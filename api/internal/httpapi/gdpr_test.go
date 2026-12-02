package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestM10GDPRExportErasureGoBDRetentionAndIsolation(t *testing.T) {
	e := setup(t)

	// 1. Kunde ohne Belege (kann vollständig anonymisiert werden) + Kontakt + Ticket mit öffentlicher & interner Nachricht.
	st, custFree := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind": "person",
		"firstName": "Sabine",
		"lastName": "Loeschbar",
		"email": "sabine@example.de",
		"phone": "+49 30 123456",
		"street": "Musterweg 1",
		"postalCode": "10115",
		"city": "Berlin",
		"country": "DE"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create free customer: %d %v", st, custFree)
	}
	freeID := custFree["id"].(string)

	// Ticket mit öffentlicher Nachricht und interner Notiz (interne Notiz darf nie im DSGVO-Export landen!).
	st, tk := e.do("POST", "/v1/tickets", userA, tenantA, `{"customerId":"`+freeID+`","type":"support","subject":"Datenschutzfrage","body":"Bitte um Auskunft"}`)
	if st != http.StatusCreated {
		t.Fatalf("create ticket: %d %v", st, tk)
	}
	ticketID := tk["id"].(string)
	if st, body := e.do("POST", "/v1/tickets/"+ticketID+"/messages", userA, tenantA, `{"body":"STRENG INTERNE NOTIZ","internal":true}`); st != http.StatusCreated {
		t.Fatalf("create internal note: %d %v", st, body)
	}

	// 2. DSGVO-Datenexport (Art. 15 / Art. 20) als ZIP abrufen und prüfen.
	exportRec := e.raw("GET", "/v1/customers/"+freeID+"/gdpr-export", userA, tenantA, "", "", nil)
	if exportRec.Code != http.StatusOK {
		t.Fatalf("gdpr export: %d %s", exportRec.Code, exportRec.Body.String())
	}
	if ct := exportRec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("expected application/zip, got %q", ct)
	}
	zr, err := zip.NewReader(bytes.NewReader(exportRec.Body.Bytes()), int64(exportRec.Body.Len()))
	if err != nil {
		t.Fatalf("open export zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = b
	}
	for _, required := range []string{"README.txt", "data.json", "retention-assessment.json"} {
		if len(files[required]) == 0 {
			t.Fatalf("missing %s in gdpr export zip", required)
		}
	}
	dataStr := string(files["data.json"])
	if !strings.Contains(dataStr, "Sabine Loeschbar") || !strings.Contains(dataStr, "Bitte um Auskunft") {
		t.Fatalf("export missing customer/public ticket data: %s", dataStr)
	}
	if strings.Contains(dataStr, "STRENG INTERNE NOTIZ") {
		t.Fatalf("internal ticket note leaked into GDPR export!")
	}

	// Fremdmandant darf weder Retention noch Export abrufen.
	if rec := e.raw("GET", "/v1/customers/"+freeID+"/gdpr-export", userB, tenantB, "", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-tenant gdpr export, got %d", rec.Code)
	}

	// 3. Vollständige Anonymisierung/Löschung ohne GoBD-Aufbewahrungspflicht.
	st, retFree := e.do("GET", "/v1/customers/"+freeID+"/gdpr-retention", userA, tenantA, "")
	if st != http.StatusOK || retFree["canEraseCompletely"] != true {
		t.Fatalf("expected canEraseCompletely=true, got %d %v", st, retFree)
	}
	st, erased := e.do("POST", "/v1/customers/"+freeID+"/gdpr-erasure", userA, tenantA, `{"reason":"Kunde bittet um Löschung nach Art. 17 DSGVO"}`)
	if st != http.StatusOK || erased["status"] != "completed" {
		t.Fatalf("expected completed erasure, got %d %v", st, erased)
	}
	// Stammdaten müssen anonymisiert und doppelt-Löschen mit 409 abgewiesen werden.
	st, custAfter := e.do("GET", "/v1/customers/"+freeID, userA, tenantA, "")
	if st != http.StatusOK || custAfter["email"] != "" || custAfter["phone"] != "" || !strings.HasPrefix(custAfter["displayName"].(string), "Gelöschter Kunde") {
		t.Fatalf("expected anonymized customer, got %d %v", st, custAfter)
	}
	if st, _ := e.do("POST", "/v1/customers/"+freeID+"/gdpr-erasure", userA, tenantA, `{}`); st != http.StatusConflict {
		t.Fatalf("expected 409 on second erasure, got %d", st)
	}

	// 4. Zweiter Kunde MIT ausgestellter Rechnung -> GoBD-Aufbewahrungspflicht geht vor (Art. 18 Einschränkung)!
	st, custBilled := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind": "organization",
		"name": "HMA Bau GmbH",
		"email": "buchhaltung@hma-bau.de",
		"street": "Baustraße 10",
		"postalCode": "50667",
		"city": "Köln",
		"country": "DE"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create billed customer: %d %v", st, custBilled)
	}
	billedID := custBilled["id"].(string)

	// Rechnungsprofil + native Rechnung anlegen, damit gesetzliche 8-Jahres-Frist greift.
	st, _ = e.do("PUT", "/v1/billing-profile", userA, tenantA, `{
		"name": "Benouarets DigITal",
		"street": "Digitalweg 5",
		"postalCode": "50667",
		"city": "Köln",
		"taxNumber": "215/5000/1234",
		"contact": "Buchhaltung",
		"email": "rechnung@benouarets.digital",
		"phone": "+49 221 123456",
		"iban": "DE89370400440532013000",
		"taxRegime": "standard",
		"defaultVatRate": 1900
	}`)
	if st != http.StatusOK {
		t.Fatalf("set billing profile: %d", st)
	}
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId": "`+billedID+`",
		"title": "Bauleitung Q1",
		"serviceDate": "2026-11-20",
		"items": [{"name": "Beratung", "quantityMilli": 1000, "unit": "Psch", "priceCents": 100000, "taxRate": 1900}]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create invoice: %d %v", st, inv)
	}

	// Portal-Kontakt (Admin) anlegen & einladen, damit der Kunde selbst über das Portal anfragen kann.
	st, contact := e.do("POST", "/v1/customers/"+billedID+"/contacts", userA, tenantA, `{
		"firstName": "Max",
		"lastName": "Muster",
		"email": "muster@hma-bau.de",
		"phone": "+49 221 9999",
		"role": "admin",
		"approver": true
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create contact: %d %v", st, contact)
	}
	contactID := contact["id"].(string)
	st, invResp := e.do("POST", "/v1/customers/"+billedID+"/contacts/"+contactID+"/invitation", userA, tenantA, "")
	if st != http.StatusCreated {
		t.Fatalf("invite contact: %d %v", st, invResp)
	}
	token := invResp["token"].(string)
	portalSub := "portal-gdpr-user"
	acceptRec := e.raw("POST", "/v1/invitations/accept", portalSub, tenantA, "", "", []byte(`{"token":"`+token+`"}`))
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("accept invitation: %d %s", acceptRec.Code, acceptRec.Body.String())
	}

	// Portal-Kunde ruft eigenen Export ab & stellt Löschantrag.
	portalExport := e.raw("GET", "/v1/portal/privacy/export", portalSub, tenantA, billedID, "", nil)
	if portalExport.Code != http.StatusOK {
		t.Fatalf("portal gdpr export: %d %s", portalExport.Code, portalExport.Body.String())
	}
	portalReqRec := e.raw("POST", "/v1/portal/privacy/erasure-request", portalSub, tenantA, billedID, "", []byte(`{"reason":"Bitte Konto und Daten löschen"}`))
	if portalReqRec.Code != http.StatusCreated {
		t.Fatalf("portal erasure request: %d %s", portalReqRec.Code, portalReqRec.Body.String())
	}
	var portalReq map[string]any
	if err := json.Unmarshal(portalReqRec.Body.Bytes(), &portalReq); err != nil {
		t.Fatal(err)
	}
	reqID := portalReq["id"].(string)
	if portalReq["status"] != "pending" || portalReq["requestedByRole"] != "portal" {
		t.Fatalf("unexpected portal erasure request: %+v", portalReq)
	}

	// Mandanten-Admin bearbeitet den Antrag -> GoBD greift -> Status muss "restricted" sein, Rechnung bleibt intakt!
	st, processed := e.do("POST", "/v1/gdpr/requests/"+reqID+"/process", userA, tenantA, `{"action":"execute"}`)
	if st != http.StatusOK {
		t.Fatalf("process gdpr request: %d %v", st, processed)
	}
	if processed["status"] != "restricted" || processed["retentionUntil"] == nil {
		t.Fatalf("expected restricted status with retentionUntil due to GoBD invoice, got %+v", processed)
	}
	// Rechnung ist weiterhin abrufbar (unveränderliches GoBD-Archiv).
	if invPDF := e.raw("GET", "/v1/invoices/"+inv["id"].(string)+"/pdf", userA, tenantA, "", "", nil); invPDF.Code != http.StatusOK {
		t.Fatalf("invoice PDF must remain archived after GDPR restriction, got %d", invPDF.Code)
	}
	// Portalzugang des Kontakts wurde gesperrt -> Zugriff jetzt 403!
	if blocked := e.raw("GET", "/v1/portal/privacy/requests", portalSub, tenantA, billedID, "", nil); blocked.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disabled portal contact after restriction, got %d", blocked.Code)
	}

	// Audit-Hashkette bleibt über alle DSGVO-Vorgänge hinweg intakt.
	st, audit := e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if st != http.StatusOK || audit["valid"] != true {
		t.Fatalf("audit chain invalid after GDPR actions: %d %v", st, audit)
	}
}
