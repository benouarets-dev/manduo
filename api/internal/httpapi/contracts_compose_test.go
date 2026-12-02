package httpapi

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
)

func TestComposeAndRecomposeContractPDFWithArial(t *testing.T) {
	e := setup(t)

	// Kunden anlegen
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Vertragspartner GmbH","street":"Allee 1","postalCode":"10115","city":"Berlin"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	// 1. Vertrag direkt in Manduo schreiben (inkl. Platzhalter, Signaturblock & Signierbarkeit)
	body := fmt.Sprintf(`{
		"customerId": %q,
		"folder": "Verträge/2026",
		"signable": true,
		"title": "Dienstleistungsvertrag IT-Betreuung",
		"subtitle": "Rahmenvertrag über laufende IT-Services",
		"contractDate": "2026-11-27",
		"effectiveDate": "2026-12-01",
		"place": "Berlin",
		"body": "<p><strong>§ 1 Vertragsgegenstand</strong></p><p>Dieser Vertrag regelt die Zusammenarbeit mit {{kunde}} ({{vertragsnummer}}).</p><ul><li>Beratung &amp; Betrieb</li><li>Monatliches Reporting</li></ul>",
		"showSignatureBlock": true,
		"providerRoleLabel": "Auftragnehmer",
		"providerSignerName": "Max Mustermann",
		"customerRoleLabel": "Auftraggeber",
		"customerSignerName": "Erika Musterfrau"
	}`, custID)
	st, doc := e.do("POST", "/v1/documents/compose", userA, tenantA, body)
	if st != http.StatusCreated {
		t.Fatalf("compose contract: %d %v", st, doc)
	}
	docID := doc["id"].(string)
	if doc["version"] != float64(1) || doc["mime"] != "application/pdf" || doc["folder"] != "Verträge/2026" {
		t.Fatalf("unexpected composed doc: %v", doc)
	}
	src, ok := doc["sourceData"].(map[string]any)
	if !ok || src["title"] != "Dienstleistungsvertrag IT-Betreuung" || src["contractNumber"] == "" {
		t.Fatalf("expected sourceData with auto contractNumber, got %v", doc["sourceData"])
	}
	fields, _ := doc["signatureFields"].([]any)
	if len(fields) != 2 {
		t.Fatalf("expected 2 auto-placed signature fields on signable contract, got %v", fields)
	}

	// PDF herunterladen & prüfen
	rec := e.raw("GET", "/v1/documents/"+docID+"/file", userA, tenantA, "", "", nil)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid PDF, status=%d len=%d", rec.Code, rec.Body.Len())
	}

	// 2. Vertrag überarbeiten -> erzeugt Version 2 in der Historie
	updateBody := fmt.Sprintf(`{
		"customerId": %q,
		"folder": "Verträge/2026",
		"signable": true,
		"title": "Dienstleistungsvertrag IT-Betreuung (aktualisiert)",
		"subtitle": "Inklusive SLA-Erweiterung",
		"contractNumber": %q,
		"contractDate": "2026-11-27",
		"body": "<p><strong>§ 1 Vertragsgegenstand</strong></p><p>Aktualisierte Fassung für {{kunde}}.</p>",
		"showSignatureBlock": true
	}`, custID, src["contractNumber"])
	st, updated := e.do("PUT", "/v1/documents/"+docID+"/compose", userA, tenantA, updateBody)
	if st != http.StatusOK || updated["version"] != float64(2) {
		t.Fatalf("recompose contract: %d %v", st, updated)
	}

	// 3. Kundenunabhängigen Mustervertrag schreiben
	st, tmplDoc := e.do("POST", "/v1/documents/compose", userA, tenantA, `{
		"folder": "Verträge/Vorlagen",
		"title": "Muster-NDA",
		"body": "<p>Standard-Geheimhaltungsvereinbarung.</p>",
		"showSignatureBlock": true
	}`)
	if st != http.StatusCreated || tmplDoc["customerId"] != nil {
		t.Fatalf("customerless contract failed: %d %v", st, tmplDoc)
	}
}
