package flows

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"sync"
	"time"
)

// Parametertypen für Formulare in Editoren.
const (
	ParamString  = "string"
	ParamText    = "text"
	ParamNumber  = "number"
	ParamBoolean = "boolean"
	ParamSelect  = "select"
	ParamJSON    = "json"
	ParamMap     = "map"
	ParamID      = "id"
)

// Option ist eine Auswahl für ParamSelect.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ParamSpec beschreibt einen Parameter einer Aktion.
type ParamSpec struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Help     string   `json:"help,omitempty"`
	Default  any      `json:"default,omitempty"`
	Options  []Option `json:"options,omitempty"`
	// Lookup verweist für ParamID auf eine Liste der Anwendung, etwa "customers".
	Lookup string `json:"lookup,omitempty"`
}

// OutputSpec dokumentiert Felder des Ergebnisses für die Ausdruckshilfe.
type OutputSpec struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Exec ist der Kontext eines Aktionsaufrufs.
type Exec struct {
	Env     Env
	StepID  string
	Attempt int
	// IdempotencyKey ist je Lauf und Schritt stabil, auch über Wiederholungen.
	IdempotencyKey string
	Scope          Scope
}

// ActionFunc führt eine Aktion mit bereits aufgelösten Parametern aus.
type ActionFunc func(ctx context.Context, x *Exec, params map[string]any) (any, error)

// Action ist eine registrierte Aktion.
type Action struct {
	Type        string       `json:"type"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	Group       string       `json:"group,omitempty"`
	Params      []ParamSpec  `json:"params"`
	Outputs     []OutputSpec `json:"outputs,omitempty"`
	Run         ActionFunc   `json:"-"`
}

// EventSpec beschreibt ein Ereignis, auf das Flows reagieren können.
type EventSpec struct {
	Name        string       `json:"name"`
	Label       string       `json:"label"`
	Group       string       `json:"group,omitempty"`
	Description string       `json:"description,omitempty"`
	Fields      []OutputSpec `json:"fields,omitempty"`
}

// Registry verwaltet Aktionen und Ereignisse einer Anwendung.
type Registry struct {
	mu      sync.RWMutex
	actions map[string]Action
	events  map[string]EventSpec
}

var typePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

// NewRegistry erzeugt ein Registry mit den eingebauten Schritten.
func NewRegistry() *Registry {
	r := &Registry{actions: map[string]Action{}, events: map[string]EventSpec{}}
	for _, a := range builtins() {
		r.actions[a.Type] = a
	}
	return r
}

// Register fügt eine Aktion hinzu. Typen sind klein geschrieben und punktgetrennt, etwa
// "crm.contact.create"; eingebaute Typen lassen sich nicht überschreiben.
func (r *Registry) Register(a Action) error {
	if !typePattern.MatchString(a.Type) || a.Label == "" || a.Run == nil {
		return fmt.Errorf("flows: ungültige Aktion %q", a.Type)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if isBuiltin(a.Type) {
		return fmt.Errorf("flows: %q ist eingebaut", a.Type)
	}
	keys := map[string]bool{}
	for _, p := range a.Params {
		if p.Key == "" || keys[p.Key] {
			return fmt.Errorf("flows: %s: Parameter doppelt oder ohne Schlüssel", a.Type)
		}
		keys[p.Key] = true
	}
	r.actions[a.Type] = a
	return nil
}

// MustRegister ist Register für die Initialisierung.
func (r *Registry) MustRegister(actions ...Action) {
	for _, a := range actions {
		if err := r.Register(a); err != nil {
			panic(err)
		}
	}
}

// RegisterEvent macht ein Ereignis im Katalog bekannt.
func (r *Registry) RegisterEvent(events ...EventSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range events {
		r.events[e.Name] = e
	}
}

// Action liefert eine registrierte Aktion.
func (r *Registry) Action(typ string) (Action, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.actions[typ]
	return a, ok
}

// HasEvent meldet, ob ein Ereignis registriert ist.
func (r *Registry) HasEvent(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.events[name]
	return ok
}

// Catalog beschreibt Auslöser, Ereignisse, Schritte und Operatoren für Editoren.
type Catalog struct {
	Triggers  []string    `json:"triggers"`
	Events    []EventSpec `json:"events"`
	Actions   []Action    `json:"actions"`
	Operators []string    `json:"operators"`
	Filters   []string    `json:"filters"`
}

// Catalog liefert den Katalog sortiert nach Gruppe und Typ.
func (r *Registry) Catalog() Catalog {
	r.mu.RLock()
	defer r.mu.RUnlock()
	actions := slices.Collect(maps.Values(r.actions))
	sort.Slice(actions, func(i, j int) bool {
		if actions[i].Group != actions[j].Group {
			return actions[i].Group < actions[j].Group
		}
		return actions[i].Type < actions[j].Type
	})
	events := slices.Collect(maps.Values(r.events))
	sort.Slice(events, func(i, j int) bool { return events[i].Name < events[j].Name })
	return Catalog{
		Triggers:  []string{TriggerEvent, TriggerWebhook, TriggerSchedule, TriggerManual},
		Events:    events,
		Actions:   actions,
		Operators: slices.Clone(Operators),
		Filters:   []string{"default", "upper", "lower", "trim", "json", "string", "number", "join", "length", "first"},
	}
}

// RetryableError markiert vorübergehende Fehler; die Engine wiederholt den Schritt.
type RetryableError struct {
	Err   error
	After time.Duration
}

func (e *RetryableError) Error() string { return e.Err.Error() }
func (e *RetryableError) Unwrap() error { return e.Err }

// Retry markiert err als vorübergehend. after=0 nutzt den Backoff der Engine.
func Retry(err error, after time.Duration) error {
	if err == nil {
		return nil
	}
	return &RetryableError{Err: err, After: after}
}

// ErrStop beendet einen Lauf erfolgreich, wenn eine Aktion ihn zurückgibt.
var ErrStop = errors.New("flows: stop")
