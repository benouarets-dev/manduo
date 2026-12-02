package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestMollieCheckoutUsesProviderURLAndReconcilesPayment(t *testing.T) {
	ctx := context.Background()
	p, _ := setupPortal(t)
	p.as(200, "PUT", "/payment-providers", `{"provider":"mollie","apiKey":"test_mock_key"}`)
	inv := p.as(201, "POST", "/invoices", fmt.Sprintf(`{"customerId":%q,"title":"Mollie","items":[{"name":"Leistung","unit":"Stk","quantityMilli":1000,"priceCents":1000,"taxRate":0}]}`, p.customer))
	invoiceID := inv["id"].(string)
	invoicePath := "/invoices/" + invoiceID
	var created int
	remoteStatus := "open"
	keys := map[string]bool{}
	transport := cardTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.mollie.com" || r.Header.Get("Authorization") != "Bearer test_mock_key" {
			t.Fatal("unexpected Mollie API request")
		}
		if r.Method == http.MethodPost {
			key := r.Header.Get("Idempotency-Key")
			if r.URL.Path != "/v2/payments" || key == "" || keys[key] {
				t.Fatalf("unexpected Mollie creation: %s", r.URL.Path)
			}
			keys[key] = true
			var input struct {
				RedirectURL string
				Amount      map[string]string
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil ||
				!strings.HasSuffix(input.RedirectURL, "/billing/invoices") ||
				input.Amount["currency"] != "EUR" || input.Amount["value"] != "10.00" {
				t.Fatalf("invalid Mollie payment input: %v %v", input, err)
			}
			created++
		} else if r.Method != http.MethodGet || r.URL.Path != fmt.Sprintf("/v2/payments/tr_actual%d", created) {
			t.Fatalf("unexpected Mollie verification: %s %s", r.Method, r.URL.Path)
		}
		raw := fmt.Sprintf(`{"id":"tr_actual%d","status":%q,"amount":{"currency":"EUR","value":"10.00"},"metadata":{"manduo_invoice":%q},"_links":{"checkout":{"href":"https://www.mollie.com/checkout/select-method/hosted%d"}}}`,
			created, remoteStatus, invoiceID, created)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	p.h = newHandler(p.app, testAuthenticator{}, testBox(t), slog.New(slog.NewTextHandler(io.Discard, nil)), nil, transport)
	start := func(want int) map[string]any {
		t.Helper()
		code, out := p.portal("POST", invoicePath+"/checkout", "muster", "{}")
		p.expect(want, code, out)
		return out
	}
	first := start(201)
	if first["checkoutUrl"] != "https://www.mollie.com/checkout/select-method/hosted1" || first["externalId"] != "tr_actual1" ||
		start(201)["id"] != first["id"] || created != 1 {
		t.Fatalf("checkout must use and reuse the Mollie response: %v", first)
	}
	p.as(409, "POST", invoicePath+"/cancel", "")
	worker := billing.CardCollectionWorker{Pool: p.app, Box: testBox(t), Transport: transport}
	tick := func() {
		t.Helper()
		if err := worker.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if got := p.as(200, "GET", invoicePath, "")["paidCents"]; got != float64(0) {
		t.Fatalf("pending checkout was booked as paid: %v", got)
	}
	remoteStatus = "expired"
	if _, err := p.owner.Exec(ctx, `UPDATE online_payments SET next_provider_check_at=now() WHERE invoice_id=$1`, invoiceID); err != nil {
		t.Fatal(err)
	}
	tick()
	remoteStatus = "open"
	if retry := start(201); retry["id"] == first["id"] || retry["externalId"] != "tr_actual2" {
		t.Fatalf("expired checkout could not be replaced: %v", retry)
	}
	remoteStatus = "paid"
	tick()
	tick()
	if result := p.as(200, "GET", invoicePath, ""); result["paidCents"] != float64(1000) || result["status"] != "paid" {
		t.Fatalf("confirmed Mollie payment was not booked exactly once: %v", result)
	}
	start(409)
}
