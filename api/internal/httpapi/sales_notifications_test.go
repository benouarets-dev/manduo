package httpapi

import (
	"testing"
)

func TestM4QuoteAndApprovalNotifications(t *testing.T) {
	e := setupSales(t)

	listPortal := func(user string) []map[string]any {
		t.Helper()
		st, body := e.portal("GET", "/notifications", user, "")
		e.expect(200, st, body)
		raw := body["items"].([]any)
		out := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			out = append(out, item.(map[string]any))
		}
		return out
	}
	listStaff := func(user, tenant string) []map[string]any {
		t.Helper()
		st, body := e.do("GET", "/v1/notifications", user, tenant, "")
		e.expect(200, st, body)
		raw := body["items"].([]any)
		out := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			out = append(out, item.(map[string]any))
		}
		return out
	}
	hasKind := func(items []map[string]any, kind string) bool {
		for _, it := range items {
			if it["kind"] == kind {
				return true
			}
		}
		return false
	}

	// 1. Versandtes Angebot benachrichtigt aktive Portalkontakte (Muster & Otto), nicht fremde Mandanten.
	id := e.quote(25000, "")
	if !hasKind(listPortal("otto"), "quote.sent") {
		t.Fatalf("expected quote.sent notification for otto, got %+v", listPortal("otto"))
	}
	if !hasKind(listPortal("muster"), "quote.sent") {
		t.Fatalf("expected quote.sent notification for muster, got %+v", listPortal("muster"))
	}
	if len(listStaff(userB, tenantB)) != 0 {
		t.Fatalf("tenantB must not receive notifications from tenantA")
	}

	// 2. Freigabe anfordern benachrichtigt Freigeber (Muster), nicht den Anfordernden (Otto).
	e.as(200, "otto", id, "approval", choice)
	if !hasKind(listPortal("muster"), "approval.requested") {
		t.Fatalf("expected approval.requested notification for muster, got %+v", listPortal("muster"))
	}
	if hasKind(listPortal("otto"), "approval.requested") {
		t.Fatalf("requester otto must not receive approval.requested notification")
	}

	// 3. Ablehnung der Freigabe benachrichtigt Otto inkl. Kommentar.
	e.as(200, "muster", id, "decision", reject)
	if !hasKind(listPortal("otto"), "approval.rejected") {
		t.Fatalf("expected approval.rejected notification for otto, got %+v", listPortal("otto"))
	}

	// 4. Erneute Anforderung + Freigabe benachrichtigt Otto.
	e.as(200, "otto", id, "approval", choice)
	e.as(200, "muster", id, "decision", approve)
	if !hasKind(listPortal("otto"), "approval.approved") {
		t.Fatalf("expected approval.approved notification for otto, got %+v", listPortal("otto"))
	}

	// 5. Annahme des Angebots benachrichtigt Mandanten-Mitarbeiter (userA), nicht tenantB.
	e.as(200, "otto", id, "accept", choice)
	if !hasKind(listStaff(userA, tenantA), "quote.accepted") {
		t.Fatalf("expected quote.accepted notification for userA, got %+v", listStaff(userA, tenantA))
	}
	if len(listStaff(userB, tenantB)) != 0 {
		t.Fatalf("tenantB must not receive quote.accepted notification from tenantA")
	}

	// 6. Ablehnung eines zweiten Angebots benachrichtigt Mandanten-Mitarbeiter.
	id2 := e.quote(10000, "")
	e.as(200, "otto", id2, "decline", choice)
	if !hasKind(listStaff(userA, tenantA), "quote.declined") {
		t.Fatalf("expected quote.declined notification for userA, got %+v", listStaff(userA, tenantA))
	}
}
