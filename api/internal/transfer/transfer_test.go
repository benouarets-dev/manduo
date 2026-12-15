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

	"github.com/benouarets-dev/manduo/api/internal/blobs"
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
INSERT INTO customer_notes (tenant_id, customer_id, author_user_id, author_name, kind, subject, body, occurred_at)
SELECT tenant_id, id, '00000000-0000-7000-8000-000000000011', 'Admin Benouarets', 'call', 'Angebot', 'Besprochen', now()
FROM customers WHERE display_name = 'Echt GmbH';
INSERT INTO crm_packages (tenant_id, key, manifest)
VALUES ('00000000-0000-7000-8000-000000000001', 'sales', '{"format":1,"version":1,"key":"sales","name":"Vertrieb"}');
INSERT INTO crm_tables (tenant_id, key, package_key, definition)
SELECT tenant_id, 'deals', key, '{"key":"deals","name":"Chancen","fields":[]}' FROM crm_packages;
INSERT INTO crm_records (tenant_id, table_key, name, values)
SELECT tenant_id, key, 'Testchance', '{}' FROM crm_tables;
INSERT INTO crm_record_relations (tenant_id, table_key, record_id, field_key, customer_id)
SELECT r.tenant_id, r.table_key, r.id, 'customer', c.id
FROM crm_records r JOIN customers c ON c.tenant_id = r.tenant_id AND c.display_name = 'Echt GmbH';
INSERT INTO crm_plugins (tenant_id, key)
SELECT tenant_id, 'webhooks' FROM crm_packages;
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
	broken[len(broken)-8] ^= 0xff
	if _, err := Import(ctx, freshDB(t), bytes.NewReader(broken)); !errors.Is(err, ErrChecksum) {
		t.Fatalf("beschädigte Prüfsumme wurde nicht abgewiesen: %v", err)
	}
}

func TestReplaceTransfersEverythingButUsers(t *testing.T) {
	ctx := context.Background()
	src := freshDB(t)
	seed, err := os.ReadFile("../../dev/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, src, string(seed))
	// Ein zweiter Nutzer, den es im Ziel nicht gibt.
	exec(t, src, `
INSERT INTO users (id, email, display_name) VALUES ('00000000-0000-7000-8000-000000000013', 'praktikant@benouarets.example', 'Praktikant');
INSERT INTO memberships (tenant_id, user_id, role) VALUES ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000013', 'sales');
INSERT INTO tenants (id, slug, name, sandbox_of) VALUES
  ('00000000-0000-7000-8000-0000000000a1', 'benouarets-test', 'Benouarets (Test)', '00000000-0000-7000-8000-000000000001');
INSERT INTO customers (tenant_id, kind, display_name) VALUES
  ('00000000-0000-7000-8000-000000000001', 'organization', 'Echt GmbH'),
  ('00000000-0000-7000-8000-0000000000a1', 'organization', 'Probe AG');
INSERT INTO saved_views (tenant_id, user_id, list, name, query) VALUES
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000011', 'invoices', 'Offen', 'status=open'),
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000013', 'invoices', 'Offen', 'status=open');
INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id) VALUES
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000011', 'a', 'tenant', '00000000-0000-7000-8000-000000000001'),
  ('00000000-0000-7000-8000-000000000001', '00000000-0000-7000-8000-000000000013', 'b', 'tenant', '00000000-0000-7000-8000-000000000001');`)
	var archive bytes.Buffer
	if _, err := Export(ctx, src, "benouarets", &archive); err != nil {
		t.Fatal(err)
	}

	// Produktion: neuer Mandant mit opngw-Organisation, Testbereich und zwei Mitgliedern. Der
	// Inhaber hat dieselbe E-Mail-Adresse wie der Admin aus der Entwicklung.
	const target, owner, colleague = "00000000-0000-7000-8000-0000000000f1", "00000000-0000-7000-8000-0000000000f2", "00000000-0000-7000-8000-0000000000f3"
	dst := freshDB(t)
	exec(t, dst, `
INSERT INTO tenants (id, slug, name, opngw_issuer, opngw_organization_id) VALUES
  ('`+target+`', 'digital', 'Neu', 'https://id.example', '00000000-0000-7000-8000-0000000000f9');
INSERT INTO tenants (id, slug, name, sandbox_of) VALUES ('00000000-0000-7000-8000-0000000000f4', 'digital-test', 'Neu (Test)', '`+target+`');
INSERT INTO users (id, email, display_name) VALUES
  ('`+owner+`', 'Admin@Benouarets.example', 'Admin'), ('`+colleague+`', 'kollege@example.com', 'Kollege');
INSERT INTO identities (issuer, subject, user_id) VALUES ('https://id.example', 'admin', '`+owner+`');
INSERT INTO memberships (tenant_id, user_id, role) VALUES
  ('`+target+`', '`+owner+`', 'admin'), ('`+target+`', '`+colleague+`', 'accounting'),
  ('00000000-0000-7000-8000-0000000000f4', '`+owner+`', 'admin');
INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id) VALUES
  ('`+target+`', '`+owner+`', 'setup', 'tenant', '`+target+`');`)

	exec(t, dst, `INSERT INTO customers (tenant_id, kind, display_name) VALUES ('`+target+`', 'organization', 'Schon da')`)
	if _, err := Replace(ctx, dst, uuid.MustParse(target), uuid.MustParse(owner), bytes.NewReader(archive.Bytes())); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("Mandant mit Kunden ersetzt: %v", err)
	}
	exec(t, dst, `DELETE FROM customers WHERE tenant_id = '`+target+`'`)

	m, err := Replace(ctx, dst, uuid.MustParse(target), uuid.MustParse(owner), bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	root := m.Tenants[0].ID

	var slug, org string
	var old, users, customers int
	if err := dst.QueryRow(ctx, `
SELECT slug, opngw_organization_id::text,
  (SELECT count(*) FROM tenants WHERE id = $2 OR sandbox_of = $2),
  (SELECT count(*) FROM users),
  (SELECT count(*) FROM customers WHERE tenant_id IN (SELECT id FROM tenants WHERE id = $1 OR sandbox_of = $1))
FROM tenants WHERE id = $1`, root, target).Scan(&slug, &org, &old, &users, &customers); err != nil {
		t.Fatal(err)
	}
	if slug != "digital" || org != "00000000-0000-7000-8000-0000000000f9" || old != 0 {
		t.Fatalf("slug %q, organisation %q, alte Mandanten %d", slug, org, old)
	}
	if users != 2 || customers != 2 {
		t.Fatalf("%d Nutzer (nur die des Ziels erwartet), %d Kunden", users, customers)
	}
	var members, sandboxMembers string
	if err := dst.QueryRow(ctx, `
SELECT (SELECT string_agg(u.email || ':' || m.role, ',' ORDER BY u.email) FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.tenant_id = $1),
       (SELECT string_agg(m.role, ',') FROM memberships m JOIN tenants t ON t.id = m.tenant_id WHERE t.sandbox_of = $1)`,
		root).Scan(&members, &sandboxMembers); err != nil {
		t.Fatal(err)
	}
	if members != "Admin@Benouarets.example:owner,kollege@example.com:accounting" || sandboxMembers == "" {
		t.Fatalf("Mitglieder: %s / Testbereich: %s", members, sandboxMembers)
	}
	// Die Ansichten von Admin (gleiche E-Mail) und Praktikant (Pflichtspalte) gehen beide an den
	// Inhaber und fallen dort zu einer zusammen.
	var views int
	if err := dst.QueryRow(ctx, `SELECT count(*) FROM saved_views WHERE tenant_id = $1 AND user_id = $2`, root, owner).Scan(&views); err != nil || views != 1 {
		t.Fatalf("gespeicherte Ansichten des Inhabers: %d %v", views, err)
	}
	var actors string
	if err := dst.QueryRow(ctx, `SELECT string_agg(coalesce(actor_user_id::text, '-'), ',' ORDER BY seq) FROM audit_events WHERE tenant_id = $1`,
		root).Scan(&actors); err != nil {
		t.Fatal(err)
	}
	if actors != owner+",-,"+owner {
		t.Fatalf("Audit-Akteure: %s", actors)
	}
	tx, err := dst.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	v, err := database.VerifyAuditChain(ctx, tx, database.Actor{TenantID: root})
	if err != nil || !v.Valid || v.Count != 3 {
		t.Fatalf("Audit-Kette: %+v %v", v, err)
	}
}

func TestExportCarriesObjectStorage(t *testing.T) {
	ctx := context.Background()
	src := freshDB(t)
	seed, err := os.ReadFile("../../dev/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, src, string(seed))
	store := blobs.NewMemory()
	restore := blobs.Use(store)
	tenant := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	_, key := blobs.Offload(ctx, tenant, "receipts", []byte("%PDF-Beleg"), "application/pdf")
	if _, err := src.Exec(ctx, `
INSERT INTO expenses (tenant_id, title, expense_date, net_cents, tax_cents, gross_cents, receipt_filename, receipt_mime, receipt_key)
VALUES ($1, 'Server', '2026-11-15', 1000, 190, 1190, 'beleg.pdf', 'application/pdf', $2)`, tenant, key); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	m, err := Export(ctx, src, "benouarets", &archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Blobs) != 1 || m.Blobs[0].Key != *key {
		t.Fatalf("Dateien im Archiv: %+v", m.Blobs)
	}

	// Ziel mit Bucket: Das Objekt landet dort, die Zeile verweist weiter darauf.
	target := blobs.NewMemory()
	blobs.Use(target)
	withStore := freshDB(t)
	if _, err := Import(ctx, withStore, bytes.NewReader(archive.Bytes())); err != nil {
		t.Fatal(err)
	}
	if got, err := target.Get(ctx, *key); err != nil || string(got) != "%PDF-Beleg" {
		t.Fatalf("Objekt im Ziel-Bucket: %q %v", got, err)
	}

	// Ziel ohne Bucket: Der Inhalt kommt zurück in die Spalte.
	blobs.Use(nil)
	defer restore()
	without := freshDB(t)
	if _, err := Import(ctx, without, bytes.NewReader(archive.Bytes())); err != nil {
		t.Fatal(err)
	}
	var data []byte
	var stored *string
	if err := without.QueryRow(ctx, `SELECT receipt_data, receipt_key FROM expenses WHERE tenant_id = $1`, tenant).Scan(&data, &stored); err != nil {
		t.Fatal(err)
	}
	if string(data) != "%PDF-Beleg" || stored != nil {
		t.Fatalf("Beleg ohne Bucket: %q %v", data, stored)
	}
}
