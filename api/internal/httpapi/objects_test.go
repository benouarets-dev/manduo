package httpapi

import (
	"testing"
)

func TestObjectFieldsValuesAndApps(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Feld Bau GmbH"}`)
	e.expect(201, status, body)
	customer := body["id"].(string)

	// Felder anlegen und prüfen.
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA,
		`{"key":"branche","name":"Branche","type":"select","options":["Bau","IT"," Handel "]}`)
	e.expect(201, status, body)
	if opts := body["options"].([]any); len(opts) != 3 || opts[2] != "Handel" {
		t.Fatalf("options: %v", body)
	}
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"branche","name":"Doppelt","type":"text"}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"x","name":"X","type":"farbe"}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"angebot","name":"Letztes Angebot","type":"relation","target":"quotes"}`)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"web","name":"Website","type":"url"}`)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/objects/nichtda/fields", userA, tenantA, `{"key":"a","name":"A","type":"text"}`)
	e.expect(404, status, body)

	// Werte setzen, prüfen und lesen.
	path := "/v1/objects/customers/records/" + customer + "/values"
	status, body = e.do("PATCH", path, userA, tenantA, `{"values":{"branche":"Bau","web":"https://feld-bau.example"}}`)
	e.expect(200, status, body)
	if v := body["values"].(map[string]any); v["branche"] != "Bau" || v["web"] != "https://feld-bau.example" {
		t.Fatalf("values: %v", body)
	}
	for _, bad := range []string{`{"values":{"branche":"Gastro"}}`, `{"values":{"web":"ftp://x"}}`, `{"values":{"gibtsnicht":1}}`,
		`{"values":{"angebot":"01a2824f-e241-7581-b111-27ccdacf82a6"}}`} {
		status, body = e.do("PATCH", path, userA, tenantA, bad)
		e.expect(422, status, body)
	}
	status, body = e.do("PATCH", path, userA, tenantA, `{"values":{"web":null}}`)
	e.expect(200, status, body)
	if v := body["values"].(map[string]any); v["web"] != nil || v["branche"] != "Bau" {
		t.Fatalf("after clear: %v", body)
	}

	// Mandantentrennung: Fremde sehen weder Felder noch Werte.
	status, body = e.do("GET", path, userB, tenantB, "")
	e.expect(404, status, body)
	status, body = e.do("GET", "/v1/objects", userB, tenantB, "")
	e.expect(200, status, body)
	for _, raw := range body["items"].([]any) {
		o := raw.(map[string]any)
		if o["key"] == "customers" && len(o["fields"].([]any)) != 0 {
			t.Fatalf("tenant B sees fields of tenant A: %v", o)
		}
	}

	// Feld löschen entfernt den Wert.
	status, body = e.do("DELETE", "/v1/objects/customers/fields/branche", userA, tenantA, "")
	e.expect(204, status, body)
	status, body = e.do("GET", path, userA, tenantA, "")
	e.expect(200, status, body)
	if len(body["values"].(map[string]any)) != 0 {
		t.Fatalf("values after delete: %v", body)
	}
	if n := e.count(`SELECT count(*) FROM object_values WHERE values ? 'branche'`); n != 0 {
		t.Fatalf("stale values: %d", n)
	}

	// Apps: standardmäßig an, schaltbar, Unbekanntes gibt es nicht.
	status, body = e.do("GET", "/v1/apps", userA, tenantA, "")
	e.expect(200, status, body)
	for _, raw := range body["items"].([]any) {
		if raw.(map[string]any)["enabled"] != true {
			t.Fatalf("app disabled by default: %v", raw)
		}
	}
	status, body = e.do("PUT", "/v1/apps/sales", userA, tenantA, `{"enabled":false}`)
	e.expect(200, status, body)
	status, body = e.do("GET", "/v1/apps", userA, tenantA, "")
	e.expect(200, status, body)
	for _, raw := range body["items"].([]any) {
		app := raw.(map[string]any)
		if app["key"] == "sales" && app["enabled"] != false {
			t.Fatalf("sales still enabled: %v", app)
		}
	}
	status, body = e.do("GET", "/v1/apps", userB, tenantB, "")
	e.expect(200, status, body)
	for _, raw := range body["items"].([]any) {
		if raw.(map[string]any)["enabled"] != true {
			t.Fatalf("tenant B affected: %v", raw)
		}
	}
	status, body = e.do("PUT", "/v1/apps/gibtsnicht", userA, tenantA, `{"enabled":false}`)
	e.expect(404, status, body)
}

func TestObjectViewsAndBulkValues(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Ansicht Bau GmbH"}`)
	e.expect(201, status, body)
	customer := body["id"].(string)
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"phase","name":"Phase","type":"select","options":["Neu","Aktiv"]}`)
	e.expect(201, status, body)
	status, body = e.do("PATCH", "/v1/objects/customers/records/"+customer+"/values", userA, tenantA, `{"values":{"phase":"Aktiv"}}`)
	e.expect(200, status, body)

	// Sammelabruf: nur vorhandene Werte, fremde Mandanten sehen nichts.
	status, body = e.do("GET", "/v1/objects/customers/values?ids="+customer, userA, tenantA, "")
	e.expect(200, status, body)
	if v := body["values"].(map[string]any)[customer].(map[string]any); v["phase"] != "Aktiv" {
		t.Fatalf("bulk values: %v", body)
	}
	status, body = e.do("GET", "/v1/objects/customers/values?ids="+customer, userB, tenantB, "")
	e.expect(200, status, body)
	if len(body["values"].(map[string]any)) != 0 {
		t.Fatalf("tenant B sees values: %v", body)
	}
	status, body = e.do("GET", "/v1/objects/customers/values?ids=nope", userA, tenantA, "")
	e.expect(400, status, body)

	// Ansichten anlegen, ändern, löschen.
	status, body = e.do("POST", "/v1/objects/customers/views", userA, tenantA, `{"name":"Nach Phase","layout":"board","config":{"groupBy":"phase"}}`)
	e.expect(201, status, body)
	view := body["id"].(string)
	status, body = e.do("POST", "/v1/objects/customers/views", userA, tenantA, `{"name":"","layout":"board"}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/objects/customers/views", userA, tenantA, `{"name":"X","layout":"gantt"}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/objects/gibtsnicht/views", userA, tenantA, `{"name":"X","layout":"table"}`)
	e.expect(404, status, body)
	status, body = e.do("PUT", "/v1/objects/customers/views/"+view, userA, tenantA, `{"name":"Phasen","layout":"table","config":{"sorts":[{"field":"title","dir":"asc"}]}}`)
	e.expect(200, status, body)
	if body["name"] != "Phasen" || body["layout"] != "table" {
		t.Fatalf("updated view: %v", body)
	}
	status, body = e.do("GET", "/v1/objects/customers/views", userB, tenantB, "")
	e.expect(200, status, body)
	if len(body["items"].([]any)) != 0 {
		t.Fatalf("tenant B sees views: %v", body)
	}
	status, body = e.do("DELETE", "/v1/objects/customers/views/"+view, userA, tenantA, "")
	e.expect(204, status, body)
	status, body = e.do("GET", "/v1/objects/customers/views", userA, tenantA, "")
	e.expect(200, status, body)
	if len(body["items"].([]any)) != 0 {
		t.Fatalf("view not deleted: %v", body)
	}
}
