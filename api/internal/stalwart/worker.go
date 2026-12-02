package stalwart

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const syncInterval = 15 * time.Minute

type SyncWorker struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
	Log  *slog.Logger
}

func (w SyncWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	w.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Tick(ctx)
		}
	}
}

const dueSync = `connected AND (last_sync_attempt_at IS NULL OR last_sync_attempt_at <= $1)`

func (w SyncWorker) Tick(ctx context.Context) {
	w.provisionStorage(ctx)
	cutoff := time.Now().Add(-syncInterval)
	var due []uuid.UUID
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT tenant_id FROM stalwart_configs WHERE `+dueSync+
			` ORDER BY last_sync_attempt_at NULLS FIRST, tenant_id`, cutoff)
		if err != nil {
			return err
		}
		due, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		w.Log.Warn("stalwart sync scan failed", "error", err)
		return
	}
	for _, tenant := range due {
		if ctx.Err() != nil {
			return
		}
		runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := database.WithWorkerTenant(runCtx, w.Pool, tenant, func(tx pgx.Tx, a database.Actor) error {
			var id uuid.UUID
			err := tx.QueryRow(runCtx, `SELECT tenant_id FROM stalwart_configs WHERE `+dueSync+
				` AND tenant_id = $2 FOR UPDATE SKIP LOCKED`, cutoff, tenant).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			overview, err := syncDirectory(runCtx, tx, a, w.Box)
			if err == nil && overview.LastError != "" {
				w.Log.Warn("stalwart directory sync failed", "tenant_id", tenant, "error", overview.LastError)
			}
			return err
		})
		cancel()
		if err != nil && ctx.Err() == nil {
			w.Log.Warn("stalwart sync transaction failed", "tenant_id", tenant, "error", err)
		}
	}
}
