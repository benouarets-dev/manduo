package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// reissueInvoice archiviert PDF und XRechnung einer ausgestellten Rechnung mit der aktuellen
// Darstellung neu. Die alten Fassungen bleiben im Belegarchiv.
func reissueInvoice(ctx context.Context, slug, number string) error {
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var tenant uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE slug = $1`, slug).Scan(&tenant); err != nil {
			return fmt.Errorf("tenant %q: %w", slug, err)
		}
		a := database.Actor{TenantID: tenant}
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		id, err := billing.ReissueDocuments(ctx, tx, a, number)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no issued Manduo invoice %q in tenant %q", number, slug)
		}
		if err == nil {
			fmt.Printf("reissued %s (%s)\n", number, id)
		}
		return err
	})
}
