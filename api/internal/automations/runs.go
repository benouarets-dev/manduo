package automations

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

// MaxInputBytes begrenzt die Eingabe eines Laufs (Webhook-Body, manueller Start).
const MaxInputBytes = 256 << 10

type Run struct {
	ID            uuid.UUID    `json:"id"`
	FlowID        uuid.UUID    `json:"flowId"`
	FlowVersion   int          `json:"flowVersion"`
	Source        string       `json:"source"`
	Status        string       `json:"status"`
	Error         *string      `json:"error"`
	Depth         int          `json:"depth"`
	NextAttemptAt *time.Time   `json:"nextAttemptAt"`
	CreatedAt     time.Time    `json:"createdAt"`
	StartedAt     *time.Time   `json:"startedAt"`
	FinishedAt    *time.Time   `json:"finishedAt"`
	Input         any          `json:"input,omitempty"`
	State         *flows.State `json:"state,omitempty"`
	Definition    *flows.Flow  `json:"definition,omitempty"`
}

func scanRun(row pgx.Row, detail bool) (r Run, err error) {
	var next time.Time
	var input, state, def []byte
	if detail {
		err = row.Scan(&r.ID, &r.FlowID, &r.FlowVersion, &r.Source, &r.Status, &r.Error, &r.Depth, &next, &r.CreatedAt,
			&r.StartedAt, &r.FinishedAt, &input, &state, &def)
	} else {
		err = row.Scan(&r.ID, &r.FlowID, &r.FlowVersion, &r.Source, &r.Status, &r.Error, &r.Depth, &next, &r.CreatedAt,
			&r.StartedAt, &r.FinishedAt)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return r, customers.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if r.Status == "pending" || r.Status == "running" || r.Status == "waiting" {
		r.NextAttemptAt = &next
	}
	if detail {
		_ = json.Unmarshal(input, &r.Input)
		if len(state) > 0 {
			r.State = &flows.State{}
			_ = json.Unmarshal(state, r.State)
		}
		r.Definition = &flows.Flow{}
		_ = json.Unmarshal(def, r.Definition)
	}
	return r, nil
}

const runColumns = `id, flow_id, flow_version, source, status, error, depth, next_attempt_at, created_at, started_at, finished_at`

// ListRuns liefert die letzten Läufe eines Flows; status filtert optional.
func ListRuns(ctx context.Context, tx pgx.Tx, a database.Actor, flowID uuid.UUID, status string, before *uuid.UUID) ([]Run, error) {
	if _, err := Get(ctx, tx, a, flowID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+runColumns+` FROM automation_runs
WHERE tenant_id = $1 AND flow_id = $2 AND ($3 = '' OR status = $3) AND ($4::uuid IS NULL OR id < $4)
ORDER BY id DESC LIMIT 50`, a.TenantID, flowID, status, before)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) { return scanRun(row, false) })
	if items == nil {
		items = []Run{}
	}
	return items, err
}

func GetRun(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Run, error) {
	return scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+`, input, state, definition FROM automation_runs
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id), true)
}

func enqueue(ctx context.Context, tx pgx.Tx, tenant, flowID uuid.UUID, source string, input map[string]any) (uuid.UUID, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return uuid.Nil, err
	}
	if len(raw) > MaxInputBytes {
		return uuid.Nil, customers.ValidationError{"input": "Eingabe ist zu groß (max. 256 KB)."}
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO automation_runs (tenant_id, flow_id, flow_version, definition, source, input)
SELECT tenant_id, id, version, definition, $3, $4 FROM automation_flows WHERE tenant_id = $1 AND id = $2
RETURNING id`, tenant, flowID, source, raw).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, customers.ErrNotFound
	}
	return id, err
}

// StartManual startet einen Flow mit beliebiger Eingabe, auch wenn er inaktiv ist (Testlauf).
func StartManual(ctx context.Context, tx pgx.Tx, a database.Actor, flowID uuid.UUID, input map[string]any) (Run, error) {
	if input == nil {
		input = map[string]any{}
	}
	payload := map[string]any{"event": "manual", "data": input, "actorId": a.UserID, "timestamp": time.Now().UTC().Format(time.RFC3339)}
	for k, v := range input {
		if _, reserved := payload[k]; !reserved {
			payload[k] = v
		}
	}
	id, err := enqueue(ctx, tx, a.TenantID, flowID, "manual", payload)
	if err != nil {
		return Run{}, err
	}
	if err := database.Audit(ctx, tx, a, "automation.started", "automation", flowID); err != nil {
		return Run{}, err
	}
	return GetRun(ctx, tx, a, id)
}

// Retry startet einen beendeten Lauf mit derselben Eingabe und der aktuellen Definition neu.
func Retry(ctx context.Context, tx pgx.Tx, a database.Actor, runID uuid.UUID) (Run, error) {
	old, err := GetRun(ctx, tx, a, runID)
	if err != nil {
		return Run{}, err
	}
	if old.Status != "failed" && old.Status != "cancelled" {
		return Run{}, customers.ValidationError{"status": "Nur fehlgeschlagene oder abgebrochene Läufe lassen sich wiederholen."}
	}
	input, _ := old.Input.(map[string]any)
	id, err := enqueue(ctx, tx, a.TenantID, old.FlowID, "retry", input)
	if err != nil {
		return Run{}, err
	}
	return GetRun(ctx, tx, a, id)
}

// Cancel bricht einen offenen Lauf ab.
func (s *Service) Cancel(ctx context.Context, tx pgx.Tx, a database.Actor, runID uuid.UUID) (Run, error) {
	r, err := GetRun(ctx, tx, a, runID)
	if err != nil {
		return Run{}, err
	}
	if r.Status != "pending" && r.Status != "running" && r.Status != "waiting" {
		return Run{}, customers.ValidationError{"status": "Der Lauf ist bereits beendet."}
	}
	st := r.State
	if st == nil {
		st = &flows.State{Status: flows.StatusRunning, Log: []flows.LogEntry{}}
	}
	s.Engine.Cancel(st)
	if _, err := tx.Exec(ctx, `
UPDATE automation_runs SET status = 'cancelled', state = $3, error = 'Abgebrochen', finished_at = now(), lease_id = NULL
WHERE tenant_id = $1 AND id = $2`, a.TenantID, runID, st); err != nil {
		return Run{}, err
	}
	return GetRun(ctx, tx, a, runID)
}
