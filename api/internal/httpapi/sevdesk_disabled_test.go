package httpapi

import (
	"net/http"
	"testing"
)

func TestSevdeskDisabled(t *testing.T) {
	t.Setenv("MANDUO_SEVDESK_ENABLED", "")
	e := setup(t)
	st, body := e.do("PUT", "/v1/integrations/sevdesk", userA, tenantA, `{"token":"abc","confirm":"x"}`)
	if st != http.StatusConflict || body["code"] != "sevdesk_disabled" {
		t.Fatalf("connect while disabled: %d %v", st, body)
	}
	if st, body = e.do("POST", "/v1/integrations/sevdesk/sync", userA, tenantA, ""); st != http.StatusConflict {
		t.Fatalf("sync while disabled: %d %v", st, body)
	}
	st, body = e.do("GET", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["disabled"] != true {
		t.Fatalf("status must say disabled: %v", body)
	}
}
