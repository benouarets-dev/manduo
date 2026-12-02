package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/config"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/jobs"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
)

// opngwIssuer liefert den geprüften Aussteller des opngw-Verzeichnisses aus OIDC_ISSUER.
func opngwIssuer() (string, error) {
	issuer := os.Getenv("OIDC_ISSUER")
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "localhost" && os.Getenv("MANDUO_ENV") == "development")) {
		return "", errors.New("OIDC_ISSUER must be the exact HTTPS issuer or the local development issuer")
	}
	return issuer, nil
}

// linkOrganization bindet einen Mandanten an die geprüfte ID aus dem opngw-Verzeichnis.
func linkOrganization(ctx context.Context, slug, organization string) error {
	issuer, err := opngwIssuer()
	if err != nil {
		return err
	}
	id, err := uuid.Parse(organization)
	if err != nil || id == uuid.Nil {
		return errors.New("organization must be a nonzero UUID")
	}
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	tag, err := conn.Exec(ctx, `
UPDATE tenants SET opngw_issuer = $1, opngw_organization_id = $2
WHERE slug = $3 AND (opngw_organization_id IS NULL OR (opngw_issuer = $1 AND opngw_organization_id = $2))`,
		issuer, id, slug)
	if err == nil && tag.RowsAffected() != 1 {
		return errors.New("Manduo tenant missing or already linked to a different organization")
	}
	return err
}

// addOwner macht die Person mit der Kennung subject (sub) aus dem opngw-Verzeichnis zur
// Inhaberin des Mandanten. Ein unbekanntes Konto wird mit der E-Mail-Adresse angelegt; die
// Person ändert Namen und Angaben danach selbst. Damit hat ein mit create-tenant angelegter
// Mandant seine erste Person, ohne dass sie sich selbst registriert.
func addOwner(ctx context.Context, slug, subject, email string) error {
	issuer, err := opngwIssuer()
	if err != nil {
		return err
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	subject = strings.TrimSpace(subject)
	email = strings.TrimSpace(email)
	if _, err := uuid.Parse(subject); err != nil {
		return errors.New("subject must be the person's id from the opngw directory (a UUID)")
	}
	if !strings.Contains(email, "@") {
		return errors.New("email must be an e-mail address")
	}
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var tenantID, userID uuid.UUID
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE slug = $1`, slug).Scan(&tenantID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errors.New("Manduo tenant missing")
			}
			return err
		}
		err := tx.QueryRow(ctx, `SELECT user_id FROM identities WHERE issuer = $1 AND subject = $2`,
			issuer, subject).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, display_name) VALUES ($1, $1) RETURNING id`,
				email).Scan(&userID); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `INSERT INTO identities (issuer, subject, user_id) VALUES ($1, $2, $3)`,
				issuer, subject, userID)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'owner')
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = 'owner'`, tenantID, userID)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("tenant=%s user=%s role=owner\n", tenantID, userID)
	return nil
}

// createTenant legt einen neuen Manduo-Mandanten an und reiht in derselben Transaktion
// das Anlegen der zugehörigen Organization im opngw-Nutzerverzeichnis in die Outbox ein.
func createTenant(ctx context.Context, slug, name string) error {
	slug = strings.ToLower(strings.TrimSpace(slug))
	name = strings.TrimSpace(name)
	if slug == "" || name == "" {
		return errors.New("slug and name are required")
	}
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var tenantID, jobID uuid.UUID
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
INSERT INTO tenants (slug, name)
VALUES ($1, $2)
RETURNING id`, slug, name).Scan(&tenantID); err != nil {
			return err
		}
		if err := database.Enter(ctx, tx, database.Actor{TenantID: tenantID}); err != nil {
			return err
		}
		var err error
		jobID, err = opngw.EnqueueOrganizationSync(ctx, tx, database.Actor{TenantID: tenantID})
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("tenant=%s slug=%s job=%s\n", tenantID, slug, jobID)
	return drainOrganizationSyncIfConfigured(ctx)
}

// syncOrganizations reiht alle unverknüpften (oder mit --all alle) Mandanten in die Outbox ein.
// Ist die opngw Management-API konfiguriert, werden die fälligen Jobs direkt ausgeführt;
// vorübergehende Fehler bleiben zur Wiederholung durch manduo worker in outbox_jobs.
func syncOrganizations(ctx context.Context, all bool) error {
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	query := `SELECT id, slug FROM tenants WHERE opngw_organization_id IS NULL AND sandbox_of IS NULL ORDER BY created_at, id`
	if all {
		query = `SELECT id, slug FROM tenants WHERE sandbox_of IS NULL ORDER BY created_at, id`
	}
	rows, err := conn.Query(ctx, query)
	if err != nil {
		return err
	}
	type target struct {
		id   uuid.UUID
		slug string
	}
	targets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t target, err error) {
		err = row.Scan(&t.id, &t.slug)
		return t, err
	})
	if err != nil {
		return err
	}
	for _, t := range targets {
		var jobID uuid.UUID
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if err := database.Enter(ctx, tx, database.Actor{TenantID: t.id}); err != nil {
				return err
			}
			var err error
			jobID, err = opngw.EnqueueOrganizationSync(ctx, tx, database.Actor{TenantID: t.id})
			return err
		})
		if err != nil {
			return fmt.Errorf("enqueue %s: %w", t.slug, err)
		}
		fmt.Printf("queued tenant=%s slug=%s job=%s\n", t.id, t.slug, jobID)
	}
	if len(targets) == 0 {
		fmt.Println("all tenants already linked")
		return nil
	}
	return drainOrganizationSyncIfConfigured(ctx)
}

func drainOrganizationSyncIfConfigured(ctx context.Context) error {
	mgmt, err := config.LoadOpngwManagement()
	if err != nil {
		return err
	}
	if mgmt == nil {
		return nil
	}
	appURL := os.Getenv("MANDUO_DATABASE_URL")
	if appURL == "" {
		return nil
	}
	pool, err := database.Open(ctx, appURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	client, err := opngw.NewClient(mgmt.ControlURL, mgmt.TenantID, mgmt.RealmID, mgmt.Token, mgmt.CAFile)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	w := jobs.Worker{
		Pool: pool,
		Log:  log,
	}
	w.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, mgmt.OIDCIssuer, log))
	for {
		worked, err := w.Once(ctx)
		if err != nil {
			return err
		}
		if !worked {
			return nil
		}
	}
}
