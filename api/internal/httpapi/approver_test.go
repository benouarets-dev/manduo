package httpapi

import (
	"context"
	"strings"
	"testing"
)

func TestApproverBesidesRole(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	base := "/customers/" + p.customer + "/contacts"
	find := func(name string) map[string]any {
		return p.as(200, "GET", base+"?search="+name, "")["items"].([]any)[0].(map[string]any)
	}
	if find("Muster")["approver"] != true || find("Otto")["approver"] != false {
		t.Fatalf("approver: %v %v", find("Muster"), find("Otto"))
	}
	set := func(want int, role, approver string) {
		o := find("Otto")
		p.as(want, "PUT", base+"/"+o["id"].(string), `{"firstName":"Otto","lastName":"Otto","email":"`+o["email"].(string)+`","role":"`+role+`","approver":`+approver+`}`, "If-Match", etag(int(o["version"].(float64))))
	}
	set(422, "approver", "false")
	// Jede Rolle kann freigeben, ohne dadurch beauftragen zu dürfen.
	set(200, "readonly", "true")
	if l := p.as(200, "GET", base+"?approver=true", ""); l["total"] != float64(2) {
		t.Fatalf("filter: %v", l)
	}
	e.rule(`"windowDays":0,"allowSelf":false`)
	quote := e.quote(100000, "")
	path, choice := "/quotes/"+quote, `{"revision":1,"selection":[]}`
	status, out := p.portal("POST", path+"/approval", "muster", choice)
	e.expect(200, status, out)
	status, out = p.portal("POST", path+"/accept", "otto", choice)
	e.expect(403, status, out)
	status, out = p.portal("GET", path, "otto", "")
	e.expect(200, status, out)
	if out["canDecide"] != true || out["canAccept"] != false {
		t.Fatalf("offer: %v", out)
	}
	decision := `{"revision":1,"selection":[],"approve":true}`
	set(200, "readonly", "false")
	status, out = p.portal("POST", path+"/decision", "otto", decision)
	e.expect(403, status, out)
	set(200, "accounting", "true")
	status, out = p.portal("POST", path+"/decision", "otto", decision)
	e.expect(200, status, out)
	status, out = p.portal("POST", path+"/accept", "muster", choice)
	e.expect(200, status, out)
	// Im Portal niemand für sich selbst.
	m := find("Muster")
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET approver = false WHERE last_name = 'Muster'`); err != nil {
		t.Fatal(err)
	}
	status, out = p.portal("PUT", "/contacts/"+m["id"].(string), "muster", `{"firstName":"Max","lastName":"Muster","email":"`+m["email"].(string)+`","role":"employee","approver":true}`, "If-Match", etag(int(m["version"].(float64))))
	e.expect(409, status, out)
	if !strings.Contains(out["code"].(string), "own_access") {
		t.Fatalf("code: %v", out)
	}
}
