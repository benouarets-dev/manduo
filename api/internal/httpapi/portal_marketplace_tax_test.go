package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestPortalMarketplaceSmallBusinessTax(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	profile := func(regime string) {
		p.as(200, "PUT", "/billing-profile", fmt.Sprintf(`{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","taxNumber":"12/345/67890","iban":"DE89370400440532013000","taxRegime":%q}`, regime))
	}
	profile("small_business")
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"konto@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	p.as(204, "PUT", customerPath+"/subscription-payment", `{"allowSepa":true}`)
	p.as(200, "PUT", "/integrations/stalwart", `{"baseUrl":"http://127.0.0.1:1","secret":"isolated-mock-config"}`)
	item := p.as(201, "POST", "/articles", `{"name":"Postfach","number":"MARKET-SMALL","unit":"Paket","priceCents":4999,"taxRate":1900}`)
	pack := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Postfach jährlich","articleId":%q,"kind":"mailbox","mailboxCount":1,"quotaMb":10240,"billingCycle":"yearly"}`, item["id"]))
	catalog := "/mail-marketplace"
	status, list := p.portal("GET", catalog, "muster", "")
	p.expect(200, status, list)
	offer := list["offers"].([]any)[0].(map[string]any)
	if offer["displayCents"] != float64(4999) || offer["taxCents"] != float64(0) || offer["taxRegime"] != "small_business" {
		t.Fatalf("small business catalog: %v", offer)
	}

	checkout := catalog + "/checkout?packageId=" + pack["id"].(string)
	status, quote := p.portal("GET", checkout, "muster", "")
	p.expect(200, status, quote)
	start, err := time.Parse(time.DateOnly, quote["startOn"].(string))
	if err != nil {
		t.Fatal(err)
	}
	newYear := time.Date(start.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	yearDays := int64(newYear.Sub(newYear.AddDate(-1, 0, 0)).Hours() / 24)
	firstDays := int64(newYear.Sub(start).Hours() / 24)
	firstCharge := (4999*firstDays + yearDays/2) / yearDays
	if quote["renewsOn"] != newYear.Format(time.DateOnly) || quote["firstGrossCents"] != float64(firstCharge) {
		t.Fatalf("calendar-year checkout: %v", quote)
	}
	if quote["fullGrossCents"] != float64(4999) || quote["firstTaxCents"] != float64(0) ||
		quote["firstTaxRegime"] != "small_business" || quote["taxRegime"] != "small_business" {
		t.Fatalf("small business checkout: %v", quote)
	}
	raw, _ := json.Marshal(quote)
	status, order := p.portal("POST", catalog+"/checkout", "muster", string(raw))
	p.expect(201, status, order)
	invoicePath := "/invoices/" + order["invoiceId"].(string)
	invoice := p.as(200, "GET", invoicePath, "")
	if invoice["dueDate"] != start.AddDate(0, 0, 7).Format(time.DateOnly) {
		t.Fatalf("SEPA checkout should have seven calendar days to pay: %v", invoice["dueDate"])
	}
	if invoice["taxRegime"] != "small_business" || invoice["taxCents"] != float64(0) || invoice["grossCents"] != quote["firstGrossCents"] {
		t.Fatalf("invoiced tax does not match checkout: %v", invoice)
	}

	created := p.as(201, "POST", "/quotes", quoteBody(p.customer, 10000, ""))
	quotePath := "/quotes/" + created["id"].(string)
	sent := p.as(200, "POST", quotePath+"/send", "")
	if sent["taxRegime"] != "small_business" || sent["totals"].(map[string]any)["taxCents"] != float64(0) {
		t.Fatalf("quote did not capture small business tax: %v", sent)
	}

	profile("standard")
	status, taxable := p.portal("GET", checkout, "muster", "")
	p.expect(200, status, taxable)
	if taxable["taxRegime"] != "standard" || taxable["taxCents"] != float64(950) || taxable["fullGrossCents"] != float64(5949) {
		t.Fatalf("standard checkout: %v", taxable)
	}
	status, historicQuote := p.portal("GET", quotePath, "muster", "")
	p.expect(200, status, historicQuote)
	if historicQuote["taxRegime"] != "small_business" || p.as(200, "GET", invoicePath, "")["taxRegime"] != "small_business" {
		t.Fatal("tax settings changed issued documents")
	}
}
