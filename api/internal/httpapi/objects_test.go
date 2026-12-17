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

	// Reihenfolge festlegen: angelegt branche, angebot, web.
	status, body = e.do("PUT", "/v1/objects/customers/fields/order", userA, tenantA, `{"keys":["web","branche"]}`)
	e.expect(200, status, body)
	order := []string{}
	for _, raw := range body["items"].([]any) {
		order = append(order, raw.(map[string]any)["key"].(string))
	}
	if len(order) != 3 || order[0] != "web" || order[1] != "branche" || order[2] != "angebot" {
		t.Fatalf("order: %v", order)
	}
	status, body = e.do("PUT", "/v1/objects/customers/fields/order", userA, tenantA, `{"keys":["web","web"]}`)
	e.expect(422, status, body)
	status, body = e.do("PUT", "/v1/objects/customers/fields/order", userA, tenantA, `{"keys":["nichtda"]}`)
	e.expect(422, status, body)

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

func TestObjectRecordQuery(t *testing.T) {
	e := setup(t)
	ids := map[string]string{}
	for _, name := range []string{"Alpha Bau GmbH", "Beta IT GmbH", "Gamma Bau AG"} {
		status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"`+name+`"}`)
		e.expect(201, status, body)
		ids[name] = body["id"].(string)
	}
	status, body := e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"branche","name":"Branche","type":"select","options":["Bau","IT"]}`)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/objects/customers/fields", userA, tenantA, `{"key":"umsatz","name":"Umsatz","type":"currency"}`)
	e.expect(201, status, body)
	for name, v := range map[string]string{"Alpha Bau GmbH": `{"branche":"Bau","umsatz":500}`, "Beta IT GmbH": `{"branche":"IT","umsatz":900}`, "Gamma Bau AG": `{"branche":"Bau","umsatz":100}`} {
		status, body = e.do("PATCH", "/v1/objects/customers/records/"+ids[name]+"/values", userA, tenantA, `{"values":`+v+`}`)
		e.expect(200, status, body)
	}
	titles := func(b map[string]any) []string {
		out := []string{}
		for _, raw := range b["items"].([]any) {
			out = append(out, raw.(map[string]any)["title"].(string))
		}
		return out
	}
	q := func(body string) map[string]any {
		t.Helper()
		status, out := e.do("POST", "/v1/objects/customers/records/query", userA, tenantA, body)
		e.expect(200, status, out)
		return out
	}

	// Filter auf eigenem Feld, Sortierung nach eigenem Betrag absteigend.
	out := q(`{"filters":[{"field":"custom.branche","op":"is","value":"Bau"}],"sorts":[{"field":"custom.umsatz","dir":"desc"}]}`)
	if got := titles(out); len(got) != 2 || got[0] != "Alpha Bau GmbH" || got[1] != "Gamma Bau AG" || out["total"].(float64) != 2 {
		t.Fatalf("custom filter/sort: %v total %v", got, out["total"])
	}
	first := out["items"].([]any)[0].(map[string]any)
	if first["href"] != "/customers/"+ids["Alpha Bau GmbH"] || first["props"].(map[string]any)["custom.branche"] != "Bau" || first["props"].(map[string]any)["kind"] != "organization" {
		t.Fatalf("row: %v", first)
	}
	// Suche über Titel und Werte, Systemfilter, Seiten.
	if got := titles(q(`{"search":"beta"}`)); len(got) != 1 || got[0] != "Beta IT GmbH" {
		t.Fatalf("search: %v", got)
	}
	if got := titles(q(`{"filters":[{"field":"custom.branche","op":"is_not","value":"Bau"},{"field":"kind","op":"is","value":"organization"}]}`)); len(got) != 1 {
		t.Fatalf("is_not: %v", got)
	}
	page := q(`{"sorts":[{"field":"title","dir":"asc"}],"limit":1,"offset":1}`)
	if got := titles(page); len(got) != 1 || page["total"].(float64) < 3 {
		t.Fatalf("paging: %v %v", got, page["total"])
	}
	status, body = e.do("POST", "/v1/objects/customers/records/query", userA, tenantA, `{"filters":[{"field":"x; DROP TABLE customers","op":"is","value":"1"}]}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/objects/customers/records/query", userA, tenantA, `{"filters":[{"field":"kind","op":"like","value":"1"}]}`)
	e.expect(422, status, body)

	// Mandantentrennung.
	status, body = e.do("POST", "/v1/objects/customers/records/query", userB, tenantB, `{"search":"Bau"}`)
	e.expect(200, status, body)
	if len(body["items"].([]any)) != 0 {
		t.Fatalf("tenant B sees tenant A: %v", body)
	}
	// Systemeigenschaften im Katalog.
	status, body = e.do("GET", "/v1/objects", userA, tenantA, "")
	e.expect(200, status, body)
	for _, raw := range body["items"].([]any) {
		o := raw.(map[string]any)
		if o["key"] == "invoices" && len(o["system"].([]any)) == 0 {
			t.Fatalf("no system fields: %v", o)
		}
	}
	// Artikel ohne Detailseite verlinken in die gefilterte Liste.
	status, body = e.do("POST", "/v1/articles", userA, tenantA, `{"number":"ART-7","name":"Wartung","description":"","unit":"Std","priceCents":9500,"taxRate":1900}`)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/objects/articles/records/query", userA, tenantA, `{"filters":[{"field":"tax","op":"is","value":"1900"}],"search":"Wartung"}`)
	e.expect(200, status, body)
	if items := body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["href"] != "/articles?q=ART-7" ||
		items[0].(map[string]any)["props"].(map[string]any)["price"] != float64(9500) {
		t.Fatalf("articles: %v", body)
	}
	// Alle Objekte mit Ansicht lassen sich abfragen.
	for _, object := range []string{"quotes", "invoices", "projects", "tickets", "orders", "articles"} {
		status, body = e.do("POST", "/v1/objects/"+object+"/records/query", userA, tenantA, `{"search":"x","sorts":[{"field":"title","dir":"asc"}]}`)
		e.expect(200, status, body)
	}
}
