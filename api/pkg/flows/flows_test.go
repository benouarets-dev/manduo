package flows

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{t: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)} }
func mustJSON(t *testing.T, s string) Flow {
	t.Helper()
	f, err := ParseFlow([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func testRegistry(t *testing.T, calls *[]map[string]any) *Registry {
	t.Helper()
	r := NewRegistry()
	r.RegisterEvent(EventSpec{Name: "ticket.created", Label: "Ticket erstellt"})
	r.MustRegister(Action{
		Type: "crm.note", Label: "Notiz",
		Params: []ParamSpec{{Key: "text", Label: "Text", Type: ParamText, Required: true}},
		Run: func(_ context.Context, x *Exec, p map[string]any) (any, error) {
			*calls = append(*calls, p)
			return map[string]any{"id": "note-" + x.StepID, "len": len(Stringify(p["text"]))}, nil
		},
	})
	return r
}

func TestTemplates(t *testing.T) {
	s := Scope{
		"trigger": map[string]any{"name": "Acme", "amount": 42.5, "items": []any{map[string]any{"sku": "A1"}}},
		"vars":    map[string]any{},
	}
	cases := map[string]any{
		"Hallo {{ trigger.name }}!":               "Hallo Acme!",
		"{{ trigger.amount }}":                    42.5,
		"{{ trigger.items.0.sku | lower }}":       "a1",
		`{{ vars.missing | default: "leer" }}`:    "leer",
		"{{ trigger.items | length }}":            float64(1),
		"Betrag: {{ trigger.amount }} €":          "Betrag: 42.5 €",
		`{{ trigger.name | default: "x|y" }}`:     "Acme",
		"{{ vars.none | default: trigger.name }}": "Acme",
	}
	for in, want := range cases {
		got, err := Render(in, s)
		if err != nil || got != want {
			t.Errorf("Render(%q) = %#v, %v; want %#v", in, got, err, want)
		}
	}
	if CheckTemplate("{{ trigger.name ") == nil || CheckTemplate("{{ x | evil }}") == nil {
		t.Fatal("broken templates must be rejected")
	}
}

func TestConditions(t *testing.T) {
	s := Scope{"trigger": map[string]any{"priority": "high", "amount": "120", "tags": []any{"vip", "b2b"}, "due": "2026-12-01"}}
	cond := func(js string) *Condition {
		var c Condition
		if err := json.Unmarshal([]byte(js), &c); err != nil {
			t.Fatal(err)
		}
		return &c
	}
	cases := map[string]bool{
		`{"left":"{{ trigger.priority }}","op":"eq","right":"high"}`:                             true,
		`{"left":"{{ trigger.amount }}","op":"gt","right":100}`:                                  true,
		`{"left":"{{ trigger.tags }}","op":"contains","right":"vip"}`:                            true,
		`{"left":"{{ trigger.priority }}","op":"in","right":"low, normal"}`:                      false,
		`{"left":"{{ trigger.due }}","op":"lt","right":"2026-12-16"}`:                            true,
		`{"left":"{{ trigger.missing }}","op":"not_exists"}`:                                     true,
		`{"any":[{"left":"1","op":"eq","right":"2"},{"left":"a","op":"matches","right":"^a$"}]}`: true,
		`{"not":{"left":"{{ trigger.priority }}","op":"starts_with","right":"HI"}}`:              false,
	}
	for js, want := range cases {
		got, err := Evaluate(cond(js), s)
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %v", js, got, err, want)
		}
	}
	if checkCondition(cond(`{"left":"x","op":"bogus"}`), 0) == nil {
		t.Fatal("unknown operator must fail validation")
	}
}

func TestBranchesVarsAndOutputs(t *testing.T) {
	var calls []map[string]any
	r := testRegistry(t, &calls)
	e := New(r)
	f := mustJSON(t, `{
	  "name": "Dringende Tickets",
	  "trigger": {"type":"event","event":"ticket.created","filter":{"left":"{{ trigger.type }}","op":"ne","right":"spam"}},
	  "steps": [
	    {"id":"prep","type":"set","params":{"values":{"label":"{{ trigger.subject | upper }}"}}},
	    {"id":"check","type":"if","when":{"left":"{{ trigger.priority }}","op":"eq","right":"high"},
	     "then":[{"id":"urgent","type":"crm.note","params":{"text":"Dringend: {{ vars.label }}"}}],
	     "else":[{"id":"normal","type":"crm.note","params":{"text":"Normal"}}]},
	    {"id":"after","type":"crm.note","params":{"text":"Notiz {{ steps.urgent.id }}"}}
	  ]}`)
	if err := r.Validate(f); err != nil {
		t.Fatal(err)
	}
	st := e.Start(f, map[string]any{"priority": "high", "subject": "drucker"}, Env{RunID: "r1"})
	if err := e.Run(context.Background(), f, &st, Env{RunID: "r1"}); err != nil {
		t.Fatal(err)
	}
	if st.Status != StatusSucceeded || len(calls) != 2 {
		t.Fatalf("status %s calls %v err %s", st.Status, calls, st.Error)
	}
	if calls[0]["text"] != "Dringend: DRUCKER" || calls[1]["text"] != "Notiz note-urgent" {
		t.Fatalf("unexpected params %v", calls)
	}
	if _, ran := st.Steps["normal"]; ran {
		t.Fatal("else branch must not run")
	}

	skipped := e.Start(f, map[string]any{"type": "spam"}, Env{})
	if skipped.Status != StatusSkipped {
		t.Fatalf("filter should skip, got %s", skipped.Status)
	}
}

func TestDelayAndRetry(t *testing.T) {
	c := newClock()
	var attempts int
	r := NewRegistry()
	r.MustRegister(Action{Type: "flaky", Label: "Flaky", Run: func(context.Context, *Exec, map[string]any) (any, error) {
		attempts++
		if attempts < 3 {
			return nil, Retry(errors.New("temporär"), 0)
		}
		return "ok", nil
	}})
	e := &Engine{Registry: r, Now: c.now, BaseBackoff: 10 * time.Second}
	f := Flow{Name: "x", Trigger: Trigger{Type: TriggerManual}, Steps: []Step{
		{ID: "wait", Type: "delay", Params: map[string]any{"amount": 2, "unit": "hours"}},
		{ID: "call", Type: "flaky"},
	}}
	if err := r.Validate(f); err != nil {
		t.Fatal(err)
	}
	st := e.Start(f, nil, Env{})
	_ = e.Run(context.Background(), f, &st, Env{})
	if st.Status != StatusWaiting || !st.WaitUntil.Equal(c.t.Add(2*time.Hour)) {
		t.Fatalf("expected wait, got %s %v", st.Status, st.WaitUntil)
	}
	c.add(2 * time.Hour)
	_ = e.Run(context.Background(), f, &st, Env{})
	if st.Status != StatusWaiting || attempts != 1 {
		t.Fatalf("expected retry wait after first attempt, got %s attempts %d", st.Status, attempts)
	}
	for range 3 {
		c.add(time.Minute)
		_ = e.Run(context.Background(), f, &st, Env{})
	}
	if st.Status != StatusSucceeded || attempts != 3 || st.Steps["call"].Output != "ok" {
		t.Fatalf("status %s attempts %d %v", st.Status, attempts, st.Steps)
	}
}

func TestFailureAndContinueOnError(t *testing.T) {
	r := NewRegistry()
	r.MustRegister(Action{Type: "boom", Label: "Boom", Run: func(context.Context, *Exec, map[string]any) (any, error) {
		return nil, errors.New("kaputt")
	}})
	e := New(r)
	f := Flow{Name: "x", Trigger: Trigger{Type: TriggerManual}, Steps: []Step{
		{ID: "a", Type: "boom", ContinueOnError: true},
		{ID: "b", Type: "set", Params: map[string]any{"values": map[string]any{"ok": true}}},
		{ID: "c", Type: "boom", Name: "Letzter"},
	}}
	st := e.Start(f, nil, Env{})
	_ = e.Run(context.Background(), f, &st, Env{})
	if st.Status != StatusFailed || st.Error != "Letzter: kaputt" || st.Vars["ok"] != true {
		t.Fatalf("got %s %q %v", st.Status, st.Error, st.Vars)
	}
}

func TestValidation(t *testing.T) {
	var calls []map[string]any
	r := testRegistry(t, &calls)
	f := Flow{Name: "", Trigger: Trigger{Type: TriggerEvent, Event: "nope"}, Steps: []Step{
		{ID: "a", Type: "crm.note"},
		{ID: "a", Type: "unknown"},
		{ID: "b", Type: "if"},
	}}
	v, ok := AsValidation(r.Validate(f))
	if !ok {
		t.Fatal("expected validation error")
	}
	for _, key := range []string{"name", "trigger.event", "steps.0.params.text", "steps.1.id", "steps.1.type", "steps.2.when"} {
		if v[key] == "" {
			t.Errorf("missing %s in %v", key, v)
		}
	}
	if r.Register(Action{Type: "if", Label: "x", Run: controlOnly}) == nil {
		t.Fatal("builtins must not be overridden")
	}
}

func TestSchedule(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	base := time.Date(2026, 12, 16, 9, 7, 0, 0, time.UTC)
	cases := []struct {
		expr string
		loc  *time.Location
		want time.Time
	}{
		{"*/15 * * * *", time.UTC, time.Date(2026, 12, 16, 9, 15, 0, 0, time.UTC)},
		{"0 8 * * 1-5", berlin, time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)},
		{"30 6 1 * *", time.UTC, time.Date(2027, 1, 1, 6, 30, 0, 0, time.UTC)},
		{"@daily", time.UTC, time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)},
		{"@every 90m", time.UTC, time.Date(2026, 12, 16, 10, 37, 0, 0, time.UTC)},
		{"0 0 29 2 *", time.UTC, time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		s, err := ParseSchedule(c.expr)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		if got := s.Next(base, c.loc); !got.Equal(c.want) {
			t.Errorf("%s: got %v want %v", c.expr, got, c.want)
		}
	}
	for _, bad := range []string{"", "* * *", "61 * * * *", "@every 10s", "*/0 * * * *"} {
		if _, err := ParseSchedule(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestSignature(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	h := Sign("geheim", now.Unix(), []byte(`{"a":1}`))
	if !Verify("geheim", h, []byte(`{"a":1}`), now, 5*time.Minute) {
		t.Fatal("valid signature rejected")
	}
	if Verify("geheim", h, []byte(`{"a":2}`), now, 5*time.Minute) || Verify("anders", h, []byte(`{"a":1}`), now, 5*time.Minute) ||
		Verify("geheim", h, []byte(`{"a":1}`), now.Add(10*time.Minute), 5*time.Minute) {
		t.Fatal("invalid signature accepted")
	}
	token, hash, err := NewToken("fh_")
	if err != nil || !strings.HasPrefix(token, "fh_") || string(HashToken(token)) != string(hash) {
		t.Fatal("token generation broken")
	}
}

func TestHTTPStepSignsAndRetries(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !Verify("s3cret", r.Header.Get("X-Test-Signature"), body, time.Now(), time.Minute) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Idempotency-Key") != "run1:call" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"received":` + string(body) + `}`))
	}))
	defer srv.Close()
	c := newClock()
	r := NewRegistry()
	r.RegisterHTTP(HTTPOptions{SignatureHeader: "X-Test-Signature"})
	e := &Engine{Registry: r, Now: c.now}
	f := Flow{Name: "x", Trigger: Trigger{Type: TriggerWebhook}, Steps: []Step{
		{ID: "call", Type: "http", Params: map[string]any{"url": srv.URL, "body": map[string]any{"id": "{{ trigger.id }}"}}},
		{ID: "check", Type: "filter", When: &Condition{Left: "{{ steps.call.body.received.id }}", Op: "eq", Right: "42"}},
	}}
	if err := r.Validate(f); err != nil {
		t.Fatal(err)
	}
	env := Env{RunID: "run1", Secret: "s3cret"}
	st := e.Start(f, map[string]any{"id": "42"}, env)
	_ = e.Run(context.Background(), f, &st, env)
	if st.Status != StatusWaiting {
		t.Fatalf("503 should schedule a retry, got %s %s", st.Status, st.Error)
	}
	c.add(time.Hour)
	_ = e.Run(context.Background(), f, &st, env)
	if st.Status != StatusSucceeded || st.Steps["check"].Status != "succeeded" {
		t.Fatalf("got %s %q %+v", st.Status, st.Error, st.Steps)
	}
}

func TestRunnerWithMemoryStore(t *testing.T) {
	var calls []map[string]any
	r := testRegistry(t, &calls)
	e := New(r)
	store := NewMemoryStore(e)
	if err := store.SaveFlow(Flow{ID: "f1", Name: "Notiz", Trigger: Trigger{Type: TriggerEvent, Event: "ticket.created"},
		Steps: []Step{{ID: "n", Type: "crm.note", Params: map[string]any{"text": "{{ trigger.subject }}"}}}}); err != nil {
		t.Fatal(err)
	}
	ids := store.Emit("ticket.created", map[string]any{"subject": "Hallo"})
	store.Emit("other.event", nil)
	runner := &Runner{Engine: e, Store: store}
	for {
		worked, err := runner.Once(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	st, _ := store.State(ids[0])
	if len(ids) != 1 || st.Status != StatusSucceeded || len(calls) != 1 || calls[0]["text"] != "Hallo" {
		t.Fatalf("ids %v status %s calls %v", ids, st.Status, calls)
	}
}
