package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

func TestPrintCreditPurchasePaymentAndCharge(t *testing.T) {
	p, _ := setupPortal(t)
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"konto@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	p.as(204, "PUT", customerPath+"/subscription-payment", `{"allowSepa":true}`)
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","taxNumber":"12/345/67890","iban":"DE89370400440532013000"}`)
	p.addOtto()

	article := p.as(201, "POST", "/articles", `{"name":"Druckguthaben 20 €","number":"DR-G20","unit":"Stk","priceCents":2000,"taxRate":1900}`)
	pack := p.as(201, "POST", "/print/credit-packs", fmt.Sprintf(`{"name":"Druckguthaben 20 €","articleId":%q,"creditCents":2000,"active":true}`, article["id"]))
	p.as(422, "POST", "/print/credit-packs", fmt.Sprintf(`{"name":"","articleId":%q,"creditCents":0,"active":true}`, article["id"]))

	// Marktplatz: nur Kunden-Admins sehen Angebote und kaufen.
	if st, _ := p.portal("GET", "/print/credit/offers", "otto", ""); st != http.StatusForbidden {
		t.Fatalf("employee must not buy credit, got %d", st)
	}
	st, offers := p.portal("GET", "/print/credit/offers", "muster", "")
	items := offers["items"].([]any)
	if st != http.StatusOK || len(items) != 1 {
		t.Fatalf("offers: %d %v", st, offers)
	}
	st, offer := p.portal("POST", "/print/credit/preview", "muster", fmt.Sprintf(`{"packId":%q}`, pack["id"]))
	if st != http.StatusOK || offer["grossCents"] != float64(2380) || offer["payment"] != "sepa" || offer["creditCents"] != float64(2000) {
		t.Fatalf("preview: %d %v", st, offer)
	}

	// Geänderte Bedingungen werden abgewiesen.
	stale := map[string]any{}
	for k, v := range offer {
		stale[k] = v
	}
	stale["grossCents"] = float64(1)
	raw, _ := json.Marshal(stale)
	if st, _ := p.portal("POST", "/print/credit/purchase", "muster", string(raw)); st != http.StatusConflict {
		t.Fatalf("stale offer must conflict, got %d", st)
	}

	// Druckguthaben läuft auch über den gemeinsamen Warenkorb (Vorschau und Kauf in einer Transaktion).
	cartPath := fmt.Sprintf("/mail-marketplace/cart/checkout?creditPackId=%s&creditPackId=%s", pack["id"], pack["id"])
	st, cart := p.portal("GET", cartPath, "muster", "")
	if st != http.StatusOK || len(cart["creditQuotes"].([]any)) != 2 || len(cart["quotes"].([]any)) != 0 {
		t.Fatalf("cart preview: %d %v", st, cart)
	}
	raw, _ = json.Marshal(cart)
	st, bought := p.portal("POST", "/mail-marketplace/cart/checkout", "muster", string(raw), "Idempotency-Key", "cart-credit-1")
	if st != http.StatusCreated || len(bought["creditOrders"].([]any)) != 2 {
		t.Fatalf("cart purchase: %d %v", st, bought)
	}
	if st, _ := p.portal("GET", "/mail-marketplace/cart/checkout", "muster", ""); st != http.StatusUnprocessableEntity {
		t.Fatalf("empty cart must be rejected, got %d", st)
	}

	raw, _ = json.Marshal(offer)
	st, order := p.portal("POST", "/print/credit/purchase", "muster", string(raw))
	if st != http.StatusCreated || order["status"] != "payment" || order["invoiceId"] == nil {
		t.Fatalf("purchase: %d %v", st, order)
	}
	st, account := p.portal("GET", "/print/credit", "otto", "")
	if st != http.StatusOK || account["balanceCents"] != float64(0) {
		t.Fatalf("credit must wait for payment: %v", account)
	}

	// Zahlung der Rechnung schreibt das Guthaben gut (genau einmal).
	p.as(200, "POST", "/invoices/"+order["invoiceId"].(string)+"/payment", `{"amountCents":2380}`)
	for range 2 {
		st, account = p.portal("GET", "/print/credit", "muster", "")
		if st != http.StatusOK || account["balanceCents"] != float64(2000) || len(account["ledger"].([]any)) != 1 {
			t.Fatalf("credited: %v", account)
		}
	}

	// Druckaufträge belasten das Guthaben; ein negativer Stand ist ausgeschlossen.
	customerID := uuid.MustParse(p.customer)
	charge := func(cents int64) (int64, error) {
		var balance int64
		err := database.WithTenant(context.Background(), p.app, identity.Principal{Issuer: "dev", Subject: userA}, uuid.MustParse(tenantA), func(tx pgx.Tx, a database.Actor) error {
			var err error
			balance, err = printing.ChargeCredit(context.Background(), tx, a, customerID, cents, nil, "Druckauftrag")
			return err
		})
		return balance, err
	}
	if balance, err := charge(180); err != nil || balance != 1820 {
		t.Fatalf("charge: %d %v", balance, err)
	}
	if _, err := charge(5000); !errors.Is(err, printing.ErrInsufficientCredit) {
		t.Fatalf("overdraft must fail with ErrInsufficientCredit, got %v", err)
	}
	account = p.as(201, "POST", customerPath+"/print-credit/adjustments", `{"amountCents":100,"note":"Kulanz"}`)
	if account["balanceCents"] != float64(1920) || len(account["ledger"].([]any)) != 3 {
		t.Fatalf("adjustment: %v", account)
	}
	p.as(422, "POST", customerPath+"/print-credit/adjustments", `{"amountCents":-5000,"note":"zu viel"}`)
	p.as(422, "POST", customerPath+"/print-credit/adjustments", `{"amountCents":100,"note":""}`)

	// Ein anderer Mandant sieht das Guthaben nicht.
	if st, _ := p.do("GET", "/v1"+customerPath+"/print-credit", userB, tenantB, ""); st != http.StatusNotFound {
		t.Fatalf("foreign tenant must get 404, got %d", st)
	}
}
