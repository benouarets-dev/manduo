package stalwart

import (
	"context"
	"errors"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var packageCycles = [...]string{"monthly", "yearly", "one_time"}

func validateTariffArticles(ctx context.Context, tx pgx.Tx, a database.Actor, tariffs map[string]*uuid.UUID) error {
	for cycle, article := range tariffs {
		switch cycle {
		case "monthly", "yearly", "one_time":
		default:
			return customers.ValidationError{"tariffArticleIds": "Ungültiger Abrechnungsrhythmus."}
		}
		if article == nil {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM articles WHERE tenant_id=$1 AND id=$2)`,
			a.TenantID, article).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return customers.ValidationError{"tariffArticleIds": "Ein ausgewählter Artikel ist für diesen Mandanten nicht verfügbar."}
		}
	}
	return nil
}

func lockPackageFamily(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (uuid.UUID, error) {
	var root uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT p.id FROM stalwart_packages p
JOIN stalwart_packages selected ON selected.tenant_id=p.tenant_id AND coalesce(selected.family_id, selected.id)=p.id
WHERE selected.tenant_id=$1 AND selected.id=$2 FOR UPDATE OF p`, a.TenantID, id).Scan(&root)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return root, err
}

func ensureUnbookedPackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, includeFamily bool) error {
	var booked bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM stalwart_packages p WHERE p.tenant_id=$1 AND (p.id=$2 OR ($3 AND p.family_id=$2))
   AND (EXISTS (SELECT 1 FROM customer_stalwart_subscriptions s WHERE s.tenant_id=p.tenant_id AND s.package_id=p.id)
     OR EXISTS (SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=p.tenant_id AND o.package_id=p.id))
)`, a.TenantID, id, includeFamily).Scan(&booked)
	if err != nil {
		return err
	}
	if booked {
		return customers.ValidationError{"tariffArticleIds": "Ein Tarif mit Buchungen oder Anfragen kann nicht entfernt werden."}
	}
	return nil
}

// Each tariff keeps its own package ID so existing orders and billing schedules retain their references.
func savePackageTariffs(ctx context.Context, tx pgx.Tx, a database.Actor, root uuid.UUID, in PackageInput) error {
	type tariff struct {
		id      uuid.UUID
		cycle   string
		article *uuid.UUID
	}
	rows, err := tx.Query(ctx, `
SELECT id,billing_cycle,article_id FROM stalwart_packages
WHERE tenant_id=$1 AND (id=$2 OR family_id=$2) ORDER BY id FOR UPDATE`, a.TenantID, root)
	if err != nil {
		return err
	}
	existing, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t tariff, err error) {
		err = row.Scan(&t.id, &t.cycle, &t.article)
		return
	})
	if err != nil {
		return err
	}
	byCycle := make(map[string]tariff, len(existing))
	for _, tariff := range existing {
		byCycle[tariff.cycle] = tariff
	}
	for _, cycle := range packageCycles {
		tariff, exists := byCycle[cycle]
		article := in.TariffArticleIDs[cycle]
		if exists && article == nil && (tariff.id != root || tariff.article != nil) {
			if err := ensureUnbookedPackage(ctx, tx, a, tariff.id, false); err != nil {
				return err
			}
			if tariff.id != root {
				if _, err := tx.Exec(ctx, `DELETE FROM stalwart_packages WHERE tenant_id=$1 AND id=$2`, a.TenantID, tariff.id); err != nil {
					return err
				}
				continue
			}
		}
		variant := in
		variant.ArticleID, variant.BillingCycle = article, cycle
		if exists {
			if _, err := updatePackageRow(ctx, tx, a, tariff.id, variant); err != nil {
				return err
			}
		} else if article != nil {
			if _, err := insertPackage(ctx, tx, a, variant, &root); err != nil {
				return err
			}
		}
	}
	return nil
}
