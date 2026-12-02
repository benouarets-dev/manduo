package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestPortalMarketplaceCartIsAtomicAndIdempotent(t *testing.T) {
	p, _ := setupPortal(t)
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"konto@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	p.as(204, "PUT", customerPath+"/subscription-payment", `{"allowSepa":true}`)
	p.as(200, "PUT", "/billing-profile", fmt.Sprintf(`{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","taxNumber":"12/345/67890","iban":"DE89370400440532013000","taxRegime":"small_business","currentYearExternalTurnoverCents":%d}`, billing.SmallBusinessCurrentYearLimitCents-7500))
	p.as(200, "PUT", "/integrations/stalwart", `{"baseUrl":"http://127.0.0.1:1","secret":"isolated-mock-config"}`)
	article := p.as(201, "POST", "/articles", `{"name":"Paket","number":"CART","description":"Für E-Mail-Programme geeignet.","unit":"Paket","priceCents":4999,"taxRate":1900}`)
	mailbox := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Postfach","articleId":%q,"kind":"mailbox","mailboxCount":1,"quotaMb":10240,"billingCycle":"one_time"}`, article["id"]))
	storage := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Speicher","articleId":%q,"kind":"storage_addon","mailboxCount":0,"quotaMb":2048,"billingCycle":"one_time"}`, article["id"]))
	p.addOtto()

	const market = "/mail-marketplace"
	const cart = market + "/cart/checkout"
	request := func(want int, method, path, actor, body string, headers ...string) map[string]any {
		t.Helper()
		status, out := p.portal(method, path, actor, body, headers...)
		p.expect(want, status, out)
		return out
	}
	selection := fmt.Sprintf("%s?packageId=%s&packageId=%s&packageId=%s", cart, mailbox["id"], storage["id"], mailbox["id"])
	catalog := request(200, "GET", market, "muster", "")["offers"].([]any)
	if len(catalog) != 2 || catalog[0].(map[string]any)["description"] != "Für E-Mail-Programme geeignet." {
		t.Fatalf("unexpected catalog details: %v", catalog)
	}
	request(403, "GET", selection, "otto", "")
	request(422, "GET", cart, "muster", "")
	preview := request(200, "GET", selection, "muster", "")
	quotes := preview["quotes"].([]any)
	if len(quotes) != 3 {
		t.Fatalf("quote count: %v", quotes)
	}
	for i, raw := range quotes {
		q := raw.(map[string]any)
		want := "standard"
		if i == 0 {
			want = "small_business"
		}
		if q["firstTaxRegime"] != want {
			t.Fatalf("tax regime for position %d: %v", i, q)
		}
	}
	assertNoOrders := func() {
		t.Helper()
		if list := request(200, "GET", market, "muster", ""); len(list["orders"].([]any)) != 0 {
			t.Fatalf("unexpected persisted orders: %v", list)
		}
		if list := p.as(200, "GET", "/invoices", ""); list["total"] != float64(0) {
			t.Fatalf("unexpected persisted invoices: %v", list)
		}
	}
	assertNoOrders()

	body, _ := json.Marshal(preview)
	request(400, "POST", cart, "muster", string(body))
	request(403, "POST", cart, "otto", string(body), "Idempotency-Key", "cart-employee")
	last := quotes[2].(map[string]any)
	price := last["firstGrossCents"]
	last["firstGrossCents"] = float64(1)
	rejected, _ := json.Marshal(preview)
	last["firstGrossCents"] = price
	request(409, "POST", cart, "muster", string(rejected), "Idempotency-Key", "cart-conflict")
	assertNoOrders()
	if profile := p.as(200, "GET", "/billing-profile", ""); profile["taxRegime"] != "small_business" {
		t.Fatalf("tax switch survived rollback: %v", profile)
	}

	confirmed := request(201, "POST", cart, "muster", string(body), "Idempotency-Key", "cart-purchase")["orders"].([]any)
	replayed := request(201, "POST", cart, "muster", string(body), "Idempotency-Key", "cart-purchase")["orders"].([]any)
	seen := make(map[string]bool)
	for i, raw := range confirmed {
		o := raw.(map[string]any)
		id := o["id"].(string)
		if seen[id] || replayed[i].(map[string]any)["id"] != id || o["status"] != "payment" {
			t.Fatalf("unexpected order or replay: %v %v", confirmed, replayed)
		}
		seen[id] = true
		q := quotes[i].(map[string]any)
		invoice := p.as(200, "GET", "/invoices/"+o["invoiceId"].(string), "")
		if invoice["grossCents"] != q["firstGrossCents"] || invoice["taxRegime"] != q["firstTaxRegime"] {
			t.Fatalf("invoice differs from quote: %v %v", q, invoice)
		}
	}
	if len(confirmed) != 3 || p.as(200, "GET", "/invoices", "")["total"] != float64(3) {
		t.Fatal("expected exactly one invoice for each of the three cart positions")
	}
}

func TestPortalPackageTariffsUseSeparateArticles(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	p.as(204, "PUT", "/customers/"+p.customer+"/subscription-payment", `{"allowSepa":true}`)
	p.as(200, "PUT", "/integrations/stalwart", `{"baseUrl":"http://127.0.0.1:1","secret":"isolated-mock-config"}`)
	monthly := p.as(201, "POST", "/articles", `{"name":"Monatstarif","number":"T-M","unit":"Monat","priceCents":590,"taxRate":1900}`)
	yearly := p.as(201, "POST", "/articles", `{"name":"Jahrestarif","number":"T-J","unit":"Jahr","priceCents":5900,"taxRate":1900}`)
	body := fmt.Sprintf(`{"name":"Business Mail","kind":"mailbox","mailboxCount":1,"quotaMb":10240,"tariffArticleIds":{"monthly":%q,"yearly":%q}}`, monthly["id"], yearly["id"])
	root := p.as(201, "POST", "/stalwart/packages", body)
	path := "/stalwart/packages/" + root["id"].(string)
	p.as(200, "PUT", path, body)
	request := func(want int, method, path, body string, headers ...string) map[string]any {
		t.Helper()
		status, out := p.portal(method, path, "muster", body, headers...)
		p.expect(want, status, out)
		return out
	}
	offers := request(200, "GET", "/mail-marketplace", "")["offers"].([]any)
	if len(offers) != 2 {
		t.Fatalf("want two tariffs: %v", offers)
	}
	for _, entry := range offers {
		offer := entry.(map[string]any)
		wantUnit, wantPrice := "Monat", float64(590)
		if offer["billingCycle"] == "yearly" {
			wantUnit, wantPrice = "Jahr", 5900
			if offer["familyId"] != root["id"] || offer["id"] == root["id"] {
				t.Fatalf("unexpected yearly family: %v", offer)
			}
		} else if offer["billingCycle"] != "monthly" || offer["id"] != root["id"] {
			t.Fatalf("unexpected monthly tariff: %v", offer)
		}
		checkout := "/mail-marketplace/checkout?packageId=" + offer["id"].(string)
		quote := request(200, "GET", checkout, "")
		if quote["unit"] != wantUnit || quote["priceCents"] != wantPrice {
			t.Fatalf("wrong article in quote: %v", quote)
		}
		raw, err := json.Marshal(quote)
		if err != nil {
			t.Fatal(err)
		}
		order := request(201, "POST", checkout, string(raw), "Idempotency-Key", offer["billingCycle"].(string))
		invoice := p.as(200, "GET", "/invoices/"+order["invoiceId"].(string), "")
		item := invoice["items"].([]any)[0].(map[string]any)
		if item["unit"] != wantUnit {
			t.Fatalf("invoice did not use tariff unit: %v", item)
		}
	}
	p.as(422, "PUT", path, fmt.Sprintf(`{"name":"Business Mail","kind":"mailbox","mailboxCount":1,"quotaMb":10240,"tariffArticleIds":{"monthly":%q}}`, monthly["id"]))
	p.as(422, "DELETE", path, "")
}
