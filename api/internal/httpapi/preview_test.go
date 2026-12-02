package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDocumentPreviewRollsBack: Die Vorschau läuft durch denselben Handler wie das Speichern,
// liefert das PDF des Export-Renderers und hinterlässt nichts in der Datenbank.
func TestDocumentPreviewRollsBack(t *testing.T) {
	e := setup(t)
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Vorschau GmbH","email":"vorschau@example.com"}`)
	if st != http.StatusCreated {
		t.Fatalf("customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)
	preview := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Dev-Subject", userA)
		req.Header.Set("X-Manduo-Tenant", tenantA)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Manduo-Preview", "pdf")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec
	}
	count := func(path string) int {
		t.Helper()
		_, body := e.do("GET", path, userA, tenantA, "")
		return len(body["items"].([]any))
	}
	invoice := `{"customerId":"` + custID + `","title":"Vorschau Rechnung","date":"2026-11-24","dueDate":"2026-12-08",
		"taxRegime":"standard","items":[{"name":"Entwicklung","unit":"Std","quantityMilli":2000,"priceCents":10000,"taxRate":1900}]}`

	before := count("/v1/invoices")
	rec := preview("POST", "/v1/invoices", invoice)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("invoice preview: %d %s %.200s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if after := count("/v1/invoices"); after != before {
		t.Fatalf("preview persisted an invoice: %d -> %d", before, after)
	}
	// Fehler in den Eingaben kommen wie beim Speichern zurück.
	if rec := preview("POST", "/v1/invoices", `{"customerId":"`+custID+`","items":[]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid preview: %d %s", rec.Code, rec.Body.String())
	}
	// Die Vorschau verbraucht keine Nummer: Zwei echte Rechnungen danach sind fortlaufend.
	_, first := e.do("POST", "/v1/invoices", userA, tenantA, invoice)
	if rec := preview("POST", "/v1/invoices", invoice); rec.Code != http.StatusOK {
		t.Fatalf("second preview: %d", rec.Code)
	}
	_, second := e.do("POST", "/v1/invoices", userA, tenantA, invoice)
	if first["number"] != nil && second["number"] != nil && first["number"] == second["number"] {
		t.Fatalf("numbers: %v %v", first["number"], second["number"])
	}

	// Angebot.
	quotesBefore := count("/v1/quotes")
	rec = preview("POST", "/v1/quotes", `{"customerId":"`+custID+`","title":"Vorschau Angebot","validUntil":"2026-12-31",
		"items":[{"description":"Beratung","unit":"Std","quantityMilli":1000,"priceCents":12000,"taxRate":1900}]}`)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("quote preview: %d %.300s", rec.Code, rec.Body.String())
	}
	if count("/v1/quotes") != quotesBefore {
		t.Fatal("preview persisted a quote")
	}

	// GET-Anfragen und Portal-Zugriffe sind keine Vorschau.
	if rec := preview("GET", "/v1/invoices", ""); rec.Header().Get("Content-Type") == "application/pdf" {
		t.Fatal("GET must not be a preview")
	}
}
