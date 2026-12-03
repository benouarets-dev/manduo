package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/transfer"
)

func ownerConn(ctx context.Context) (*pgx.Conn, error) {
	// Dateien im Bucket wandern mit ins Archiv bzw. aus ihm in den Bucket.
	if err := useObjectStorage(); err != nil {
		return nil, err
	}
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	return pgx.Connect(ctx, dsn)
}

// exportTenant schreibt den Mandanten samt Testbereich in ein Archiv für import-tenant.
func exportTenant(ctx context.Context, slug, path string) error {
	conn, err := ownerConn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	m, err := transfer.Export(ctx, conn, slug, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	report("exported", m)
	return nil
}

// importTenant spielt ein Archiv in eine migrierte Instanz ein, in der der Mandant noch fehlt.
func importTenant(ctx context.Context, path string) error {
	conn, err := ownerConn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	m, err := transfer.Import(ctx, conn, f)
	if err != nil {
		return err
	}
	report("imported", m)
	return nil
}

func report(verb string, m transfer.Manifest) {
	var rows int64
	for _, t := range m.Tables {
		rows += t.Rows
	}
	for _, t := range m.Tenants {
		fmt.Printf("%s tenant %s (%s)\n", verb, t.Slug, t.ID)
	}
	fmt.Printf("%d tables, %d rows, schema version %d\n", len(m.Tables), rows, m.SchemaVersion)
}
