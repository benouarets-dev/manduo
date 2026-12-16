package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/automations"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

func automationWorker(t *testing.T, e env) *automations.Worker {
	t.Helper()
	return &automations.Worker{Pool: e.app, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Service: automations.NewService(automations.NewRegistry(webhooks.NewSender(true)), testBox(t))}
}

func drain(t *testing.T, w *automations.Worker) {
	t.Helper()
	for range 50 {
		worked, err := w.Once(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
	t.Fatal("worker did not settle")
}

func (e env) hookCall(method, path string, body []byte, headers ...string) (int, map[string]any) {
	e.t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func flowBody(t *testing.T, name string, def map[string]any, extra ...string) string {
	t.Helper()
	body := map[string]any{"name": name, "definition": def}
	for i := 0; i < len(extra); i += 2 {
		body[extra[i]] = extra[i+1] == "true"
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAutomationEventFlowRunsActionsAndSignsHTTP(t *testing.T) {
	e := setup(t)
	var mu sync.Mutex
	var received []map[string]any
	var secret string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		if !flows.Verify(secret, r.Header.Get(automations.SignatureHeader), body, time.Now(), time.Minute) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		received = append(received, payload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer hook.Close()

	status, body := e.do("POST", "/v1/automations", userA, tenantA, flowBody(t, "Neukunden begrüßen", map[string]any{
		"trigger": map[string]any{"type": "event", "event": "customer.created",
			"filter": map[string]any{"left": "{{ trigger.object.displayName }}", "op": "contains", "right": "Bau"}},
		"steps": []any{
			map[string]any{"id": "history", "type": "manduo.customer.history", "params": map[string]any{
				"customerId": "{{ trigger.objectId }}", "body": "Automatisch begrüßt: {{ trigger.object.displayName }}"}},
			map[string]any{"id": "ticket", "type": "manduo.ticket.create", "params": map[string]any{
				"customerId": "{{ trigger.objectId }}", "subject": "Onboarding {{ trigger.object.displayName }}",
				"body": "Willkommen!", "priority": "high"}},
			map[string]any{"id": "notify", "type": "http", "params": map[string]any{
				"url": hook.URL, "body": map[string]any{"ticket": "{{ steps.ticket.number }}", "customer": "{{ trigger.objectId }}"}}},
		},
	}))
	e.expect(201, status, body)
	flow := body["flow"].(map[string]any)
	id := flow["id"].(string)
	mu.Lock()
	secret = body["secret"].(string)
	mu.Unlock()
	if !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("secret missing: %v", body)
	}

	// Inaktive Flows reagieren nicht.
	status, body = e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	if n := e.count(`SELECT count(*) FROM automation_runs`); n != 0 {
		t.Fatalf("inactive flow started %d runs", n)
	}
	status, body = e.do("POST", "/v1/automations/"+id+"/activate", userA, tenantA, "")
	e.expect(200, status, body)

	status, body = e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	customer := body["id"].(string)
	status, body = e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Gärtnerei Grün"}`)
	e.expect(201, status, body)

	w := automationWorker(t, e)
	drain(t, w)

	status, body = e.do("GET", "/v1/automations/"+id+"/runs", userA, tenantA, "")
	e.expect(200, status, body)
	runs := body["items"].([]any)
	statuses := map[string]int{}
	var succeeded string
	for _, r := range runs {
		run := r.(map[string]any)
		statuses[run["status"].(string)]++
		if run["status"] == "succeeded" {
			succeeded = run["id"].(string)
		}
	}
	if statuses["succeeded"] != 1 || statuses["skipped"] != 1 || len(runs) != 2 {
		t.Fatalf("unexpected runs: %v", runs)
	}
	status, body = e.do("GET", "/v1/automation-runs/"+succeeded, userA, tenantA, "")
	e.expect(200, status, body)
	state := body["state"].(map[string]any)
	if len(state["log"].([]any)) != 3 {
		t.Fatalf("expected three log entries: %v", state["log"])
	}
	if n := e.count(fmt.Sprintf(`SELECT count(*) FROM customer_notes WHERE customer_id = '%s' AND body LIKE 'Automatisch begrüßt: HMA Bau GmbH'`, customer)); n != 1 {
		t.Fatalf("history entries: %d", n)
	}
	if n := e.count(fmt.Sprintf(`SELECT count(*) FROM tickets WHERE customer_id = '%s' AND subject = 'Onboarding HMA Bau GmbH' AND priority = 'high'`, customer)); n != 1 {
		t.Fatalf("tickets: %d", n)
	}
	mu.Lock()
	if len(received) != 1 || received[0]["customer"] != customer || !strings.HasPrefix(fmt.Sprint(received[0]["ticket"]), "TK") {
		t.Fatalf("http step payload: %v", received)
	}
	mu.Unlock()

	// Der andere Mandant sieht weder Flow noch Läufe.
	status, body = e.do("GET", "/v1/automations/"+id, userB, tenantB, "")
	e.expect(404, status, body)
	status, body = e.do("GET", "/v1/automation-runs/"+succeeded, userB, tenantB, "")
	e.expect(404, status, body)
}

func TestAutomationLoopProtectionAndValidation(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	customer := body["id"].(string)

	status, body = e.do("POST", "/v1/automations", userA, tenantA, flowBody(t, "Kaputt", map[string]any{
		"trigger": map[string]any{"type": "event", "event": "nope"},
		"steps":   []any{map[string]any{"id": "x", "type": "manduo.unknown"}},
	}))
	e.expect(422, status, body)
	errs := body["errors"].(map[string]any)
	if errs["definition.trigger.event"] == nil || errs["definition.steps.0.type"] == nil {
		t.Fatalf("validation errors: %v", errs)
	}

	// Zwei Flows, die sich gegenseitig Tickets anlegen, enden nach drei Stufen.
	for _, name := range []string{"Ping", "Pong"} {
		status, body = e.do("POST", "/v1/automations", userA, tenantA, flowBody(t, name, map[string]any{
			"trigger": map[string]any{"type": "event", "event": "ticket.created"},
			"steps": []any{map[string]any{"id": "t", "type": "manduo.ticket.create", "params": map[string]any{
				"customerId": customer, "subject": name, "body": "Schleife"}}},
		}))
		e.expect(201, status, body)
		id := body["flow"].(map[string]any)["id"].(string)
		status, body = e.do("POST", "/v1/automations/"+id+"/activate", userA, tenantA, "")
		e.expect(200, status, body)
	}
	status, body = e.do("POST", "/v1/tickets", userA, tenantA, fmt.Sprintf(`{"customerId":%q,"type":"support","subject":"Start","body":"Los"}`, customer))
	e.expect(201, status, body)
	drain(t, automationWorker(t, e))
	if n := e.count(`SELECT count(*) FROM automation_runs`); n != 6 {
		t.Fatalf("expected 6 runs (2 flows × 3 levels), got %d", n)
	}
	if n := e.count(`SELECT count(*) FROM automation_runs WHERE status <> 'succeeded'`); n != 0 {
		t.Fatalf("runs not succeeded: %d", n)
	}
	if n := e.count(`SELECT max(depth) FROM automation_runs`); n != 3 {
		t.Fatalf("max depth %d", n)
	}
}

func TestAutomationWebhookScheduleDelayAndCancel(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	customer := body["id"].(string)

	status, body = e.do("POST", "/v1/automations", userA, tenantA, flowBody(t, "Formular aus n8n", map[string]any{
		"trigger": map[string]any{"type": "webhook"},
		"steps": []any{map[string]any{"id": "note", "type": "manduo.customer.history", "params": map[string]any{
			"customerId": "{{ trigger.body.customerId }}", "kind": "call", "subject": "{{ trigger.body.subject }}", "body": "{{ trigger.body.text }}"}}},
	}, "requireSignature", "true"))
	e.expect(201, status, body)
	token := body["hookToken"].(string)
	secret := body["secret"].(string)
	id := body["flow"].(map[string]any)["id"].(string)
	payload := []byte(fmt.Sprintf(`{"customerId":%q,"subject":"Rückruf","text":"Kunde bittet um Rückruf"}`, customer))

	status, _ = e.hookCall("POST", "/v1/automation-hooks/"+token, payload)
	if status != 404 {
		t.Fatalf("inactive hook answered %d", status)
	}
	e.do("POST", "/v1/automations/"+id+"/activate", userA, tenantA, "")
	status, _ = e.hookCall("POST", "/v1/automation-hooks/"+token, payload)
	if status != 401 {
		t.Fatalf("unsigned hook answered %d", status)
	}
	status, _ = e.hookCall("POST", "/v1/automation-hooks/mfh_wrongwrongwrongwrong", payload)
	if status != 404 {
		t.Fatalf("unknown hook answered %d", status)
	}
	sig := flows.Sign(secret, time.Now().Unix(), payload)
	status, out := e.hookCall("POST", "/v1/automation-hooks/"+token, payload, automations.SignatureHeader, sig, "Authorization", "Bearer geheim")
	if status != 202 || out["runId"] == nil {
		t.Fatalf("signed hook answered %d %v", status, out)
	}
	w := automationWorker(t, e)
	drain(t, w)
	if n := e.count(fmt.Sprintf(`SELECT count(*) FROM customer_notes WHERE customer_id = '%s' AND kind = 'call' AND subject = 'Rückruf'`, customer)); n != 1 {
		t.Fatalf("webhook note missing: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM automation_runs WHERE input->'headers' ? 'authorization'`); n != 0 {
		t.Fatal("authorization header must not be stored")
	}

	// Zeitplan mit Verzögerung: der Lauf wartet und lässt sich abbrechen.
	status, body = e.do("POST", "/v1/automations", userA, tenantA, flowBody(t, "Täglicher Bericht", map[string]any{
		"trigger": map[string]any{"type": "schedule", "schedule": "0 7 * * 1-5", "timezone": "Europe/Berlin"},
		"steps":   []any{map[string]any{"id": "wait", "type": "delay", "params": map[string]any{"amount": 2, "unit": "hours"}}},
	}))
	e.expect(201, status, body)
	scheduled := body["flow"].(map[string]any)["id"].(string)
	status, body = e.do("POST", "/v1/automations/"+scheduled+"/activate", userA, tenantA, "")
	e.expect(200, status, body)
	if body["nextRunAt"] == nil {
		t.Fatal("next run missing")
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE automation_flows SET next_run_at = now() - interval '1 minute' WHERE id = $1`, scheduled); err != nil {
		t.Fatal(err)
	}
	started, err := w.Schedule(context.Background())
	if err != nil || started != 1 {
		t.Fatalf("schedule started %d: %v", started, err)
	}
	if again, _ := w.Schedule(context.Background()); again != 0 {
		t.Fatalf("schedule started twice")
	}
	drain(t, w)
	status, body = e.do("GET", "/v1/automations/"+scheduled+"/runs", userA, tenantA, "")
	e.expect(200, status, body)
	run := body["items"].([]any)[0].(map[string]any)
	if run["status"] != "waiting" || run["source"] != "schedule" {
		t.Fatalf("scheduled run: %v", run)
	}
	status, body = e.do("POST", "/v1/automation-runs/"+run["id"].(string)+"/cancel", userA, tenantA, "")
	e.expect(200, status, body)
	if body["status"] != "cancelled" {
		t.Fatalf("cancel: %v", body)
	}
	status, body = e.do("POST", "/v1/automation-runs/"+run["id"].(string)+"/retry", userA, tenantA, "")
	e.expect(202, status, body)

	// Manueller Testlauf mit Eingabe und Rotation der Zugangsdaten.
	status, body = e.do("POST", "/v1/automations/"+id+"/run", userA, tenantA, fmt.Sprintf(`{"input":{"body":{"customerId":%q,"subject":"Test","text":"Manuell"}}}`, customer))
	e.expect(202, status, body)
	status, body = e.do("POST", "/v1/automations/"+id+"/credentials", userA, tenantA, "")
	e.expect(200, status, body)
	if body["hookToken"] == token || body["hookToken"] == nil {
		t.Fatal("token not rotated")
	}
	status, _ = e.hookCall("POST", "/v1/automation-hooks/"+token, payload, automations.SignatureHeader, flows.Sign(secret, time.Now().Unix(), payload))
	if status != 404 {
		t.Fatalf("old token still accepted: %d", status)
	}
}

func TestAutomationLookups(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Lookup Bau GmbH"}`)
	e.expect(201, status, body)
	customer := body["id"].(string)
	status, body = e.do("POST", "/v1/tickets", userA, tenantA, fmt.Sprintf(`{"customerId":%q,"type":"support","subject":"Heizung defekt","body":"Hilfe"}`, customer))
	e.expect(201, status, body)
	ticket := body["id"].(string)

	items := func(path, user, tenant string) []any {
		t.Helper()
		status, body := e.do("GET", path, user, tenant, "")
		e.expect(200, status, body)
		return body["items"].([]any)
	}
	found := items("/v1/automation-lookups/customers?search=lookup%20bau", userA, tenantA)
	if len(found) != 1 || found[0].(map[string]any)["id"] != customer || found[0].(map[string]any)["label"] != "Lookup Bau GmbH" {
		t.Fatalf("customers: %v", found)
	}
	// Platzhalter gelten wörtlich.
	if got := items("/v1/automation-lookups/customers?search=%25", userA, tenantA); len(got) != 0 {
		t.Fatalf("wildcard: %v", got)
	}
	found = items("/v1/automation-lookups/tickets?search=heizung", userA, tenantA)
	if len(found) != 1 || found[0].(map[string]any)["id"] != ticket || found[0].(map[string]any)["sublabel"] != "Lookup Bau GmbH" {
		t.Fatalf("tickets: %v", found)
	}
	found = items("/v1/automation-lookups/customers?ids="+customer+",{{%20trigger.objectId%20}}", userA, tenantA)
	if len(found) != 1 {
		t.Fatalf("ids: %v", found)
	}
	if got := items("/v1/automation-lookups/customers?ids="+customer, userB, tenantB); len(got) != 0 {
		t.Fatalf("other tenant sees %v", got)
	}
	items("/v1/automation-lookups/crm_tables", userA, tenantA)
	items("/v1/automation-lookups/projects?search=x", userA, tenantA)
	status, body = e.do("GET", "/v1/automation-lookups/users", userA, tenantA, "")
	e.expect(404, status, body)
}
