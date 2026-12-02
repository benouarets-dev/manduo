package httpapi

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
)

func TestContractTemplateToSignedContractWithFields(t *testing.T) {
	e := setup(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Muster Kunde GmbH","street":"Weg 2","postalCode":"57610","city":"Altenkirchen"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	// Mustervertrag: Preis legen wir vor dem Versand fest, die Firmierung trägt der Kunde ein.
	st, tpl := e.do("POST", "/v1/documents/compose", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"signable": true,
		"isTemplate": true,
		"title": "Vertrag über wiederkehrende Dienstleistungen",
		"body": "<p>§1 Vergütung</p><p>Die Vergütung beträgt {{preis}} pro Jahr.</p><p>Firmierung des {{rolle_kunde}}: {{firma}}</p>",
		"showSignatureBlock": true,
		"variables": [
			{"key": "preis", "label": "Preis", "value": "800 EUR", "fillBy": "sender"},
			{"key": "firma", "label": "Firmierung", "value": "", "fillBy": "signer"}
		]
	}`, custID))
	if st != http.StatusCreated {
		t.Fatalf("compose template: %d %v", st, tpl)
	}
	src := tpl["sourceData"].(map[string]any)
	if tpl["customerId"] != nil || tpl["signable"] != false || src["isTemplate"] != true || src["contractNumber"] != "" {
		t.Fatalf("template must stay customerless, unsignable and unnumbered: %v", tpl)
	}

	// Ungültige Platzhalter werden abgewiesen.
	st, _ = e.do("POST", "/v1/documents/compose", userA, tenantA, `{"title":"X","body":"<p>x</p>","variables":[{"key":"kunde","label":"K","value":"","fillBy":"sender"}]}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("builtin key as variable must be rejected, got %d", st)
	}

	// Ohne Preis kein Vertrag.
	st, _ = e.do("POST", "/v1/documents/"+tpl["id"].(string)+"/contract-from-template", userA, tenantA,
		fmt.Sprintf(`{"customerId": %q, "values": {"preis": ""}}`, custID))
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("empty sender value must be rejected, got %d", st)
	}

	st, doc := e.do("POST", "/v1/documents/"+tpl["id"].(string)+"/contract-from-template", userA, tenantA,
		fmt.Sprintf(`{"customerId": %q, "values": {"preis": "1.200 EUR"}}`, custID))
	if st != http.StatusCreated {
		t.Fatalf("contract from template: %d %v", st, doc)
	}
	docID := doc["id"].(string)
	dsrc := doc["sourceData"].(map[string]any)
	if doc["customerId"] != custID || doc["signable"] != true || dsrc["isTemplate"] != false || dsrc["contractNumber"] == "" {
		t.Fatalf("unexpected contract: %v", doc)
	}
	var textField map[string]any
	for _, f := range doc["signatureFields"].([]any) {
		if m := f.(map[string]any); m["type"] == "text" {
			textField = m
		}
	}
	if textField == nil || textField["key"] != "firma" || textField["label"] != "Firmierung" || textField["page"] != float64(1) {
		t.Fatalf("expected fill-in field for firma, got %v", doc["signatureFields"])
	}

	// Native Signatur: Ohne Firmierung nicht möglich, mit Firmierung abgeschlossen.
	st, sub := e.do("POST", "/v1/documents/"+docID+"/docuseal-submissions", userA, tenantA,
		`{"provider":"manduo","signers":[{"name":"Erika Kunde","email":"erika@example.com","role":"Kunde"}]}`)
	if st != http.StatusCreated {
		t.Fatalf("create submission: %d %v", st, sub)
	}
	subID := sub["id"].(string)
	st, res := e.do("POST", "/v1/docuseal/submissions/"+subID+"/sign", userA, tenantA,
		`{"signerName":"Erika Kunde","signerEmail":"erika@example.com","accept":true}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("missing field value must be rejected: %d %v", st, res)
	}
	st, res = e.do("POST", "/v1/docuseal/submissions/"+subID+"/sign", userA, tenantA,
		`{"signerName":"Erika Kunde","signerEmail":"erika@example.com","accept":true,"fieldValues":{"firma":"Muster Kunde GmbH & Co. KG"}}`)
	if st != http.StatusOK || res["status"] != "completed" {
		t.Fatalf("sign: %d %v", st, res)
	}
	signers := res["signers"].([]any)
	if values := signers[0].(map[string]any)["fieldValues"].(map[string]any); values["firma"] != "Muster Kunde GmbH & Co. KG" {
		t.Fatalf("field value not stored: %v", signers)
	}
	rec := e.raw("GET", "/v1/documents/"+docID+"/file", userA, tenantA, "", "", nil)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) || rec.Body.Len() < 20000 {
		t.Fatalf("signed contract pdf: status=%d len=%d", rec.Code, rec.Body.Len())
	}
}
