package blobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

const (
	migrateBatch    = 20
	migrateInterval = 5 * time.Minute
	sweepInterval   = 24 * time.Hour
	// orphanAge schützt Objekte, deren Transaktion noch läuft oder gerade erst bestätigt wurde.
	orphanAge = 24 * time.Hour
)

// Worker zieht Inhalte aus PostgreSQL in den Objektspeicher um und löscht Objekte, auf die keine
// Zeile mehr zeigt (gelöschte Belege, geleerter Testbereich, ersetzter Mandant).
type Worker struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
}

func (w Worker) Run(ctx context.Context) {
	if Current() == nil {
		return
	}
	migrate := time.NewTicker(migrateInterval)
	defer migrate.Stop()
	sweep := time.NewTicker(sweepInterval)
	defer sweep.Stop()
	w.Migrate(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-migrate.C:
			w.Migrate(ctx)
		case <-sweep.C:
			w.Sweep(ctx)
		}
	}
}

func (w Worker) tenants(ctx context.Context) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM tenants ORDER BY id`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	return out, err
}

// Migrate zieht alle Inhalte, die noch in PostgreSQL liegen, in den Objektspeicher um.
func (w Worker) Migrate(ctx context.Context) {
	s := Current()
	if s == nil {
		return
	}
	tenants, err := w.tenants(ctx)
	if err != nil {
		w.Log.Warn("blob migration: tenants", "error", err)
		return
	}
	for _, tenant := range tenants {
		for _, c := range Columns {
			for ctx.Err() == nil {
				seen, moved, err := w.migrateBatch(ctx, s, tenant, c)
				if err != nil {
					w.Log.Warn("blob migration failed", "tenant", tenant, "kind", c.Kind, "error", err)
					break
				}
				if seen < migrateBatch || moved == 0 {
					break
				}
			}
		}
	}
}

// migrateBatch zieht einen Stapel um; seen zählt die gefundenen, moved die umgezogenen Zeilen.
func (w Worker) migrateBatch(ctx context.Context, s Store, tenant uuid.UUID, c Column) (seen, moved int, err error) {
	err = database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		type row struct {
			ctid string
			data []byte
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT ctid::text, %s FROM %s WHERE tenant_id = $1 AND %s IS NOT NULL AND %s IS NULL LIMIT %d`,
			pgx.Identifier{c.Data}.Sanitize(), pgx.Identifier{c.Table}.Sanitize(), pgx.Identifier{c.Data}.Sanitize(),
			pgx.Identifier{c.Key}.Sanitize(), migrateBatch), tenant)
		if err != nil {
			return err
		}
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var it row
			return it, r.Scan(&it.ctid, &it.data)
		})
		if err != nil {
			return err
		}
		seen = len(items)
		for _, it := range items {
			key := NewKey(tenant, c.Kind, it.data)
			if err := s.Put(ctx, key, it.data, ""); err != nil {
				return err
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT app_offload_blob($1, $2::tid, $3)`, c.Kind, it.ctid, key).Scan(&ok); err != nil {
				return err
			}
			if ok {
				moved++
			}
		}
		return nil
	})
	return seen, moved, err
}

// Sweep löscht Objekte, die älter als einen Tag sind und auf die keine Zeile mehr zeigt.
func (w Worker) Sweep(ctx context.Context) {
	s := Current()
	if s == nil {
		return
	}
	cutoff := time.Now().Add(-orphanAge)
	deleted := 0
	err := s.List(ctx, "", func(o Object) error {
		if o.LastModified.After(cutoff) {
			return nil
		}
		tenant, kind, ok := ParseKey(o.Key)
		c, known := ColumnOf(kind)
		if !ok || !known {
			return nil
		}
		used := true
		err := database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
			return tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE tenant_id = $1 AND %s = $2)`,
				pgx.Identifier{c.Table}.Sanitize(), pgx.Identifier{c.Key}.Sanitize()), tenant, o.Key).Scan(&used)
		})
		if err != nil && !errors.Is(err, database.ErrNoAccess) {
			return err
		}
		if used {
			return nil
		}
		if err := s.Delete(ctx, o.Key); err != nil {
			return err
		}
		deleted++
		return nil
	})
	if err != nil {
		w.Log.Warn("blob sweep failed", "error", err)
	}
	if deleted > 0 {
		w.Log.Info("blob sweep", "deleted", deleted)
	}
}
