package flows

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Engine führt Flows schrittweise aus.
type Engine struct {
	Registry *Registry
	// Now ist austauschbar für Tests.
	Now func() time.Time
	// MaxAttempts begrenzt Versuche je Schritt bei vorübergehenden Fehlern (Standard 5).
	MaxAttempts int
	// BaseBackoff ist die erste Wartezeit vor einer Wiederholung (Standard 30 s, verdoppelt
	// sich je Versuch, höchstens 1 h).
	BaseBackoff time.Duration
	// MaxDelay begrenzt delay-Schritte (Standard 30 Tage).
	MaxDelay time.Duration
	// MaxLog begrenzt das Protokoll je Lauf (Standard 200 Einträge).
	MaxLog int
	// MaxOutputBytes kürzt sehr große Schrittergebnisse im Zustand (Standard 64 KiB).
	MaxOutputBytes int
}

// New erzeugt eine Engine mit Standardwerten.
func New(r *Registry) *Engine {
	return &Engine{Registry: r}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

func (e *Engine) maxAttempts() int {
	if e.MaxAttempts > 0 {
		return e.MaxAttempts
	}
	return 5
}

func (e *Engine) backoff(attempt int) time.Duration {
	base := e.BaseBackoff
	if base <= 0 {
		base = 30 * time.Second
	}
	d := time.Duration(float64(base) * math.Pow(2, float64(attempt-1)))
	return min(d, time.Hour)
}

// Matches meldet, ob ein Ereignis den Auslöser trifft. Der Filter wird erst in Start geprüft.
func Matches(t Trigger, event string) bool {
	return t.Type == TriggerEvent && t.Event == event
}

// Start legt den Zustand eines neuen Laufs an und prüft den Filter des Auslösers.
func (e *Engine) Start(f Flow, input map[string]any, env Env) State {
	now := e.now()
	if input == nil {
		input = map[string]any{}
	}
	st := State{
		Status:    StatusRunning,
		Input:     input,
		Vars:      map[string]any{},
		Steps:     map[string]StepResult{},
		Cursor:    []Pos{{Index: 0}},
		Log:       []LogEntry{},
		StartedAt: now,
	}
	ok, err := Evaluate(f.Trigger.Filter, st.scope(env, now.Format(time.RFC3339)))
	switch {
	case err != nil:
		e.finish(&st, StatusFailed, "Filter: "+err.Error())
	case !ok:
		e.finish(&st, StatusSkipped, "")
	case len(f.Steps) == 0:
		e.finish(&st, StatusSucceeded, "")
	}
	return st
}

func (e *Engine) finish(st *State, status Status, msg string) {
	now := e.now()
	st.Status = status
	st.Error = msg
	st.EndedAt = &now
	st.WaitUntil = nil
	st.Cursor = nil
}

// Cancel bricht einen offenen Lauf ab.
func (e *Engine) Cancel(st *State) {
	if !st.Status.Done() {
		e.finish(st, StatusCancelled, "abgebrochen")
	}
}

// current liefert den Schritt am Cursor; nil, wenn der Lauf am Ende ist.
func current(steps []Step, cursor []Pos) *Step {
	list := steps
	for depth, p := range cursor {
		if p.Index < 0 || p.Index >= len(list) {
			return nil
		}
		s := &list[p.Index]
		if depth == len(cursor)-1 {
			return s
		}
		switch p.Branch {
		case "then":
			list = s.Then
		case "else":
			list = s.Else
		default:
			return nil
		}
	}
	return nil
}

// advance bewegt den Cursor hinter den aktuellen Schritt und verlässt fertige Zweige.
func advance(steps []Step, cursor []Pos) []Pos {
	cursor[len(cursor)-1].Index++
	cursor[len(cursor)-1].Branch = ""
	for len(cursor) > 0 && current(steps, cursor) == nil {
		cursor = cursor[:len(cursor)-1]
		if len(cursor) == 0 {
			return nil
		}
		cursor[len(cursor)-1].Index++
		cursor[len(cursor)-1].Branch = ""
	}
	return cursor
}

// Ready meldet, ob der Lauf jetzt weiterlaufen darf.
func (e *Engine) Ready(st *State) bool {
	if st.Status == StatusRunning {
		return true
	}
	return st.Status == StatusWaiting && st.WaitUntil != nil && !e.now().Before(*st.WaitUntil)
}

// Step führt genau einen Schritt aus. Ein Fehler zurück bedeutet ein Problem der Ausführung
// (etwa ein ungültiger Zustand); fachliche Fehler stehen im Zustand.
func (e *Engine) Step(ctx context.Context, f Flow, st *State, env Env) error {
	if st.Status.Done() {
		return nil
	}
	if !e.Ready(st) {
		return fmt.Errorf("flows: Lauf wartet bis %v", st.WaitUntil)
	}
	resumed := st.Status == StatusWaiting
	st.Status = StatusRunning
	st.WaitUntil = nil
	step := current(f.Steps, st.Cursor)
	if step == nil {
		e.finish(st, StatusSucceeded, "")
		return nil
	}
	started := e.now()
	scope := st.scope(env, started.Format(time.RFC3339))
	attempt := st.Attempt + 1

	output, err := e.run(ctx, f, st, env, step, scope, attempt, resumed)
	entry := LogEntry{StepID: step.ID, Type: step.Type, Attempt: attempt, StartedAt: started,
		DurationMS: e.now().Sub(started).Milliseconds()}

	var retry *RetryableError
	var wait *waitSignal
	switch {
	case errors.As(err, &wait):
		entry.Status = "waiting"
		st.Steps[step.ID] = StepResult{Status: "waiting", Output: output}
		until := wait.until
		st.Status = StatusWaiting
		st.WaitUntil = &until
		e.log(st, entry)
		return nil
	case errors.Is(err, ErrStop):
		entry.Status = "stopped"
		st.Steps[step.ID] = StepResult{Status: "succeeded", Output: e.trim(output)}
		e.log(st, entry)
		e.finish(st, StatusSucceeded, "")
		return nil
	case errors.Is(err, errSkipRest):
		entry.Status = "filtered"
		st.Steps[step.ID] = StepResult{Status: "filtered"}
		e.log(st, entry)
		e.finish(st, StatusSucceeded, "")
		return nil
	case errors.As(err, &retry) && attempt < e.maxAttempts() && ctx.Err() == nil:
		entry.Status, entry.Error = "retry", err.Error()
		e.log(st, entry)
		delay := retry.After
		if delay <= 0 {
			delay = e.backoff(attempt)
		}
		until := e.now().Add(delay)
		st.Attempt = attempt
		st.Status = StatusWaiting
		st.WaitUntil = &until
		return nil
	case err != nil:
		entry.Status, entry.Error = "failed", err.Error()
		st.Steps[step.ID] = StepResult{Status: "failed", Output: e.trim(output), Error: err.Error()}
		e.log(st, entry)
		st.Attempt = 0
		if !step.ContinueOnError {
			e.finish(st, StatusFailed, fmt.Sprintf("%s: %s", stepLabel(step), err.Error()))
			return nil
		}
		st.Cursor = advance(f.Steps, st.Cursor)
	default:
		entry.Status = "succeeded"
		if step.Type != "if" {
			st.Steps[step.ID] = StepResult{Status: "succeeded", Output: e.trim(output)}
		}
		e.log(st, entry)
		st.Attempt = 0
		if step.Type == "if" {
			branch := "else"
			if output == true {
				branch = "then"
			}
			st.Steps[step.ID] = StepResult{Status: "succeeded", Output: map[string]any{"result": output, "branch": branch}}
			body := step.Else
			if branch == "then" {
				body = step.Then
			}
			if len(body) > 0 {
				st.Cursor[len(st.Cursor)-1].Branch = branch
				st.Cursor = append(st.Cursor, Pos{Index: 0})
				break
			}
		}
		st.Cursor = advance(f.Steps, st.Cursor)
	}
	if len(st.Cursor) == 0 && !st.Status.Done() {
		e.finish(st, StatusSucceeded, "")
	}
	return nil
}

func stepLabel(s *Step) string {
	if s.Name != "" {
		return s.Name
	}
	return s.ID
}

func (e *Engine) log(st *State, entry LogEntry) {
	limit := e.MaxLog
	if limit <= 0 {
		limit = 200
	}
	st.Log = append(st.Log, entry)
	if len(st.Log) > limit {
		st.Log = st.Log[len(st.Log)-limit:]
	}
}

func (e *Engine) trim(v any) any {
	limit := e.MaxOutputBytes
	if limit <= 0 {
		limit = 64 << 10
	}
	s := Stringify(v)
	if len(s) <= limit {
		return v
	}
	return map[string]any{"truncated": true, "preview": strings.ToValidUTF8(s[:limit], "")}
}

type waitSignal struct{ until time.Time }

func (w *waitSignal) Error() string { return "waiting" }

var errSkipRest = errors.New("flows: filtered")

// Run führt einen Lauf aus, bis er endet oder wartet. Für Anwendungen ohne eigene Persistenz
// zwischen den Schritten.
func (e *Engine) Run(ctx context.Context, f Flow, st *State, env Env) error {
	for e.Ready(st) && !st.Status.Done() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := e.Step(ctx, f, st, env); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) run(ctx context.Context, f Flow, st *State, env Env, step *Step, scope Scope, attempt int, resumed bool) (any, error) {
	switch step.Type {
	case "if":
		return Evaluate(step.When, scope)
	case "filter":
		ok, err := Evaluate(step.When, scope)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errSkipRest
		}
		return true, nil
	case "stop":
		return nil, ErrStop
	case "set":
		resolved, err := Resolve(step.Params["values"], scope)
		if err != nil {
			return nil, err
		}
		values, _ := normalize(resolved).(map[string]any)
		for k, v := range values {
			st.Vars[k] = v
		}
		return values, nil
	case "delay":
		if resumed {
			if prev, ok := st.Steps[step.ID]; ok && prev.Status == "waiting" {
				return prev.Output, nil
			}
		}
		until, err := e.delayUntil(step, scope)
		if err != nil {
			return nil, err
		}
		if !until.After(e.now()) {
			return map[string]any{"until": until.Format(time.RFC3339)}, nil
		}
		return map[string]any{"until": until.Format(time.RFC3339)}, &waitSignal{until: until}
	}
	action, ok := e.Registry.Action(step.Type)
	if !ok || action.Run == nil {
		return nil, fmt.Errorf("unbekannter Schritt %q", step.Type)
	}
	raw := make(map[string]any, len(step.Params)+len(action.Params))
	for _, p := range action.Params {
		if p.Default != nil {
			raw[p.Key] = p.Default
		}
	}
	for k, v := range step.Params {
		if v != nil && v != "" {
			raw[k] = v
		}
	}
	resolved, err := Resolve(raw, scope)
	if err != nil {
		return nil, err
	}
	params, _ := resolved.(map[string]any)
	for _, p := range action.Params {
		if p.Required && isEmpty(normalize(params[p.Key])) {
			return nil, fmt.Errorf("%s fehlt", p.Label)
		}
	}
	x := &Exec{Env: env, StepID: step.ID, Attempt: attempt, Scope: scope,
		IdempotencyKey: env.RunID + ":" + step.ID}
	return action.Run(ctx, x, params)
}

func (e *Engine) delayUntil(step *Step, scope Scope) (time.Time, error) {
	resolved, err := Resolve(map[string]any(step.Params), scope)
	if err != nil {
		return time.Time{}, err
	}
	params, _ := resolved.(map[string]any)
	maxDelay := e.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 30 * 24 * time.Hour
	}
	now := e.now()
	if raw, ok := params["until"]; ok && !isEmpty(raw) {
		t, ok := toTime(Stringify(raw))
		if !ok {
			return time.Time{}, fmt.Errorf("Zeitpunkt %q ist ungültig", Stringify(raw))
		}
		if t.Sub(now) > maxDelay {
			return time.Time{}, fmt.Errorf("Wartezeit länger als %s", maxDelay)
		}
		return t, nil
	}
	amount, ok := toNumber(params["amount"])
	if !ok || amount < 0 {
		return time.Time{}, fmt.Errorf("Dauer fehlt")
	}
	unit := map[string]time.Duration{"seconds": time.Second, "minutes": time.Minute, "hours": time.Hour, "days": 24 * time.Hour}[Stringify(params["unit"])]
	if unit == 0 {
		unit = time.Minute
	}
	d := time.Duration(amount * float64(unit))
	if d > maxDelay {
		return time.Time{}, fmt.Errorf("Wartezeit länger als %s", maxDelay)
	}
	return now.Add(d), nil
}
