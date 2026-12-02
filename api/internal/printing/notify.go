package printing

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Benachrichtigungen an die Verwaltung (Owner, Admin, Vertrieb) über notify_tenant_staff.
func notifyStaff(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, $2, $3, $4, $5)`, tenant, kind, title, body, href)
	return err
}

// offlineAfter: so lange ohne Lebenszeichen gilt ein Gateway als offline.
const offlineAfter = 3 * HeartbeatSeconds * time.Second

// gatewayOnline prüft, ob der Mandant ein verbundenes Gateway hat (Verwaltungskontext).
func gatewayOnline(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (bool, error) {
	var online bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM print_gateways WHERE tenant_id = $1 AND status = 'active' AND last_seen_at > now() - $2::interval)`,
		tenant, fmt.Sprintf("%d seconds", int(offlineAfter.Seconds()))).Scan(&online)
	return online, err
}

// NotifyOfflineGateways meldet Gateways, die seit dem letzten Lebenszeichen nicht gemeldet wurden,
// einmal je Ausfall.
func (w Worker) NotifyOfflineGateways(ctx context.Context) (int, error) {
	var due []struct {
		Tenant, ID uuid.UUID
		Name       string
		LastSeen   time.Time
	}
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT tenant_id, id, name, last_seen_at FROM print_gateways
WHERE status = 'active' AND last_seen_at < now() - $1::interval
  AND (offline_notified_at IS NULL OR offline_notified_at < last_seen_at)
LIMIT 200`, fmt.Sprintf("%d seconds", int(offlineAfter.Seconds())))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item struct {
				Tenant, ID uuid.UUID
				Name       string
				LastSeen   time.Time
			}
			if err := rows.Scan(&item.Tenant, &item.ID, &item.Name, &item.LastSeen); err != nil {
				return err
			}
			due = append(due, item)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	for _, g := range due {
		err := database.WithWorkerTenant(ctx, w.Pool, g.Tenant, func(tx pgx.Tx, a database.Actor) error {
			if _, err := tx.Exec(ctx, `UPDATE print_gateways SET offline_notified_at = now() WHERE tenant_id = $1 AND id = $2`, g.Tenant, g.ID); err != nil {
				return err
			}
			return notifyStaff(ctx, tx, g.Tenant, "print.gateway_offline",
				"Druck-Gateway offline: "+g.Name,
				"Seit "+g.LastSeen.In(berlin()).Format("02.01.2006 15:04")+" Uhr keine Verbindung. Neue Briefe bleiben in der Warteschlange; drucke sie bei Bedarf über „Warteschlange drucken“.",
				"/print?tab=gateways")
		})
		if err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

// lowSupplies liefert die Verbrauchsmaterialien mit höchstens 10 %, sortiert.
func lowSupplies(supplies map[string]int32) []string {
	var out []string
	for name, level := range supplies {
		if level >= 0 && level <= 10 {
			out = append(out, fmt.Sprintf("%s %d %%", name, level))
		}
	}
	sort.Strings(out)
	return out
}

// notifySupplies meldet fast leeres Verbrauchsmaterial einmal; über 20 % wird der Merker gelöst.
func notifySupplies(ctx context.Context, tx pgx.Tx, tenant, gateway uuid.UUID, p GatewayPrinter) error {
	low := lowSupplies(p.Supplies)
	if len(low) == 0 {
		refilled := true
		for _, level := range p.Supplies {
			if level >= 0 && level <= 20 {
				refilled = false
			}
		}
		if refilled {
			_, err := tx.Exec(ctx, `UPDATE print_printers SET low_supply_notified = false
WHERE tenant_id = $1 AND gateway_id = $2 AND printer_id = $3 AND low_supply_notified`, tenant, gateway, p.ID)
			return err
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE print_printers SET low_supply_notified = true
WHERE tenant_id = $1 AND gateway_id = $2 AND printer_id = $3 AND NOT low_supply_notified`, tenant, gateway, p.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	name := p.Name
	if name == "" {
		name = p.ID
	}
	return notifyStaff(ctx, tx, tenant, "print.supplies_low",
		"Verbrauchsmaterial fast leer: "+name,
		"Füllstand: "+strings.Join(low, ", ")+". Bitte rechtzeitig nachfüllen.",
		"/print?tab=gateways")
}
