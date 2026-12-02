package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

type fixedPrincipal struct{ identity.Principal }

func (a fixedPrincipal) Authenticate(*http.Request) (identity.Principal, error) {
	return a.Principal, nil
}

func TestOpngwOrganizationsBoundToManduoTenants(t *testing.T) {
	e, _ := setupPortal(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"
	const otherIssuer = "https://other.manduo.example"
	a, b := uuid.New(), uuid.New()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.owner.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO identities (issuer, subject, user_id)
SELECT $1, subject, user_id FROM identities WHERE issuer = 'dev' AND subject IN ($2, 'muster')`, issuer, userA)
	exec(`INSERT INTO identities (issuer, subject, user_id)
SELECT $1, subject, user_id FROM identities WHERE issuer = 'dev' AND subject = $2`, otherIssuer, userA)
	exec(`INSERT INTO memberships (tenant_id, user_id, role)
SELECT $1, user_id, 'owner' FROM identities WHERE issuer = 'dev' AND subject = $2`, tenantB, userA)

	with := func(iss, user string, organization uuid.UUID) env {
		current := e.env
		current.h = newHandler(e.app, fixedPrincipal{identity.Principal{
			Issuer: iss, Subject: user, Organization: organization,
		}}, testBox(t), slog.New(slog.NewTextHandler(io.Discard, nil)), webhooks.NewSender(true), nil)
		return current
	}
	check := func(want int, p env, method, path, tenant, body string, headers ...string) {
		t.Helper()
		got, response := p.do(method, path, "", tenant, body, headers...)
		p.expect(want, got, response)
	}
	mapped := with(issuer, userA, a)
	unscoped := with(issuer, userA, uuid.Nil)
	check(200, unscoped, "GET", "/v1/me", tenantA, "")
	check(403, mapped, "GET", "/v1/me", tenantA, "")

	exec(`UPDATE tenants SET opngw_issuer = $1, opngw_organization_id = $2 WHERE id = $3`, issuer, a, tenantA)
	exec(`UPDATE tenants SET opngw_issuer = $1, opngw_organization_id = $2 WHERE id = $3`, issuer, b, tenantB)
	check(200, mapped, "GET", "/v1/me", tenantA, "")
	check(200, mapped, "GET", "/v1/me", "", "")
	check(200, with(issuer, userA, b), "GET", "/v1/me", tenantB, "")
	check(403, mapped, "GET", "/v1/me", tenantB, "")
	check(403, unscoped, "GET", "/v1/me", tenantA, "")
	check(403, with(otherIssuer, userA, a), "GET", "/v1/me", tenantA, "")
	check(403, with(otherIssuer, userA, a), "GET", "/v1/me", "", "")
	check(403, with(issuer, "muster", a), "GET", "/v1/me", tenantA, "")
	check(200, with(issuer, "muster", a), "GET", "/v1/portal/me", tenantA, "", "X-Manduo-Customer", e.customer)
	check(403, with(issuer, "muster", b), "GET", "/v1/portal/me", tenantA, "", "X-Manduo-Customer", e.customer)

	request := httptest.NewRequest("GET", "/v1/portal/access", nil)
	request.Header.Set("X-Manduo-Tenant", tenantA)
	response := httptest.NewRecorder()
	with(issuer, "muster", a).h.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() == "[]" {
		t.Fatalf("portal access list: %d %s", response.Code, response.Body)
	}
	check(403, with(issuer, "muster", b), "GET", "/v1/portal/access", tenantA, "")

	newContact := e.staff(201, "POST", "/contacts", `{"firstName":"Neu","lastName":"Kontakt","email":"neu@example.test"}`)
	token := e.staff(201, "POST", "/contacts/"+newContact["id"].(string)+"/invitation", "")["token"].(string)
	body := `{"token":"` + token + `"}`
	check(403, with(issuer, "new-contact", b), "POST", "/v1/invitations/accept", tenantA, body)
	check(403, with(issuer, "new-contact", uuid.Nil), "POST", "/v1/invitations/accept", tenantA, body)
	check(200, with(issuer, "new-contact", a), "POST", "/v1/invitations/accept", tenantA, body)
	check(404, with(issuer, "new-contact", a), "POST", "/v1/invitations/accept", tenantA, body)

	status, portal := e.do("GET", "/v1/portals/benouarets", "", "", "")
	e.expect(200, status, portal)
	if portal["organizationId"] != a.String() {
		t.Fatalf("expected organization in portal metadata: %v", portal)
	}
}
