package httpapi

import "testing"

func TestPortalLegalTexts(t *testing.T) {
	p, _ := setupPortal(t)
	p.addOtto()
	status, saved := p.do("PUT", "/v1/portal-legal-texts/privacy", userA, tenantA, `{"content":"## Datenschutz"}`)
	p.expect(200, status, saved)
	status, saved = p.do("PUT", "/v1/portal-legal-texts/imprint", userA, tenantA, `{"content":"**Firma**"}`)
	p.expect(200, status, saved)

	status, read := p.portal("GET", "/legal-texts", "otto", "")
	p.expect(200, status, read)
	items := read["items"].([]any)
	if len(items) != 2 || items[1].(map[string]any)["content"] != "## Datenschutz" {
		t.Fatalf("unexpected portal documents: %v", items)
	}
	status, read = p.do("GET", "/v1/portal-legal-texts", userB, tenantB, "")
	p.expect(200, status, read)
	if len(read["items"].([]any)) != 0 {
		t.Fatalf("documents exposed across tenants: %v", read)
	}

	status, body := p.do("PUT", "/v1/portal-legal-texts/privacy", "muster", tenantA, `{"content":"changed"}`)
	p.expect(403, status, body)
	status, body = p.do("GET", "/v1/portal/legal-texts", "", tenantA, "", "X-Manduo-Customer", p.customer)
	p.expect(401, status, body)
	status, body = p.do("PUT", "/v1/portal-legal-texts/privacy", userA, tenantA, `{}`)
	p.expect(422, status, body)
	status, body = p.do("PUT", "/v1/portal-legal-texts/privacy", userA, tenantA, `{"content":" "}`)
	p.expect(200, status, body)

	status, read = p.portal("GET", "/legal-texts", "muster", "")
	p.expect(200, status, read)
	items = read["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["kind"] != "imprint" {
		t.Fatalf("clearing one text affected other documents: %v", items)
	}
}

func TestBookingLegalTextsPublishLinksAndMarkdown(t *testing.T) {
	p, _ := setupPortal(t)
	slug := func(user, tenant string) string {
		status, me := p.do("GET", "/v1/me", user, tenant, "")
		p.expect(200, status, me)
		return me["tenantSlug"].(string)
	}
	save := func(kind, body string, want int) map[string]any {
		status, out := p.do("PUT", "/v1/portal-legal-texts/"+kind, userA, tenantA, body)
		p.expect(want, status, out)
		return out
	}
	public := func(tenantSlug string) []any {
		status, out := p.do("GET", "/v1/public/booking/legal-texts/"+tenantSlug, "", "", "")
		p.expect(200, status, out)
		return out["items"].([]any)
	}

	save("imprint", `{"content":"## Firmenimpressum","showOnBooking":true}`, 200)
	save("privacy", `{"content":"## Nur im Portal"}`, 200)
	save("terms", `{"url":"https://example.com/agb","showOnBooking":true}`, 200)
	save("terms", `{"url":"javascript:alert(1)","showOnBooking":true}`, 422)
	save("terms", `{"url":"https://example.com@other.example/agb"}`, 422)
	save("imprint", `{"url":"https://example.com/impressum"}`, 422)

	tenantSlug := slug(userA, tenantA)
	items := public(tenantSlug)
	if len(items) != 2 || items[0].(map[string]any)["content"] != "## Firmenimpressum" ||
		items[1].(map[string]any)["url"] != "https://example.com/agb" {
		t.Fatalf("unexpected booking documents: %v", items)
	}
	if other := public(slug(userB, tenantB)); len(other) != 0 {
		t.Fatalf("booking documents exposed across tenants: %v", other)
	}

	status, out := p.portal("GET", "/legal-texts", "muster", "")
	p.expect(200, status, out)
	items = out["items"].([]any)
	if len(items) != 3 || items[2].(map[string]any)["url"] != "https://example.com/agb" {
		t.Fatalf("unexpected portal documents: %v", items)
	}

	save("terms", `{"content":"## Neue AGB"}`, 200)
	items = public(tenantSlug)
	if len(items) != 2 || items[1].(map[string]any)["content"] != "## Neue AGB" ||
		items[1].(map[string]any)["url"] != "" {
		t.Fatalf("changing source lost publication or retained old link: %v", items)
	}
	save("terms", `{"content":"## Neue AGB","showOnBooking":false}`, 200)
	if items := public(tenantSlug); len(items) != 1 {
		t.Fatalf("unpublishing did not remove the booking document: %v", items)
	}
}
