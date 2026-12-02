package httpapi

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNativeBillingTaxPaymentsCancellationAndXRechnung(t *testing.T) {
	e := setup(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Rechnung GmbH","vatId":"DE123456789","leitwegId":"991-12345-67"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	// 1. Standardrechnung mit 19 % USt.
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"title":"Beratung Q4",
		"date":"2026-11-24",
		"dueDate":"2026-12-08",
		"taxRegime":"standard",
		"items":[{"name":"Entwicklung","unit":"Std","quantityMilli":2000,"priceCents":10000,"taxRate":1900}]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create native invoice: %d %v", st, inv)
	}
	invID := inv["id"].(string)
	if inv["netCents"].(float64) != 20000 || inv["taxCents"].(float64) != 3800 || inv["grossCents"].(float64) != 23800 {
		t.Fatalf("unexpected totals: %+v", inv)
	}

	// 2. XRechnung-XML exportieren und auf Validität + Leitweg-ID prüfen.
	req := httptest.NewRequest("GET", "/v1/invoices/"+invID+"/xrechnung", nil)
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("xrechnung status: %d %s", rec.Code, rec.Body.String())
	}
	xmlBody := rec.Body.String()
	if !strings.Contains(xmlBody, "xrechnung_3.0") || !strings.Contains(xmlBody, "991-12345-67") || !strings.Contains(xmlBody, "238.00") {
		t.Fatalf("unexpected xrechnung xml: %s", xmlBody)
	}
	var parsed any
	if err := xml.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid xrechnung xml: %v", err)
	}

	// 3. Teilzahlung und Restzahlung buchen.
	st, paid := e.do("POST", "/v1/invoices/"+invID+"/payment", userA, tenantA, `{"amountCents":10000}`)
	if st != http.StatusOK || paid["status"] != "partially_paid" || paid["paidCents"].(float64) != 10000 {
		t.Fatalf("partial payment: %d %v", st, paid)
	}
	st, paid = e.do("POST", "/v1/invoices/"+invID+"/payment", userA, tenantA, `{"amountCents":13800}`)
	if st != http.StatusOK || paid["status"] != "paid" || paid["paidCents"].(float64) != 23800 {
		t.Fatalf("full payment: %d %v", st, paid)
	}
	st, blocked := e.do("POST", "/v1/invoices/"+invID+"/cancel", userA, tenantA, "")
	e.expect(http.StatusConflict, st, blocked)
	st, stillPaid := e.do("GET", "/v1/invoices/"+invID, userA, tenantA, "")
	e.expect(http.StatusOK, st, stillPaid)
	if stillPaid["status"] != "paid" || stillPaid["paidCents"] != float64(23800) {
		t.Fatalf("cancellation changed a paid invoice: %v", stillPaid)
	}

	// 4. Kleinunternehmer (§ 19) -> 0 % Steuer + Storno erstellt Gegenbuchung.
	st, small := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"title":"Kleinunternehmer",
		"taxRegime":"small_business",
		"items":[{"name":"Setup","unit":"Psch","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`)
	if st != http.StatusCreated || small["taxCents"].(float64) != 0 || small["grossCents"].(float64) != 50000 {
		t.Fatalf("small business invoice: %d %v", st, small)
	}
	smallID := small["id"].(string)
	st, storno := e.do("POST", "/v1/invoices/"+smallID+"/cancel", userA, tenantA, "")
	if st != http.StatusOK || storno["type"] != "cancellation" || storno["grossCents"].(float64) != -50000 {
		t.Fatalf("cancel invoice: %d %v", st, storno)
	}

	// 5. Native Gutschrift (Credit Note) mit Bezug zur Rechnung, eigenem GS-Nummernkreis und XRechnung-Code 381.
	st, credit := e.do("POST", "/v1/credit-notes", userA, tenantA, `{
		"customerId":"`+custID+`",
		"invoiceId":"`+invID+`",
		"title":"Teilerlass Beratung Q4",
		"date":"2026-11-25",
		"taxRegime":"standard",
		"items":[{"name":"Kulanzgutschrift","unit":"Psch","quantityMilli":1000,"priceCents":5000,"taxRate":1900}]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create credit note: %d %v", st, credit)
	}
	creditID := credit["id"].(string)
	if credit["type"] != "credit_note" || !strings.HasPrefix(credit["number"].(string), "GS-") ||
		credit["netCents"].(float64) != -5000 || credit["taxCents"].(float64) != -950 || credit["grossCents"].(float64) != -5950 {
		t.Fatalf("unexpected credit note: %+v", credit)
	}
	// XRechnung einer Gutschrift nutzt UBL CreditNote mit CreditNoteTypeCode 381 und BillingReference.
	req = httptest.NewRequest("GET", "/v1/invoices/"+creditID+"/xrechnung", nil)
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	creditXML := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(creditXML, "<cn:CreditNote") ||
		!strings.Contains(creditXML, "<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>") ||
		!strings.Contains(creditXML, "<cac:BillingReference>") {
		t.Fatalf("unexpected credit note xrechnung: %d %s", rec.Code, creditXML)
	}
	// Auf eine Gutschrift darf weder gezahlt noch erneut storniert werden.
	if st, _ := e.do("POST", "/v1/invoices/"+creditID+"/payment", userA, tenantA, `{"amountCents":100}`); st != http.StatusConflict {
		t.Fatalf("expected 409 payment on credit note, got %d", st)
	}
	if st, _ := e.do("POST", "/v1/invoices/"+creditID+"/cancel", userA, tenantA, ""); st != http.StatusConflict {
		t.Fatalf("expected 409 cancel on credit note, got %d", st)
	}
}
