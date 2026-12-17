// Package database verbindet mit PostgreSQL und setzt den Mandantenkontext.
package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/benouarets-dev/manduo/api/internal/identity"
)

//go:embed migrations/*.sql
var migrations embed.FS

var (
	ErrUnknownUser = errors.New("unknown user")
	ErrNoAccess    = errors.New("no access to tenant")
)

// Actor ist ein Nutzer mit geprüftem Zugang: Mitarbeiter des Mandanten oder,
// mit gesetzter CustomerID, Ansprechpartner eines Endkunden.
type Actor struct {
	UserID      uuid.UUID
	TenantID    uuid.UUID
	Role        identity.Role
	BillingRead bool

	CustomerID  uuid.UUID
	ContactID   uuid.UUID
	ContactRole identity.ContactRole
	// Approver darf Vorgänge freigeben; Admins dürfen es immer.
	Approver bool
	// SandboxOf ist im Testbereich der echte Mandant.
	SandboxOf uuid.UUID
}

func (a Actor) IsPortal() bool { return a.CustomerID != uuid.Nil }

func (a Actor) IsSandbox() bool { return a.SandboxOf != uuid.Nil }

// Home ist der echte Mandant, auch im Testbereich.
func (a Actor) Home() uuid.UUID {
	if a.IsSandbox() {
		return a.SandboxOf
	}
	return a.TenantID
}

// Migrate benötigt die Eigentümerrolle, nicht die Anwendungsrolle.
func Migrate(ctx context.Context, url string) error {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer db.Close()
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, dir)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

// Open lehnt Rollen ab, für die Row-Level Security nicht gilt.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	var bypass bool
	err = pool.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass)
	if err == nil && bypass {
		err = errors.New("database role must not bypass row-level security")
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// ResolveUser sucht den Nutzer zur Identität und macht ihn zum Nutzer der Transaktion.
func ResolveUser(ctx context.Context, tx pgx.Tx, p identity.Principal) (uuid.UUID, error) {
	var id uuid.UUID
	if _, err := tx.Exec(ctx, `SELECT set_config('app.issuer', $1, true), set_config('app.subject', $2, true)`, p.Issuer, p.Subject); err != nil {
		return id, err
	}
	err := tx.QueryRow(ctx, `SELECT user_id FROM identities WHERE issuer = $1 AND subject = $2`, p.Issuer, p.Subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, ErrUnknownUser
	} else if err != nil {
		return id, err
	}
	return id, setUser(ctx, tx, id)
}

func setUser(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, id.String())
	return err
}

// NewUser vergibt die ID eines Nutzers, den InsertUser anlegt.
func NewUser(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return id, err
	}
	return id, setUser(ctx, tx, id)
}

// InsertUser legt den Nutzer mit den Angaben des Kontakts an.
func InsertUser(ctx context.Context, tx pgx.Tx, p identity.Principal, id, contact uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO users (id, email, display_name) SELECT $1, email, first_name || ' ' || last_name FROM contacts WHERE tenant_id = app_tenant_id() AND id = $2`, id, contact)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO identities (issuer, subject, user_id) VALUES ($1, $2, $3)`, p.Issuer, p.Subject, id)
	return err
}

// Enter begrenzt die Transaktion auf den Mandanten und im Portal auf den Kunden.
func Enter(ctx context.Context, tx pgx.Tx, a Actor) error {
	customer := ""
	if a.IsPortal() {
		customer = a.CustomerID.String()
	}
	_, err := tx.Exec(ctx, `SELECT set_config('app.customer_id', $1, true), set_config('app.tenant_id', $2, true)`, customer, a.TenantID.String())
	return err
}

// CheckOrganization prüft die opngw-Zuordnung nach Enter in derselben Transaktion.
func CheckOrganization(ctx context.Context, tx pgx.Tx, p identity.Principal, tenant uuid.UUID) error {
	if p.Issuer == "dev" {
		return nil
	}
	var issuer string
	var organization uuid.NullUUID
	err := tx.QueryRow(ctx, `SELECT coalesce(opngw_issuer, ''), opngw_organization_id FROM tenants WHERE id = $1`, tenant).
		Scan(&issuer, &organization)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoAccess
	}
	if err != nil {
		return err
	}
	if !organization.Valid && p.Organization == uuid.Nil ||
		organization.Valid && p.Issuer == issuer && p.Organization == organization.UUID {
		return nil
	}
	return ErrNoAccess
}

// OrganizationTenant löst den Mandanten aus dem signierten Organisationskontext auf.
func OrganizationTenant(ctx context.Context, pool *pgxpool.Pool, p identity.Principal) (tenant uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.opngw_issuer', $1, true), set_config('app.opngw_organization', $2, true)`,
			p.Issuer, p.Organization.String()); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT id FROM tenants WHERE opngw_issuer = $1 AND opngw_organization_id = $2`,
			p.Issuer, p.Organization).Scan(&tenant)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoAccess
	}
	return tenant, err
}

// WithTenant führt fn in einer Transaktion aus, die nur Daten des Mandanten sieht.
func WithTenant(ctx context.Context, pool *pgxpool.Pool, p identity.Principal, tenant uuid.UUID, fn func(pgx.Tx, Actor) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		a, err := EnterMember(ctx, tx, p, tenant)
		if err != nil {
			return err
		}
		return fn(tx, a)
	})
}

// EnterMember resolves a staff identity and establishes its tenant in an existing transaction.
func EnterMember(ctx context.Context, tx pgx.Tx, p identity.Principal, tenant uuid.UUID) (Actor, error) {
	user, err := ResolveUser(ctx, tx, p)
	if err != nil {
		return Actor{}, err
	}
	a := Actor{UserID: user, TenantID: tenant}
	err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenant, user).Scan(&a.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Actor{}, ErrNoAccess
	} else if err != nil {
		return Actor{}, err
	}
	if err := Enter(ctx, tx, a); err != nil {
		return Actor{}, err
	}
	if err := CheckOrganization(ctx, tx, p, tenant); err != nil {
		return Actor{}, err
	}
	if p.Sandbox {
		if err := enterSandbox(ctx, tx, &a); err != nil {
			return Actor{}, err
		}
	}
	return a, nil
}

// enterSandbox wechselt nach den Prüfungen am echten Mandanten in dessen Testbereich.
func enterSandbox(ctx context.Context, tx pgx.Tx, a *Actor) error {
	var sandbox uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT app_enter_sandbox()`).Scan(&sandbox); err != nil {
		return err
	}
	a.SandboxOf, a.TenantID = a.TenantID, sandbox
	return Enter(ctx, tx, *a)
}

// ResetSandbox leert den Testbereich, in dem die Transaktion läuft.
func ResetSandbox(ctx context.Context, tx pgx.Tx) (deleted int64, err error) {
	err = tx.QueryRow(ctx, `SELECT app_reset_sandbox()`).Scan(&deleted)
	return deleted, err
}

// WithWorkerTenant führt fn für Hintergrundjobs strikt im RLS-Kontext genau eines Mandanten aus.
func WithWorkerTenant(ctx context.Context, pool *pgxpool.Pool, tenant uuid.UUID, fn func(pgx.Tx, Actor) error) error {
	if tenant == uuid.Nil {
		return ErrNoAccess
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		a := Actor{TenantID: tenant}
		if err := Enter(ctx, tx, a); err != nil {
			return err
		}
		return fn(tx, a)
	})
}

// WithPortal führt fn in einer Transaktion aus, die nur Daten eines Endkunden sieht.
func WithPortal(ctx context.Context, pool *pgxpool.Pool, p identity.Principal, tenant, customer uuid.UUID, fn func(pgx.Tx, Actor) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		user, err := ResolveUser(ctx, tx, p)
		if err != nil {
			return err
		}
		a := Actor{UserID: user, TenantID: tenant, CustomerID: customer}
		err = tx.QueryRow(ctx, `SELECT id, role, approver FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND user_id = $3 AND status = 'active'`,
			tenant, customer, user).Scan(&a.ContactID, &a.ContactRole, &a.Approver)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoAccess
		} else if err != nil {
			return err
		}
		if err := Enter(ctx, tx, a); err != nil {
			return err
		}
		if err := CheckOrganization(ctx, tx, p, tenant); err != nil {
			return err
		}
		var closed bool
		if err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL OR (source = 'manduo' AND app_managed()) FROM customers WHERE id = $1`, customer).Scan(&closed); err != nil {
			return err
		}
		if closed {
			return ErrNoAccess
		}
		return fn(tx, a)
	})
}

// Tenant liefert die öffentlichen Angaben zu einem Portal.
func Tenant(ctx context.Context, pool *pgxpool.Pool, slug string) (id uuid.UUID, name string, org *uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.slug', $1, true)`, slug); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT id, name, opngw_organization_id FROM tenants WHERE slug = $1`, slug).
			Scan(&id, &name, &org)
	})
	return id, name, org, err
}

// PortalAccent liefert die Akzentfarbe eines Mandanten für sein Kundenportal ("" ohne Branding).
func PortalAccent(ctx context.Context, pool *pgxpool.Pool, slug string) (accent string, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.slug', $1, true)`, slug); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT coalesce(brand_accent, '') FROM tenants WHERE slug = $1`, slug).Scan(&accent)
	})
	return accent, err
}

// Audit schreibt in derselben Transaktion wie die Änderung. Ohne Nutzer handelt das System.
func Audit(ctx context.Context, tx pgx.Tx, a Actor, action, objectType string, objectID uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id) VALUES ($1, $2, $3, $4, $5)`,
		a.TenantID, uuid.NullUUID{UUID: a.UserID, Valid: a.UserID != uuid.Nil}, action, objectType, objectID)
	return err
}

// Number vergibt fortlaufende Nummern; nutzt konfigurierte Nummernkreise (mit {JAHR}, {MONAT}, {TAG}, {NR})
// oder fällt auf das Standardformat PREFIX-JAHR-0001 zurück.
func Number(ctx context.Context, tx pgx.Tx, a Actor, prefix string) (string, error) {
	if kind := kindForPrefix(prefix); kind != "" {
		if formatted, ok, err := NumberIfConfigured(ctx, tx, a, kind); err != nil {
			return "", err
		} else if ok {
			return formatted, nil
		}
	}
	var year, value int
	err := tx.QueryRow(ctx, `
WITH y AS (SELECT extract(year FROM now() AT TIME ZONE 'Europe/Berlin')::int AS year)
INSERT INTO counters (tenant_id, name, value) SELECT $1, $2 || '-' || year, 1 FROM y
ON CONFLICT (tenant_id, name) DO UPDATE SET value = counters.value + 1
RETURNING (SELECT year FROM y), value`, a.TenantID, prefix).Scan(&year, &value)
	if strings.EqualFold(strings.TrimSpace(prefix), "BR") {
		return fmt.Sprintf("%d%04d", year, value), err
	}
	return fmt.Sprintf("%s-%d-%04d", prefix, year, value), err
}

// Managed meldet, ob sevDesk die Stammdaten des Mandanten führt.
func Managed(ctx context.Context, tx pgx.Tx, a Actor) (managed bool, err error) {
	err = tx.QueryRow(ctx, `SELECT master = 'sevdesk' FROM tenants WHERE id = $1`, a.TenantID).Scan(&managed)
	return managed, err
}
