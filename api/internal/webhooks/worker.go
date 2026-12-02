package webhooks

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/telemetry"
)

const maxAttempts = 6

type Worker struct {
	Pool    *pgxpool.Pool
	Box     *secrets.Box
	Log     *slog.Logger
	Sender  *Sender
	Metrics *telemetry.Worker
}

type queuedDelivery struct {
	tenant, id, lease uuid.UUID
	url, event        string
	secret, body      []byte
	attempts          int
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		worked, err := w.Once(ctx)
		if ctx.Err() != nil {
			return
		}
		w.Metrics.Cycle("webhook", worked, err)
		if err != nil {
			w.Log.Error("webhook worker", "error", err)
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

// Backlog measures due deliveries from active subscriptions without tenant labels.
func Backlog(ctx context.Context, pool *pgxpool.Pool) (count int64, oldestSeconds float64, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL app.webhook_worker = 'on'`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
SELECT count(*), coalesce(extract(epoch FROM now() - min(d.next_attempt_at)), 0)::double precision
FROM webhook_deliveries d
JOIN webhooks h ON h.tenant_id = d.tenant_id AND h.id = d.webhook_id
WHERE d.status = 'pending' AND d.event <> 'test.ping' AND d.next_attempt_at <= now() AND h.active`).
			Scan(&count, &oldestSeconds)
	})
	return
}

func (w *Worker) claim(ctx context.Context) (d queuedDelivery, err error) {
	d.lease = uuid.New()
	err = pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.webhook_worker', 'on', true)`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
WITH next AS (
  SELECT d.tenant_id, d.id, h.url, h.secret_encrypted
  FROM webhook_deliveries d
  JOIN webhooks h ON h.tenant_id = d.tenant_id AND h.id = d.webhook_id
  WHERE d.status = 'pending' AND d.event <> 'test.ping' AND d.next_attempt_at <= now() AND h.active
  ORDER BY d.next_attempt_at, d.id
  LIMIT 1 FOR UPDATE OF d SKIP LOCKED
)
UPDATE webhook_deliveries d SET lease_id = $1, next_attempt_at = now() + interval '45 seconds'
FROM next n WHERE (d.tenant_id, d.id) = (n.tenant_id, n.id)
RETURNING d.tenant_id, d.id, d.event, (d.payload || jsonb_build_object('deliveryId', d.id))::text,
          d.attempts, n.url, n.secret_encrypted`, d.lease).
			Scan(&d.tenant, &d.id, &d.event, &d.body, &d.attempts, &d.url, &d.secret)
	})
	return d, err
}

// Once verarbeitet höchstens eine Zustellung. Die Lease deckt auch einen Prozessabsturz ab.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	d, err := w.claim(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	secret := string(d.secret)
	if w.Box != nil {
		secret, err = w.Box.Open(d.secret, d.tenant.String())
	}
	out := failedSend("Webhook-Geheimnis konnte nicht entschlüsselt werden.")
	if err == nil {
		out = w.Sender.send(ctx, d.url, d.event, secret, d.id, d.body)
	}
	if ctx.Err() != nil {
		// Der Prozess wird beendet. Ein anderer Worker darf nach Ablauf der Lease übernehmen.
		return true, ctx.Err()
	}
	return true, w.finish(ctx, d, out, err != nil)
}

func (w *Worker) finish(ctx context.Context, d queuedDelivery, out sendResult, permanent bool) error {
	status := "pending"
	switch {
	case out.message == nil:
		status = "delivered"
	case permanent || d.attempts+1 >= maxAttempts:
		status = "failed"
	}
	delay := 15 * (1 << d.attempts)
	var updated bool
	err := database.WithWorkerTenant(ctx, w.Pool, d.tenant, func(tx pgx.Tx, _ database.Actor) error {
		tag, err := tx.Exec(ctx, `
UPDATE webhook_deliveries
SET status = $4, attempts = attempts + 1, response_status = $5, error = $6,
    delivered_at = CASE WHEN $4 = 'delivered' THEN now() END,
    next_attempt_at = now() + make_interval(secs => $7), lease_id = NULL
WHERE tenant_id = $1 AND id = $2 AND lease_id = $3`,
			d.tenant, d.id, d.lease, status, out.code, out.message, float64(delay))
		updated = tag.RowsAffected() != 0
		return err
	})
	if err == nil && updated {
		outcome := status
		if status == "pending" {
			outcome = "retry"
		}
		w.Metrics.Outcome("webhook", outcome)
	}
	return err
}
