package transfer

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// freshDB legt eine migrierte Datenbank an und liefert eine Verbindung der Eigentümerrolle.
func freshDB(t *testing.T) *pgx.Conn {
	t.Helper()
	admin := os.Getenv("MANDUO_TEST_OWNER_URL")
	if admin == "" {
		t.Skip("MANDUO_TEST_OWNER_URL is not set")
	}
	ctx := context.Background()
	root, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := root.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(admin)
	u.Path = "/" + name
	t.Cleanup(func() {
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = root.Close(ctx)
	})
	if err := database.Migrate(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	return conn
}

func exec(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%v: %s", err, sql)
	}
}

// fingerprint fasst alle Zeilen der Benouarets-Mandanten je Tabelle zusammen.
func fingerprint(t *testing.T, conn *pgx.Conn) map[string]string {
	t.Helper()
	rows, err := conn.Query(context.Background(), `
SELECT c.relname::text, (xpath('/row/h/text()', query_to_xml(format(
  'select count(*) || '':'' || coalesce(md5(string_agg(md5(t::text), '''' order by md5(t::text))), '''') as h from %I t where %s',
  c.relname, CASE WHEN c.relname = 'tenants' THEN 'slug like ''benouarets%'''
                  ELSE 'tenant_id in (select id from tenants where slug like ''benouarets%'')' END), false, true, '')))[1]::text
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = CASE WHEN c.relname = 'tenants' THEN 'id' ELSE 'tenant_id' END
WHERE n.nspname = 'public' AND c.relkind = 'r' AND NOT c.relispartition`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	err = forRows(rows, func(table, h string) { out[table] = h })
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	src := freshDB(t)
	seed, err := os.ReadFile("../../dev/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, src, string(seed))
	exec(t, src, `
INSERT INTO tenants (id, slug, name, sandbox_of) VALUES
  ('00000000-0000-7000-8000-0000000000a1', 'benouarets-test', 'Benouarets (Test)', '00000000-0000-7000-8000-000000000001');
INSERT INTO memberships (tenant_id, user_id, role) VALUES
  ('00000000-0000-7000-8000-0000000000a1', '00000000-0000-7000-8000-000000000011', 'owner');
INSERT INTO customers (tenant_id, kind, display_name) VALUES
  ('00000000-0000-7000-8000-000000000001', 'organization', 'Echt GmbH'),
  ('00000000-0000-7000-8000-0000000000a1', 'organization', 'Probe AG'),
  ('00000000-0000-7000-8000-000000000002', 'organization', 'Fremd KG');
INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id) VALUES
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000011', 'a', 'tenant', '00000000-0000-7000-8000-000000000001'),
  ('00000000-0000-7000-8000-000000000001', NULL, 'b', 'tenant', '00000000-0000-7000-8000-000000000001');
UPDATE tenants SET brand_logo_data = '\xdeadbeef'::bytea WHERE slug = 'benouarets';`)

	var archive bytes.Buffer
	m, err := Export(ctx, src, "benouarets", &archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tenants) != 2 || m.Tenants[1].SandboxOf == nil {
		t.Fatalf("Testbereich fehlt im Export: %+v", m.Tenants)
	}
	if _, err := Export(ctx, src, "benouarets-test", &bytes.Buffer{}); !errors.Is(err, ErrSandbox) {
		t.Fatalf("Export des Testbereichs allein: %v", err)
	}

	dst := freshDB(t)
	// Derselbe Nutzer existiert dort schon, etwa durch einen anderen Mandanten.
	exec(t, dst, `
INSERT INTO users (id, email, display_name) VALUES ('00000000-0000-7000-8000-000000000011', 'admin@benouarets.example', 'Admin Benouarets');
INSERT INTO identities (issuer, subject, user_id) VALUES ('dev', 'benouarets-admin', '00000000-0000-7000-8000-000000000011');`)
	if _, err := Import(ctx, dst, bytes.NewReader(archive.Bytes())); err != nil {
		t.Fatal(err)
	}

	want, got := fingerprint(t, src), fingerprint(t, dst)
	for table, h := range want {
		if got[table] != h {
			t.Errorf("%s: %s, want %s", table, got[table], h)
		}
	}
	var foreign int
	if err := dst.QueryRow(ctx, `SELECT count(*) FROM customers WHERE display_name = 'Fremd KG'`).Scan(&foreign); err != nil || foreign != 0 {
		t.Fatalf("fremder Mandant im Import: %d %v", foreign, err)
	}
	// Die Audit-Kette läuft nahtlos weiter.
	exec(t, dst, `INSERT INTO audit_events (tenant_id, action, object_type, object_id) VALUES ('00000000-0000-7000-8000-000000000001', 'c', 'tenant', '00000000-0000-7000-8000-000000000001')`)
	var seq int
	if err := dst.QueryRow(ctx, `SELECT max(seq) FROM audit_events WHERE tenant_id = '00000000-0000-7000-8000-000000000001'`).Scan(&seq); err != nil || seq != 3 {
		t.Fatalf("seq = %d %v", seq, err)
	}

	if _, err := Import(ctx, dst, bytes.NewReader(archive.Bytes())); !errors.Is(err, ErrTenantExists) {
		t.Fatalf("zweiter Import: %v", err)
	}
	broken := bytes.Clone(archive.Bytes())
	broken[len(broken)/2] ^= 0xff
	if _, err := Import(ctx, freshDB(t), bytes.NewReader(broken)); err == nil {
		t.Fatal("beschädigtes Archiv wurde eingespielt")
	}
}
