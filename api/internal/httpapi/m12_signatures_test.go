package httpapi

import (
	"net/http"
	"testing"
)

func TestM12SignaturesAndAcceptanceProtocol(t *testing.T) {
	e := setup(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Abnahme GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	st, proj := e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+custID+`","title":"Relaunch","billing":"fixed"}`)
	if st != http.StatusCreated {
		t.Fatalf("create project: %d %v", st, proj)
	}
	projID := proj["id"].(string)

	// Abnahmeprotokoll anlegen.
	st, req := e.do("POST", "/v1/signatures", userA, tenantA, `{
		"customerId":"`+custID+`",
		"scopeType":"project",
		"scopeId":"`+projID+`",
		"title":"Abnahmeprotokoll Go-Live",
		"description":"Alle Leistungen gemäß Angebot wurden abgenommen."
	}`)
	if st != http.StatusCreated || req["status"] != "pending" || len(req["documentHash"].(string)) != 64 {
		t.Fatalf("create signature request: %d %v", st, req)
	}
	reqID := req["id"].(string)

	// Auflisten nach Projekt-Scope.
	st, list := e.do("GET", "/v1/signatures?scopeType=project&scopeId="+projID, userA, tenantA, "")
	if st != http.StatusOK || len(list["items"].([]any)) != 1 {
		t.Fatalf("list signatures: %d %v", st, list)
	}

	// Signieren -> unveränderliches Protokoll mit SHA-256-Siegel.
	st, signed := e.do("POST", "/v1/signatures/"+reqID+"/sign", userA, tenantA, `{"signerName":"Max Mustermann","accept":true}`)
	if st != http.StatusOK || signed["status"] != "signed" || len(signed["signatureHash"].(string)) != 64 || signed["signedAt"] == nil {
		t.Fatalf("sign request: %d %v", st, signed)
	}

	// Zweites Signieren wird mit 409 abgelehnt (unveränderlich).
	st, _ = e.do("POST", "/v1/signatures/"+reqID+"/sign", userA, tenantA, `{"signerName":"Andere Person","accept":false}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 on re-sign, got %d", st)
	}
}
