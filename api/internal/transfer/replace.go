package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// businessTables zeigen, dass in einem Mandanten schon gearbeitet wird. Nur ohne Zeilen darin
// lässt sich der Mandant durch ein Archiv ersetzen.
var businessTables = []string{"customers", "articles", "quotes", "orders", "invoices", "expenses", "projects", "tickets", "documents", "bookings", "crm_records"}

// userRemap bildet beim Ersetzen die Nutzer des Archivs auf Mitglieder des Ziels ab.
type userRemap struct {
	owner uuid.UUID
	// columns nennt je Tabelle die Spalten, die auf Nutzer oder Mitgliedschaften zeigen.
	columns      map[string][]userColumn
	afterTenants func() error
}

type userColumn struct {
	name    string
	notNull bool
}

// Replace überträgt die Daten eines Archivs in einen neuen, noch leeren Mandanten, etwa aus der
// Entwicklung in die Produktion: alles außer den Nutzern. Mandant und Testbereich werden durch das
// Archiv ersetzt und bekommen dessen IDs. Slug, Anmeldung über die opngw-Organisation, Nutzer und
// Mitglieder des Ziels bleiben; owner ist danach Inhaber. Verweise auf Nutzer des Archivs gehen an
// das Mitglied mit derselben E-Mail-Adresse, sonst bleiben sie leer, und wo eine Person Pflicht
// ist, an owner. Das Audit-Protokoll wird mit diesen Personen neu verkettet.
func Replace(ctx context.Context, conn *pgx.Conn, target, owner uuid.UUID, r io.Reader) (Manifest, error) {
	m, tr, err := openArchive(r)
	if err != nil {
		return m, err
	}
	defer tr.gzip.Close()
	if len(m.Tenants) == 0 || m.Tenants[0].SandboxOf != nil {
		return m, ErrFormat
	}
	imported := make([]uuid.UUID, len(m.Tenants))
	for i, t := range m.Tenants {
		imported[i] = t.ID
	}
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var slug string
		var issuer *string
		var organization, sandboxOf *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT slug, opngw_issuer, opngw_organization_id, sandbox_of FROM tenants WHERE id = $1 FOR UPDATE`,
			target).Scan(&slug, &issuer, &organization, &sandboxOf)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if sandboxOf != nil {
			return ErrSandbox
		}
		for _, table := range businessTables {
			var used bool
			if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM public.%s WHERE tenant_id = $1)`,
				pgx.Identifier{table}.Sanitize()), target).Scan(&used); err != nil {
				return err
			}
			if used {
				return fmt.Errorf("%w: %s", ErrNotEmpty, table)
			}
		}

		// Mitglieder des Ziels samt Personalnummer merken; sie gelten danach im neuen Mandanten.
		if _, err := tx.Exec(ctx, `
CREATE TEMP TABLE replace_members ON COMMIT DROP AS
SELECT m.user_id, m.role, m.employee_number, m.external_ref, lower(u.email) AS email
FROM memberships m JOIN users u ON u.id = m.user_id WHERE false`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO replace_members
SELECT m.user_id, CASE WHEN m.user_id = $2 THEN 'owner' ELSE m.role END, m.employee_number, m.external_ref, lower(u.email)
FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.tenant_id = $1`, target, owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TEMP TABLE replace_users (old uuid PRIMARY KEY, new uuid NOT NULL) ON COMMIT DROP`); err != nil {
			return err
		}
		columns, err := userColumns(ctx, tx)
		if err != nil {
			return err
		}

		tables, err := tenantTables(ctx, tx.Conn())
		if err != nil {
			return err
		}
		qualified := make([]string, len(tables))
		for i, t := range tables {
			qualified[i] = "public." + pgx.Identifier{t}.Sanitize()
		}
		if err := setTriggers(ctx, tx, qualified, "DISABLE"); err != nil {
			return err
		}
		old := []uuid.UUID{target}
		var sandbox uuid.UUID
		switch err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE sandbox_of = $1`, target).Scan(&sandbox); {
		case err == nil:
			old = append(old, sandbox)
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		for i := len(tables) - 1; i >= 0; i-- {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = ANY($1)`, qualified[i]), old); err != nil {
				return fmt.Errorf("%s: %w", tables[i], err)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE sandbox_of = $1`, target); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, target); err != nil {
			return err
		}

		users := &userRemap{owner: owner, columns: columns, afterTenants: func() error {
			_, err := tx.Exec(ctx, `
INSERT INTO memberships (tenant_id, user_id, role, employee_number, external_ref)
SELECT t, r.user_id, r.role, r.employee_number, r.external_ref FROM unnest($1::uuid[]) t, replace_members r`, imported)
			return err
		}}
		if err := load(ctx, tx, m, tr, users); err != nil {
			return err
		}
		root := imported[0]
		if _, err := tx.Exec(ctx, `UPDATE tenants SET slug = $2, opngw_issuer = $3, opngw_organization_id = $4 WHERE id = $1`,
			root, slug, issuer, organization); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tenants SET slug = left($2, 58) || '-test' WHERE sandbox_of = $1`, root, slug); err != nil {
			return err
		}
		for _, id := range imported {
			if err := rechainAudit(ctx, tx, id); err != nil {
				return err
			}
		}

		// Aufgeschobene Fremdschlüssel jetzt prüfen, sonst lassen sich die Trigger nicht einschalten.
		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			return err
		}
		if err := setTriggers(ctx, tx, qualified, "ENABLE"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id) VALUES ($1, $2, 'tenant.transfer_imported', 'tenant', $1)`,
			root, owner)
		return err
	})
	return m, err
}

// userColumns liefert je Tabelle eines Mandanten die Spalten, die auf Nutzer oder auf die
// Person einer Mitgliedschaft zeigen.
func userColumns(ctx context.Context, tx pgx.Tx) (map[string][]userColumn, error) {
	rows, err := tx.Query(ctx, `
SELECT DISTINCT c.conrelid::regclass::text, a.attname::text, a.attnotnull
FROM pg_constraint c
CROSS JOIN LATERAL unnest(c.conkey, c.confkey) AS k(child, parent)
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.child
JOIN pg_attribute p ON p.attrelid = c.confrelid AND p.attnum = k.parent
WHERE c.contype = 'f' AND c.connamespace = 'public'::regnamespace
  AND (c.confrelid = 'public.users'::regclass OR (c.confrelid = 'public.memberships'::regclass AND p.attname = 'user_id'))
  AND EXISTS (SELECT 1 FROM pg_attribute t WHERE t.attrelid = c.conrelid AND t.attname = 'tenant_id' AND NOT t.attisdropped)
ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]userColumn{}
	for rows.Next() {
		var table string
		var c userColumn
		if err := rows.Scan(&table, &c.name, &c.notNull); err != nil {
			return nil, err
		}
		out[table] = append(out[table], c)
	}
	return out, rows.Err()
}

// rechainAudit berechnet die Hash-Kette des Audit-Protokolls neu, nachdem Personen ersetzt
// wurden; Reihenfolge, Zeitpunkte und Inhalte bleiben, die Formel ist die von audit_events_chain.
func rechainAudit(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT id FROM audit_events WHERE tenant_id = $1 ORDER BY seq`, tenant)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	prev := make([]byte, 32)
	for _, id := range ids {
		if err := tx.QueryRow(ctx, `
UPDATE audit_events SET prev_hash = $2, event_hash = sha256($2 || convert_to(
  seq::text || '|' || tenant_id::text || '|' || coalesce(actor_user_id::text, '') || '|' ||
  action || '|' || object_type || '|' || object_id::text || '|' ||
  to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), 'UTF8'))
WHERE id = $1 RETURNING event_hash`, id, prev).Scan(&prev); err != nil {
			return err
		}
	}
	return nil
}
