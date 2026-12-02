package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestNativeElectronicInvoice(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	profile := `{"name":"Testaussteller GmbH","street":"Musterstraße 11","postalCode":"10115","city":"Berlin",
		"vatId":"DE136695976","taxNumber":"12/345/67890","contact":"Buchhaltung",
		"email":"rechnung@example.org","phone":"+49301234567","iban":"DE89 3704 0044 0532 0130 00"}`
	p.as(422, "PUT", "/billing-profile", strings.Replace(profile, "0130 00", "0130 99", 1))
	p.as(200, "PUT", "/billing-profile", profile)
	if otherStatus, other := p.do("GET", "/v1/billing-profile", userB, tenantB, ""); otherStatus != 200 || other != nil {
		t.Fatalf("separate tenant profile: %d %v", otherStatus, other)
	}
	project := e.project("fixed")
	draftBody := fmt.Sprintf(`{"customerId":%q,"title":"Beratung","date":"2026-11-02","serviceDate":"2026-11-01",
		"items":[{"name":"Beratung","quantityMilli":1000,"priceCents":12003,"taxRate":1900}]}`, p.customer)
	if result := p.as(409, "POST", "/invoices", draftBody); result["code"] != "invoice_buyer_incomplete" {
		t.Fatalf("unexpected buyer validation: %v", result)
	}
	cust := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"Testkunde GmbH","email":"buchhaltung@example.com","street":"Testallee 2","postalCode":"20095","city":"Hamburg","country":"DE","vatId":"DE123456789"}`,
		"If-Match", etag(int(cust["version"].(float64))))
	// Lieferdatum ist optional – eine Rechnung ohne Lieferdatum wird sauber als Entwurf angelegt.
	noDeliveryDraft := p.as(201, "POST", "/invoices", strings.Replace(draftBody, `"serviceDate":"2026-11-01",`, `"draft":true,`, 1))
	if noDeliveryDraft["serviceDate"] != nil || noDeliveryDraft["status"] != "draft" {
		t.Fatalf("unexpected draft without serviceDate: %v", noDeliveryDraft)
	}
	standard := p.as(201, "POST", "/invoices", fmt.Sprintf(`{"customerId":%q,"title":"Beratung","date":"2026-11-02",
		"dueDate":"2026-11-30","serviceDate":"2026-11-01","items":[
			{"name":"Beratung","quantityMilli":1000,"priceCents":12003,"taxRate":1900},
			{"name":"Projektleitung","quantityMilli":1000,"priceCents":12003,"taxRate":1900},
			{"name":"Buch","quantityMilli":1000,"priceCents":1000,"taxRate":700}]}`, p.customer))
	if standard["taxCents"] != float64(4631) {
		t.Fatalf("tax must be rounded per category: %v", standard)
	}
	discountedBody := fmt.Sprintf(`{"customerId":%q,"title":"Rechnung mit Rabatt","date":"2026-11-02",
		"draft":true,"invoiceDiscountCents":901,"items":[
			{"name":"Beratung","quantityMilli":2500,"priceCents":4000,"discountPercent":1000,"taxRate":1900},
			{"name":"Buch","quantityMilli":1000,"priceCents":1000,"taxRate":700}]}`, p.customer)
	p.as(422, "POST", "/invoices", strings.Replace(discountedBody, ":901", ":10001", 1))
	discounted := p.as(201, "POST", "/invoices", discountedBody)
	path := "/invoices/" + discounted["id"].(string)
	discounted = p.as(200, "PUT", path, strings.Replace(discountedBody, ":901", ":1000", 1))
	if discounted["netCents"] != float64(9000) || discounted["taxCents"] != float64(1602) || discounted["grossCents"] != float64(10602) {
		t.Fatalf("discounted totals: %v", discounted)
	}
	lines := discounted["items"].([]any)
	line := lines[0].(map[string]any)
	if line["discountCents"] != float64(1000) || line["invoiceDiscountCents"] != float64(900) {
		t.Fatalf("persisted discounts: %v", lines)
	}
	p.as(200, "POST", path+"/send", "")
	rendered := e.raw("GET", "/v1"+path+"/xrechnung", userA, tenantA, "", "", nil)
	for _, expected := range []string{
		"<cbc:AllowanceChargeReason>Rabatt</cbc:AllowanceChargeReason>",
		">19.00</cbc:Amount>", ">81.00</cbc:LineExtensionAmount>", ">106.02</cbc:PayableAmount>",
	} {
		if rendered.Code != 200 || !strings.Contains(rendered.Body.String(), expected) {
			t.Fatalf("discounted XRechnung: status %d, missing %q", rendered.Code, expected)
		}
	}
	pdf := e.raw("GET", "/v1"+path+"/zugferd", userA, tenantA, "", "", nil)
	if pdf.Code != 200 || !strings.HasPrefix(pdf.Body.String(), "%PDF") {
		t.Fatalf("discounted ZUGFeRD PDF: HTTP %d", pdf.Code)
	}
	drafts := "/projects/" + project + "/installment-drafts"
	partial := p.as(201, "POST", drafts,
		`{"kind":"partial","title":"Planung","description":"Abgenommene Teilleistung","netCents":120000,"serviceDate":"2026-10-30"}`)
	advance := p.as(201, "POST", drafts,
		`{"kind":"advance","title":"Anzahlung","description":"Vorauszahlung zum Projektstart","netCents":100000}`)
	issue := func(d map[string]any, body string) map[string]any {
		return p.as(201, "POST", "/invoice-installment-drafts/"+d["id"].(string)+"/issue", body)
	}
	issuedPartial := issue(partial, `{"date":"2026-11-02","taxRate":1900}`)
	issuedAdvance := issue(advance, `{"date":"2026-11-02","advanceReceivedOn":"2026-11-01","taxRate":1900}`)
	p.as(200, "PUT", "/billing-profile", strings.Replace(profile, "Testaussteller GmbH", "Geänderter Aussteller GmbH", 1))
	cust = p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"Geänderter Kunde GmbH","email":"anschrift@example.com","street":"Andere Straße 3","postalCode":"10115","city":"Berlin","country":"DE"}`,
		"If-Match", etag(int(cust["version"].(float64))))
	for _, sample := range []struct {
		invoice map[string]any
		code    string
	}{{standard, "380"}, {issuedPartial, "326"}, {issuedAdvance, "386"}} {
		r := e.raw("GET", "/v1/invoices/"+sample.invoice["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		xml := r.Body.String()
		for _, expected := range []string{"Testaussteller GmbH", "Testkunde GmbH", "DE89370400440532013000", "<cac:TaxSubtotal>", "<cac:ClassifiedTaxCategory>", ">" + sample.code + "</cbc:InvoiceTypeCode>"} {
			if r.Code != 200 || !strings.Contains(xml, expected) {
				t.Fatalf("XML status %d, missing %q: %s", r.Code, expected, xml)
			}
		}
		if strings.Contains(xml, "Geänderter Aussteller GmbH") || strings.Contains(xml, "Geänderter Kunde GmbH") {
			t.Fatal("master data change altered an existing invoice")
		}
	}
}
