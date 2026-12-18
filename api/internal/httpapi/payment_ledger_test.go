package httpapi

import (
	"context"
	"net/http"
	"testing"
)

// TestPaymentLedgerForEUR prüft das Zahlungsbuch (Zuflussprinzip): manuelle Zahlung mit Datum,
// Bankabgleich mit Buchungstag, Ausgleich durch den Trigger, Datumskorrektur und das Bezahldatum
// von Ausgaben.
func TestPaymentLedgerForEUR(t *testing.T) {
	e := setup(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Zufluss GmbH"}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)
	newInvoice := func(title string) string {
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId":"`+custID+`","title":"`+title+`","date":"2026-11-20","dueDate":"2026-12-04",
			"taxRegime":"standard",
			"items":[{"name":"Beratung","unit":"Std","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]
		}`)
		e.expect(http.StatusCreated, st, inv)
		return inv["id"].(string)
	}
	payments := func(invID string) []any {
		st, res := e.do("GET", "/v1/invoices/"+invID+"/payments", userA, tenantA, "")
		e.expect(http.StatusOK, st, res)
		return res["items"].([]any)
	}

	// 1) Manuelle Teilzahlung mit Datum im Folgejahr, Rest ohne Datum (heute).
	invID := newInvoice("Dezemberleistung")
	st, paid := e.do("POST", "/v1/invoices/"+invID+"/payment", userA, tenantA, `{"amountCents":5000,"paidOn":"2026-12-01"}`)
	e.expect(http.StatusOK, st, paid)
	st, paid = e.do("POST", "/v1/invoices/"+invID+"/payment", userA, tenantA, `{"amountCents":6900}`)
	e.expect(http.StatusOK, st, paid)
	items := payments(invID)
	if len(items) != 2 {
		t.Fatalf("expected 2 ledger entries, got %v", items)
	}
	first := items[0].(map[string]any)
	if first["paidOn"] != "2026-12-01" || first["amountCents"] != float64(5000) || first["source"] != "manual" || first["estimated"] != false {
		t.Fatalf("unexpected first entry: %v", first)
	}

	// 2) Zahlungsdatum in der Zukunft wird abgelehnt.
	inv2 := newInvoice("Zukunft")
	st, bad := e.do("POST", "/v1/invoices/"+inv2+"/payment", userA, tenantA, `{"amountCents":100,"paidOn":"2099-01-01"}`)
	e.expect(http.StatusUnprocessableEntity, st, bad)

	// 3) Bankabgleich bucht mit dem Buchungstag.
	st, accs := e.do("GET", "/v1/payment-accounts", userA, tenantA, "")
	e.expect(http.StatusOK, st, accs)
	accID := accs["items"].([]any)[0].(map[string]any)["id"].(string)
	st, btx := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{
		"paymentAccountId":"`+accID+`","bookingDate":"2026-12-03","counterparty":"Zufluss GmbH","purpose":"Zukunft","amountCents":11900
	}`)
	e.expect(http.StatusCreated, st, btx)
	st, m := e.do("POST", "/v1/bank-transactions/"+btx["id"].(string)+"/match", userA, tenantA, `{"invoiceId":"`+inv2+`"}`)
	e.expect(http.StatusOK, st, m)
	items = payments(inv2)
	if len(items) != 1 || items[0].(map[string]any)["paidOn"] != "2026-12-03" || items[0].(map[string]any)["source"] != "bank" {
		t.Fatalf("bank match should book on booking date: %v", items)
	}

	// 4) Ändert ein Weg paid_cents ohne Buchung (etwa der sevDesk-Abgleich), gleicht der Trigger
	//    mit einem geschätzten Eintrag aus; das Datum lässt sich danach korrigieren.
	inv3 := newInvoice("Ausgleich")
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE invoices SET paid_cents = 11900, status = 'paid' WHERE id = $1`, inv3); err != nil {
		t.Fatal(err)
	}
	items = payments(inv3)
	adj := items[0].(map[string]any)
	if len(items) != 1 || adj["source"] != "adjustment" || adj["estimated"] != true || adj["amountCents"] != float64(11900) {
		t.Fatalf("trigger should balance the ledger: %v", items)
	}
	st, fixed := e.do("PATCH", "/v1/invoices/"+inv3+"/payments/"+adj["id"].(string), userA, tenantA, `{"paidOn":"2026-12-10"}`)
	e.expect(http.StatusOK, st, fixed)
	if fixed["paidOn"] != "2026-12-10" || fixed["estimated"] != false {
		t.Fatalf("date correction failed: %v", fixed)
	}

	// 5) Ausgaben: Bezahldatum explizit, sonst Belegdatum; offen ohne Datum.
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"voucherType":"expense","title":"Software","vendor":"Anbieter","category":"Software","expenseDate":"2026-11-29",
		"netCents":10000,"taxRate":1900,"status":"paid","paidOn":"2026-12-02"
	}`)
	e.expect(http.StatusCreated, st, exp)
	if exp["paidOn"] != "2026-12-02" || exp["paidOnEstimated"] != false {
		t.Fatalf("expense paidOn: %v", exp)
	}
	st, exp2 := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"voucherType":"expense","title":"Büro","vendor":"Händler","category":"Büro","expenseDate":"2026-12-15",
		"netCents":5000,"taxRate":1900,"status":"paid"
	}`)
	e.expect(http.StatusCreated, st, exp2)
	if exp2["paidOn"] != "2026-12-15" {
		t.Fatalf("expense paidOn should default to expense date: %v", exp2)
	}
	st, exp3 := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"voucherType":"expense","title":"Offen","vendor":"Händler","category":"Büro","expenseDate":"2026-12-15",
		"netCents":5000,"taxRate":1900,"status":"open"
	}`)
	e.expect(http.StatusCreated, st, exp3)
	if exp3["paidOn"] != nil {
		t.Fatalf("open expense must not have paidOn: %v", exp3)
	}
}
