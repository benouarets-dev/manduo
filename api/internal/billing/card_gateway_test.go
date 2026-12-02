package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type cardTransport func(*http.Request) (*http.Response, error)

func (fn cardTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func cardResponse(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestStripeCardSetupAndOffSessionCharge(t *testing.T) {
	setupID, invoiceID := uuid.New(), uuid.New()
	provider := cardProvider{name: "stripe", account: "acct_connected", key: "example-secret"}
	var submissions int
	g := cardGateway{client: &http.Client{Transport: cardTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.stripe.com" || r.Header.Get("Stripe-Account") != provider.account ||
			r.Header.Get("Authorization") != "Bearer "+provider.key {
			t.Fatalf("Stripe request was not scoped to the configured account: %s", r.URL)
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/customers":
			return cardResponse(200, `{"id":"cus_setup"}`)
		case "POST /v1/checkout/sessions":
			if err := r.ParseForm(); err != nil || r.Form.Get("mode") != "setup" ||
				r.Form.Get("payment_method_types[0]") != "card" || r.Form.Get("customer") != "cus_setup" {
				t.Fatalf("unexpected Stripe setup: %v, %v", r.Form, err)
			}
			return cardResponse(200, `{"id":"cs_test_setup","url":"https://checkout.stripe.com/c/setup/example"}`)
		case "GET /v1/checkout/sessions/cs_test_setup":
			return cardResponse(200, `{"status":"complete","mode":"setup","customer":"cus_setup","setup_intent":"seti_setup"}`)
		case "GET /v1/setup_intents/seti_setup":
			return cardResponse(200, `{"status":"succeeded","usage":"off_session","customer":"cus_setup",
				"payment_method":{"id":"pm_card","type":"card","customer":"cus_setup","card":{"brand":"visa","last4":"4242"}}}`)
		case "POST /v1/payment_intents":
			submissions++
			if err := r.ParseForm(); err != nil || r.Form.Get("off_session") != "true" || r.Form.Get("confirm") != "true" ||
				r.Form.Get("amount") != "1190" || r.Form.Get("payment_method") != "pm_card" ||
				r.Header.Get("Idempotency-Key") != "manduo-invoice-card-"+invoiceID.String() {
				t.Fatalf("unexpected Stripe recurring charge: %v, %v", r.Form, err)
			}
			return cardResponse(200, fmt.Sprintf(`{"id":"pi_payment","status":"succeeded","customer":"cus_setup","amount":1190,"amount_received":1190,"currency":"eur","metadata":{"manduo_invoice":%q}}`, invoiceID))
		default:
			t.Fatalf("unexpected Stripe call: %s %s", r.Method, r.URL.Path)
			return nil, nil
		}
	})}}
	ctx := context.Background()
	setup, err := g.beginSetup(ctx, provider, setupID, "Manduo Test", "https://test.example/return?setup="+setupID.String())
	if err != nil || setup.id != "cs_test_setup" {
		t.Fatalf("Stripe setup: %v, %v", setup, err)
	}
	method, err := g.confirmSetup(ctx, provider, setup)
	if err != nil || method.id != "pm_card" || method.lastFour != "4242" {
		t.Fatalf("Stripe method: %v, %v", method, err)
	}
	for range 2 {
		result, err := g.charge(ctx, cardChargeTask{invoiceID: invoiceID, provider: provider, customer: setup.customer, method: method.id, currency: "EUR", amount: 1190})
		if err != nil || result != (cardChargeResult{id: "pi_payment", state: "paid"}) {
			t.Fatalf("Stripe payment: %v, %v", result, err)
		}
	}
	if submissions != 2 {
		t.Fatalf("expected two requests with the same idempotency key, got %d", submissions)
	}
}

func TestMollieZeroAmountSetupAndRecurringCharge(t *testing.T) {
	setupID, invoiceID := uuid.New(), uuid.New()
	provider := cardProvider{name: "mollie", key: "live_example"}
	verified := false
	mode := "live"
	g := cardGateway{client: &http.Client{Transport: cardTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.mollie.com" || r.Header.Get("Authorization") != "Bearer "+provider.key {
			t.Fatalf("unexpected Mollie request: %s", r.URL)
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v2/customers":
			return cardResponse(201, `{"id":"cst_setup"}`)
		case "GET /v2/payments/tr_setup":
			status := "open"
			if verified {
				status = "authorized"
			}
			return cardResponse(200, fmt.Sprintf(`{"id":"tr_setup","status":%q,"mode":%q,"sequenceType":"first","method":"creditcard","customerId":"cst_setup","amount":{"currency":"EUR","value":"0.00"}}`, status, mode))
		case "GET /v2/customers/cst_setup/mandates":
			return cardResponse(200, `{"_embedded":{"mandates":[{"id":"mdt_card","status":"valid","method":"creditcard","details":{"cardLabel":"Mastercard","cardNumber":"1234"}}]}}`)
		case "POST /v2/payments":
			var p struct {
				SequenceType, CustomerID, MandateID, Method string
				Amount                                      mollieAmount
			}
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.CustomerID != "cst_setup" {
				t.Fatalf("invalid Mollie payload: %v, %v", p, err)
			}
			if p.SequenceType == "first" {
				if p.Amount.Value != "0.00" || p.Method != "creditcard" || p.Amount.Currency != "EUR" {
					t.Fatalf("setup must be a zero-amount card verification: %v", p)
				}
				return cardResponse(201, `{"id":"tr_setup","_links":{"checkout":{"href":"https://www.mollie.com/checkout/example"}}}`)
			}
			if p.SequenceType != "recurring" || p.Amount.Value != "11.90" || p.MandateID != "mdt_card" ||
				r.Header.Get("Idempotency-Key") != "manduo-invoice-card-"+invoiceID.String() {
				t.Fatalf("invalid recurring charge: %v", p)
			}
			return cardResponse(201, fmt.Sprintf(`{"id":"tr_charge","status":"pending","sequenceType":"recurring","customerId":"cst_setup","amount":{"currency":"EUR","value":"11.90"},"metadata":{"manduo_invoice":%q}}`, invoiceID))
		case "GET /v2/payments/tr_charge":
			return cardResponse(200, fmt.Sprintf(`{"id":"tr_charge","status":"paid","sequenceType":"recurring","customerId":"cst_setup","amount":{"currency":"EUR","value":"11.90"},"metadata":{"manduo_invoice":%q}}`, invoiceID))
		default:
			t.Fatalf("unexpected Mollie call: %s %s", r.Method, r.URL.Path)
			return nil, nil
		}
	})}}
	ctx := context.Background()
	setup, err := g.beginSetup(ctx, provider, setupID, "Manduo Test", "https://test.example/return?setup="+setupID.String())
	if err != nil || setup.id != "tr_setup" {
		t.Fatalf("Mollie setup: %v, %v", setup, err)
	}
	if _, err := g.confirmSetup(ctx, provider, setup); err != ErrCardPending {
		t.Fatalf("unconfirmed setup accepted: %v", err)
	}
	verified = true
	method, err := g.confirmSetup(ctx, provider, setup)
	if err != nil || method != (cardMethod{id: "mdt_card", brand: "Mastercard", lastFour: "1234"}) {
		t.Fatalf("Mollie mandate: %v, %v", method, err)
	}
	mode = "test"
	sandbox, err := g.confirmSetup(ctx, provider, setup)
	if err != nil || sandbox != (cardMethod{id: "mdt_card", brand: "Testkarte", lastFour: "1234"}) {
		t.Fatalf("simulated Mollie brand should be hidden: %v, %v", sandbox, err)
	}
	task := cardChargeTask{invoiceID: invoiceID, provider: provider, customer: setup.customer, method: method.id, currency: "EUR", amount: 1190}
	first, err := g.charge(ctx, task)
	if err != nil || first != (cardChargeResult{id: "tr_charge", state: "pending"}) {
		t.Fatalf("Mollie payment submission: %v, %v", first, err)
	}
	task.externalID = first.id
	paid, err := g.charge(ctx, task)
	if err != nil || paid != (cardChargeResult{id: "tr_charge", state: "paid"}) {
		t.Fatalf("Mollie payment verification: %v, %v", paid, err)
	}
}

func TestMollieCardDetailsOnlyAcceptLastFour(t *testing.T) {
	method := mollieCardMethod("mdt_test",
		mollieCardDetails{CardLabel: "Visa", CardNumber: "4242424242424242"},
		mollieCardDetails{CardNumberLast4: "4242"})
	if method.brand != "Visa" || method.lastFour != "4242" {
		t.Fatalf("unexpected card details: %q, %q", method.brand, method.lastFour)
	}
	method = mollieCardMethod("mdt_test", mollieCardDetails{CardNumber: "4242424242424242"})
	if method.lastFour != "" {
		t.Fatal("must never retain more than the last four digits")
	}
}

func TestMollieSandboxCardBrands(t *testing.T) {
	for lastFour, want := range map[string]string{
		"0005": "American Express-Testkarte",
		"9399": "Mastercard-Testkarte",
		"9996": "Visa-Testkarte",
		"1234": "Testkarte",
		"":     "Testkarte",
	} {
		if got := mollieTestCardBrand(lastFour); got != want {
			t.Errorf("sandbox card ending in %q: got %q, want %q", lastFour, got, want)
		}
	}
}
