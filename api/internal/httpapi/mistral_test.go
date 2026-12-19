package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

// fakeMistral ist ein Ersatz für Mistral Document AI mit einem festen Beleg.
type fakeMistral struct {
	mu       sync.Mutex
	requests []map[string]any
	fail     bool
}

func (f *fakeMistral) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer sk-gut-1234" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if auth(w, r) {
			_, _ = w.Write([]byte(`{"data":[{"id":"mistral-ocr-latest"}]}`))
		}
	})
	mux.HandleFunc("POST /v1/ocr", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("ocr body: %v", err)
		}
		f.mu.Lock()
		f.requests = append(f.requests, body)
		fail := f.fail
		f.mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"Service unavailable"}`))
			return
		}
		annotation, _ := json.Marshal(map[string]any{
			"vendor": "Hetzner Online GmbH", "title": "Cloud-Server Dezember", "invoiceNumber": "R0012345",
			"invoiceDate": "2026-12-01", "dueDate": "15.12.2026", "paymentTermDays": 14,
			"discountPercent": 2, "discountDays": 7, "documentKind": "invoice", "netAmount": 100.0, "taxRatePercent": 19,
			"taxAmount": 19.0, "grossAmount": 119.0, "currency": "EUR", "iban": "DE89 3704 0044 0532 0130 00",
			"category": "Hosting & Cloud",
		})
		// document_annotation ist ein JSON-String.
		out, _ := json.Marshal(map[string]any{
			"model":               "mistral-ocr-2512",
			"pages":               []map[string]any{{"index": 0, "markdown": "# Rechnung R0012345\nHetzner Online GmbH"}},
			"document_annotation": string(annotation),
			"usage_info":          map[string]any{"pages_processed": 1},
		})
		_, _ = w.Write(out)
	})
	return mux
}

func TestMistralReceiptScan(t *testing.T) {
	e := setup(t)
	fake := &fakeMistral{}
	srv := httptest.NewServer(fake.handler(t))
	t.Cleanup(srv.Close)
	use := func(key string) {
		t.Cleanup(billing.UseMistral(billing.Mistral{APIKey: key, Model: "mistral-ocr-latest", BaseURL: srv.URL, HTTP: srv.Client()}))
	}
	pdf := []byte("%PDF-1.4\n1 0 obj << >> endobj\ntrailer << >>\n%%EOF")

	// Ohne Schlüssel greift die lokale Erkennung, Mistral wird nicht gefragt.
	use("")
	st, res := uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "beleg.pdf", "application/pdf", pdf)
	if st != http.StatusOK || res["source"] == "mistral" || res["warning"] != nil || len(fake.requests) != 0 {
		t.Fatalf("ohne Mistral: %d %v", st, res)
	}

	// Falscher Schlüssel: lokale Erkennung mit Hinweis.
	use("sk-falsch-0000")
	st, res = uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "beleg.pdf", "application/pdf", pdf)
	if st != http.StatusOK || res["source"] == "mistral" || !strings.Contains(res["warning"].(string), "abgelehnt") {
		t.Fatalf("falscher Schlüssel: %d %v", st, res)
	}
	use("sk-gut-1234")

	// Mistral ist keine Integration mehr: keine Einstellungen je Mandant.
	if rec := e.raw("GET", "/v1/integrations/mistral", userA, tenantA, "", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("integration endpoint still present: %d", rec.Code)
	}

	st, res = uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "beleg.pdf", "application/pdf", pdf)
	if st != http.StatusOK || res["source"] != "mistral" || res["vendor"] != "Hetzner Online GmbH" || res["reference"] != "R0012345" ||
		res["expenseDate"] != "2026-12-01" || res["dueDate"] != "2026-12-15" || res["grossCents"] != float64(11900) ||
		res["netCents"] != float64(10000) || res["taxRate"] != float64(1900) || res["iban"] != "DE89370400440532013000" ||
		res["category"] != "Hosting & Cloud" || res["confidence"] != "high" ||
		res["discountRate"] != float64(200) || res["discountUntil"] != "2026-12-08" || res["documentKind"] != "invoice" {
		t.Fatalf("mistral scan: %d %v", st, res)
	}
	req := fake.requests[len(fake.requests)-1]
	doc := req["document"].(map[string]any)
	format := req["document_annotation_format"].(map[string]any)
	if req["model"] != "mistral-ocr-latest" || doc["type"] != "document_url" ||
		!strings.HasPrefix(doc["document_url"].(string), "data:application/pdf;base64,") || format["type"] != "json_schema" {
		t.Fatalf("ocr request: %v", req)
	}
	// Mistral liest auch Zahlungsziel, Skonto und Mahnungsangaben.
	props := format["json_schema"].(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
	for _, field := range []string{"documentKind", "paymentTermDays", "discountPercent", "discountDays", "dunnedInvoiceNumber", "dunningLevel", "dunningFee"} {
		if props[field] == nil {
			t.Fatalf("schema without %s", field)
		}
	}
	// Fotos gehen als image_url.
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	if st, res = uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "foto.png", "image/png", png); res["source"] != "mistral" {
		t.Fatalf("foto: %d %v", st, res)
	}
	if doc := fake.requests[len(fake.requests)-1]["document"].(map[string]any); doc["type"] != "image_url" ||
		!strings.HasPrefix(doc["image_url"].(string), "data:image/png;base64,") {
		t.Fatalf("foto request: %v", doc)
	}

	// Fällt Mistral aus, greift die lokale Erkennung mit Hinweis.
	fake.fail = true
	st, res = uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "beleg.pdf", "application/pdf", pdf)
	if st != http.StatusOK || res["source"] == "mistral" || !strings.Contains(res["warning"].(string), "lokale Erkennung") {
		t.Fatalf("ausfall: %d %v", st, res)
	}
	fake.fail = false

	// XRechnung wird weiterhin exakt gelesen, ohne Mistral zu fragen.
	calls := len(fake.requests)
	xml := `<?xml version="1.0"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"><cbc:ID>X-1</cbc:ID><cbc:IssueDate>2026-12-01</cbc:IssueDate><cac:AccountingSupplierParty><cac:Party><cac:PartyName><cbc:Name>Lieferant GmbH</cbc:Name></cac:PartyName></cac:Party></cac:AccountingSupplierParty><cac:LegalMonetaryTotal><cbc:TaxExclusiveAmount>10.00</cbc:TaxExclusiveAmount><cbc:PayableAmount>11.90</cbc:PayableAmount></cac:LegalMonetaryTotal></Invoice>`
	st, res = uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "x.xml", "application/xml", []byte(xml))
	if st != http.StatusOK || res["source"] != "xml" || len(fake.requests) != calls {
		t.Fatalf("xrechnung: %d %v", st, res)
	}

}
