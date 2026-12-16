package automations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/telemetry"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

// leaseTime hält einen beanspruchten Lauf; danach darf ein anderer Worker übernehmen.
const leaseTime = 2 * time.Minute

// Worker arbeitet Läufe ab und startet fällige Zeitpläne.
type Worker struct {
	Pool    *pgxpool.Pool
	Service *Service
	Log     *slog.Logger
	Metrics *telemetry.Worker
}

type pgStore struct{ w *Worker }

type jobMeta struct {
	tenant, run, flow, lease, owner uuid.UUID
	depth                           int
}

func meta(job *flows.Job) jobMeta { return job.Env.Meta["manduo"].(jobMeta) }

// actor baut die Rechte der Person, die den Flow gespeichert hat. Hat sie den Mandanten
// verlassen, scheitert der Lauf.
func actor(ctx context.Context, tx pgx.Tx, tenant, owner uuid.UUID) (database.Actor, error) {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, owner.String()); err != nil {
		return database.Actor{}, err
	}
	var role identity.Role
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenant, owner).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return database.Actor{}, errors.New("Die Person, die den Flow gespeichert hat, gehört nicht mehr zum Mandanten.")
	}
	if err != nil {
		return database.Actor{}, err
	}
	return database.Actor{UserID: owner, TenantID: tenant, Role: role, BillingRead: role.CanSeeInvoices()}, nil
}

func (p *pgStore) Claim(ctx context.Context, _ time.Time) (*flows.Job, error) {
	w := p.w
	lease := uuid.New()
	var (
		tenant, runID, flowID uuid.UUID
		def, input, state     []byte
		depth                 int
	)
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.automation_worker', 'on', true)`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
WITH next AS (
  SELECT tenant_id, id FROM automation_runs
  WHERE status IN ('pending', 'running', 'waiting') AND next_attempt_at <= now()
  ORDER BY next_attempt_at, id
  LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE automation_runs r SET lease_id = $1, next_attempt_at = now() + make_interval(secs => $2)
FROM next n WHERE (r.tenant_id, r.id) = (n.tenant_id, n.id)
RETURNING r.tenant_id, r.id, r.flow_id, r.definition, r.input, r.state, r.depth`, lease, leaseTime.Seconds()).
			Scan(&tenant, &runID, &flowID, &def, &input, &state, &depth)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, flows.ErrNoWork
	}
	if err != nil {
		return nil, err
	}
	job := &flows.Job{RunID: runID.String(), Lease: lease.String()}
	if err := json.Unmarshal(def, &job.Flow); err != nil {
		return nil, p.fail(ctx, tenant, runID, lease, "Definition ist beschädigt.")
	}
	job.Flow.ID = flowID.String()
	var payload map[string]any
	_ = json.Unmarshal(input, &payload)

	err = database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		var owner uuid.UUID
		var sealed []byte
		if err := tx.QueryRow(ctx, `SELECT owner_id, secret_encrypted FROM automation_flows WHERE tenant_id = $1 AND id = $2`,
			tenant, flowID).Scan(&owner, &sealed); err != nil {
			return err
		}
		secret, err := w.Service.secret(database.Actor{TenantID: tenant}, sealed)
		if err != nil {
			return err
		}
		job.Env = flows.Env{RunID: runID.String(), FlowID: flowID.String(), Secret: secret,
			Meta: map[string]any{"manduo": jobMeta{tenant: tenant, run: runID, flow: flowID, lease: lease, owner: owner, depth: depth}}}
		if len(state) > 0 {
			return json.Unmarshal(state, &job.State)
		}
		// Erster Schritt: Ereignisdaten anreichern, Filter prüfen und den Start speichern.
		a, err := actor(ctx, tx, tenant, owner)
		if err != nil {
			job.State = w.Service.Engine.Start(flows.Flow{Trigger: flows.Trigger{Type: flows.TriggerManual}}, payload, job.Env)
			job.State.Status, job.State.Error = flows.StatusFailed, err.Error()
			now := time.Now().UTC()
			job.State.EndedAt = &now
		} else {
			if kind, _ := payload["objectType"].(string); kind != "" {
				if id, err := uuid.Parse(fmt.Sprint(payload["objectId"])); err == nil {
					sp, err := tx.Begin(ctx)
					if err != nil {
						return err
					}
					if obj, err := LoadObject(ctx, sp, a, kind, id); err == nil {
						payload["object"] = obj
						_ = sp.Commit(ctx)
					} else {
						_ = sp.Rollback(ctx)
					}
				}
			}
			job.State = w.Service.Engine.Start(job.Flow, payload, job.Env)
		}
		return save(ctx, tx, tenant, runID, lease, job.State, true)
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

func (p *pgStore) fail(ctx context.Context, tenant, run, lease uuid.UUID, msg string) error {
	return database.WithWorkerTenant(ctx, p.w.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(ctx, `UPDATE automation_runs SET status = 'failed', error = $4, finished_at = now(), lease_id = NULL
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`, tenant, run, lease, msg)
		return err
	})
}

var errLeaseLost = errors.New("automation run lease lost")

// save schreibt den Zustand. Laufende Läufe behalten ihre Lease; wartende werden zum
// Wartezeitpunkt wieder fällig.
func save(ctx context.Context, tx pgx.Tx, tenant, run, lease uuid.UUID, st flows.State, start bool) error {
	next := time.Now().Add(leaseTime)
	if st.Status == flows.StatusWaiting && st.WaitUntil != nil {
		next = *st.WaitUntil
	}
	var errMsg *string
	if st.Error != "" {
		errMsg = &st.Error
	}
	tag, err := tx.Exec(ctx, `
UPDATE automation_runs SET status = $4, state = $5, error = $6, next_attempt_at = $7,
  started_at = CASE WHEN $8 THEN coalesce(started_at, now()) ELSE started_at END,
  finished_at = CASE WHEN $4 IN ('succeeded', 'failed', 'skipped', 'cancelled') THEN now() END,
  lease_id = CASE WHEN $4 IN ('succeeded', 'failed', 'skipped', 'cancelled') THEN NULL ELSE lease_id END
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`,
		tenant, run, lease, string(st.Status), st, errMsg, next, start)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errLeaseLost
	}
	return nil
}

func (p *pgStore) Execute(ctx context.Context, job *flows.Job, fn func(context.Context) (flows.State, error)) error {
	m := meta(job)
	return database.WithWorkerTenant(ctx, p.w.Pool, m.tenant, func(tx pgx.Tx, _ database.Actor) error {
		var current string
		err := tx.QueryRow(ctx, `SELECT status FROM automation_runs WHERE tenant_id = $1 AND id = $2 AND lease_id = $3 FOR UPDATE`,
			m.tenant, m.run, m.lease).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLeaseLost
		}
		if err != nil {
			return err
		}
		if current == "cancelled" {
			return errLeaseLost
		}
		a, err := actor(ctx, tx, m.tenant, m.owner)
		if err != nil {
			st := job.State
			p.w.Service.Engine.Cancel(&st)
			st.Status, st.Error = flows.StatusFailed, err.Error()
			job.State = st
			return save(ctx, tx, m.tenant, m.run, m.lease, st, false)
		}
		// Ereignisse aus diesem Lauf lösen weitere Flows nur begrenzt und nie sich selbst aus.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.automation_depth', $1, true), set_config('app.automation_flow_id', $2, true)`,
			strconv.Itoa(m.depth), m.flow.String()); err != nil {
			return err
		}
		st, err := fn(withTx(ctx, tx, a))
		if err != nil {
			return err
		}
		return save(ctx, tx, m.tenant, m.run, m.lease, st, false)
	})
}

func (p *pgStore) Release(ctx context.Context, job *flows.Job) error {
	m := meta(job)
	return database.WithWorkerTenant(ctx, p.w.Pool, m.tenant, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(ctx, `
UPDATE automation_runs SET lease_id = NULL,
  next_attempt_at = CASE WHEN status = 'running' THEN now() ELSE next_attempt_at END
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`, m.tenant, m.run, m.lease)
		return err
	})
}

// Once bearbeitet höchstens einen Lauf.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	r := flows.Runner{Engine: w.Service.Engine, Store: &pgStore{w}}
	worked, err := r.Once(ctx)
	if errors.Is(err, errLeaseLost) {
		return worked, nil
	}
	return worked, err
}

// Schedule startet fällige Zeitpläne und liefert die Anzahl gestarteter Läufe.
func (w *Worker) Schedule(ctx context.Context) (int, error) {
	type due struct {
		tenant, id uuid.UUID
		def        flows.Flow
		at         time.Time
	}
	var list []due
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.automation_worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT tenant_id, id, definition, next_run_at FROM automation_flows
WHERE active AND trigger_type = 'schedule' AND next_run_at <= now()
ORDER BY next_run_at LIMIT 100`)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d due, err error) {
			err = row.Scan(&d.tenant, &d.id, &d.def, &d.at)
			return d, err
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	started := 0
	for _, d := range list {
		next := w.Service.nextRun(d.def, time.Now())
		err := database.WithWorkerTenant(ctx, w.Pool, d.tenant, func(tx pgx.Tx, _ database.Actor) error {
			tag, err := tx.Exec(ctx, `UPDATE automation_flows SET next_run_at = $4
WHERE tenant_id = $1 AND id = $2 AND active AND next_run_at = $3`, d.tenant, d.id, d.at, next)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			_, err = enqueue(ctx, tx, d.tenant, d.id, "schedule", map[string]any{
				"event": "schedule", "scheduledAt": d.at.UTC().Format(time.RFC3339),
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			})
			if err == nil {
				started++
			}
			return err
		})
		if err != nil {
			return started, err
		}
	}
	return started, nil
}

// Run arbeitet, bis ctx endet.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	lastSchedule := time.Time{}
	for ctx.Err() == nil {
		if time.Since(lastSchedule) >= 20*time.Second {
			if _, err := w.Schedule(ctx); err != nil && ctx.Err() == nil {
				w.Log.Error("automation scheduler", "error", err)
			}
			lastSchedule = time.Now()
		}
		worked, err := w.Once(ctx)
		if ctx.Err() != nil {
			return
		}
		w.Metrics.Cycle("automation", worked, err)
		if err != nil {
			w.Log.Error("automation worker", "error", err)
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
