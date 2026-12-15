// Package transfer exportiert einen Mandanten vollständig und spielt ihn in eine andere
// Manduo-Instanz ein. Das Archiv (tar.gz) enthält ein Manifest und je Tabelle eine CSV-Datei
// im Format von PostgreSQL COPY; Dateien, PDFs und Belege liegen als bytea darin.
//
// Beide Richtungen brauchen die Eigentümerrolle der Datenbank (MANDUO_OWNER_DATABASE_URL),
// die wie bei den Migrationen Row-Level Security umgeht.
package transfer

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	Format = "manduo-tenant-export"
	// FormatVersion 2 bringt die Dateien aus dem Objektspeicher als blobs/<Schlüssel> mit.
	FormatVersion = 2
	manifestName  = "manifest.json"
)

// Globale Tabellen: Nutzer und Identitäten wandern mit, soweit der Mandant sie verwendet.
// Sitzungen (web_auth), Tarife (saas_plans) und der Migrationsstand bleiben bei der Instanz.
const (
	usersTable      = "users"
	identitiesTable = "identities"
	tenantsTable    = "tenants"
	// membershipsTable übernimmt Replace nicht; das Ziel behält seine Mitglieder.
	membershipsTable = "memberships"
)

type Manifest struct {
	Format        string        `json:"format"`
	Version       int           `json:"version"`
	SchemaVersion int64         `json:"schemaVersion"`
	ExportedAt    time.Time     `json:"exportedAt"`
	Tenants       []TenantInfo  `json:"tenants"`
	Tables        []TableExport `json:"tables"`
	Blobs         []BlobExport  `json:"blobs,omitempty"`
}

// BlobExport ist eine Datei aus dem Objektspeicher; Zeilen verweisen über ihren Schlüssel darauf.
type BlobExport struct {
	Key    string `json:"key"`
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type TenantInfo struct {
	ID        uuid.UUID  `json:"id"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	SandboxOf *uuid.UUID `json:"sandboxOf,omitempty"`
}

type TableExport struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Rows   int64  `json:"rows"`
	SHA256 string `json:"sha256"`
}

var (
	ErrNotFound      = errors.New("tenant not found")
	ErrSandbox       = errors.New("export the real tenant; its sandbox is included")
	ErrFormat        = errors.New("not a Manduo tenant export")
	ErrSchemaNewer   = errors.New("export is from a newer schema; migrate this instance first")
	ErrTenantExists  = errors.New("tenant id or slug already exists in this instance")
	ErrChecksum      = errors.New("checksum mismatch")
	ErrUnknownColumn = errors.New("column missing in this instance")
	ErrNotEmpty      = errors.New("target tenant already has business data")
)

// Export schreibt den Mandanten mit seinem Testbereich nach w.
func Export(ctx context.Context, conn *pgx.Conn, slug string, w io.Writer) (Manifest, error) {
	m := Manifest{Format: Format, Version: FormatVersion, ExportedAt: time.Now().UTC()}
	if err := conn.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&m.SchemaVersion); err != nil {
		return m, err
	}
	rows, err := conn.Query(ctx, `
SELECT id, slug, name, sandbox_of FROM tenants
WHERE slug = $1 OR sandbox_of = (SELECT id FROM tenants WHERE slug = $1)
ORDER BY sandbox_of NULLS FIRST`, slug)
	if err != nil {
		return m, err
	}
	m.Tenants, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (TenantInfo, error) {
		var t TenantInfo
		return t, r.Scan(&t.ID, &t.Slug, &t.Name, &t.SandboxOf)
	})
	if err != nil {
		return m, err
	}
	if len(m.Tenants) == 0 {
		return m, ErrNotFound
	}
	if m.Tenants[0].SandboxOf != nil {
		return m, ErrSandbox
	}
	ids := make([]string, len(m.Tenants))
	for i, t := range m.Tenants {
		ids[i] = quote(t.ID.String())
	}
	tenantIDs := "(" + strings.Join(ids, ",") + ")"

	tables, err := tenantTables(ctx, conn)
	if err != nil {
		return m, err
	}
	users, err := usedUsers(ctx, conn, tables, tenantIDs)
	if err != nil {
		return m, err
	}

	type job struct{ table, where string }
	jobs := []job{
		{tenantsTable, "id IN " + tenantIDs},
		{usersTable, "id IN " + users},
		{identitiesTable, "user_id IN " + users},
	}
	for _, t := range tables {
		jobs = append(jobs, job{t, "tenant_id IN " + tenantIDs})
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	files := make([]*os.File, 0, len(jobs))
	defer func() {
		for _, f := range files {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	for _, j := range jobs {
		cols, err := columns(ctx, conn, j.table)
		if err != nil {
			return m, err
		}
		f, err := os.CreateTemp("", "manduo-export-*.csv")
		if err != nil {
			return m, err
		}
		files = append(files, f)
		sum := sha256.New()
		tag, err := conn.PgConn().CopyTo(ctx, io.MultiWriter(f, sum), fmt.Sprintf(
			`COPY (SELECT %s FROM public.%s WHERE %s) TO STDOUT WITH (FORMAT csv, HEADER true)`,
			quoted(cols), pgx.Identifier{j.table}.Sanitize(), j.where))
		if err != nil {
			return m, fmt.Errorf("%s: %w", j.table, err)
		}
		m.Tables = append(m.Tables, TableExport{
			Name: j.table, File: "data/" + j.table + ".csv", Rows: tag.RowsAffected(), SHA256: hex.EncodeToString(sum.Sum(nil)),
		})
	}

	blobFile, err := exportBlobs(ctx, conn, tenantIDs, &m)
	if blobFile != nil {
		defer func() { blobFile.Close(); os.Remove(blobFile.Name()) }()
	}
	if err != nil {
		return m, err
	}

	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return m, err
	}
	if err := writeEntry(tw, manifestName, int64(len(manifest)), bytes.NewReader(manifest)); err != nil {
		return m, err
	}
	for i, t := range m.Tables {
		f := files[i]
		size, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			return m, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return m, err
		}
		if err := writeEntry(tw, t.File, size, f); err != nil {
			return m, err
		}
	}
	if blobFile != nil {
		if _, err := blobFile.Seek(0, io.SeekStart); err != nil {
			return m, err
		}
		for _, b := range m.Blobs {
			if err := writeEntry(tw, b.File, b.Size, io.LimitReader(blobFile, b.Size)); err != nil {
				return m, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return m, err
	}
	return m, gz.Close()
}

// Import spielt ein Archiv in einer Transaktion ein. Trigger bleiben dabei aus, damit
// Audit-Kette, Nummern und Zeitstempel exakt erhalten bleiben; Fremdschlüssel gelten weiter.
func Import(ctx context.Context, conn *pgx.Conn, r io.Reader) (Manifest, error) {
	m, tr, err := openArchive(r)
	if err != nil {
		return m, err
	}
	defer tr.gzip.Close()
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var tables []string
		for _, t := range m.Tables {
			if t.Name != usersTable && t.Name != identitiesTable {
				tables = append(tables, "public."+pgx.Identifier{t.Name}.Sanitize())
			}
		}
		if err := setTriggers(ctx, tx, tables, "DISABLE"); err != nil {
			return err
		}
		if err := load(ctx, tx, m, tr, nil); err != nil {
			return err
		}
		// Aufgeschobene Fremdschlüssel jetzt prüfen, sonst lassen sich die Trigger nicht einschalten.
		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			return err
		}
		return setTriggers(ctx, tx, tables, "ENABLE")
	})
	return m, err
}

type archiveReader struct {
	*tar.Reader
	gzip *gzip.Reader
}

// openArchive liest das Manifest; die Tabellen folgen im zurückgegebenen Reader.
func openArchive(r io.Reader) (Manifest, *archiveReader, error) {
	var m Manifest
	gz, err := gzip.NewReader(r)
	if err != nil {
		return m, nil, ErrFormat
	}
	tr := tar.NewReader(gz)
	head, err := tr.Next()
	if err != nil || head.Name != manifestName {
		_ = gz.Close()
		return m, nil, ErrFormat
	}
	if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil || m.Format != Format {
		_ = gz.Close()
		return m, nil, ErrFormat
	}
	if m.Version > FormatVersion {
		_ = gz.Close()
		return m, nil, fmt.Errorf("%w: format version %d", ErrFormat, m.Version)
	}
	return m, &archiveReader{Reader: tr, gzip: gz}, nil
}

// load spielt die Tabellen des Archivs ein. Die Trigger der Tabellen muss der Aufrufer
// vorher ausschalten. Mit users übernimmt load keine Nutzer, sondern bildet sie ab (Replace).
func load(ctx context.Context, tx pgx.Tx, m Manifest, tr *archiveReader, users *userRemap) error {
	var schema int64
	if err := tx.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&schema); err != nil {
		return err
	}
	if m.SchemaVersion > schema {
		return fmt.Errorf("%w (export %d, instance %d)", ErrSchemaNewer, m.SchemaVersion, schema)
	}
	for _, t := range m.Tenants {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1 OR slug = $2)`, t.ID, t.Slug).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: %s", ErrTenantExists, t.Slug)
		}
	}
	expected := map[string]TableExport{}
	for _, t := range m.Tables {
		expected[t.File] = t
	}
	expectedBlobs := map[string]BlobExport{}
	for _, b := range m.Blobs {
		expectedBlobs[b.File] = b
	}
	tenants := make([]uuid.UUID, len(m.Tenants))
	for i, t := range m.Tenants {
		tenants[i] = t.ID
	}
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if b, ok := expectedBlobs[h.Name]; ok {
			seen[h.Name] = true
			if err := importBlob(ctx, tx, tenants, b, tr); err != nil {
				return fmt.Errorf("%s: %w", b.Key, err)
			}
			continue
		}
		t, ok := expected[h.Name]
		if !ok {
			return fmt.Errorf("%w: unexpected file %s", ErrFormat, h.Name)
		}
		seen[h.Name] = true
		if err := importTable(ctx, tx, t, tr, users); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		if t.Name == tenantsTable && users != nil {
			if err := users.afterTenants(); err != nil {
				return err
			}
		}
	}
	for _, t := range m.Tables {
		if !seen[t.File] {
			return fmt.Errorf("%w: missing %s", ErrFormat, t.File)
		}
	}
	for _, b := range m.Blobs {
		if !seen[b.File] {
			return fmt.Errorf("%w: missing %s", ErrFormat, b.File)
		}
	}
	// tar stops at its end marker. Read through the gzip trailer before committing.
	var trailing [1]byte
	if n, err := io.ReadFull(tr.gzip, trailing[:]); n != 0 || !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: invalid gzip trailer", ErrChecksum)
	}
	return nil
}

// setTriggers schaltet die Trigger der Anwendung (nicht die der Fremdschlüssel) aus oder ein.
func setTriggers(ctx context.Context, tx pgx.Tx, tables []string, mode string) error {
	for _, t := range tables {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`ALTER TABLE %s %s TRIGGER USER`, t, mode)); err != nil {
			return err
		}
	}
	return nil
}

func importTable(ctx context.Context, tx pgx.Tx, t TableExport, r io.Reader, users *userRemap) error {
	sum := sha256.New()
	br := bufio.NewReaderSize(io.TeeReader(r, sum), 64<<10)
	header, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	names, err := csv.NewReader(strings.NewReader(header)).Read()
	if err != nil {
		return fmt.Errorf("%w: header", ErrFormat)
	}
	target, err := columns(ctx, tx.Conn(), t.Name)
	if err != nil {
		return err
	}
	for _, n := range names {
		if !slices.Contains(target, n) {
			return fmt.Errorf("%w: %s.%s", ErrUnknownColumn, t.Name, n)
		}
	}
	cols := quoted(names)
	table := pgx.Identifier{t.Name}.Sanitize()
	data := io.MultiReader(strings.NewReader(header), br)

	var rows int64
	switch {
	case users != nil && (t.Name == usersTable || t.Name == identitiesTable || t.Name == membershipsTable):
		// Nutzer, Anmeldungen und Mitglieder bleiben die des Ziels; aus den Nutzern des Archivs
		// entsteht nur die Zuordnung über die E-Mail-Adresse.
		staging, n, err := stage(ctx, tx, t.Name, cols, data)
		if err != nil {
			return err
		}
		rows = n
		if t.Name == usersTable {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`
INSERT INTO replace_users (old, new)
SELECT s.id, r.user_id FROM %s s JOIN replace_members r ON r.email = lower(s.email)`, staging)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DROP TABLE `+staging); err != nil {
			return err
		}
	case users != nil && len(users.columns[t.Name]) > 0:
		staging, n, err := stage(ctx, tx, t.Name, cols, data)
		if err != nil {
			return err
		}
		rows = n
		for _, c := range users.columns[t.Name] {
			col := pgx.Identifier{c.name}.Sanitize()
			fallback := "NULL"
			if c.notNull {
				fallback = quote(users.owner.String()) + "::uuid"
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s s SET %s = coalesce((SELECT r.new FROM replace_users r WHERE r.old = s.%s), %s) WHERE s.%s IS NOT NULL`,
				staging, col, col, fallback, col)); err != nil {
				return err
			}
		}
		// Mehrere Nutzer können auf dasselbe Mitglied fallen; doppelte Einstellungen entfallen.
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO public.%s (%s) SELECT %s FROM %s ON CONFLICT DO NOTHING`,
			table, cols, cols, staging)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DROP TABLE `+staging); err != nil {
			return err
		}
	case t.Name == usersTable, t.Name == identitiesTable:
		// Nutzer können in der Zielinstanz schon existieren (gleiche Anmeldung, anderer Mandant).
		staging, n, err := stage(ctx, tx, t.Name, cols, data)
		if err != nil {
			return err
		}
		rows = n
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO public.%s (%s) SELECT %s FROM %s ON CONFLICT DO NOTHING`,
			table, cols, cols, staging)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DROP TABLE `+staging); err != nil {
			return err
		}
	default:
		tag, err := tx.Conn().PgConn().CopyFrom(ctx, data, fmt.Sprintf(`COPY public.%s (%s) FROM STDIN WITH (FORMAT csv, HEADER true)`, table, cols))
		if err != nil {
			return err
		}
		rows = tag.RowsAffected()
	}
	// Rest lesen, damit die Prüfsumme die ganze Datei abdeckt.
	if _, err := io.Copy(io.Discard, br); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != t.SHA256 || rows != t.Rows {
		return ErrChecksum
	}
	return nil
}

// stage liest eine Tabelle des Archivs in eine temporäre Kopie der Zieltabelle.
func stage(ctx context.Context, tx pgx.Tx, name, cols string, data io.Reader) (string, int64, error) {
	staging := pgx.Identifier{"import_" + name}.Sanitize()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`CREATE TEMP TABLE %s (LIKE public.%s INCLUDING DEFAULTS) ON COMMIT DROP`,
		staging, pgx.Identifier{name}.Sanitize())); err != nil {
		return "", 0, err
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, data, fmt.Sprintf(`COPY %s (%s) FROM STDIN WITH (FORMAT csv, HEADER true)`, staging, cols))
	if err != nil {
		return "", 0, err
	}
	return staging, tag.RowsAffected(), nil
}

// tenantTables liefert alle Tabellen mit tenant_id, Eltern vor Kindern.
func tenantTables(ctx context.Context, conn *pgx.Conn) ([]string, error) {
	rows, err := conn.Query(ctx, `
SELECT c.relname::text FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relname <> 'tenants'
ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	rows, err = conn.Query(ctx, `
SELECT conrelid::regclass::text, confrelid::regclass::text FROM pg_constraint
WHERE contype = 'f' AND conrelid <> confrelid AND connamespace = 'public'::regnamespace`)
	if err != nil {
		return nil, err
	}
	deps := map[string][]string{}
	err = forRows(rows, func(child, parent string) { deps[child] = append(deps[child], parent) })
	if err != nil {
		return nil, err
	}
	return topoSort(tables, deps)
}

func topoSort(tables []string, deps map[string][]string) ([]string, error) {
	in := map[string]bool{}
	for _, t := range tables {
		in[t] = true
	}
	done := map[string]bool{}
	var order []string
	for len(order) < len(tables) {
		progress := false
		for _, t := range tables {
			if done[t] {
				continue
			}
			ready := true
			for _, p := range deps[t] {
				if in[p] && !done[p] {
					ready = false
					break
				}
			}
			if ready {
				done[t] = true
				order = append(order, t)
				progress = true
			}
		}
		if !progress {
			var rest []string
			for _, t := range tables {
				if !done[t] {
					rest = append(rest, t)
				}
			}
			return nil, fmt.Errorf("foreign key cycle between %v", rest)
		}
	}
	return order, nil
}

// usedUsers sammelt alle Nutzer, auf die Zeilen des Mandanten verweisen.
func usedUsers(ctx context.Context, conn *pgx.Conn, tables []string, tenantIDs string) (string, error) {
	rows, err := conn.Query(ctx, `
SELECT c.conrelid::regclass::text, a.attname::text FROM pg_constraint c
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
WHERE c.contype = 'f' AND c.confrelid = 'public.users'::regclass AND cardinality(c.conkey) = 1`)
	if err != nil {
		return "", err
	}
	var parts []string
	err = forRows(rows, func(table, column string) {
		if slices.Contains(tables, table) {
			parts = append(parts, fmt.Sprintf(`SELECT %s FROM public.%s WHERE tenant_id IN %s`,
				pgx.Identifier{column}.Sanitize(), pgx.Identifier{table}.Sanitize(), tenantIDs))
		}
	})
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return "(NULL)", nil
	}
	return "(" + strings.Join(parts, " UNION ") + ")", nil
}

func quoted(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = pgx.Identifier{n}.Sanitize()
	}
	return strings.Join(out, ", ")
}

// columns liefert die beschreibbaren Spalten (ohne berechnete) in Tabellenreihenfolge.
func columns(ctx context.Context, conn *pgx.Conn, table string) ([]string, error) {
	rows, err := conn.Query(ctx, `
SELECT attname::text FROM pg_attribute
WHERE attrelid = ('public.' || quote_ident($1))::regclass AND attnum > 0 AND NOT attisdropped AND attgenerated = ''
ORDER BY attnum`, table)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func forRows(rows pgx.Rows, fn func(a, b string)) error {
	defer rows.Close()
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			return err
		}
		fn(a, b)
	}
	return rows.Err()
}

func writeEntry(tw *tar.Writer, name string, size int64, r io.Reader) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: time.Now()}); err != nil {
		return err
	}
	_, err := io.Copy(tw, r)
	return err
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
