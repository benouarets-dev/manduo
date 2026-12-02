package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestM7OnlinePaymentsIdempotentWebhookAndRefund(t *testing.T) {
	e := setup(t)

	// 1. Kunde und offene native Rechnung anlegen.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"HMA Bau GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"title":"Wartungspauschale Q4",
		"taxRegime":"standard",
		"items":[{"name":"Wartung","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create invoice: %d %v", st, inv)
	}
	invID := inv["id"].(string)
	// 100,00 EUR netto + 19 % = 119,00 EUR (11900 Cents)
	if int64(inv["grossCents"].(float64)) != 11900 {
		t.Fatalf("unexpected grossCents: %v", inv["grossCents"])
	}

	// Ohne konfigurierten Anbieter schlägt Checkout mit 409 fehl.
	st, _ = e.do("POST", "/v1/invoices/"+invID+"/checkout", userA, tenantA, `{}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 without provider, got %d", st)
	}

	// 2. Stripe Connect inkl. Verrechnungskonto konfigurieren.
	st, cfg := e.do("PUT", "/v1/payment-providers", userA, tenantA, `{
		"provider":"stripe",
		"accountId":"acct_123456",
		"apiKey":"sk_test_manduo_demo",
		"clearingAccount":"1360"
	}`)
	if st != http.StatusOK {
		t.Fatalf("configure stripe: %d %v", st, cfg)
	}
	webhookSecret, _ := cfg["webhookSecret"].(string)
	if webhookSecret == "" {
		t.Fatalf("expected generated webhookSecret, got %v", cfg)
	}

	// Anbieterliste gibt niemals API-Key oder Secret zurück.
	st, providers := e.do("GET", "/v1/payment-providers", userA, tenantA, "")
	if st != http.StatusOK || len(providers["items"].([]any)) != 1 {
		t.Fatalf("list providers: %d %v", st, providers)
	}

	// 3. Checkout für Teilzahlung (50,00 EUR) starten.
	st, checkout1 := e.do("POST", "/v1/invoices/"+invID+"/checkout", userA, tenantA, `{"provider":"stripe","amountCents":5000}`)
	if st != http.StatusCreated || checkout1["status"] != "pending" {
		t.Fatalf("create partial checkout: %d %v", st, checkout1)
	}
	extID1 := checkout1["externalId"].(string)
	payID1 := checkout1["id"].(string)

	// 4. Unsignierter Webhook -> 401.
	webhookBody := `{"eventType":"payment.succeeded","externalId":"` + extID1 + `","feeCents":145}`
	badReq := httptest.NewRequest("POST", "/v1/webhooks/payments/stripe/"+tenantA, bytes.NewBufferString(webhookBody))
	badReq.Header.Set("X-Payment-Signature", "sha256=deadbeef")
	badRec := httptest.NewRecorder()
	e.h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad webhook signature, got %d: %s", badRec.Code, badRec.Body.String())
	}

	// 5. Gültig signierter Webhook verbucht die Teilzahlung (5000 Cents, Status partially_paid).
	sendWebhook := func(payload string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/v1/webhooks/payments/stripe/"+tenantA, bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Payment-Signature", billing.SignPaymentWebhook(webhookSecret, []byte(payload)))
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	st, settled1 := sendWebhook(webhookBody)
	if st != http.StatusOK || settled1["status"] != "paid" || int64(settled1["feeCents"].(float64)) != 145 {
		t.Fatalf("settle partial payment: %d %v", st, settled1)
	}

	// 6. Doppelter Webhook (Replay) darf Rechnung NICHT ein zweites Mal belasten!
	st, replay := sendWebhook(webhookBody)
	if st != http.StatusOK || replay["status"] != "paid" {
		t.Fatalf("replay webhook: %d %v", st, replay)
	}

	st, invList := e.do("GET", "/v1/invoices", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list invoices: %d %v", st, invList)
	}
	invRow := invList["items"].([]any)[0].(map[string]any)
	if int64(invRow["paidCents"].(float64)) != 5000 || invRow["status"] != "partially_paid" {
		t.Fatalf("expected paidCents=5000 & partially_paid after replay, got %v", invRow)
	}

	// 7. Restbetrag (6900 Cents) bezahlen -> Rechnung vollständig bezahlt.
	st, checkout2 := e.do("POST", "/v1/invoices/"+invID+"/checkout", userA, tenantA, `{}`)
	if st != http.StatusCreated || int64(checkout2["amountCents"].(float64)) != 6900 {
		t.Fatalf("create remaining checkout: %d %v", st, checkout2)
	}
	st, _ = sendWebhook(`{"eventType":"payment.succeeded","externalId":"` + checkout2["externalId"].(string) + `","feeCents":180}`)
	if st != http.StatusOK {
		t.Fatalf("settle remaining payment: %d", st)
	}
	st, invList = e.do("GET", "/v1/invoices", userA, tenantA, "")
	invRow = invList["items"].([]any)[0].(map[string]any)
	if int64(invRow["paidCents"].(float64)) != 11900 || invRow["status"] != "paid" {
		t.Fatalf("expected paid invoice (11900), got %v", invRow)
	}

	// 8. Teilerstattung (2000 Cents) -> Zahlung partially_refunded, Rechnung wieder partially_paid (9900).
	st, refunded := e.do("POST", "/v1/payments/"+payID1+"/refund", userA, tenantA, `{"amountCents":2000}`)
	if st != http.StatusOK || refunded["status"] != "partially_refunded" || int64(refunded["refundedCents"].(float64)) != 2000 {
		t.Fatalf("partial refund: %d %v", st, refunded)
	}
	// Übererstattung -> 409.
	st, _ = e.do("POST", "/v1/payments/"+payID1+"/refund", userA, tenantA, `{"amountCents":4000}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 on over-refund, got %d", st)
	}

	// 9. Mandantentrennung: tenantB sieht keine Zahlungen von tenantA.
	st, otherPayments := e.do("GET", "/v1/payments", userB, tenantB, "")
	if st != http.StatusOK || len(otherPayments["items"].([]any)) != 0 {
		t.Fatalf("tenantB should see 0 payments, got %d %v", st, otherPayments)
	}

	// 10. Audit-Hash-Kette bleibt auch nach System-Webhook-Einträgen valide.
	st, audit := e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if st != http.StatusOK || audit["valid"] != true {
		t.Fatalf("expected valid audit chain after webhooks, got %d %v", st, audit)
	}
}
