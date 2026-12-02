package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/google/uuid"
)

type cardTestTransport func(*http.Request) (*http.Response, error)

func (fn cardTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestPortalSavedCardCollection(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	ctx := context.Background()
	status, methods := p.portal("GET", "/payment-card", "muster", "")
	e.expect(200, status, methods)
	if len(methods["providers"].([]any)) != 0 || methods["card"] != nil {
		t.Fatalf("disabled provider exposed a card option: %v", methods)
	}
	setupBody := `{"provider":"stripe","returnOrigin":"https://hcp.example","consent":true}`
	status, body := p.portal("POST", "/payment-card/setup", "muster", setupBody)
	e.expect(409, status, body)
	status, body = p.portal("POST", "/payment-card/setup", "otto", setupBody)
	e.expect(403, status, body)
	status, body = p.portal("POST", "/payment-card/setup", "muster", `{"provider":"stripe","consent":false}`)
	e.expect(422, status, body)

	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_test","apiKey":"example-test-key"}`)
	status, body = p.portal("POST", "/payment-card/setup", "muster", setupBody)
	e.expect(422, status, body)
	cardID := uuid.New()
	_, err := e.owner.Exec(ctx, `
INSERT INTO customer_payment_cards (tenant_id,customer_id,id,provider,provider_revision,provider_customer,
 provider_setup,provider_method,brand,last_four,status)
SELECT tenant_id,$2,$3,provider,revision,'cus_test','cs_test','pm_test','visa','4242','active'
FROM payment_providers WHERE tenant_id=$1 AND provider='stripe'`, tenantA, p.customer, cardID)
	if err != nil {
		t.Fatal(err)
	}
	status, methods = p.portal("GET", "/payment-card", "muster", "")
	e.expect(200, status, methods)
	card := methods["card"].(map[string]any)
	if card["lastFour"] != "4242" || len(card) != 4 {
		t.Fatalf("unexpected public card fields: %v", card)
	}
	for _, replacement := range []string{"", `,"replaceCardId":"00000000-0000-7000-8000-000000000008"`} {
		status, response := p.portal("POST", "/payment-card/setup", "muster",
			`{"provider":"stripe","consent":true`+replacement+`}`)
		e.expect(409, status, response)
		if response["code"] != "payment_card_replacement_changed" {
			t.Fatalf("unexpected replacement error: %v", response)
		}
	}
	status, body = p.portal("POST", "/payment-card/setup/00000000-0000-7000-8000-000000000009/confirm", "muster", "")
	e.expect(404, status, body)

	pkg := p.as(201, "POST", "/stalwart/packages", `{"name":"Wartung","service":"Website","billingCycle":"monthly"}`)
	booking := p.as(201, "POST", "/customers/"+p.customer+"/stalwart/subscriptions", fmt.Sprintf(`{"packageId":%q}`, pkg["id"]))
	template := p.as(201, "POST", "/recurring-invoices",
		fmt.Sprintf(`{"customerId":%q,"subscriptionId":%q,"title":"Abo Rechnung","interval":"monthly","nextRunDate":"2026-01-01",
		"items":[{"name":"Wartung","unit":"Monat","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, p.customer, booking["id"]))
	path := "/recurring-invoices/" + template["id"].(string) + "/run"
	invoice := p.as(201, "POST", path, "")
	invoiceID := invoice["id"].(string)
	var scheduledAtDueDate bool
	if err := e.owner.QueryRow(ctx, `SELECT c.next_check_at = (i.due_date::timestamp AT TIME ZONE 'Europe/Berlin')
FROM subscription_card_charges c JOIN invoices i ON i.tenant_id=c.tenant_id AND i.id=c.invoice_id WHERE c.invoice_id=$1`, invoiceID).Scan(&scheduledAtDueDate); err != nil || !scheduledAtDueDate {
		t.Fatalf("recurring invoice should be collected on its due date: %v", err)
	}
	invoicePath := "/invoices/" + invoiceID
	paymentCount := 0
	worker := billing.CardCollectionWorker{Pool: e.app, Box: testBox(t), Transport: cardTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.stripe.com" || r.Header.Get("Stripe-Account") != "acct_test" {
			t.Fatalf("unexpected provider call to %s", r.URL)
		}
		switch r.Method {
		case "POST":
			if r.URL.Path != "/v1/payment_intents" || r.Header.Get("Idempotency-Key") != "manduo-invoice-card-"+invoiceID {
				t.Fatalf("bad charge key or path: %s", r.URL.Path)
			}
			paymentCount++
		case "GET":
			if r.URL.Path != "/v1/payment_intents/pi_test_collection" {
				t.Fatalf("wrong payment id: %s", r.URL.Path)
			}
		default:
			t.Fatalf("unexpected provider method: %s", r.Method)
		}
		providerStatus, received := "processing", 0
		if r.Method == "GET" {
			providerStatus, received = "succeeded", int(invoice["grossCents"].(float64))
		}
		raw, err := json.Marshal(map[string]any{
			"id": "pi_test_collection", "status": providerStatus, "customer": "cus_test",
			"amount": invoice["grossCents"], "amount_received": received, "currency": "eur",
			"metadata": map[string]string{"manduo_invoice": invoiceID},
		})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}
	for range 2 {
		if err := worker.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	current := p.as(200, "GET", invoicePath, "")
	if current["cardChargeState"] != "pending" || current["paidCents"] != float64(0) || paymentCount != 1 {
		t.Fatalf("unsettled charge was misbooked or retried: %v; %d", current, paymentCount)
	}
	status, body = p.portal("POST", invoicePath+"/checkout", "muster", `{}`)
	e.expect(409, status, body)
	if body["code"] != "invoice_card_charge_pending" {
		t.Fatalf("unexpected checkout error for pending card: %v", body)
	}

	if _, err := e.owner.Exec(ctx, "UPDATE subscription_card_charges SET next_check_at = now() WHERE invoice_id=$1", invoiceID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := worker.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	paid := p.as(200, "GET", invoicePath, "")
	if paid["cardChargeState"] != "paid" || paid["status"] != "paid" || paid["paidCents"] != paid["grossCents"] {
		t.Fatalf("confirmed charge not reconciled: %v", paid)
	}
	if paymentCount != 1 || e.count("SELECT count(*) FROM online_payments") != 1 {
		t.Fatal("automatic invoice was collected more than once")
	}
	payments := p.as(200, "GET", "/payments?invoiceId="+invoiceID, "")["items"].([]any)
	paymentID := payments[0].(map[string]any)["id"].(string)
	if refund := p.as(409, "POST", "/payments/"+paymentID+"/refund", `{"amountCents":100}`); refund["code"] != "card_refund_at_provider" {
		t.Fatalf("provider charge was accepted by the local refund flow: %v", refund)
	}
	status, body = p.portal("DELETE", "/payment-card", "muster", "")
	e.expect(204, status, body)
	next := p.as(201, "POST", path, "")
	if next["cardChargeState"] != nil {
		t.Fatalf("retired card scheduled another charge: %v", next)
	}
}

func TestPortalCardLegal(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_test","apiKey":"example-test-key"}`)
	p.as(422, "PUT", "/payment-card/legal", `{"terms":"  "}`)
	initial := p.as(200, "GET", "/payment-card/legal", "")
	if initial["revision"] != nil {
		t.Fatalf("unexpected initial version: %v", initial)
	}
	previousTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })
	providerCalls, allowCheckout := 0, false
	http.DefaultTransport = cardTestTransport(func(r *http.Request) (*http.Response, error) {
		if !allowCheckout || r.URL.Host != "api.stripe.com" || r.Method != "POST" {
			t.Errorf("unexpected card provider request: %s", r.URL)
			return nil, fmt.Errorf("unexpected provider request")
		}
		var body string
		switch r.URL.Path {
		case "/v1/customers":
			body = `{"id":"cus_legal"}`
		case "/v1/checkout/sessions":
			body = `{"id":"cs_legal","url":"https://checkout.stripe.com/c/pay/test"}`
		default:
			return nil, fmt.Errorf("unexpected provider path: %s", r.URL.Path)
		}
		providerCalls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	checkSetup := func(revision string, terms, privacy bool, field string) {
		t.Helper()
		status, body := p.portal("POST", "/payment-card/setup", "muster", fmt.Sprintf(
			`{"provider":"stripe","returnOrigin":"https://benouarets.manduo.app","consent":true,"legalRevision":%q,"termsAccepted":%t,"privacyAcknowledged":%t}`,
			revision, terms, privacy))
		e.expect(422, status, body)
		if fields, _ := body["errors"].(map[string]any); fields[field] == nil {
			t.Fatalf("expected %q validation error: %v", field, body)
		}
	}
	checkSetup(uuid.NewString(), true, true, "legalRevision")

	privacyOnly := p.as(200, "PATCH", "/payment-card/legal", `{"privacyNotice":"## Datenschutz"}`)
	if privacyOnly["terms"] != "" || privacyOnly["privacyNotice"] != "## Datenschutz" {
		t.Fatalf("privacy document could not be saved on its own: %v", privacyOnly)
	}
	checkSetup(privacyOnly["revision"].(string), true, true, "legalRevision")
	termsOnly := p.as(200, "PATCH", "/payment-card/legal", `{"terms":"## Bedingungen"}`)
	if termsOnly["terms"] != "## Bedingungen" || termsOnly["privacyNotice"] != "## Datenschutz" {
		t.Fatalf("saving terms overwrote privacy text: %v", termsOnly)
	}
	next := p.as(200, "PATCH", "/payment-card/legal", `{"privacyNotice":"**Hinweis**"}`)
	if next["terms"] != "## Bedingungen" || next["privacyNotice"] != "**Hinweis**" ||
		next["revision"] == termsOnly["revision"] {
		t.Fatalf("privacy update did not retain terms and advance revision: %v", next)
	}

	text := `{"terms":"Bedingungen A","privacyNotice":"Ergänzender Hinweis"}`
	first := p.as(200, "PUT", "/payment-card/legal", text)
	unchanged := p.as(200, "PUT", "/payment-card/legal", text)
	if first["revision"] != unchanged["revision"] {
		t.Fatalf("unchanged text received a new revision: %v", unchanged)
	}
	status, portal := p.portal("GET", "/payment-card", "muster", "")
	e.expect(200, status, portal)
	legal := portal["legal"].(map[string]any)
	if legal["revision"] != first["revision"] || legal["terms"] != "Bedingungen A" ||
		legal["privacyNotice"] != "Ergänzender Hinweis" {
		t.Fatalf("portal texts differ from settings: %v", legal)
	}
	status, other := e.do("GET", "/v1/payment-card/legal", userB, tenantB, "")
	e.expect(200, status, other)
	if other["revision"] != nil {
		t.Fatalf("other tenant can see the policy: %v", other)
	}

	revision := first["revision"].(string)
	checkSetup(revision, false, true, "termsAccepted")
	checkSetup(revision, true, false, "termsAccepted")
	updated := p.as(200, "PUT", "/payment-card/legal", `{"terms":"Bedingungen B"}`)
	if updated["revision"] == revision {
		t.Fatalf("updated text did not receive a new revision: %v", updated)
	}
	checkSetup(revision, true, true, "legalRevision")

	allowCheckout = true
	status, checkout := p.portal("POST", "/payment-card/setup", "muster", fmt.Sprintf(
		`{"provider":"stripe","returnOrigin":"https://benouarets.manduo.app","consent":true,"legalRevision":%q,"termsAccepted":true,"privacyAcknowledged":true}`,
		updated["revision"]))
	e.expect(201, status, checkout)
	if providerCalls != 2 {
		t.Fatalf("unexpected number of provider calls: %d", providerCalls)
	}
	p.as(200, "PUT", "/payment-card/legal", `{"terms":"Bedingungen C"}`)
	var acceptedRevision, acceptedTerms string
	err := e.owner.QueryRow(context.Background(), `
SELECT legal_snapshot->>'revision', legal_snapshot->>'terms'
FROM customer_payment_cards WHERE tenant_id=$1 AND customer_id=$2 AND provider_setup='cs_legal'`, tenantA, p.customer).
		Scan(&acceptedRevision, &acceptedTerms)
	if err != nil || acceptedRevision != updated["revision"] || acceptedTerms != "Bedingungen B" {
		t.Fatalf("setup did not retain the accepted version: %q, %q, %v", acceptedRevision, acceptedTerms, err)
	}

}
