package flows

import (
	"encoding/json"
	"time"
)

// Auslösertypen.
const (
	TriggerEvent    = "event"
	TriggerWebhook  = "webhook"
	TriggerSchedule = "schedule"
	TriggerManual   = "manual"
)

// Flow ist eine versionierte Automatisierung.
type Flow struct {
	ID      string  `json:"id,omitempty"`
	Name    string  `json:"name"`
	Version int     `json:"version,omitempty"`
	Trigger Trigger `json:"trigger"`
	Steps   []Step  `json:"steps"`
}

// Trigger beschreibt, wann ein Flow startet. Filter wird gegen die Eingabe des Auslösers
// geprüft; ist er nicht erfüllt, endet der Lauf als übersprungen.
type Trigger struct {
	Type     string     `json:"type"`
	Event    string     `json:"event,omitempty"`
	Schedule string     `json:"schedule,omitempty"`
	Timezone string     `json:"timezone,omitempty"`
	Filter   *Condition `json:"filter,omitempty"`
}

// Step ist ein Schritt. Für den Typ "if" gelten When, Then und Else; für "filter" nur When.
type Step struct {
	ID              string         `json:"id"`
	Type            string         `json:"type"`
	Name            string         `json:"name,omitempty"`
	Params          map[string]any `json:"params,omitempty"`
	When            *Condition     `json:"when,omitempty"`
	Then            []Step         `json:"then,omitempty"`
	Else            []Step         `json:"else,omitempty"`
	ContinueOnError bool           `json:"continueOnError,omitempty"`
}

// Condition ist entweder eine Gruppe (All, Any, Not) oder ein Vergleich Left Op Right.
// Left und Right dürfen Ausdrücke enthalten.
type Condition struct {
	All   []Condition `json:"all,omitempty"`
	Any   []Condition `json:"any,omitempty"`
	Not   *Condition  `json:"not,omitempty"`
	Left  any         `json:"left,omitempty"`
	Op    string      `json:"op,omitempty"`
	Right any         `json:"right,omitempty"`
}

// Status eines Laufs.
type Status string

const (
	StatusRunning   Status = "running"
	StatusWaiting   Status = "waiting"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusSkipped   Status = "skipped"
	StatusCancelled Status = "cancelled"
)

// Done meldet, ob der Lauf abgeschlossen ist.
func (s Status) Done() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusSkipped || s == StatusCancelled
}

// Pos ist eine Position im Schrittbaum. Branch ist "then" oder "else", wenn die Position in
// einen Zweig des Schritts an Index führt.
type Pos struct {
	Index  int    `json:"i"`
	Branch string `json:"b,omitempty"`
}

// StepResult hält das Ergebnis eines Schritts; spätere Schritte lesen Output über
// {{ steps.<id>.… }}.
type StepResult struct {
	Status string `json:"status"`
	Output any    `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// LogEntry protokolliert einen ausgeführten Schritt.
type LogEntry struct {
	StepID     string    `json:"stepId"`
	Type       string    `json:"type"`
	Status     string    `json:"status"`
	Attempt    int       `json:"attempt"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	DurationMS int64     `json:"durationMs"`
}

// State ist der vollständige, serialisierbare Zustand eines Laufs.
type State struct {
	Status    Status                `json:"status"`
	Input     map[string]any        `json:"input"`
	Vars      map[string]any        `json:"vars"`
	Steps     map[string]StepResult `json:"steps"`
	Cursor    []Pos                 `json:"cursor"`
	Attempt   int                   `json:"attempt"`
	WaitUntil *time.Time            `json:"waitUntil,omitempty"`
	Error     string                `json:"error,omitempty"`
	Log       []LogEntry            `json:"log"`
	StartedAt time.Time             `json:"startedAt"`
	EndedAt   *time.Time            `json:"endedAt,omitempty"`
}

// Env beschreibt den Lauf gegenüber Aktionen. Meta ist für die einbettende Anwendung
// (zum Beispiel Mandant oder ausführender Nutzer); die Engine liest es nicht.
type Env struct {
	RunID  string
	FlowID string
	// Secret signiert ausgehende HTTP-Schritte mit sign=true.
	Secret string
	Meta   map[string]any
}

// ParseFlow liest eine Flow-Definition aus JSON.
func ParseFlow(raw []byte) (Flow, error) {
	var f Flow
	err := json.Unmarshal(raw, &f)
	return f, err
}
