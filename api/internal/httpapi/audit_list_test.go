package httpapi

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAuditEventsListFilterAndPaging(t *testing.T) {
	e := setup(t)
	for i := range 3 {
		st, c := e.do("POST", "/v1/customers", userA, tenantA, fmt.Sprintf(`{"kind":"organization","name":"Kunde %d GmbH"}`, i))
		e.expect(http.StatusCreated, st, c)
	}
	st, page := e.do("GET", "/v1/audit/events?action=customer.&limit=2", userA, tenantA, "")
	e.expect(http.StatusOK, st, page)
	items := page["items"].([]any)
	if len(items) != 2 || page["nextBefore"].(float64) == 0 {
		t.Fatalf("first page: %v", page)
	}
	first := items[0].(map[string]any)
	if first["actor"] == "" || first["action"].(string)[:9] != "customer." {
		t.Fatalf("event: %v", first)
	}
	st, older := e.do("GET", fmt.Sprintf("/v1/audit/events?action=customer.&limit=2&before=%.0f", page["nextBefore"]), userA, tenantA, "")
	e.expect(http.StatusOK, st, older)
	if n := len(older["items"].([]any)); n < 1 || older["items"].([]any)[0].(map[string]any)["seq"].(float64) >= items[1].(map[string]any)["seq"].(float64) {
		t.Fatalf("older page: %v", older)
	}
	if len(page["actors"].([]any)) == 0 {
		t.Fatal("actors missing")
	}
	if st, _ := e.do("GET", "/v1/audit/events?from=gestern", userA, tenantA, ""); st != http.StatusUnprocessableEntity {
		t.Fatalf("invalid date: %d", st)
	}
}
