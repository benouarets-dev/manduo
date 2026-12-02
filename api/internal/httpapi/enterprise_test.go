package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestM13EnterpriseRolesSSOSCIMGroupMappingsAndAuditExport(t *testing.T) {
	e := setup(t)

	// 1. Individuelle Rolle anlegen, aktualisieren & Dublettenschutz prüfen.
	st, role := e.do("POST", "/v1/roles", userA, tenantA, `{
		"name": "Projektleitung Bau",
		"description": "Sieht Projekte, Dokumente und Angebote, aber keine Buchhaltung.",
		"baseRole": "sales",
		"permissions": ["projects:read", "projects:write", "documents:read", "sales:read"]
	}`)
	if st != http.StatusCreated || role["name"] != "Projektleitung Bau" {
		t.Fatalf("create custom role: %d %+v", st, role)
	}
	roleID := role["id"].(string)

	// Doppelter Rollenname -> 409.
	if st, _ := e.do("POST", "/v1/roles", userA, tenantA, `{"name":"Projektleitung Bau","baseRole":"sales","permissions":[]}`); st != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate role name, got %d", st)
	}
	// Ungültige Berechtigung -> 422.
	if st, _ := e.do("POST", "/v1/roles", userA, tenantA, `{"name":"Ungueltig","baseRole":"sales","permissions":["invalid:perm"]}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unknown permission, got %d", st)
	}

	// Update Rolle.
	st, updated := e.do("PUT", "/v1/roles/"+roleID, userA, tenantA, `{
		"name": "Projektleitung Bau Senior",
		"description": "Erweitert um Audit-Export.",
		"baseRole": "admin",
		"permissions": ["projects:read", "projects:write", "audit:export"]
	}`)
	if st != http.StatusOK || updated["baseRole"] != "admin" {
		t.Fatalf("update custom role: %d %+v", st, updated)
	}

	// Mandant B sieht Rollen von Mandant A nicht (RLS).
	st, rolesB := e.do("GET", "/v1/roles", userB, tenantB, "")
	if st != http.StatusOK || len(rolesB["items"].([]any)) != 0 {
		t.Fatalf("tenant isolation violated on custom roles: %d %+v", st, rolesB)
	}

	// 2. SSO (OIDC) mit verschlüsseltem Secret, SSO-Pflicht, SCIM-Token & Gruppen-Mapping.
	st, sso := e.do("PUT", "/v1/enterprise/sso", userA, tenantA, `{
		"protocol": "oidc",
		"enforced": true,
		"idpName": "Microsoft Entra ID",
		"issuerUrl": "https://login.microsoftonline.com/tenant-123/v2.0",
		"clientId": "manduo-entra-client",
		"clientSecret": "super-secret-value",
		"allowedDomains": ["hma-bau.de", "benouarets.digital"],
		"scimEnabled": true
	}`)
	if st != http.StatusOK || sso["protocol"] != "oidc" || sso["enforced"] != true || sso["hasClientSecret"] != true {
		t.Fatalf("update enterprise sso: %d %+v", st, sso)
	}

	st, scimTok := e.do("POST", "/v1/enterprise/sso/scim-token", userA, tenantA, "")
	if st != http.StatusCreated || !strings.HasPrefix(scimTok["token"].(string), "mdu_scim_") {
		t.Fatalf("rotate scim token: %d %+v", st, scimTok)
	}

	st, mapping := e.do("POST", "/v1/enterprise/group-mappings", userA, tenantA, `{
		"idpGroup": "Entra-Projektleitung",
		"targetRole": "sales",
		"customRoleId": "`+roleID+`"
	}`)
	if st != http.StatusCreated || mapping["customRoleName"] != "Projektleitung Bau Senior" {
		t.Fatalf("create group mapping: %d %+v", st, mapping)
	}
	mappingID := mapping["id"].(string)

	// 3. Revisionssicherer Audit-Export als JSON und CSV inkl. Hashkette.
	jsonRec := e.raw("GET", "/v1/audit/export?format=json", userA, tenantA, "", "", nil)
	if jsonRec.Code != http.StatusOK || !strings.Contains(jsonRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("audit export json: %d %s", jsonRec.Code, jsonRec.Body.String())
	}
	var auditJSON map[string]any
	if err := json.Unmarshal(jsonRec.Body.Bytes(), &auditJSON); err != nil {
		t.Fatal(err)
	}
	chain := auditJSON["auditChain"].(map[string]any)
	if chain["valid"] != true || int(auditJSON["count"].(float64)) < 5 {
		t.Fatalf("unexpected audit json export: %+v", auditJSON)
	}

	csvRec := e.raw("GET", "/v1/audit/export?format=csv&action=role.", userA, tenantA, "", "", nil)
	if csvRec.Code != http.StatusOK || !strings.Contains(csvRec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("audit export csv: %d %s", csvRec.Code, csvRec.Body.String())
	}
	csvBody := csvRec.Body.String()
	if !strings.Contains(csvBody, "role.created") || !strings.Contains(csvBody, "role.updated") {
		t.Fatalf("expected role events in filtered audit csv: %s", csvBody)
	}

	// Aufräumen: Mapping und Rolle löschen -> Audit-Kette bleibt intakt.
	if st, _ := e.do("DELETE", "/v1/enterprise/group-mappings/"+mappingID, userA, tenantA, ""); st != http.StatusOK {
		t.Fatalf("delete group mapping: %d", st)
	}
	if st, _ := e.do("DELETE", "/v1/roles/"+roleID, userA, tenantA, ""); st != http.StatusOK {
		t.Fatalf("delete custom role: %d", st)
	}
	st, verify := e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if st != http.StatusOK || verify["valid"] != true {
		t.Fatalf("audit chain broken after enterprise operations: %d %+v", st, verify)
	}
}
