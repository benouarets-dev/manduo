package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestM11SaaSSignupPlansExportAndOperatorSupportAccess(t *testing.T) {
	e := setup(t)

	// 1. Öffentliche Status- und Tarif-Endpunkte ohne Authentifizierung.
	statusRec := e.raw("GET", "/v1/status", "", "", "", "", nil)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/status: %d %s", statusRec.Code, statusRec.Body.String())
	}
	var statusBody map[string]any
	if err := json.Unmarshal(statusRec.Body.Bytes(), &statusBody); err != nil {
		t.Fatal(err)
	}
	if statusBody["status"] != "operational" {
		t.Fatalf("expected operational status, got %+v", statusBody)
	}

	plansRec := e.raw("GET", "/v1/plans", "", "", "", "", nil)
	if plansRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/plans: %d %s", plansRec.Code, plansRec.Body.String())
	}
	var plansBody map[string]any
	if err := json.Unmarshal(plansRec.Body.Bytes(), &plansBody); err != nil {
		t.Fatal(err)
	}
	if len(plansBody["items"].([]any)) != 3 {
		t.Fatalf("expected 3 SaaS plans, got %+v", plansBody)
	}

	// 2. Self-Service-Registrierung ohne manuelle Hilfe.
	// Reservierter Slug wird abgelehnt.
	badRec := e.raw("POST", "/v1/signup", "new-founder-sub", "", "", "", []byte(`{"name":"Test GmbH","slug":"admin","planCode":"pro"}`))
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for reserved slug, got %d %s", badRec.Code, badRec.Body.String())
	}

	// Gültiger neuer Mandant startet automatisch in 14-tägiger Testphase.
	signupRec := e.raw("POST", "/v1/signup", "new-founder-sub", "", "", "", []byte(`{
		"name": "Nordwerk Studio GmbH",
		"slug": "nordwerk-studio",
		"planCode": "pro",
		"email": "gruender@nordwerk.de",
		"displayName": "Clara Nord"
	}`))
	if signupRec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/signup: %d %s", signupRec.Code, signupRec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(signupRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	newTenantID := created["tenantId"].(string)
	if created["status"] != "trialing" || created["slug"] != "nordwerk-studio" {
		t.Fatalf("unexpected signup result: %+v", created)
	}

	// Doppelter Slug wird mit 409 abgewiesen.
	dupRec := e.raw("POST", "/v1/signup", "other-founder-sub", "", "", "", []byte(`{"name":"Duplikat","slug":"nordwerk-studio"}`))
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate slug, got %d %s", dupRec.Code, dupRec.Body.String())
	}

	// Neuer Mandant kann sofort ohne manuelle Hilfe arbeiten (/v1/me, /v1/subscription, Kunde anlegen).
	st, me := e.do("GET", "/v1/me", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || me["role"] != "owner" || me["tenantSlug"] != "nordwerk-studio" {
		t.Fatalf("new tenant /v1/me: %d %+v", st, me)
	}
	st, sub := e.do("GET", "/v1/subscription", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || sub["status"] != "trialing" || sub["planCode"] != "pro" {
		t.Fatalf("new tenant /v1/subscription: %d %+v", st, sub)
	}

	// 3. Tarifwechsel erzeugt SaaS-Rechnung, Kündigung & Reaktivierung funktionieren.
	st, sub = e.do("PUT", "/v1/subscription/plan", "new-founder-sub", newTenantID, `{
		"planCode": "enterprise",
		"billingCycle": "yearly",
		"billingEmail": "buchhaltung@nordwerk.de"
	}`)
	// Upgrade erst nach Zahlung: Tarif nur vorgemerkt, Rechnung offen.
	if st != http.StatusOK || sub["planCode"] == "enterprise" || sub["pendingPlanCode"] != "enterprise" || sub["pendingBillingCycle"] != "yearly" {
		t.Fatalf("upgrade must wait for payment: %d %+v", st, sub)
	}
	invoices := sub["invoices"].([]any)
	if len(invoices) != 1 || invoices[0].(map[string]any)["status"] != "open" {
		t.Fatalf("expected 1 open SaaS invoice for the upgrade, got %+v", invoices)
	}
	invoiceID := invoices[0].(map[string]any)["id"].(string)
	confirmPath := "/v1/operator/tenants/" + newTenantID + "/saas-invoices/" + invoiceID + "/paid"
	if rec := e.raw("POST", confirmPath, "new-founder-sub", "", "", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("tenant admin must not confirm its own payment: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE users SET is_operator = true WHERE id = (SELECT user_id FROM identities WHERE subject = $1 LIMIT 1)`, userA); err != nil {
		t.Fatalf("promote operator: %v", err)
	}
	if rec := e.raw("POST", confirmPath, userA, "", "", "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("operator confirms payment: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.raw("POST", confirmPath, userA, "", "", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("paid invoice cannot be confirmed twice: %d", rec.Code)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE users SET is_operator = false WHERE id = (SELECT user_id FROM identities WHERE subject = $1 LIMIT 1)`, userA); err != nil {
		t.Fatal(err)
	}
	st, sub = e.do("GET", "/v1/subscription", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || sub["status"] != "active" || sub["planCode"] != "enterprise" || sub["billingCycle"] != "yearly" || sub["pendingPlanCode"] != nil {
		t.Fatalf("upgrade active after payment: %d %+v", st, sub)
	}
	// Herabstufen geht sofort.
	st, sub = e.do("PUT", "/v1/subscription/plan", "new-founder-sub", newTenantID, `{"planCode":"pro","billingCycle":"yearly"}`)
	if st != http.StatusOK || sub["planCode"] != "pro" || sub["pendingPlanCode"] != nil {
		t.Fatalf("downgrade applies immediately: %d %+v", st, sub)
	}

	st, sub = e.do("POST", "/v1/subscription/cancel", "new-founder-sub", newTenantID, `{"reason":"Saisonpause"}`)
	if st != http.StatusOK || sub["cancelAtPeriodEnd"] != true {
		t.Fatalf("cancel subscription: %d %+v", st, sub)
	}
	st, sub = e.do("POST", "/v1/subscription/reactivate", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || sub["cancelAtPeriodEnd"] != false {
		t.Fatalf("reactivate subscription: %d %+v", st, sub)
	}

	// 4. Vollständiger portabler Mandanten-Datenexport (ZIP).
	expRec := e.raw("GET", "/v1/tenant/export", "new-founder-sub", newTenantID, "", "", nil)
	if expRec.Code != http.StatusOK || expRec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("tenant export: %d ct=%s", expRec.Code, expRec.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(expRec.Body.Bytes()), int64(expRec.Body.Len()))
	if err != nil {
		t.Fatalf("open tenant export zip: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range zr.File {
		seen[f.Name] = true
	}
	for _, req := range []string{"manifest.json", "tenant.json", "customers.json", "invoices.json"} {
		if !seen[req] {
			t.Fatalf("missing %s in tenant export zip", req)
		}
	}

	// 5. Betreiberkonsole & zeitlich begrenzter, freigegebener, protokollierter Supportzugriff.
	// Normale Nutzer dürfen die Betreiberkonsole nicht aufrufen.
	if rec := e.raw("GET", "/v1/operator/tenants", userA, "", "", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("non-operator must get 403, got %d", rec.Code)
	}

	// Betreiber-Flag für userA in Test-DB setzen (Owner-Verbindung).
	if _, err := e.owner.Exec(context.Background(), `UPDATE users SET is_operator = true WHERE id = (SELECT user_id FROM identities WHERE subject = $1 LIMIT 1)`, userA); err != nil {
		t.Fatalf("promote operator: %v", err)
	}

	opListRec := e.raw("GET", "/v1/operator/tenants", userA, "", "", "", nil)
	if opListRec.Code != http.StatusOK {
		t.Fatalf("operator list tenants: %d %s", opListRec.Code, opListRec.Body.String())
	}

	// Ohne aktive Freigabe ist kein Diagnosezugriff möglich.
	noGrantRec := e.raw("POST", "/v1/operator/support-access/00000000-0000-0000-0000-000000000001/inspect", userA, "", "", "", []byte(`{"note":"Test"}`))
	if noGrantRec.Code != http.StatusForbidden {
		t.Fatalf("inspect without grant must be 403, got %d", noGrantRec.Code)
	}

	// Mandant erteilt zeitlich begrenzten Supportzugriff (4h).
	st, grant := e.do("POST", "/v1/support-access", "new-founder-sub", newTenantID, `{
		"scope": "diagnostic",
		"reason": "Hilfe bei E-Rechnungs-Export",
		"durationHours": 4
	}`)
	if st != http.StatusCreated || grant["active"] != true {
		t.Fatalf("grant support access: %d %+v", st, grant)
	}
	grantID := grant["id"].(string)

	// Betreiber führt protokollierten Diagnosezugriff aus.
	inspRec := e.raw("POST", "/v1/operator/support-access/"+grantID+"/inspect", userA, "", "", "", []byte(`{"note":"Prüfe Outbox & Audit"}`))
	if inspRec.Code != http.StatusOK {
		t.Fatalf("operator inspect with valid grant: %d %s", inspRec.Code, inspRec.Body.String())
	}

	// Mandant sieht den protokollierten Zugriff sofort im eigenen Support-Protokoll & Audit-Chain bleibt intakt!
	st, overview := e.do("GET", "/v1/support-access", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || len(overview["logs"].([]any)) != 1 {
		t.Fatalf("expected 1 logged support access, got %d %+v", st, overview)
	}
	st, audit := e.do("GET", "/v1/audit/verify", "new-founder-sub", newTenantID, "")
	if st != http.StatusOK || audit["valid"] != true {
		t.Fatalf("audit hash chain invalid after operator support access: %d %+v", st, audit)
	}

	// Widerruf sperrt den Betreiberzugriff sofort.
	if st, body := e.do("DELETE", "/v1/support-access/"+grantID, "new-founder-sub", newTenantID, ""); st != http.StatusOK {
		t.Fatalf("revoke support access: %d %+v", st, body)
	}
	revokedRec := e.raw("POST", "/v1/operator/support-access/"+grantID+"/inspect", userA, "", "", "", []byte(`{"note":"Nach Widerruf"}`))
	if revokedRec.Code != http.StatusForbidden {
		t.Fatalf("inspect after revoke must be 403, got %d %s", revokedRec.Code, revokedRec.Body.String())
	}
}
