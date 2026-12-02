// Package jobs bietet eine transaktionale PostgreSQL-Outbox und Job-Queue mit Mandantenkontext.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/telemetry"
)

const (
	defaultMaxAttempts = 5
	leaseSeconds       = 60
	maxErrorLength     = 500
)

// Job beschreibt einen in der Outbox vorgemerkten Hintergrundauftrag eines Mandanten.
type Job struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Kind        string
	DedupeKey   *string
	Payload     json.RawMessage
	Attempts    int
	MaxAttempts int
	lease       uuid.UUID
}

// Input definiert die Angaben zum transaktionalen Einreihen eines Hintergrundjobs.
type Input struct {
	Kind        string
	DedupeKey   string
	Payload     any
	MaxAttempts int
	RunAt       time.Time
}

// Handler verarbeitet einen Job strikt innerhalb des RLS-Mandantenkontexts.
type Handler func(ctx context.Context, tx pgx.Tx, actor database.Actor, job Job) error

// Enqueue reiht einen Job in derselben Transaktion wie die Fachänderung ein.
// Ist DedupeKey gesetzt und bereits ein offener/erledigter Job vorhanden, gibt Enqueue
// dessen ID zurück, ohne ein Duplikat anzulegen.
func Enqueue(ctx context.Context, tx pgx.Tx, a database.Actor, in Input) (uuid.UUID, error) {
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return uuid.Nil, errors.New("job kind is required")
	}
	maxAttempts := in.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	if maxAttempts > 20 {
		maxAttempts = 20
	}
	raw := []byte(`{}`)
	if in.Payload != nil {
		b, err := json.Marshal(in.Payload)
		if err != nil {
			return uuid.Nil, fmt.Errorf("marshal job payload: %w", err)
		}
		raw = b
	}
	var dedupe *string
	if k := strings.TrimSpace(in.DedupeKey); k != "" {
		dedupe = &k
	}
	var runAt *time.Time
	if !in.RunAt.IsZero() {
		t := in.RunAt.UTC()
		runAt = &t
	}

	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO outbox_jobs (tenant_id, kind, dedupe_key, payload, max_attempts, next_attempt_at)
VALUES ($1, $2, $3, $4, $5, coalesce($6, now()))
ON CONFLICT (tenant_id, kind, dedupe_key) WHERE dedupe_key IS NOT NULL AND status = 'pending'
DO NOTHING
RETURNING id`, a.TenantID, kind, dedupe, raw, maxAttempts, runAt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) && dedupe != nil {
		err = tx.QueryRow(ctx, `
SELECT id FROM outbox_jobs
WHERE tenant_id = $1 AND kind = $2 AND dedupe_key = $3 AND status = 'pending'`,
			a.TenantID, kind, *dedupe).Scan(&id)
	}
	return id, err
}

// Worker zieht fällige Jobs mit SKIP LOCKED und führt sie im Mandantenkontext aus.
type Worker struct {
	Pool     *pgxpool.Pool
	Log      *slog.Logger
	Metrics  *telemetry.Worker
	Handlers map[string]Handler
}

// Register registriert einen Handler für eine Job-Art.
func (w *Worker) Register(kind string, fn Handler) {
	if w.Handlers == nil {
		w.Handlers = map[string]Handler{}
	}
	w.Handlers[kind] = fn
}

// Backlog liefert Anzahl und Alter fälliger Jobs ohne Mandantenbezug für Metriken.
func Backlog(ctx context.Context, pool *pgxpool.Pool) (count int64, oldestSeconds float64, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL app.job_worker = 'on'`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
SELECT count(*), coalesce(extract(epoch FROM now() - min(next_attempt_at)), 0)::double precision
FROM outbox_jobs
WHERE status = 'pending' AND next_attempt_at <= now()`).Scan(&count, &oldestSeconds)
	})
	return count, oldestSeconds, err
}

// Run verarbeitet fällige Jobs, bis ctx abgebrochen wird.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		worked, err := w.Once(ctx)
		if ctx.Err() != nil {
			return
		}
		w.Metrics.Cycle("jobs", worked, err)
		if err != nil && w.Log != nil {
			w.Log.Error("job worker", "error", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) claim(ctx context.Context) (j Job, err error) {
	j.lease = uuid.New()
	err = pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.job_worker', 'on', true)`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
WITH next AS (
  SELECT tenant_id, id
  FROM outbox_jobs
  WHERE status = 'pending' AND next_attempt_at <= now()
  ORDER BY next_attempt_at, id
  LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE outbox_jobs j
SET lease_id = $1, next_attempt_at = now() + make_interval(secs => $2)
FROM next n
WHERE (j.tenant_id, j.id) = (n.tenant_id, n.id)
RETURNING j.tenant_id, j.id, j.kind, j.dedupe_key, j.payload, j.attempts, j.max_attempts`,
			j.lease, leaseSeconds).Scan(&j.TenantID, &j.ID, &j.Kind, &j.DedupeKey, &j.Payload, &j.Attempts, &j.MaxAttempts)
	})
	return j, err
}

// Once bearbeitet höchstens einen fälligen Job.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	j, err := w.claim(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	handler, ok := w.Handlers[j.Kind]
	if !ok {
		return true, w.fail(ctx, j, fmt.Errorf("unknown job kind %q", j.Kind), true)
	}

	var completed bool
	runErr := database.WithWorkerTenant(ctx, w.Pool, j.TenantID, func(tx pgx.Tx, a database.Actor) error {
		if err := handler(ctx, tx, a, j); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
UPDATE outbox_jobs
SET status = 'done', attempts = attempts + 1, last_error = NULL, completed_at = now(), lease_id = NULL
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`, j.TenantID, j.ID, j.lease)
		if err != nil {
			return err
		}
		completed = tag.RowsAffected() != 0
		return nil
	})
	if runErr == nil {
		if completed {
			w.Metrics.Outcome("jobs", "done")
		}
		return true, nil
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	return true, w.fail(ctx, j, runErr, false)
}

func (w *Worker) fail(ctx context.Context, j Job, runErr error, permanent bool) error {
	status := "pending"
	if permanent || j.Attempts+1 >= j.MaxAttempts {
		status = "failed"
	}
	delay := 15 * (1 << min(j.Attempts, 6))
	msg := runErr.Error()
	if len(msg) > maxErrorLength {
		msg = msg[:maxErrorLength]
	}
	var updated bool
	err := database.WithWorkerTenant(ctx, w.Pool, j.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		tag, err := tx.Exec(ctx, `
UPDATE outbox_jobs
SET status = $4, attempts = attempts + 1, last_error = $5,
    next_attempt_at = now() + make_interval(secs => $6), lease_id = NULL
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`,
			j.TenantID, j.ID, j.lease, status, msg, float64(delay))
		updated = tag.RowsAffected() != 0
		return err
	})
	if err == nil && updated {
		if status == "failed" {
			w.Metrics.Outcome("jobs", "failed")
		} else {
			w.Metrics.Outcome("jobs", "retry")
		}
	}
	return err
}
