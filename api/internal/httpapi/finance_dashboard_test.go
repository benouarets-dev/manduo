package httpapi

import (
	"net/http"
	"testing"
)

func TestFinanceDashboardRevenueExpensesProfitAndOpenReceivables(t *testing.T) {
	e := setupSales(t)

	// Rechnungsprofil & vollständigen Kunden anlegen.
	st, bp := e.do("PUT", "/v1/billing-profile", userA, tenantA, `{
		"name":"Manduo Finance GmbH",
		"street":"Musterweg 1",
		"postalCode":"10115",
		"city":"Berlin",
		"vatId":"DE123456789",
		"email":"finance@manduo.test",
		"estimatedProfitTaxBps":3050,
		"iban":"DE89370400440532013000"
	}`)
	e.expect(http.StatusOK, st, bp)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind":"organization",
		"name":"Acme Kunde GmbH",
		"email":"acme@test.de",
		"street":"Hauptstraße 10",
		"postalCode":"80331",
		"city":"München",
		"country":"DE"
	}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)

	// Artikel mit Einkaufspreis (20,00 € netto EK -> 100,00 € netto VK) anlegen.
	st, art := e.do("POST", "/v1/articles", userA, tenantA, `{
		"number":"ART-FIN-1",
		"name":"Hardware-Paket",
		"unit":"Stk",
		"priceCents":10000,
		"purchasePriceCents":2000,
		"taxRate":1900
	}`)
	e.expect(http.StatusCreated, st, art)
	artID := art["id"].(string)

	// 1) Ausgestellte Rechnung im März 2026 (2 Stk = 200,00 € netto, 38,00 € USt, 238,00 € brutto, EK = 40,00 €).
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"title":"Lieferung März",
		"date":"2026-03-10",
		"dueDate":"2026-03-24",
		"items":[
			{"articleId":"`+artID+`","name":"Hardware-Paket","unit":"Stk","quantityMilli":2000,"priceCents":10000,"taxRate":1900}
		]
	}`)
	e.expect(http.StatusCreated, st, inv)

	// 2) Betriebsausgabe im März 2026 (50,00 € netto, 19 % = 9,50 € Vorsteuer, 59,50 € brutto).
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"title":"Cloud Hosting",
		"vendor":"Hetzner",
		"category":"Hosting & Cloud",
		"expenseDate":"2026-03-15",
		"netCents":5000,
		"taxRate":1900,
		"status":"paid",
		"reference":"HETZ-2026-03"
	}`)
	e.expect(http.StatusCreated, st, exp)
	expID := exp["id"].(string)
	if exp["taxCents"] != float64(950) || exp["grossCents"] != float64(5950) {
		t.Fatalf("unexpected expense totals: %v", exp)
	}

	// 3) Finanz-Dashboard für 2026 abrufen und alle Kennzahlen prüfen.
	st, dash := e.do("GET", "/v1/dashboard/finance?year=2026", userA, tenantA, "")
	e.expect(http.StatusOK, st, dash)

	// Umsatz: 20.000 Cent netto, 3.800 Cent USt, 23.800 Cent brutto
	if dash["revenueNetCents"] != float64(20000) || dash["revenueTaxCents"] != float64(3800) || dash["revenueGrossCents"] != float64(23800) {
		t.Fatalf("unexpected revenue: %v", dash)
	}
	// Ausgaben: 5.000 Cent Beleg + 4.000 Cent EK = 9.000 Cent netto
	if dash["directExpensesNetCents"] != float64(5000) || dash["cogsNetCents"] != float64(4000) || dash["expensesNetCents"] != float64(9000) {
		t.Fatalf("unexpected expenses: direct=%v cogs=%v total=%v", dash["directExpensesNetCents"], dash["cogsNetCents"], dash["expensesNetCents"])
	}
	// Gewinn netto: 20.000 - 9.000 = 11.000 Cent
	if dash["profitNetCents"] != float64(11000) {
		t.Fatalf("expected profitNetCents=11000, got %v", dash["profitNetCents"])
	}
	if dash["estimatedProfitTaxBps"] != float64(3050) || dash["estimatedProfitTaxCents"] != float64(3355) {
		t.Fatalf("unexpected profit tax rate or estimate: rate=%v estimate=%v", dash["estimatedProfitTaxBps"], dash["estimatedProfitTaxCents"])
	}
	// USt-Saldo: 3.800 - 950 = 2.850 Cent
	if dash["vatBalanceCents"] != float64(2850) {
		t.Fatalf("expected vatBalanceCents=2850, got %v", dash["vatBalanceCents"])
	}
	// Offene & überfällige Forderung (Fälligkeit 2026-03-24 liegt in der Vergangenheit).
	if dash["openCount"] != float64(1) || dash["openGrossCents"] != float64(23800) {
		t.Fatalf("unexpected open receivables: count=%v gross=%v", dash["openCount"], dash["openGrossCents"])
	}

	// 12 Monats-Einträge, März (Index 2) enthält Umsatz, Ausgaben und Gewinn.
	months := dash["months"].([]any)
	if len(months) != 12 {
		t.Fatalf("expected 12 months, got %d", len(months))
	}
	mar := months[2].(map[string]any)
	if mar["label"] != "Mär" || mar["revenueNetCents"] != float64(20000) || mar["expensesNetCents"] != float64(9000) || mar["profitNetCents"] != float64(11000) {
		t.Fatalf("unexpected March bucket: %v", mar)
	}
	if mar["estimatedProfitTaxCents"] != float64(3355) || months[0].(map[string]any)["estimatedProfitTaxCents"] != float64(0) {
		t.Fatalf("unexpected monthly profit tax estimate: %v", months)
	}

	// 4) Ausgabe löschen und prüfen, dass nur noch Wareneinsatz (4.000 Cent) verbleibt.
	st, del := e.do("DELETE", "/v1/expenses/"+expID, userA, tenantA, "")
	e.expect(http.StatusNoContent, st, del)

	st, dashAfter := e.do("GET", "/v1/dashboard/finance?year=2026", userA, tenantA, "")
	e.expect(http.StatusOK, st, dashAfter)
	if dashAfter["expensesNetCents"] != float64(4000) || dashAfter["profitNetCents"] != float64(16000) {
		t.Fatalf("unexpected dashboard after delete: exp=%v profit=%v", dashAfter["expensesNetCents"], dashAfter["profitNetCents"])
	}

	st, loss := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"title":"Betriebsausgabe April",
		"expenseDate":"2026-04-15",
		"netCents":12000,
		"taxRate":1900,
		"status":"paid"
	}`)
	e.expect(http.StatusCreated, st, loss)
	st, dashWithLoss := e.do("GET", "/v1/dashboard/finance?year=2026", userA, tenantA, "")
	e.expect(http.StatusOK, st, dashWithLoss)
	if dashWithLoss["profitNetCents"] != float64(4000) || dashWithLoss["estimatedProfitTaxCents"] != float64(1220) {
		t.Fatalf("unexpected estimate after a loss: profit=%v estimate=%v", dashWithLoss["profitNetCents"], dashWithLoss["estimatedProfitTaxCents"])
	}
	monthsWithLoss := dashWithLoss["months"].([]any)
	march := monthsWithLoss[2].(map[string]any)
	april := monthsWithLoss[3].(map[string]any)
	if march["estimatedProfitTaxCents"] != float64(4880) || april["estimatedProfitTaxCents"] != float64(0) {
		t.Fatalf("unexpected estimates for March and April: %v, %v", march["estimatedProfitTaxCents"], april["estimatedProfitTaxCents"])
	}
}
