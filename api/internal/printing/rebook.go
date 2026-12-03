package printing

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

const rebookNote = "Gateway seit 5 Minuten nicht erreichbar – umgebucht"

// rebookLost stellt Aufträge von Gateways ohne Lebenszeichen seit RebookAfter zurück in die
// Warteschlange, damit ein anderes Gateway übernimmt. Die Fehlversuche zählen nicht hoch (der
// Auftrag ist nicht schuld); die Verwaltung erfährt es einmal je Gateway.
func rebookLost(ctx context.Context, tx pgx.Tx, a database.Actor) (int, error) {
	rows, err := tx.Query(ctx, `
WITH lost AS (
  SELECT j.id, j.gateway_id, coalesce(j.printer_id, '') AS printer_id
  FROM print_jobs j JOIN print_gateways g ON g.tenant_id = j.tenant_id AND g.id = j.gateway_id
  WHERE j.tenant_id = $1 AND j.status = 'printing' AND g.last_seen_at < now() - $2::interval
  FOR UPDATE OF j SKIP LOCKED
)
UPDATE print_jobs j SET status = 'queued', gateway_id = NULL, printer_id = NULL, assigned_at = NULL, status_note = $3
FROM lost WHERE j.tenant_id = $1 AND j.id = lost.id
RETURNING j.id, lost.gateway_id, lost.printer_id`, a.TenantID, fmt.Sprintf("%d seconds", int(RebookAfter.Seconds())), rebookNote)
	if err != nil {
		return 0, err
	}
	type lostJob struct {
		id, gateway uuid.UUID
		printer     string
	}
	lost, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l lostJob, err error) {
		err = row.Scan(&l.id, &l.gateway, &l.printer)
		return l, err
	})
	if err != nil || len(lost) == 0 {
		return 0, err
	}
	perGateway := map[uuid.UUID]int{}
	for _, l := range lost {
		if _, err := tx.Exec(ctx, `
INSERT INTO print_job_attempts (tenant_id, job_id, gateway_id, printer_id, result, note) VALUES ($1, $2, $3, $4, 'rebooked', $5)`,
			a.TenantID, l.id, l.gateway, l.printer, rebookNote); err != nil {
			return 0, err
		}
		if err := addEvent(ctx, tx, a, l.id, JobQueued, "gateway", rebookNote, uuid.Nil); err != nil {
			return 0, err
		}
		perGateway[l.gateway]++
	}
	for gateway, n := range perGateway {
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM print_gateways WHERE tenant_id = $1 AND id = $2`, a.TenantID, gateway).Scan(&name); err != nil {
			return 0, err
		}
		body := fmt.Sprintf("%d Aufträge wurden umgebucht und gehen an ein anderes Gateway. Doppeldruck ist möglich, die Trennseite macht ihn sichtbar.", n)
		if n == 1 {
			body = "Ein Auftrag wurde umgebucht und geht an ein anderes Gateway. Doppeldruck ist möglich, die Trennseite macht ihn sichtbar."
		}
		if err := notifyStaff(ctx, tx, a.TenantID, "print.jobs_rebooked", "Druck-Gateway ausgefallen: "+name, body, "/print?tab=gateways"); err != nil {
			return 0, err
		}
	}
	return len(lost), nil
}

// RebookTenant bucht die Aufträge ausgefallener Gateways eines Mandanten um. Verbundene Gateways
// rufen das bei jedem Takt auf und übernehmen danach sofort.
func RebookTenant(ctx context.Context, pool *pgxpool.Pool, tenant uuid.UUID) (int, error) {
	var n int
	err := database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) (err error) {
		n, err = rebookLost(ctx, tx, a)
		return err
	})
	return n, err
}

// RebookLostJobs bucht mandantenübergreifend um, auch wenn gerade kein Gateway verbunden ist
// (dann warten die Aufträge sichtbar in der Warteschlange statt „wird gedruckt“).
func (w Worker) RebookLostJobs(ctx context.Context) (int, error) {
	var tenants []uuid.UUID
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT DISTINCT j.tenant_id FROM print_jobs j JOIN print_gateways g ON g.tenant_id = j.tenant_id AND g.id = j.gateway_id
WHERE j.status = 'printing' AND g.last_seen_at < now() - $1::interval LIMIT 200`, fmt.Sprintf("%d seconds", int(RebookAfter.Seconds())))
		if err != nil {
			return err
		}
		tenants, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	for _, tenant := range tenants {
		n, err := RebookTenant(ctx, w.Pool, tenant)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
