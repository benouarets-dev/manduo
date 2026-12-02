package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestMarketplaceCardRetriesCancelUnpaidOrder(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	p.addOtto()
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"konto@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","taxNumber":"12/345/67890","iban":"DE89370400440532013000","taxRegime":"small_business"}`)
	p.as(200, "PUT", "/integrations/stalwart", `{"baseUrl":"http://127.0.0.1:1","secret":"isolated-mock-config"}`)
	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_test","apiKey":"example-test-key"}`)
	_, err := p.owner.Exec(ctx, `
INSERT INTO customer_payment_cards (tenant_id,customer_id,id,provider,provider_revision,provider_customer,provider_setup,provider_method,last_four,status)
SELECT tenant_id,$2,uuidv7(),provider,revision,'cus_test','seti_test','pm_test','1234','active'
FROM payment_providers WHERE tenant_id=$1 AND provider='stripe'`, tenantA, p.customer)
	if err != nil {
		t.Fatal(err)
	}
	article := p.as(201, "POST", "/articles", `{"name":"Paket","number":"RETRY","unit":"Paket","priceCents":4999,"taxRate":1900}`)
	pack := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Postfach","articleId":%q,"kind":"mailbox","mailboxCount":1,"quotaMb":10240,"billingCycle":"monthly"}`, article["id"]))
	base := "/mail-marketplace/checkout"
	status, quote := p.portal("GET", base+"?packageId="+pack["id"].(string), "muster", "")
	p.expect(200, status, quote)
	body, _ := json.Marshal(quote)
	status, order := p.portal("POST", base, "muster", string(body), "Idempotency-Key", "retry-checkout")
	p.expect(201, status, order)
	id := order["invoiceId"].(string)
	path := "/invoices/" + id
	invoice := p.as(200, "GET", path, "")
	if invoice["dueDate"] != quote["startOn"] {
		t.Fatalf("first card invoice must be due today: %v", invoice)
	}
	var calls int
	cards := billing.CardCollectionWorker{Pool: p.app, Box: testBox(t), Transport: cardTestTransport(func(r *http.Request) (*http.Response, error) {
		key := "manduo-invoice-card-" + id
		if calls > 0 {
			key += "-" + strconv.Itoa(calls)
		}
		if r.Method != http.MethodPost || r.Header.Get("Idempotency-Key") != key {
			t.Fatalf("unexpected payment request for attempt %d", calls)
		}
		calls++
		return &http.Response{StatusCode: http.StatusPaymentRequired, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"card declined"}}`))}, nil
	})}
	tick := func() {
		t.Helper()
		if err := cards.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	for number, hours := range []int{4, 12, 24} {
		var scheduled int
		var state string
		err := p.owner.QueryRow(ctx, `SELECT state, EXTRACT(EPOCH FROM (next_check_at-checkout_started_at))::int/3600 FROM subscription_card_charges WHERE invoice_id=$1`, id).Scan(&state, &scheduled)
		if err != nil || state != "failed" || scheduled != hours {
			t.Fatalf("wrong retry schedule: %s %d %v", state, scheduled, err)
		}
		tick()
		if calls != number+1 {
			t.Fatal("retry before scheduled time")
		}
		if number == 1 {
			for _, tc := range []struct {
				user string
				want int
			}{{"otto", 403}, {"muster", 204}, {"muster", 409}} {
				code, out := p.portal("POST", path+"/retry-card-payment", tc.user, "")
				p.expect(tc.want, code, out)
			}
		} else if _, err := p.owner.Exec(ctx, `UPDATE subscription_card_charges SET next_check_at=now() WHERE invoice_id=$1`, id); err != nil {
			t.Fatal(err)
		}
		tick()
	}
	tick()
	if calls != 4 || p.as(200, "GET", path, "")["status"] != "cancelled" {
		t.Fatalf("unpaid order was not cancelled after four total attempts: %d", calls)
	}
	var reversed, closed bool
	err = p.owner.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM invoices s JOIN invoices i ON i.tenant_id=s.tenant_id AND s.cancelled_invoice_id=i.id
    WHERE i.id=$1 AND s.type='cancellation' AND s.gross_cents=-i.gross_cents),
  EXISTS(SELECT 1 FROM mail_storage_orders o JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
    JOIN recurring_invoices r ON r.tenant_id=s.tenant_id AND r.subscription_id=s.id
    WHERE o.invoice_id=$1 AND o.status='ended' AND s.status='cancelled' AND NOT r.active)`, id).Scan(&reversed, &closed)
	if err != nil || !reversed || !closed || p.count(`SELECT count(*) FROM online_payments`) != 0 {
		t.Fatalf("incomplete cancellation or incorrect payment booking: %v %v %v", reversed, closed, err)
	}
}

// Druckguthaben per Karte: Der Worker belastet die Karte (statt den Kauf zu überspringen),
// der Kunde kann erneut starten, und nach allen Fehlversuchen wird der Kauf storniert.
func TestPrintCreditCardChargeRetriesAndCancels(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"konto@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","taxNumber":"12/345/67890","iban":"DE89370400440532013000","taxRegime":"small_business"}`)
	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_test","apiKey":"example-test-key"}`)
	if _, err := p.owner.Exec(ctx, `
INSERT INTO customer_payment_cards (tenant_id,customer_id,id,provider,provider_revision,provider_customer,provider_setup,provider_method,last_four,status)
SELECT tenant_id,$2,uuidv7(),provider,revision,'cus_test','seti_test','pm_test','1234','active'
FROM payment_providers WHERE tenant_id=$1 AND provider='stripe'`, tenantA, p.customer); err != nil {
		t.Fatal(err)
	}
	article := p.as(201, "POST", "/articles", `{"name":"Druckguthaben 10 €","number":"DR-10","unit":"Stk","priceCents":1000,"taxRate":1900}`)
	pack := p.as(201, "POST", "/print/credit-packs", fmt.Sprintf(`{"name":"Druckguthaben 10 €","articleId":%q,"creditCents":1000,"active":true}`, article["id"]))

	status, cart := p.portal("GET", "/mail-marketplace/cart/checkout?creditPackId="+pack["id"].(string), "muster", "")
	p.expect(200, status, cart)
	if q := cart["creditQuotes"].([]any)[0].(map[string]any); q["payment"] != "card" {
		t.Fatalf("expected card payment: %v", q)
	}
	body, _ := json.Marshal(cart)
	status, bought := p.portal("POST", "/mail-marketplace/cart/checkout", "muster", string(body), "Idempotency-Key", "credit-card-1")
	p.expect(201, status, bought)
	id := bought["creditOrders"].([]any)[0].(map[string]any)["invoiceId"].(string)

	var calls int
	cards := billing.CardCollectionWorker{Pool: p.app, Box: testBox(t), Transport: cardTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusPaymentRequired, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"card declined"}}`))}, nil
	})}
	if err := cards.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := p.owner.QueryRow(ctx, `SELECT state FROM subscription_card_charges WHERE invoice_id=$1`, id).Scan(&state); err != nil || calls != 1 || state != "failed" {
		t.Fatalf("credit card charge must be attempted, got state=%s calls=%d err=%v", state, calls, err)
	}
	// Der Kunde startet die Kartenzahlung erneut.
	code, out := p.portal("POST", "/invoices/"+id+"/retry-card-payment", "muster", "")
	p.expect(204, code, out)
	for range 4 {
		if _, err := p.owner.Exec(ctx, `UPDATE subscription_card_charges SET next_check_at=now() WHERE invoice_id=$1`, id); err != nil {
			t.Fatal(err)
		}
		if err := cards.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var orderStatus string
	if err := p.owner.QueryRow(ctx, `SELECT status FROM print_credit_orders WHERE invoice_id=$1`, id).Scan(&orderStatus); err != nil || orderStatus != "cancelled" {
		t.Fatalf("credit order must be cancelled after failed attempts: %s %v", orderStatus, err)
	}
	if p.as(200, "GET", "/invoices/"+id, "")["status"] != "cancelled" {
		t.Fatal("credit invoice must be cancelled")
	}
	if _, account := p.portal("GET", "/print/credit", "muster", ""); account["balanceCents"] != float64(0) {
		t.Fatalf("no credit without payment: %v", account)
	}
}
