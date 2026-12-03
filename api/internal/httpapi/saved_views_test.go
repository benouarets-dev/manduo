package httpapi

import (
	"net/http"
	"testing"
)

func TestSavedViewsPerUser(t *testing.T) {
	e := setup(t)
	addStaff(t, e, "kollege", "admin")
	st, v := e.do("POST", "/v1/saved-views", userA, tenantA, `{"list":"invoices","name":"Offen Q4","query":"?status=open&q=RE"}`)
	e.expect(http.StatusCreated, st, v)
	if v["query"] != "status=open&q=RE" {
		t.Fatalf("query: %v", v)
	}
	if st, _ := e.do("POST", "/v1/saved-views", userA, tenantA, `{"list":"invoices","name":"Offen Q4","query":""}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate name: %d", st)
	}
	st, list := e.do("GET", "/v1/saved-views?list=invoices", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("list: %v", list)
	}
	// Ansichten sind persönlich.
	st, other := e.do("GET", "/v1/saved-views?list=invoices", "kollege", tenantA, "")
	e.expect(http.StatusOK, st, other)
	if len(other["items"].([]any)) != 0 {
		t.Fatalf("foreign views visible: %v", other)
	}
	if st, _ := e.do("DELETE", "/v1/saved-views/"+v["id"].(string), "kollege", tenantA, ""); st != http.StatusNotFound {
		t.Fatalf("foreign delete: %d", st)
	}
	if st, _ := e.do("DELETE", "/v1/saved-views/"+v["id"].(string), userA, tenantA, ""); st != http.StatusNoContent {
		t.Fatalf("delete: %d", st)
	}
}
