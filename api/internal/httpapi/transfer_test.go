package httpapi

import (
	"net/http"
	"testing"
)

func TestTenantTransferOverHTTP(t *testing.T) {
	e := setup(t)
	if rec := e.raw("GET", "/v1/tenant/transfer", userA, tenantA, "", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ohne Eigentümerzugang: %d %s", rec.Code, rec.Body)
	}
	t.Setenv("MANDUO_OWNER_DATABASE_URL", e.owner.Config().ConnString())
	if _, err := e.owner.Exec(t.Context(), `UPDATE memberships SET role = 'admin' WHERE tenant_id = $1`, tenantA); err != nil {
		t.Fatal(err)
	}
	if rec := e.raw("GET", "/v1/tenant/transfer", userA, tenantA, "", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("Admin darf nicht umziehen: %d", rec.Code)
	}
	if _, err := e.owner.Exec(t.Context(), `UPDATE memberships SET role = 'owner' WHERE tenant_id = $1`, tenantA); err != nil {
		t.Fatal(err)
	}

	rec := e.raw("GET", "/v1/tenant/transfer", userA, tenantA, "", "", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/gzip" {
		t.Fatalf("Export: %d %s", rec.Code, rec.Body)
	}
	archive := rec.Body.Bytes()

	status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(http.StatusCreated, status, body)
	if rec := e.raw("POST", "/v1/tenant/transfer", userA, tenantA, "", "", archive); rec.Code != http.StatusConflict {
		t.Fatalf("Mandant mit Kunden ersetzt: %d %s", rec.Code, rec.Body)
	}
	if _, err := e.owner.Exec(t.Context(), `DELETE FROM customers WHERE tenant_id = $1`, tenantA); err != nil {
		t.Fatal(err)
	}
	if rec := e.raw("POST", "/v1/tenant/transfer", userA, tenantA, "", "", []byte("kein Archiv")); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ungültiges Archiv: %d %s", rec.Code, rec.Body)
	}
	if rec := e.raw("POST", "/v1/tenant/transfer", userA, tenantA, "", "", archive); rec.Code != http.StatusOK {
		t.Fatalf("Übernahme: %d %s", rec.Code, rec.Body)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE tenant_id = '` + tenantA + `' AND action = 'tenant.transfer_imported'`); n != 1 {
		t.Fatalf("Audit-Ereignis der Übernahme: %d", n)
	}
	status, body = e.do("GET", "/v1/me", userA, tenantA, "")
	e.expect(http.StatusOK, status, body)
}
