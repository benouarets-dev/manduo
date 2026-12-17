package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

// AddonCode ist der Code des Add-ons in saas_addons.
const AddonCode = "assistant"

var (
	// ErrInactive: Das Add-on ist für den Mandanten nicht gebucht.
	ErrInactive = errors.New("assistant addon inactive")
	// ErrLimit: Das monatliche Nutzungslimit ist erreicht.
	ErrLimit = errors.New("assistant usage limit reached")
	// ErrSandbox: Im Testbereich steht der Assistent nicht zur Verfügung.
	ErrSandbox = errors.New("assistant unavailable in sandbox")
	// ErrState: Der Auftrag ist gerade nicht in dem Zustand, den die Aktion braucht.
	ErrState = errors.New("assistant session state")
)

// Service bündelt, was die API für den Assistenten braucht.
type Service struct {
	// Model ist nil, wenn kein KI-Dienst konfiguriert ist.
	Model Model
}

// Status zeigt Verfügbarkeit, Buchung und Verbrauch.
type Status struct {
	Available         bool       `json:"available"`
	Active            bool       `json:"active"`
	PaymentPending    bool       `json:"paymentPending"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	MonthlyPriceCents int64      `json:"monthlyPriceCents"`
	TokenLimit        int64      `json:"tokenLimit"`
	TokensUsed        int64      `json:"tokensUsed"`
	PeriodEnd         *time.Time `json:"periodEnd"`
	CancelAtPeriodEnd bool       `json:"cancelAtPeriodEnd"`
}

// Session ist ein Auftrag an den Assistenten.
type Session struct {
	ID           uuid.UUID      `json:"id"`
	Title        string         `json:"title"`
	Status       string         `json:"status"`
	Pending      map[string]any `json:"pending"`
	Error        *string        `json:"error"`
	Page         string         `json:"page"`
	InputTokens  int64          `json:"inputTokens"`
	OutputTokens int64          `json:"outputTokens"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

// Event ist ein Eintrag im sichtbaren Protokoll.
type Event struct {
	ID        uuid.UUID      `json:"id"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Data      map[string]any `json:"data"`
	Rev       int64          `json:"rev"`
	CreatedAt time.Time      `json:"createdAt"`
}

// Detail ist ein Auftrag mit den Protokolleinträgen seit einer Revision.
type Detail struct {
	Session Session `json:"session"`
	Events  []Event `json:"events"`
}

// StartInput beginnt einen Auftrag oder setzt ihn fort.
type StartInput struct {
	Message string `json:"message"`
	Page    string `json:"page"`
}

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// GetStatus liest Buchung und Verbrauch des laufenden Kalendermonats.
func (s *Service) GetStatus(ctx context.Context, tx pgx.Tx, a database.Actor) (Status, error) {
	out := Status{Available: s.Model != nil}
	if err := tx.QueryRow(ctx, `SELECT name, description, monthly_price_cents, monthly_token_limit FROM saas_addons WHERE code = $1`,
		AddonCode).Scan(&out.Name, &out.Description, &out.MonthlyPriceCents, &out.TokenLimit); err != nil {
		return out, err
	}
	tenant := a.TenantID
	if a.SandboxOf != uuid.Nil {
		return out, nil
	}
	err := tx.QueryRow(ctx, `
SELECT tenant_addon_active($1, $2),
  (SELECT current_period_end FROM tenant_addons WHERE tenant_id = $1 AND addon_code = $2),
  coalesce((SELECT cancel_at_period_end FROM tenant_addons WHERE tenant_id = $1 AND addon_code = $2), false),
  EXISTS (SELECT 1 FROM saas_invoices WHERE tenant_id = $1 AND addon_code = $2 AND status = 'open'),
  coalesce((SELECT input_tokens + output_tokens FROM assistant_usage WHERE tenant_id = $1 AND month = $3), 0)`,
		tenant, AddonCode, monthStart(time.Now())).Scan(&out.Active, &out.PeriodEnd, &out.CancelAtPeriodEnd, &out.PaymentPending, &out.TokensUsed)
	return out, err
}

func (s *Service) ready(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	if s.Model == nil {
		return ErrUnavailable
	}
	if a.SandboxOf != uuid.Nil {
		return ErrSandbox
	}
	st, err := s.GetStatus(ctx, tx, a)
	if err != nil {
		return err
	}
	if !st.Active {
		return ErrInactive
	}
	if st.TokensUsed >= st.TokenLimit {
		return ErrLimit
	}
	return nil
}

func cleanMessage(in *StartInput) error {
	in.Message = strings.TrimSpace(in.Message)
	in.Page = strings.TrimSpace(in.Page)
	v := customers.ValidationError{}
	if in.Message == "" {
		v["message"] = "Bitte beschreibe die Aufgabe."
	} else if utf8.RuneCountInString(in.Message) > 8000 {
		v["message"] = "Höchstens 8000 Zeichen."
	}
	if len(in.Page) > 300 || (in.Page != "" && !strings.HasPrefix(in.Page, "/")) {
		in.Page = ""
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

const sessionColumns = `id, title, status, pending, error, page, input_tokens, output_tokens, created_at, updated_at`

func scanSession(row pgx.Row) (Session, error) {
	var out Session
	var pending []byte
	err := row.Scan(&out.ID, &out.Title, &out.Status, &pending, &out.Error, &out.Page, &out.InputTokens, &out.OutputTokens, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, customers.ErrNotFound
	}
	if len(pending) > 0 {
		var p map[string]any
		_ = json.Unmarshal(pending, &p)
		out.Pending = publicPending(p)
	}
	return out, err
}

// publicPending zeigt nur, was die Oberfläche braucht.
func publicPending(p map[string]any) map[string]any {
	if p == nil {
		return nil
	}
	out := map[string]any{}
	for _, k := range []string{"kind", "eventId", "question", "options", "label", "summary", "decision"} {
		if v, ok := p[k]; ok {
			out[k] = v
		}
	}
	return out
}

func insertEvent(ctx context.Context, tx pgx.Tx, tenant, session uuid.UUID, kind, status string, data map[string]any) (uuid.UUID, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO assistant_events (tenant_id, session_id, kind, status, data) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		tenant, session, kind, status, raw).Scan(&id)
	return id, err
}

func updateEvent(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID, status string, data map[string]any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE assistant_events SET status = $3, data = data || $4 WHERE tenant_id = $1 AND id = $2`, tenant, id, status, raw)
	return err
}

func title(message string) string {
	line := strings.TrimSpace(strings.SplitN(message, "\n", 2)[0])
	return truncate(line, 80)
}

// Start legt einen Auftrag an. principal ist die Anmeldung der Person; der Worker handelt
// später in ihrem Namen.
func (s *Service) Start(ctx context.Context, tx pgx.Tx, a database.Actor, p identity.Principal, in StartInput) (Session, error) {
	if err := cleanMessage(&in); err != nil {
		return Session{}, err
	}
	if err := s.ready(ctx, tx, a); err != nil {
		return Session{}, err
	}
	if p.Subject == "" || a.UserID == uuid.Nil {
		return Session{}, database.ErrNoAccess
	}
	messages, _ := json.Marshal([]Message{{Role: "user", Content: in.Message}})
	org := uuid.NullUUID{UUID: p.Organization, Valid: p.Organization != uuid.Nil}
	sess, err := scanSession(tx.QueryRow(ctx, `
INSERT INTO assistant_sessions (tenant_id, user_id, issuer, subject, organization, title, messages, page)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+sessionColumns,
		a.TenantID, a.UserID, p.Issuer, p.Subject, org, title(in.Message), messages, in.Page))
	if err != nil {
		return sess, err
	}
	_, err = insertEvent(ctx, tx, a.TenantID, sess.ID, "user", "done", map[string]any{"text": in.Message})
	return sess, err
}

// lock lädt einen eigenen Auftrag zum Ändern.
func lock(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (string, map[string]any, []Message, error) {
	var status string
	var pending, raw []byte
	err := tx.QueryRow(ctx, `SELECT status, pending, messages FROM assistant_sessions WHERE tenant_id = $1 AND id = $2 AND user_id = $3 FOR UPDATE`,
		a.TenantID, id, a.UserID).Scan(&status, &pending, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil, customers.ErrNotFound
	}
	if err != nil {
		return "", nil, nil, err
	}
	var p map[string]any
	if len(pending) > 0 {
		_ = json.Unmarshal(pending, &p)
	}
	var msgs []Message
	if err := json.Unmarshal(raw, &msgs); err != nil {
		return "", nil, nil, err
	}
	return status, p, msgs, nil
}

func queue(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, msgs []Message, pending any) (Session, error) {
	raw, err := json.Marshal(msgs)
	if err != nil {
		return Session{}, err
	}
	var p []byte
	if pending != nil {
		if p, err = json.Marshal(pending); err != nil {
			return Session{}, err
		}
	}
	return scanSession(tx.QueryRow(ctx, `
UPDATE assistant_sessions SET status = 'queued', messages = $3, pending = $4, error = NULL, lease_id = NULL,
  next_attempt_at = now(), updated_at = now()
WHERE tenant_id = $1 AND id = $2 RETURNING `+sessionColumns, a.TenantID, id, raw, p))
}

// Send setzt einen beendeten Auftrag mit einer neuen Nachricht fort.
func (s *Service) Send(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in StartInput) (Session, error) {
	if err := cleanMessage(&in); err != nil {
		return Session{}, err
	}
	if err := s.ready(ctx, tx, a); err != nil {
		return Session{}, err
	}
	status, _, msgs, err := lock(ctx, tx, a, id)
	if err != nil {
		return Session{}, err
	}
	if status != "idle" && status != "failed" && status != "cancelled" {
		return Session{}, ErrState
	}
	msgs = append(msgs, Message{Role: "user", Content: in.Message})
	if _, err := insertEvent(ctx, tx, a.TenantID, id, "user", "done", map[string]any{"text": in.Message}); err != nil {
		return Session{}, err
	}
	if in.Page != "" {
		if _, err := tx.Exec(ctx, `UPDATE assistant_sessions SET page = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Page); err != nil {
			return Session{}, err
		}
	}
	return queue(ctx, tx, a, id, msgs, nil)
}

func pendingEvent(p map[string]any) uuid.UUID {
	id, _ := uuid.Parse(str(p["eventId"]))
	return id
}

func str(v any) string { s, _ := v.(string); return s }

// Answer beantwortet die offene Frage des Assistenten.
func (s *Service) Answer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, answer string) (Session, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" || utf8.RuneCountInString(answer) > 4000 {
		return Session{}, customers.ValidationError{"answer": "Bitte gib eine Antwort mit höchstens 4000 Zeichen."}
	}
	status, p, msgs, err := lock(ctx, tx, a, id)
	if err != nil {
		return Session{}, err
	}
	if status != "waiting_input" || str(p["kind"]) != "question" {
		return Session{}, ErrState
	}
	msgs = append(msgs, Message{Role: "tool", Name: "ask_user", ToolCallID: str(p["toolCallId"]), Content: answer})
	if err := updateEvent(ctx, tx, a.TenantID, pendingEvent(p), "answered", map[string]any{"answer": answer}); err != nil {
		return Session{}, err
	}
	return queue(ctx, tx, a, id, msgs, nil)
}

// Decide gibt eine geplante Aktion frei oder lehnt sie ab. Ausgeführt wird sie vom Worker.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, approve bool, note string, edits map[string]string) (Session, error) {
	note = truncate(strings.TrimSpace(note), 1000)
	if approve {
		if err := s.ready(ctx, tx, a); err != nil {
			return Session{}, err
		}
	}
	status, p, msgs, err := lock(ctx, tx, a, id)
	if err != nil {
		return Session{}, err
	}
	if status != "waiting_approval" || str(p["kind"]) != "approval" {
		return Session{}, ErrState
	}
	if approve {
		p["decision"] = "approved"
		data := map[string]any{}
		if len(edits) > 0 {
			changed, err := applyEdits(p, edits)
			if err != nil {
				return Session{}, err
			}
			if changed != nil {
				data["arguments"], data["summary"], data["edited"] = changed.args, changed.summary, changed.keys
			}
		}
		if err := updateEvent(ctx, tx, a.TenantID, pendingEvent(p), "approved", data); err != nil {
			return Session{}, err
		}
		return queue(ctx, tx, a, id, msgs, p)
	}
	content := "Die Person hat die Aktion abgelehnt. Führe sie nicht aus."
	if note != "" {
		content += " Begründung: " + note
	}
	msgs = append(msgs, Message{Role: "tool", Name: str(p["name"]), ToolCallID: str(p["toolCallId"]), Content: content})
	if err := updateEvent(ctx, tx, a.TenantID, pendingEvent(p), "rejected", map[string]any{"note": note}); err != nil {
		return Session{}, err
	}
	return queue(ctx, tx, a, id, msgs, nil)
}

// Cancel bricht einen Auftrag ab; ein laufender Schritt endet beim nächsten Speichern.
func (s *Service) Cancel(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Session, error) {
	status, _, _, err := lock(ctx, tx, a, id)
	if err != nil {
		return Session{}, err
	}
	if status == "idle" || status == "failed" || status == "cancelled" {
		return Session{}, ErrState
	}
	if _, err := tx.Exec(ctx, `UPDATE assistant_events SET status = 'cancelled' WHERE tenant_id = $1 AND session_id = $2 AND status IN ('running', 'pending')`,
		a.TenantID, id); err != nil {
		return Session{}, err
	}
	if _, err := insertEvent(ctx, tx, a.TenantID, id, "notice", "done", map[string]any{"text": "Abgebrochen."}); err != nil {
		return Session{}, err
	}
	return scanSession(tx.QueryRow(ctx, `
UPDATE assistant_sessions SET status = 'cancelled', pending = NULL, lease_id = NULL, updated_at = now()
WHERE tenant_id = $1 AND id = $2 RETURNING `+sessionColumns, a.TenantID, id))
}

// Delete entfernt einen eigenen, nicht laufenden Auftrag samt Protokoll.
func (s *Service) Delete(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	status, _, _, err := lock(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if status == "queued" || status == "running" {
		return ErrState
	}
	_, err = tx.Exec(ctx, `DELETE FROM assistant_sessions WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	return err
}

// List zeigt die letzten Aufträge der Person.
func (s *Service) List(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Session, error) {
	rows, err := tx.Query(ctx, `SELECT `+sessionColumns+` FROM assistant_sessions WHERE tenant_id = $1 AND user_id = $2 ORDER BY updated_at DESC, id DESC LIMIT 50`,
		a.TenantID, a.UserID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Session, error) { return scanSession(row) })
	if items == nil {
		items = []Session{}
	}
	return items, err
}

// Get liest einen eigenen Auftrag mit den Protokolleinträgen nach der Revision since.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, since int64) (Detail, error) {
	sess, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionColumns+` FROM assistant_sessions WHERE tenant_id = $1 AND id = $2 AND user_id = $3`,
		a.TenantID, id, a.UserID))
	if err != nil {
		return Detail{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id, kind, status, data, rev, created_at FROM assistant_events WHERE tenant_id = $1 AND session_id = $2 AND rev > $3 ORDER BY created_at, id LIMIT 500`,
		a.TenantID, id, since)
	if err != nil {
		return Detail{}, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		var data []byte
		if err := row.Scan(&e.ID, &e.Kind, &e.Status, &data, &e.Rev, &e.CreatedAt); err != nil {
			return e, err
		}
		return e, json.Unmarshal(data, &e.Data)
	})
	if events == nil {
		events = []Event{}
	}
	return Detail{Session: sess, Events: events}, err
}

// editable nennt die Felder, die die Person vor der Freigabe ändern darf.
func editable(t *Tool) []string {
	if t.Editable == nil {
		return []string{}
	}
	return t.Editable
}

type edited struct {
	args    args
	summary string
	keys    []string
}

// applyEdits übernimmt Änderungen der Person in die wartende Aktion. Nur freigegebene Felder
// zählen; Auswahlfelder müssen einen erlaubten Wert haben, und der Aufruf muss sich weiter bauen
// lassen. Ohne echte Änderung bleibt alles wie vorgeschlagen (nil).
func applyEdits(p map[string]any, edits map[string]string) (*edited, error) {
	tool := toolIndex[str(p["name"])]
	if tool == nil || tool.Kind != KindConsent {
		return nil, ErrState
	}
	var a args
	if err := json.Unmarshal([]byte(str(p["arguments"])), &a); err != nil || a == nil {
		a = args{}
	}
	props, _ := tool.Params["properties"].(map[string]any)
	var keys []string
	for _, key := range tool.Editable {
		value, ok := edits[key]
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > 8000 {
			return nil, customers.ValidationError{key: "Höchstens 8000 Zeichen."}
		}
		if spec, ok := props[key].(map[string]any); ok && value != "" {
			if allowed, ok := spec["enum"].([]string); ok && !slices.Contains(allowed, value) {
				return nil, customers.ValidationError{key: "Dieser Wert ist nicht erlaubt."}
			}
		}
		if a.str(key) == value {
			continue
		}
		a[key] = value
		keys = append(keys, key)
	}
	for key := range edits {
		if !slices.Contains(tool.Editable, key) {
			return nil, customers.ValidationError{key: "Dieses Feld lässt sich nicht ändern."}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if _, err := tool.Build(a); err != nil {
		return nil, customers.ValidationError{"changes": err.Error()}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	out := &edited{args: a, summary: tool.Summary(a), keys: keys}
	p["arguments"], p["summary"], p["edited"] = string(raw), out.summary, strings.Join(keys, ", ")
	return out, nil
}
