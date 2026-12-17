package httpapi

import (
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

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/assistant"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

// fakeAI spielt Antworten des Sprachmodells der Reihe nach ab.
type fakeAI struct {
	mu      sync.Mutex
	replies []func(messages []map[string]any) map[string]any
	seen    [][]map[string]any
}

func (f *fakeAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-token" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var req struct {
		Messages []map[string]any `json:"messages"`
		Tools    []any            `json:"tools"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, req.Messages)
	if len(f.replies) == 0 || len(req.Tools) == 0 {
		http.Error(w, "no reply", http.StatusInternalServerError)
		return
	}
	msg := f.replies[0](req.Messages)
	f.replies = f.replies[1:]
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": msg}},
		"usage":   map[string]any{"prompt_tokens": 1000, "completion_tokens": 100},
	})
}

func (f *fakeAI) push(fn ...func([]map[string]any) map[string]any) {
	f.mu.Lock()
	f.replies = append(f.replies, fn...)
	f.mu.Unlock()
}

func toolCall(name string, args any) func([]map[string]any) map[string]any {
	return func([]map[string]any) map[string]any {
		raw, _ := json.Marshal(args)
		return map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
			"id": "c" + uuid.NewString()[:8], "type": "function",
			"function": map[string]any{"name": name, "arguments": string(raw)}}}}
	}
}

func say(text string) func([]map[string]any) map[string]any {
	return func([]map[string]any) map[string]any { return map[string]any{"role": "assistant", "content": text} }
}

func assistantRunner(t *testing.T, e env, url string) *assistant.Runner {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &assistant.Runner{Pool: e.app, Log: log,
		Model: &assistant.Gateway{BaseURL: url, Token: "test-token", Model: "test", HTTP: http.DefaultClient},
		Call:  NewAssistantCaller(e.app, testBox(t), log, webhooks.NewSender(true))}
}

func runAssistant(t *testing.T, r *assistant.Runner) {
	t.Helper()
	for range 30 {
		worked, err := r.Once(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
	t.Fatal("assistant did not settle")
}

func activateAssistant(t *testing.T, e env, tenant string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO tenant_addons (tenant_id, addon_code, current_period_start, current_period_end)
VALUES ($1, 'assistant', now(), now() + interval '1 month')`, tenant); err != nil {
		t.Fatal(err)
	}
}

func TestAssistantDraftsAsksAndWaitsForApproval(t *testing.T) {
	ai := &fakeAI{}
	server := httptest.NewServer(ai)
	defer server.Close()
	t.Setenv("MANDUO_AI_URL", server.URL)
	t.Setenv("MANDUO_AI_TOKEN", "test-token")
	e := setup(t)
	runner := assistantRunner(t, e, server.URL)

	// Ohne Add-on kein Auftrag.
	status, body := e.do("POST", "/v1/assistant/sessions", userA, tenantA, `{"message":"Hallo"}`)
	e.expect(402, status, body)
	status, body = e.do("GET", "/v1/assistant/status", userA, tenantA, "")
	e.expect(200, status, body)
	if body["available"] != true || body["active"] != false {
		t.Fatalf("status: %v", body)
	}
	activateAssistant(t, e, tenantA)

	status, body = e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Assistenz Bau GmbH"}`)
	e.expect(201, status, body)
	customer := body["id"].(string)

	ai.push(
		toolCall("search_customers", map[string]any{"search": "Assistenz"}),
		toolCall("create_invoice_draft", map[string]any{"customerId": customer, "title": "Beratung Dezember",
			"items": []any{map[string]any{"name": "Beratung", "quantity": 2, "unit": "Std", "unitPrice": 90.5}}}),
		toolCall("ask_user", map[string]any{"question": "Soll ich das am Kunden notieren?", "options": []any{"Ja", "Nein"}}),
	)
	status, body = e.do("POST", "/v1/assistant/sessions", userA, tenantA, `{"message":"Rechnung für Assistenz Bau über 2 Std Beratung","page":"/customers"}`)
	e.expect(201, status, body)
	session := body["id"].(string)
	if body["status"] != "queued" {
		t.Fatalf("session: %v", body)
	}
	runAssistant(t, runner)

	if n := e.count(`SELECT count(*) FROM invoices WHERE customer_id = '` + customer + `' AND status = 'draft'`); n != 1 {
		t.Fatalf("draft invoices = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM invoices WHERE customer_id = '` + customer + `' AND status <> 'draft'`); n != 0 {
		t.Fatalf("finalized invoices = %d", n)
	}
	status, body = e.do("GET", "/v1/assistant/sessions/"+session, userA, tenantA, "")
	e.expect(200, status, body)
	sess := body["session"].(map[string]any)
	if sess["status"] != "waiting_input" || sess["pending"].(map[string]any)["question"] != "Soll ich das am Kunden notieren?" {
		t.Fatalf("session: %v", sess)
	}
	var draftLink string
	for _, raw := range body["events"].([]any) {
		ev := raw.(map[string]any)
		data := ev["data"].(map[string]any)
		if data["tool"] == "create_invoice_draft" {
			if ev["status"] != "done" {
				t.Fatalf("draft event: %v", ev)
			}
			draftLink, _ = data["href"].(string)
		}
	}
	if !strings.HasPrefix(draftLink, "/invoices/") {
		t.Fatalf("draft link = %q", draftLink)
	}
	// Die Positionen kommen in Cent und Tausendsteln an.
	if n := e.count(`SELECT count(*) FROM invoices WHERE customer_id = '` + customer + `' AND net_cents = 18100`); n != 1 {
		t.Fatalf("invoice net amount wrong")
	}
	if n := e.count(`SELECT count(*) FROM notifications WHERE kind = 'assistant' AND href = '/assistant/` + session + `'`); n != 1 {
		t.Fatalf("notifications = %d", n)
	}

	// Fremde sehen den Auftrag nicht.
	status, body = e.do("GET", "/v1/assistant/sessions/"+session, userB, tenantB, "")
	e.expect(404, status, body)

	// Antwort → Vorschlag mit Freigabe; ohne Freigabe wird nichts geschrieben.
	ai.push(toolCall("add_customer_note", map[string]any{"customerId": customer, "body": "Rechnungsentwurf vorbereitet."}))
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/answer", userA, tenantA, `{"answer":"Ja"}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	if n := e.count(`SELECT count(*) FROM customer_notes WHERE customer_id = '` + customer + `'`); n != 0 {
		t.Fatalf("note written before approval")
	}
	status, body = e.do("GET", "/v1/assistant/sessions/"+session, userA, tenantA, "")
	e.expect(200, status, body)
	if s := body["session"].(map[string]any); s["status"] != "waiting_approval" {
		t.Fatalf("session: %v", s)
	}

	ai.push(say("Fertig. Bitte prüfe den Rechnungsentwurf und setze ihn selbst fest."))
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/approval", userA, tenantA, `{"approve":true}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	if n := e.count(`SELECT count(*) FROM customer_notes WHERE customer_id = '` + customer + `'`); n != 1 {
		t.Fatalf("notes after approval = %d", n)
	}
	status, body = e.do("GET", "/v1/assistant/sessions/"+session, userA, tenantA, "")
	e.expect(200, status, body)
	if s := body["session"].(map[string]any); s["status"] != "idle" {
		t.Fatalf("session: %v", s)
	}
	if n := e.count(`SELECT count(*) FROM assistant_usage WHERE requests = 5 AND input_tokens = 5000 AND output_tokens = 500`); n != 1 {
		t.Fatalf("usage not recorded")
	}
	// Das Modell bekommt den Systemhinweis zu finalen Aktionen.
	ai.mu.Lock()
	first := ai.seen[0][0]["content"].(string)
	ai.mu.Unlock()
	if !strings.Contains(first, "Finale Aktionen führst du nie aus") || !strings.Contains(first, "/customers") {
		t.Fatalf("system prompt: %s", first)
	}

	// Ablehnen: Ergebnis geht ans Modell, nichts wird geschrieben.
	ai.push(toolCall("create_customer", map[string]any{"kind": "organization", "name": "Doppelt GmbH"}),
		say("Verstanden, ich lege keinen Kunden an."))
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/messages", userA, tenantA, `{"message":"Lege Doppelt GmbH an"}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/approval", userA, tenantA, `{"approve":false,"note":"Gibt es schon"}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	if n := e.count(`SELECT count(*) FROM customers WHERE display_name = 'Doppelt GmbH'`); n != 0 {
		t.Fatalf("rejected customer was created")
	}
	ai.mu.Lock()
	last := ai.seen[len(ai.seen)-1]
	ai.mu.Unlock()
	if tool := last[len(last)-1]; tool["role"] != "tool" || !strings.Contains(tool["content"].(string), "Gibt es schon") {
		t.Fatalf("rejection not passed to model: %v", tool)
	}
}

func TestAssistantCannotFinalize(t *testing.T) {
	for _, c := range []struct {
		method, path, body string
	}{
		{"POST", "/v1/invoices", `{"draft":false}`},
		{"POST", "/v1/invoices", `{}`},
		{"PUT", "/v1/invoices/" + uuid.NewString(), `{"draft":false}`},
		{"POST", "/v1/invoices/final", `{}`},
		{"POST", "/v1/invoices/" + uuid.NewString() + "/send", ``},
		{"POST", "/v1/invoices/" + uuid.NewString() + "/deliver", ``},
		{"POST", "/v1/invoices/" + uuid.NewString() + "/cancel", ``},
		{"POST", "/v1/quotes/" + uuid.NewString() + "/send", ``},
		{"DELETE", "/v1/quotes/" + uuid.NewString(), ``},
		{"DELETE", "/v1/customers/" + uuid.NewString(), ``},
		{"POST", "/v1/tickets/" + uuid.NewString() + "/messages", `{"body":"Hallo","internal":false}`},
		{"POST", "/v1/projects/" + uuid.NewString() + "/tasks", `{"title":"x","public":true}`},
		{"GET", "/v1/invoices/" + uuid.NewString() + "/pdf", ``},
		{"GET", "/v1/api-keys", ``},
		{"PUT", "/v1/billing-profile", `{}`},
	} {
		if err := assistant.Permitted(c.method, c.path, []byte(c.body)); err == nil {
			t.Errorf("%s %s %s permitted", c.method, c.path, c.body)
		}
	}
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/v1/invoices", `{"draft":true}`},
		{"PUT", "/v1/invoices/" + uuid.NewString(), `{"draft":true}`},
		{"POST", "/v1/quotes", `{}`},
		{"GET", "/v1/customers", ``},
		{"POST", "/v1/tickets/" + uuid.NewString() + "/messages", `{"body":"x","internal":true}`},
	} {
		if err := assistant.Permitted(c.method, c.path, []byte(c.body)); err != nil {
			t.Errorf("%s %s rejected: %v", c.method, c.path, err)
		}
	}

	// Auch der interne Zugang selbst lehnt finale Aktionen ab, falls ein Werkzeug sie bauen würde.
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	customer := body["id"].(string)
	status, body = e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Entwurf","date":"2026-12-01","taxRegime":"standard","draft":true,"items":[{"name":"A","text":"","unit":"Stk","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, customer))
	e.expect(201, status, body)
	invoice := body["id"].(string)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	caller := NewAssistantCaller(e.app, testBox(t), log, webhooks.NewSender(true))
	var user uuid.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT user_id FROM identities WHERE subject = $1`, userA).Scan(&user); err != nil {
		t.Fatal(err)
	}
	id := assistant.Identity{Tenant: uuid.MustParse(tenantA), User: user, Principal: identity.Principal{Issuer: "dev", Subject: userA}}
	code, raw, err := caller(context.Background(), id, assistant.Request{Method: "POST", Path: "/v1/invoices/" + invoice + "/send"})
	if err != nil || code != http.StatusForbidden || !strings.Contains(string(raw), "assistant_forbidden") {
		t.Fatalf("send via assistant = %d %s %v", code, raw, err)
	}
	code, raw, err = caller(context.Background(), id, assistant.Request{Method: "PUT", Path: "/v1/invoices/" + invoice,
		Body: json.RawMessage(fmt.Sprintf(`{"customerId":%q,"title":"Fest","date":"2026-12-01","taxRegime":"standard","draft":false,"items":[{"name":"A","text":"","unit":"Stk","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, customer))})
	if err != nil || code != http.StatusForbidden {
		t.Fatalf("finalize via assistant = %d %s %v", code, raw, err)
	}
	code, _, err = caller(context.Background(), id, assistant.Request{Method: "GET", Path: "/v1/invoices/" + invoice})
	if err != nil || code != http.StatusOK {
		t.Fatalf("read via assistant = %d %v", code, err)
	}
	// Eine fremde Identität kommt nicht in den Mandanten.
	other := id
	other.Principal.Subject = userB
	code, _, _ = caller(context.Background(), other, assistant.Request{Method: "GET", Path: "/v1/invoices/" + invoice})
	if code == http.StatusOK {
		t.Fatalf("foreign identity read invoice")
	}
	if n := e.count(`SELECT count(*) FROM invoices WHERE id = '` + invoice + `' AND status = 'draft'`); n != 1 {
		t.Fatalf("invoice no longer draft")
	}
}

func TestAssistantAddonBooking(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/subscription/addons/assistant", userA, tenantA, "")
	e.expect(200, status, body)
	if body["paymentPending"] != true || body["active"] != false {
		t.Fatalf("addon: %v", body)
	}
	if n := e.count(`SELECT count(*) FROM saas_invoices WHERE addon_code = 'assistant' AND status = 'open' AND net_cents = 1900 AND tax_cents = 361`); n != 1 {
		t.Fatalf("addon invoice missing")
	}
	// Erneut buchen erzeugt keine zweite Rechnung.
	status, body = e.do("POST", "/v1/subscription/addons/assistant", userA, tenantA, "")
	e.expect(200, status, body)
	if n := e.count(`SELECT count(*) FROM saas_invoices WHERE addon_code = 'assistant'`); n != 1 {
		t.Fatalf("duplicate addon invoice")
	}
	// Der Betreiber bestätigt die Zahlung, danach ist das Add-on aktiv.
	ctx := context.Background()
	var operator, invoice uuid.UUID
	if err := e.owner.QueryRow(ctx, `UPDATE users SET is_operator = true WHERE id = (SELECT user_id FROM identities WHERE subject = $1) RETURNING id`, userB).Scan(&operator); err != nil {
		t.Fatal(err)
	}
	if err := e.owner.QueryRow(ctx, `SELECT id FROM saas_invoices WHERE addon_code = 'assistant'`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(ctx, `SELECT operator_confirm_saas_payment($1, $2, $3)`, operator, tenantA, invoice); err != nil {
		t.Fatal(err)
	}
	status, body = e.do("GET", "/v1/subscription", userA, tenantA, "")
	e.expect(200, status, body)
	addons := body["addons"].([]any)
	if a := addons[0].(map[string]any); a["active"] != true || a["paymentPending"] != false {
		t.Fatalf("addon after payment: %v", a)
	}
	status, body = e.do("POST", "/v1/subscription/addons/assistant/cancel", userA, tenantA, "")
	e.expect(200, status, body)
	if body["cancelAtPeriodEnd"] != true || body["active"] != true {
		t.Fatalf("cancelled addon: %v", body)
	}
	// Mandanten können sich das Add-on nicht selbst freischalten.
	if _, err := e.app.Exec(ctx, `UPDATE tenant_addons SET current_period_end = now() + interval '10 years'`); err == nil {
		t.Fatal("tenant could extend its addon")
	}
}

func TestAssistantEditedApprovalAndDraftChanges(t *testing.T) {
	ai := &fakeAI{}
	server := httptest.NewServer(ai)
	defer server.Close()
	t.Setenv("MANDUO_AI_URL", server.URL)
	t.Setenv("MANDUO_AI_TOKEN", "test-token")
	e := setup(t)
	runner := assistantRunner(t, e, server.URL)
	activateAssistant(t, e, tenantA)

	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Karten Bau GmbH"}`)
	e.expect(201, status, body)
	customer := body["id"].(string)

	// Angebotsentwurf anlegen und danach ändern: Karte und Vorher/Nachher im Protokoll.
	var quote string
	ai.push(
		toolCall("create_quote_draft", map[string]any{"customerId": customer, "title": "Website",
			"items": []any{map[string]any{"name": "Konzept", "quantity": 2, "unit": "Std", "unitPrice": 100}}}),
		func(msgs []map[string]any) map[string]any {
			var out map[string]any
			_ = json.Unmarshal([]byte(msgs[len(msgs)-1]["content"].(string)), &out)
			quote, _ = out["id"].(string)
			return toolCall("update_quote_draft", map[string]any{"id": quote, "customerId": customer, "title": "Website",
				"items": []any{
					map[string]any{"name": "Konzept", "quantity": 3, "unit": "Std", "unitPrice": 100},
					map[string]any{"name": "Design", "quantity": 1, "unit": "pauschal", "unitPrice": 500},
				}})(msgs)
		},
		say("Entwurf steht."),
	)
	status, body = e.do("POST", "/v1/assistant/sessions", userA, tenantA, `{"message":"Angebot Website"}`)
	e.expect(201, status, body)
	session := body["id"].(string)
	runAssistant(t, runner)

	status, body = e.do("GET", "/v1/assistant/sessions/"+session, userA, tenantA, "")
	e.expect(200, status, body)
	var created, updated map[string]any
	for _, raw := range body["events"].([]any) {
		ev := raw.(map[string]any)
		data := ev["data"].(map[string]any)
		switch data["tool"] {
		case "create_quote_draft":
			created = data
		case "update_quote_draft":
			if ev["status"] != "done" {
				t.Fatalf("update failed: %v", ev)
			}
			updated = data
		}
	}
	rec, _ := created["record"].(map[string]any)
	if rec == nil || rec["type"] != "quote" || rec["customer"] != "Karten Bau GmbH" || rec["netCents"] != float64(20000) {
		t.Fatalf("record: %v", created["record"])
	}
	diff, _ := json.Marshal(updated["changes"])
	for _, want := range []string{"Menge 2 Std", "Menge 3 Std", "Neue Position", "Design", "200,00 €", "800,00 €"} {
		if !strings.Contains(string(diff), want) {
			t.Fatalf("changes missing %q: %s", want, diff)
		}
	}
	if n := e.count(`SELECT count(*) FROM quotes WHERE id = '` + quote + `' AND status = 'draft'`); n != 1 {
		t.Fatalf("quote not draft")
	}

	// Freigabe mit Änderung: nur erlaubte Felder, gültige Werte, ausgeführt wird die geänderte Fassung.
	ai.push(toolCall("add_customer_note", map[string]any{"customerId": customer, "body": "Angebot vorbereitet."}),
		say("Notiert."))
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/messages", userA, tenantA, `{"message":"Notiere das"}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/approval", userA, tenantA, `{"approve":true,"changes":{"customerId":"`+uuid.NewString()+`"}}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/approval", userA, tenantA, `{"approve":true,"changes":{"kind":"fax"}}`)
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/assistant/sessions/"+session+"/approval", userA, tenantA, `{"approve":true,"changes":{"body":"Angebot Website vorbereitet, Rückruf Freitag.","kind":"call","subject":"Rückruf"}}`)
	e.expect(200, status, body)
	runAssistant(t, runner)
	if n := e.count(`SELECT count(*) FROM customer_notes WHERE customer_id = '` + customer + `' AND body = 'Angebot Website vorbereitet, Rückruf Freitag.' AND kind = 'call'`); n != 1 {
		t.Fatalf("edited note not written")
	}
	ai.mu.Lock()
	last := ai.seen[len(ai.seen)-1]
	ai.mu.Unlock()
	if tool := last[len(last)-1]; !strings.Contains(tool["content"].(string), "Angaben geändert (kind, subject, body)") {
		t.Fatalf("edit hint missing: %v", tool["content"])
	}
}
