package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestCRMImportRecordsAndTenantIsolation(t *testing.T) {
	e := setup(t)
	do := func(want int, method, path, body string) map[string]any {
		t.Helper()
		status, out := e.do(method, path, userA, tenantA, body)
		e.expect(want, status, out)
		return out
	}
	manifest := `{
	  "format":1,"version":1,"key":"sales","name":"Vertrieb",
	  "tables":[
	    {"key":"deals","name":"Chancen","fields":[
	      {"key":"buyer","name":"Kunde","type":"relation","target":"customers","required":true},
	      {"key":"stage","name":"Phase","type":"relation","target":"stages","required":true},
	      {"key":"value","name":"Wert","type":"number"},
	      {"key":"quote","name":"Angebot","type":"relation","target":"quotes"},
	      {"key":"invoice","name":"Rechnung","type":"relation","target":"invoices"}
	    ]},
	    {"key":"stages","name":"Phasen","fields":[]}
	  ],
	  "plugins":["webhooks"]
	}`
	bad := `{"format":1,"version":1,"key":"bad","name":"Fehler","plugins":["docuseal"],"tables":[
	  {"key":"bad","name":"Fehler","fields":[{"key":"ref","name":"Fehlt","type":"relation","target":"missing"}]}
	]}`
	do(http.StatusUnprocessableEntity, "POST", "/v1/crm/packages", bad)
	catalog := do(http.StatusOK, "GET", "/v1/crm", "")
	if len(catalog["tables"].([]any)) != 0 || len(catalog["packages"].([]any)) != 0 {
		t.Fatalf("rejected package was persisted: %v", catalog)
	}
	for i := 0; i < 2; i++ {
		do(http.StatusNoContent, "POST", "/v1/crm/packages", manifest)
	}
	catalog = do(http.StatusOK, "GET", "/v1/crm", "")
	if len(catalog["tables"].([]any)) != 2 || len(catalog["packages"].([]any)) != 1 {
		t.Fatalf("unexpected catalog after retry: %v", catalog)
	}
	for _, entry := range catalog["plugins"].([]any) {
		plugin := entry.(map[string]any)
		if plugin["key"] == "webhooks" && plugin["installed"] != true {
			t.Fatalf("package did not install webhooks: %v", plugin)
		}
		if plugin["key"] == "docuseal" && plugin["installed"] != false {
			t.Fatalf("rejected package installed docuseal: %v", plugin)
		}
	}
	stages := "/v1/crm/tables/stages/records"
	deals := "/v1/crm/tables/deals/records"
	stage := do(http.StatusCreated, "POST", stages, `{"name":"Angebot","values":{}}`)
	customer := do(http.StatusCreated, "POST", "/v1/customers", `{"kind":"organization","name":"Chancen GmbH","country":"DE"}`)
	status, other := e.do("POST", "/v1/customers", userB, tenantB, `{"kind":"organization","name":"Anderer Kunde","country":"DE"}`)
	e.expect(http.StatusCreated, status, other)
	quote := do(http.StatusCreated, "POST", "/v1/quotes", quoteBody(customer["id"].(string), 2400, ""))
	invoice := do(http.StatusCreated, "POST", "/v1/invoices", fmt.Sprintf(`{
	  "customerId":%q,"type":"invoice","title":"Pilot","date":"2026-02-10","dueDate":"2026-02-24",
	  "items":[{"name":"Beratung","unit":"Stunde","quantityMilli":1000,"priceCents":20000,"taxRate":1900}]
	}`, customer["id"]))
	body := func(buyer any, version int) string {
		return fmt.Sprintf(`{"name":"Pilot","version":%d,"values":{"stage":%q,"buyer":%q,"value":2400.5,"quote":%q,"invoice":%q}}`,
			version, stage["id"], buyer, quote["id"], invoice["id"])
	}
	do(http.StatusUnprocessableEntity, "POST", deals, body(other["id"], 0))
	do(http.StatusUnprocessableEntity, "POST", deals, `{"name":"Fehler","values":{"stage":["incorrect"]}}`)
	page := do(http.StatusOK, "GET", deals, "")
	if page["total"] != float64(0) {
		t.Fatalf("rejected record was persisted: %v", page)
	}
	deal := do(http.StatusCreated, "POST", deals, body(customer["id"], 0))
	relations := deal["relations"].(map[string]any)
	if relations["buyer"].(map[string]any)["name"] != "Chancen GmbH" || relations["stage"].(map[string]any)["name"] != "Angebot" ||
		relations["invoice"].(map[string]any)["id"] != invoice["id"] || relations["quote"].(map[string]any)["id"] != quote["id"] {
		t.Fatalf("unexpected relations: %v", relations)
	}
	status, out := e.do("GET", deals, userB, tenantB, "")
	e.expect(http.StatusNotFound, status, out)

	dealPath := deals + "/" + deal["id"].(string)
	stagePath := stages + "/" + stage["id"].(string)
	do(http.StatusOK, "PUT", dealPath, body(customer["id"], 1))
	do(http.StatusConflict, "PUT", dealPath, body(customer["id"], 1))
	do(http.StatusConflict, "DELETE", stagePath, "")
	page = do(http.StatusOK, "GET", deals+"?search="+deal["id"].(string), "")
	if page["total"] != float64(1) {
		t.Fatalf("record deep link did not resolve: %v", page)
	}
	upgrade := strings.Replace(manifest, `"version":1`, `"version":2`, 1)
	upgrade = strings.Replace(upgrade, `"fields":[]`, `"fields":[{"key":"description","name":"Beschreibung","type":"text"}]`, 1)
	do(http.StatusNoContent, "POST", "/v1/crm/packages", upgrade)
	do(http.StatusUnprocessableEntity, "POST", "/v1/crm/packages", manifest)
	setRole := func(role string) {
		t.Helper()
		if _, err := e.owner.Exec(t.Context(), `UPDATE memberships SET role = $2 WHERE tenant_id = $1`, tenantA, role); err != nil {
			t.Fatal(err)
		}
	}
	setRole("support")
	page = do(http.StatusOK, "GET", deals, "")
	visible := page["items"].([]any)[0].(map[string]any)["relations"].(map[string]any)
	if visible["invoice"] != nil || visible["quote"] == nil {
		t.Fatalf("incorrect document permissions: %v", visible)
	}
	do(http.StatusUnprocessableEntity, "PUT", dealPath, body(customer["id"], 2))
	withoutInvoice := strings.Replace(body(customer["id"], 2), fmt.Sprintf(`,"invoice":%q`, invoice["id"]), "", 1)
	do(http.StatusOK, "PUT", dealPath, withoutInvoice)
	setRole("owner")
	page = do(http.StatusOK, "GET", deals, "")
	visible = page["items"].([]any)[0].(map[string]any)["relations"].(map[string]any)
	if visible["invoice"].(map[string]any)["id"] != invoice["id"] {
		t.Fatalf("editing without invoice permission removed the link: %v", visible)
	}
	do(http.StatusNoContent, "DELETE", dealPath, "")
	do(http.StatusNoContent, "DELETE", stagePath, "")

	setRole("readonly")
	do(http.StatusForbidden, "POST", "/v1/crm/packages", manifest)
	do(http.StatusForbidden, "POST", deals, body(customer["id"], 0))
	do(http.StatusOK, "GET", deals, "")
}

func TestCRMContactHistory(t *testing.T) {
	e := setup(t)
	do := func(want int, method, path, body string) map[string]any {
		t.Helper()
		status, out := e.do(method, path, userA, tenantA, body)
		e.expect(want, status, out)
		return out
	}
	customer := do(http.StatusCreated, "POST", "/v1/customers", `{"kind":"organization","name":"Kontakt GmbH","country":"DE"}`)
	other := do(http.StatusCreated, "POST", "/v1/customers", `{"kind":"organization","name":"Andere GmbH","country":"DE"}`)
	path := "/v1/customers/" + customer["id"].(string)
	person := `{"firstName":"Anne","lastName":"Beispiel","role":"employee"}`
	contact := do(http.StatusCreated, "POST", path+"/contacts", person)
	outside := do(http.StatusCreated, "POST", "/v1/customers/"+other["id"].(string)+"/contacts", person)
	entry := func(kind, date string, person any) string {
		return fmt.Sprintf(`{"kind":%q,"subject":"Einführung","body":"Nächste Schritte","occurredAt":%q,"contactId":%q}`, kind, date, person)
	}

	notePath := path + "/notes"
	do(http.StatusUnprocessableEntity, "POST", notePath, entry("call", "2020-03-01T10:00:00Z", outside["id"]))
	do(http.StatusUnprocessableEntity, "POST", notePath, entry("call", "2999-03-01T10:00:00Z", contact["id"]))
	created := do(http.StatusCreated, "POST", notePath, entry("call", "2020-03-01T10:00:00Z", contact["id"]))
	amended := do(http.StatusOK, "PUT", notePath+"/"+created["id"].(string), entry("meeting", "2020-02-01T10:00:00Z", contact["id"]))
	if amended["kind"] != "meeting" || amended["contactName"] != "Anne Beispiel" {
		t.Fatalf("unexpected edited activity: %v", amended)
	}
	do(http.StatusCreated, "POST", notePath, entry("email", "2020-02-02T10:00:00Z", contact["id"]))
	do(http.StatusCreated, "POST", notePath, `{"body":"Bestehendes Notizformat"}`)
	analytics := do(http.StatusOK, "GET", path+"/analytics", "")
	timeline := analytics["timeline"].([]any)
	var contactKinds []string
	for _, raw := range timeline {
		item := raw.(map[string]any)
		if item["noteId"] != nil {
			contactKinds = append(contactKinds, item["kind"].(string))
		}
	}
	if fmt.Sprint(contactKinds) != "[note email meeting]" {
		t.Fatalf("activities are not chronologically ordered: %v", timeline)
	}
	first := do(http.StatusOK, "GET", notePath+"?limit=2", "")
	next := do(http.StatusOK, "GET", notePath+"?limit=2&cursor="+first["nextCursor"].(string), "")
	items := next["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != created["id"] || next["nextCursor"] != nil {
		t.Fatalf("unexpected second history page: %v", next)
	}
	do(http.StatusOK, "POST", path+"/archive", "")
	do(http.StatusConflict, "POST", notePath, entry("call", "2020-03-01T10:00:00Z", contact["id"]))
}
