package automations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

// HookTokenPrefix kennzeichnet Tokens eingehender Webhooks.
const HookTokenPrefix = "mfh_"

const secretPrefix = "whsec_"

// ErrConflict meldet einen veralteten Stand beim Speichern (HTTP 412).
var ErrConflict = customers.ErrStale

// Service bündelt Registry, Engine und Verschlüsselung.
type Service struct {
	Registry *flows.Registry
	Engine   *flows.Engine
	Box      *secrets.Box
}

func NewService(r *flows.Registry, box *secrets.Box) *Service {
	return &Service{Registry: r, Engine: flows.New(r), Box: box}
}

type RunSummary struct {
	ID         uuid.UUID  `json:"id"`
	Status     string     `json:"status"`
	Source     string     `json:"source"`
	Error      *string    `json:"error"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

type Flow struct {
	ID               uuid.UUID   `json:"id"`
	Name             string      `json:"name"`
	Description      string      `json:"description"`
	Active           bool        `json:"active"`
	Definition       flows.Flow  `json:"definition"`
	TriggerType      string      `json:"triggerType"`
	TriggerEvent     *string     `json:"triggerEvent"`
	NextRunAt        *time.Time  `json:"nextRunAt"`
	HookTokenPrefix  *string     `json:"hookTokenPrefix"`
	RequireSignature bool        `json:"requireSignature"`
	Version          int         `json:"version"`
	OwnerID          uuid.UUID   `json:"ownerId"`
	OwnerName        string      `json:"ownerName"`
	CreatedAt        time.Time   `json:"createdAt"`
	UpdatedAt        time.Time   `json:"updatedAt"`
	LastRun          *RunSummary `json:"lastRun"`
	RunsLast7Days    int         `json:"runsLast7Days"`
	FailedLast7Days  int         `json:"failedLast7Days"`
}

type Input struct {
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	Definition       flows.Flow `json:"definition"`
	RequireSignature bool       `json:"requireSignature"`
	// Version ist beim Ändern der zuletzt gelesene Stand.
	Version int `json:"version"`
}

// Saved enthält einmalig angezeigte Zugangsdaten.
type Saved struct {
	Flow Flow `json:"flow"`
	// HookToken ist der letzte Teil der Webhook-Adresse; nur nach dem Erzeugen sichtbar.
	HookToken string `json:"hookToken,omitempty"`
	// Secret signiert ausgehende Anfragen und prüft eingehende Webhooks.
	Secret string `json:"secret,omitempty"`
}

const flowColumns = `
f.id, f.name, f.description, f.active, f.definition, f.trigger_type, f.trigger_event, f.next_run_at,
f.hook_token_prefix, f.require_signature, f.version, f.owner_id, coalesce(u.display_name, ''),
f.created_at, f.updated_at,
lr.id, lr.status, lr.source, lr.error, lr.created_at, lr.finished_at,
(SELECT count(*) FROM automation_runs s WHERE s.tenant_id = f.tenant_id AND s.flow_id = f.id
   AND s.created_at > now() - interval '7 days' AND s.status <> 'skipped'),
(SELECT count(*) FROM automation_runs s WHERE s.tenant_id = f.tenant_id AND s.flow_id = f.id
   AND s.created_at > now() - interval '7 days' AND s.status = 'failed')
FROM automation_flows f
LEFT JOIN users u ON u.id = f.owner_id
LEFT JOIN LATERAL (
  SELECT r.id, r.status, r.source, r.error, r.created_at, r.finished_at FROM automation_runs r
  WHERE r.tenant_id = f.tenant_id AND r.flow_id = f.id AND r.status <> 'skipped'
  ORDER BY r.created_at DESC, r.id DESC LIMIT 1
) lr ON true`

func scanFlow(row pgx.Row) (f Flow, err error) {
	var (
		lastID                 uuid.NullUUID
		lastStatus, lastSource *string
		lastError              *string
		lastCreated            *time.Time
		lastFinished           *time.Time
	)
	err = row.Scan(&f.ID, &f.Name, &f.Description, &f.Active, &f.Definition, &f.TriggerType, &f.TriggerEvent, &f.NextRunAt,
		&f.HookTokenPrefix, &f.RequireSignature, &f.Version, &f.OwnerID, &f.OwnerName, &f.CreatedAt, &f.UpdatedAt,
		&lastID, &lastStatus, &lastSource, &lastError, &lastCreated, &lastFinished, &f.RunsLast7Days, &f.FailedLast7Days)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, customers.ErrNotFound
	}
	if err == nil && lastID.Valid {
		f.LastRun = &RunSummary{ID: lastID.UUID, Status: *lastStatus, Source: *lastSource, Error: lastError,
			CreatedAt: *lastCreated, FinishedAt: lastFinished}
	}
	f.Definition.ID = f.ID.String()
	f.Definition.Version = f.Version
	return f, err
}

func List(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Flow, error) {
	rows, err := tx.Query(ctx, `SELECT `+flowColumns+` WHERE f.tenant_id = $1 ORDER BY f.name, f.id LIMIT 500`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Flow, error) { return scanFlow(row) })
	if items == nil {
		items = []Flow{}
	}
	return items, err
}

func Get(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Flow, error) {
	return scanFlow(tx.QueryRow(ctx, `SELECT `+flowColumns+` WHERE f.tenant_id = $1 AND f.id = $2`, a.TenantID, id))
}

func (s *Service) validate(in *Input) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Definition.Name = in.Name
	in.Definition.ID, in.Definition.Version = "", 0
	if in.Definition.Steps == nil {
		in.Definition.Steps = []flows.Step{}
	}
	v := customers.ValidationError{}
	if utf8.RuneCountInString(in.Description) > 1000 {
		v["description"] = "Höchstens 1000 Zeichen."
	}
	if err := s.Registry.Validate(in.Definition); err != nil {
		fields, ok := flows.AsValidation(err)
		if !ok {
			return err
		}
		for k, msg := range fields {
			if k == "name" {
				v["name"] = msg
			} else {
				v["definition."+k] = msg
			}
		}
	}
	raw, err := json.Marshal(in.Definition)
	if err != nil {
		return err
	}
	if len(raw) > 256<<10 {
		v["definition"] = "Definition ist zu groß (max. 256 KB)."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

func (s *Service) nextRun(def flows.Flow, after time.Time) *time.Time {
	if def.Trigger.Type != flows.TriggerSchedule {
		return nil
	}
	sched, err := flows.ParseSchedule(def.Trigger.Schedule)
	if err != nil {
		return nil
	}
	loc := time.UTC
	if def.Trigger.Timezone != "" {
		if l, err := time.LoadLocation(def.Trigger.Timezone); err == nil {
			loc = l
		}
	}
	next := sched.Next(after, loc)
	if next.IsZero() {
		return nil
	}
	return &next
}

func triggerEvent(def flows.Flow) *string {
	if def.Trigger.Type == flows.TriggerEvent {
		return &def.Trigger.Event
	}
	return nil
}

func (s *Service) newSecret(a database.Actor) (string, []byte, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	secret := secretPrefix + hex.EncodeToString(raw)
	if s.Box == nil {
		return secret, []byte(secret), nil
	}
	return secret, s.Box.Seal(secret, a.TenantID.String()), nil
}

func (s *Service) secret(a database.Actor, sealed []byte) (string, error) {
	if s.Box == nil {
		return string(sealed), nil
	}
	return s.Box.Open(sealed, a.TenantID.String())
}

func newHookToken() (token string, hash []byte, prefix string, err error) {
	token, hash, err = flows.NewToken(HookTokenPrefix)
	if err != nil {
		return "", nil, "", err
	}
	return token, hash, token[:len(HookTokenPrefix)+6], nil
}

// Create legt einen inaktiven Flow an.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, a database.Actor, in Input) (Saved, error) {
	if err := s.validate(&in); err != nil {
		return Saved{}, err
	}
	secret, sealed, err := s.newSecret(a)
	if err != nil {
		return Saved{}, err
	}
	out := Saved{Secret: secret}
	var hash []byte
	var prefix *string
	if in.Definition.Trigger.Type == flows.TriggerWebhook {
		token, h, p, err := newHookToken()
		if err != nil {
			return Saved{}, err
		}
		out.HookToken, hash, prefix = token, h, &p
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO automation_flows (tenant_id, name, description, definition, trigger_type, trigger_event,
  hook_token_hash, hook_token_prefix, secret_encrypted, require_signature, owner_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		a.TenantID, in.Name, in.Description, in.Definition, in.Definition.Trigger.Type, triggerEvent(in.Definition),
		hash, prefix, sealed, in.RequireSignature, a.UserID).Scan(&id)
	if err != nil {
		return Saved{}, err
	}
	if err := database.Audit(ctx, tx, a, "automation.created", "automation", id); err != nil {
		return Saved{}, err
	}
	out.Flow, err = Get(ctx, tx, a, id)
	return out, err
}

// Update ersetzt die Definition. Laufende Läufe behalten ihre Fassung.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in Input) (Saved, error) {
	if err := s.validate(&in); err != nil {
		return Saved{}, err
	}
	var version int
	var active bool
	var hasHook bool
	err := tx.QueryRow(ctx, `SELECT version, active, hook_token_hash IS NOT NULL FROM automation_flows WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		a.TenantID, id).Scan(&version, &active, &hasHook)
	if errors.Is(err, pgx.ErrNoRows) {
		return Saved{}, customers.ErrNotFound
	}
	if err != nil {
		return Saved{}, err
	}
	if in.Version != version {
		return Saved{}, ErrConflict
	}
	out := Saved{}
	var next *time.Time
	if active {
		next = s.nextRun(in.Definition, time.Now())
	}
	_, err = tx.Exec(ctx, `
UPDATE automation_flows SET name = $3, description = $4, definition = $5, trigger_type = $6, trigger_event = $7,
  require_signature = $8, next_run_at = $9, owner_id = $10, version = version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Name, in.Description, in.Definition, in.Definition.Trigger.Type, triggerEvent(in.Definition),
		in.RequireSignature, next, a.UserID)
	if err != nil {
		return Saved{}, err
	}
	if in.Definition.Trigger.Type == flows.TriggerWebhook && !hasHook {
		token, hash, prefix, err := newHookToken()
		if err != nil {
			return Saved{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE automation_flows SET hook_token_hash = $3, hook_token_prefix = $4 WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, id, hash, prefix); err != nil {
			return Saved{}, err
		}
		out.HookToken = token
	}
	if err := database.Audit(ctx, tx, a, "automation.updated", "automation", id); err != nil {
		return Saved{}, err
	}
	out.Flow, err = Get(ctx, tx, a, id)
	return out, err
}

// SetActive schaltet einen Flow ein oder aus. Beim Einschalten übernimmt die handelnde Person
// die Ausführungsrechte.
func (s *Service) SetActive(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, active bool) (Flow, error) {
	f, err := Get(ctx, tx, a, id)
	if err != nil {
		return Flow{}, err
	}
	var next *time.Time
	if active {
		next = s.nextRun(f.Definition, time.Now())
	}
	if _, err := tx.Exec(ctx, `
UPDATE automation_flows SET active = $3, next_run_at = $4, owner_id = CASE WHEN $3 THEN $5 ELSE owner_id END, updated_at = now()
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, active, next, a.UserID); err != nil {
		return Flow{}, err
	}
	action := "automation.deactivated"
	if active {
		action = "automation.activated"
	}
	if err := database.Audit(ctx, tx, a, action, "automation", id); err != nil {
		return Flow{}, err
	}
	return Get(ctx, tx, a, id)
}

// RotateCredentials erzeugt ein neues Geheimnis und, bei Webhook-Flows, eine neue Adresse.
func (s *Service) RotateCredentials(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Saved, error) {
	f, err := Get(ctx, tx, a, id)
	if err != nil {
		return Saved{}, err
	}
	secret, sealed, err := s.newSecret(a)
	if err != nil {
		return Saved{}, err
	}
	out := Saved{Secret: secret}
	var hash []byte
	var prefix *string
	if f.TriggerType == flows.TriggerWebhook {
		token, h, p, err := newHookToken()
		if err != nil {
			return Saved{}, err
		}
		out.HookToken, hash, prefix = token, h, &p
	}
	if _, err := tx.Exec(ctx, `
UPDATE automation_flows SET secret_encrypted = $3, hook_token_hash = $4, hook_token_prefix = $5, updated_at = now()
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, sealed, hash, prefix); err != nil {
		return Saved{}, err
	}
	if err := database.Audit(ctx, tx, a, "automation.credentials_rotated", "automation", id); err != nil {
		return Saved{}, err
	}
	out.Flow, err = Get(ctx, tx, a, id)
	return out, err
}

func Delete(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM automation_flows WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "automation.deleted", "automation", id)
}
