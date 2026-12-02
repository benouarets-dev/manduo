package httpapi

import "testing"

func TestSandboxIsSeparateAndResettable(t *testing.T) {
	e := setup(t)
	sandbox := []string{"X-Manduo-Sandbox", "1"}
	realCustomers := e.count(`SELECT count(*) FROM customers WHERE tenant_id = '` + tenantA + `'`)

	status, body := e.do("GET", "/v1/me", userA, tenantA, "", sandbox...)
	e.expect(200, status, body)
	if body["sandbox"] != true || body["tenant"] == "" {
		t.Fatalf("me im Testbereich: %v", body)
	}

	status, body = e.do("POST", "/v1/customers", userA, tenantA, org, sandbox...)
	e.expect(201, status, body)
	customer := body["id"].(string)
	status, body = e.do("POST", "/v1/customers/"+customer+"/contacts", userA, tenantA, `{"firstName":"Tina","lastName":"Test"}`, sandbox...)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+customer+`","title":"Probe","billing":"fixed"}`, sandbox...)
	e.expect(201, status, body)

	// Der echte Mandant sieht nichts davon, auch nicht über die ID.
	status, body = e.do("GET", "/v1/customers/"+customer, userA, tenantA, "")
	e.expect(404, status, body)
	if n := e.count(`SELECT count(*) FROM customers WHERE tenant_id = '` + tenantA + `'`); n != realCustomers {
		t.Fatalf("echte Kunden = %d, want %d", n, realCustomers)
	}

	status, body = e.do("POST", "/v1/stalwart/sync", userA, tenantA, "", sandbox...)
	e.expect(403, status, body)
	if body["code"] != "sandbox_unavailable" {
		t.Fatalf("code = %v", body["code"])
	}
	status, body = e.do("POST", "/v1/sandbox/reset", userA, tenantA, "")
	e.expect(409, status, body)

	status, body = e.do("POST", "/v1/sandbox/reset", userA, tenantA, "", sandbox...)
	e.expect(200, status, body)
	if body["deleted"].(float64) < 4 {
		t.Fatalf("gelöscht = %v", body["deleted"])
	}
	status, body = e.do("GET", "/v1/customers", userA, tenantA, "", sandbox...)
	e.expect(200, status, body)
	if n := len(body["items"].([]any)); n != 0 {
		t.Fatalf("Testbereich hat nach dem Leeren %d Kunden", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_events a JOIN tenants t ON t.id = a.tenant_id WHERE t.sandbox_of = '` + tenantA + `'`); n != 0 {
		t.Fatalf("Audit im Testbereich = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM customers WHERE tenant_id = '` + tenantA + `'`); n != realCustomers {
		t.Fatalf("echte Kunden nach dem Leeren = %d, want %d", n, realCustomers)
	}
	// Mitgliedschaften bleiben, der Bereich ist sofort wieder nutzbar.
	status, body = e.do("POST", "/v1/customers", userA, tenantA, org, sandbox...)
	e.expect(201, status, body)
}
