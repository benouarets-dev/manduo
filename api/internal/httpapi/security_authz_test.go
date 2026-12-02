package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAPIKeyFollowsCreatorMembership: Ein API-Key kann nie mehr als die Person, die ihn angelegt
// hat, und erlischt, wenn sie den Mandanten verlässt.
func TestAPIKeyFollowsCreatorMembership(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/api-keys", userA, tenantA, `{"name":"Admin","scopes":["admin"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create key: %d %v", status, body)
	}
	key := body["secret"].(string)
	call := func(method, path, payload string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec.Code
	}
	if st := call("GET", "/v1/api-keys", ""); st != http.StatusOK {
		t.Fatalf("admin key must manage keys while creator is admin: %d", st)
	}

	membership := func(sql string) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(), sql+`
WHERE tenant_id = $1 AND user_id = (SELECT user_id FROM identities WHERE subject = $2)`, tenantA, userA); err != nil {
			t.Fatal(err)
		}
	}
	// Herabgestuft: Der Admin-Key verliert die Verwaltungsrechte, Lesen geht weiter.
	membership(`UPDATE memberships SET role = 'readonly'`)
	if st := call("POST", "/v1/api-keys", `{"name":"Hintertür","scopes":["admin"]}`); st != http.StatusForbidden {
		t.Fatalf("demoted creator's key must not create keys: %d", st)
	}
	if st := call("GET", "/v1/customers", ""); st != http.StatusOK {
		t.Fatalf("read access stays: %d", st)
	}
	// Ausgeschieden: Der Key ist ungültig.
	membership(`DELETE FROM memberships`)
	if st := call("GET", "/v1/customers", ""); st != http.StatusUnauthorized {
		t.Fatalf("key of a former member must be rejected: %d", st)
	}
}

// TestPublicLogoCannotRunScripts: Ein SVG-Logo eines Mandanten wird öffentlich ausgeliefert und
// darf, direkt geöffnet, keine Skripte im Kontext der App ausführen.
func TestPublicLogoCannotRunScripts(t *testing.T) {
	e := setup(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(document.domain)</script></svg>`
	up := httptest.NewRequest("POST", "/v1/branding/logo", strings.NewReader(svg))
	up.Header.Set("X-Dev-Subject", userA)
	up.Header.Set("X-Manduo-Tenant", tenantA)
	up.Header.Set("Content-Type", "image/svg+xml")
	up.Header.Set("X-Manduo-Filename", "logo.svg")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, up)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload svg logo: %d %s", rec.Code, rec.Body.String())
	}
	_, me := e.do("GET", "/v1/me", userA, tenantA, "")
	for _, path := range []string{"/v1/public/booking/logo/" + me["tenantSlug"].(string), "/v1/branding/logo"} {
		res := e.raw("GET", path, userA, tenantA, "", "", nil)
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/svg+xml" {
			t.Fatalf("%s: %d %s", path, res.Code, res.Header().Get("Content-Type"))
		}
		if csp := res.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
			t.Fatalf("%s: svg must be sandboxed, csp=%q", path, csp)
		}
		if res.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: nosniff missing", path)
		}
	}
}

// TestFinanceDataLikeInvoices: Finanzdaten (Dashboard, Ausgaben, Konten, Banktransaktionen) sehen
// nur Rollen, die auch Rechnungen sehen dürfen.
func TestFinanceDataLikeInvoices(t *testing.T) {
	e := setup(t)
	paths := []string{"/v1/dashboard/finance", "/v1/expenses", "/v1/payment-accounts", "/v1/payment-methods",
		"/v1/cost-centers", "/v1/accounting/parties", "/v1/bank-transactions"}
	for _, path := range paths {
		if st, body := e.do("GET", path, userA, tenantA, ""); st != http.StatusOK {
			t.Fatalf("admin %s: %d %v", path, st, body)
		}
	}
	for _, role := range []string{"support", "readonly"} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = $1 WHERE tenant_id = $2`, role, tenantA); err != nil {
			t.Fatal(err)
		}
		for _, path := range append(paths, "/v1/invoices") {
			if st, _ := e.do("GET", path, userA, tenantA, ""); st != http.StatusForbidden {
				t.Fatalf("%s must not read %s: %d", role, path, st)
			}
		}
	}
}

// TestStaffCannotBecomeCustomerContact: Wer zur Verwaltung des Mandanten gehört, kann keine
// Kundeneinladung annehmen – sonst könnte er sich selbst zum Portal-Admin machen und im Namen des
// Kunden freigeben oder einkaufen.
func TestStaffCannotBecomeCustomerContact(t *testing.T) {
	p, _ := setupPortal(t)
	id := p.staff(201, "POST", "/contacts", `{"firstName":"Ich","lastName":"Selbst","email":"admin@benouarets.example","role":"admin","approver":true}`)["id"].(string)
	token := p.staff(201, "POST", "/contacts/"+id+"/invitation", "")["token"].(string)
	status, body := p.do("POST", "/v1/invitations/accept", userA, tenantA, `{"token":"`+token+`"}`)
	if status != http.StatusForbidden || body["code"] != "staff_invitation" {
		t.Fatalf("staff member must not accept a customer invitation: %d %v", status, body)
	}
	// Die Einladung bleibt für die richtige Person gültig.
	p.accept(200, "selbst", tenantA, token)
}

// TestDocumentPDFInline: Zum Ansehen (inline=1) kommt ein PDF inline und ohne Sandbox (sonst startet
// der PDF-Viewer des Browsers nicht und der Browser lädt die Datei herunter); zum Herunterladen als
// Anhang mit Sandbox.
func TestDocumentPDFInline(t *testing.T) {
	p, _ := setupPortal(t)
	doc := p.put(201, userA, "/documents", `{"name":"Vertrag"}`, "vertrag.pdf", string(testPDF(t, 1, "A4")))
	path := "/v1/documents/" + doc["id"].(string) + "/file"
	view := p.raw("GET", path+"?inline=1", userA, tenantA, "", "", nil)
	if view.Code != http.StatusOK || !strings.HasPrefix(view.Header().Get("Content-Disposition"), "inline") ||
		strings.Contains(view.Header().Get("Content-Security-Policy"), "sandbox") ||
		!strings.Contains(view.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("inline pdf: %d %v", view.Code, view.Header())
	}
	dl := p.raw("GET", path, userA, tenantA, "", "", nil)
	if !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(dl.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download pdf: %v", dl.Header())
	}
}
