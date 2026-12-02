package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPortalAdminCreatesMailboxAndResetsPrimaryPassword(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	path := "/customers/" + p.customer
	domain := p.as(201, "POST", "/stalwart/domains", fmt.Sprintf(`{"name":"hma.example","customerId":%q}`, p.customer))
	foreign := p.as(201, "POST", "/stalwart/domains", `{"name":"foreign.example"}`)
	unassigned := p.as(201, "POST", "/stalwart/mailboxes", `{"email":"away@foreign.example"}`)
	pack := p.as(201, "POST", "/stalwart/packages", `{"name":"Postfach Solo","kind":"mailbox","mailboxCount":1,"quotaMb":2048}`)
	original := p.as(201, "POST", path+"/stalwart/subscriptions", fmt.Sprintf(`{"packageId":%q}`, pack["id"]))

	var allowCreate, mailboxDisabled, denyUpdate atomic.Bool
	var quotaBytes, usedBytes atomic.Int64
	var creationCalls, resetCalls atomic.Int64
	createdPassword, resetPassword := make(chan string, 2), make(chan string, 1)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ MethodCalls [][]json.RawMessage }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.MethodCalls) != 1 {
			http.Error(w, "invalid request", 400)
			return
		}
		call := in.MethodCalls[0]
		var method, id string
		_ = json.Unmarshal(call[0], &method)
		_ = json.Unmarshal(call[2], &id)
		var response string
		switch {
		case method == "x:Domain/query":
			response = `{"ids":["domain-hma"]}`
		case method == "x:Account/set" && id == "as":
			creationCalls.Add(1)
			var args struct {
				Create map[string]struct {
					Name, DomainID string
					Quotas         map[string]int64
					Credentials    map[string]struct{ Secret string }
				}
			}
			_ = json.Unmarshal(call[1], &args)
			item := args.Create["u1"]
			if item.Name != "team" || item.DomainID != "domain-hma" || item.Quotas["maxDiskQuota"] != 2048*1024*1024 {
				t.Error("unexpected mailbox domain, name or quota")
			}
			if !allowCreate.Load() {
				response = `{"notCreated":{"u1":{"type":"forbidden"}}}`
			} else {
				createdPassword <- item.Credentials["0"].Secret
				response = `{"created":{"u1":{"id":"account-team"}}}`
			}
		case method == "x:Account/get":
			response = fmt.Sprintf(`{"list":[{"id":"account-team","@type":"User","emailAddress":"team@hma.example","enable":%t,"usedDiskQuota":%d,"credentials":{"0":{"@type":"ApiKey"},"2":{"@type":"Password","otpAuth":{"otpUrl":"not-returned"}}}}]}`, !mailboxDisabled.Load(), usedBytes.Load())
		case method == "x:Account/set" && id == "update":
			var args struct {
				Update map[string]struct {
					Enable *bool `json:"enable"`
					Quota  int64 `json:"quotas/maxDiskQuota"`
				}
			}
			_ = json.Unmarshal(call[1], &args)
			patch, ok := args.Update["account-team"]
			if !ok {
				t.Error("unexpected license account")
			}
			if denyUpdate.Load() {
				response = `{"notUpdated":{"account-team":{"type":"forbidden"}}}`
				break
			}
			if patch.Enable != nil {
				mailboxDisabled.Store(!*patch.Enable)
			}
			if patch.Quota > 0 {
				quotaBytes.Store(patch.Quota)
			}
			response = `{"updated":{"account-team":null}}`
		case method == "x:Account/set" && id == "reset":
			resetCalls.Add(1)
			var args struct{ Update map[string]map[string]string }
			_ = json.Unmarshal(call[1], &args)
			fields := args.Update["account-team"]
			if len(fields) != 1 || fields["credentials/2/secret"] == "" {
				t.Error("reset must only replace the primary password")
			}
			resetPassword <- fields["credentials/2/secret"]
			response = `{"updated":{"account-team":null}}`
		default:
			t.Errorf("unexpected method: %s", method)
			response = `{}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": [][]any{{method, json.RawMessage(response), id}}})
	}))
	defer mock.Close()
	p.as(200, "PUT", "/integrations/stalwart", fmt.Sprintf(`{"baseUrl":%q,"secret":"test-stalwart-token"}`, mock.URL))
	portal := func(want int, method, endpoint, user, body string, headers ...string) map[string]any {
		t.Helper()
		status, out := e.portal(method, endpoint, user, body, headers...)
		e.expect(want, status, out)
		return out
	}
	payload := fmt.Sprintf(`{"domainId":%q,"localPart":"TEAM","displayName":"Team"}`, domain["id"])
	if license := portal(200, "GET", "/stalwart", "muster", "")["mailboxLicenses"].(map[string]any); license["available"] != float64(1) {
		t.Fatalf("expected one available license: %v", license)
	}
	if employee := portal(200, "GET", "/stalwart", "otto", ""); employee["mailboxLicenses"] != nil {
		t.Fatal("license availability is only exposed to customer admins")
	}
	portal(403, "POST", "/mailboxes", "otto", payload)
	portal(422, "POST", "/mailboxes", "muster", fmt.Sprintf(`{"domainId":%q,"localPart":"team"}`, foreign["id"]))
	portal(502, "POST", "/mailboxes", "muster", payload)
	allowCreate.Store(true)
	c := portal(201, "POST", "/mailboxes", "muster", payload, "Idempotency-Key", "mailbox-secret")
	if c["email"] != "team@hma.example" || c["secret"] != <-createdPassword {
		t.Fatal("mailbox credentials do not match upstream")
	}
	portal(422, "POST", "/mailboxes", "muster", payload)
	if creationCalls.Load() != 2 {
		t.Fatal("extra mailbox was created despite capacity")
	}
	overview := portal(200, "GET", "/stalwart", "muster", "")
	if license := overview["mailboxLicenses"].(map[string]any); license["available"] != float64(0) {
		t.Fatalf("the created mailbox did not consume a license: %v", license)
	}
	if p.count(`SELECT count(*) FROM invoices`) != 0 {
		t.Fatal("mailbox creation produced an invoice")
	}
	items := overview["mailboxes"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["package"].(map[string]any)["name"] != "Postfach Solo" {
		t.Fatal("new mailbox isn't assigned to the existing plan")
	}
	resetPath := "/mailboxes/" + items[0].(map[string]any)["id"].(string) + "/reset-password"
	portal(403, "POST", resetPath, "otto", "")
	portal(404, "POST", "/mailboxes/"+unassigned["id"].(string)+"/reset-password", "muster", "")
	r := portal(200, "POST", resetPath, "muster", "", "Idempotency-Key", "reset-secret")
	if r["secret"] != <-resetPassword || r["secret"] == c["secret"] || resetCalls.Load() != 1 {
		t.Fatal("unexpected password reset result")
	}
	if p.count(`SELECT count(*) FROM idempotency_keys WHERE key IN ('mailbox-secret','reset-secret')`) != 0 {
		t.Fatal("a password response was persisted")
	}
	larger := p.as(201, "POST", "/stalwart/packages", `{"name":"Postfach Plus","kind":"mailbox","mailboxCount":1,"quotaMb":4096}`)
	replacement := p.as(201, "POST", path+"/stalwart/subscriptions", fmt.Sprintf(`{"packageId":%q}`, larger["id"]))
	licensePath := "/mailboxes/" + items[0].(map[string]any)["id"].(string) + "/license"
	originalInput := fmt.Sprintf(`{"subscriptionId":%q}`, original["id"])
	replacementInput := fmt.Sprintf(`{"subscriptionId":%q}`, replacement["id"])
	portal(403, "PUT", licensePath, "otto", replacementInput)
	portal(400, "PUT", licensePath, "muster", `{}`)
	denyUpdate.Store(true)
	portal(502, "PUT", licensePath, "muster", replacementInput)
	current := portal(200, "GET", "/stalwart", "muster", "")["mailboxes"].([]any)[0].(map[string]any)
	if current["package"].(map[string]any)["subscriptionId"] != original["id"] {
		t.Fatal("license changed despite upstream rejection")
	}
	denyUpdate.Store(false)
	portal(204, "PUT", licensePath, "muster", replacementInput)
	if quotaBytes.Load() != 4096*1024*1024 {
		t.Fatal("quota must follow the new license")
	}
	usedBytes.Store(3 * 1024 * 1024 * 1024)
	portal(422, "PUT", licensePath, "muster", originalInput)
	portal(204, "DELETE", licensePath, "muster", "")
	portal(204, "DELETE", licensePath, "muster", "")
	if !mailboxDisabled.Load() {
		t.Fatal("revoked account must be suspended")
	}
	overview = portal(200, "GET", "/stalwart", "muster", "")
	current = overview["mailboxes"].([]any)[0].(map[string]any)
	if current["status"] != "suspended" || current["package"] != nil || overview["mailboxLicenses"].(map[string]any)["available"] != float64(2) {
		t.Fatalf("revocation did not free the license: %v", current)
	}
	portal(204, "PUT", licensePath, "muster", replacementInput)
	if mailboxDisabled.Load() || p.count(`SELECT count(*) FROM invoices`) != 0 {
		t.Fatal("assigning a booked license must reactivate the account without billing")
	}

}
