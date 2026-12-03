package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
)

// maxBlob begrenzt eine einzelne Datei im Archiv; größer lädt Manduo keine Uploads hoch.
const maxBlob = 1 << 30

// exportBlobs lädt alle Dateien der Mandanten aus dem Objektspeicher in eine temporäre Datei und
// trägt sie ins Manifest ein. Ohne Verweise auf den Objektspeicher entsteht keine Datei.
func exportBlobs(ctx context.Context, conn *pgx.Conn, tenantIDs string, m *Manifest) (*os.File, error) {
	var keys []string
	for _, c := range blobs.Columns {
		rows, err := conn.Query(ctx, fmt.Sprintf(`SELECT %s FROM public.%s WHERE tenant_id IN %s AND %s IS NOT NULL ORDER BY 1`,
			pgx.Identifier{c.Key}.Sanitize(), pgx.Identifier{c.Table}.Sanitize(), tenantIDs, pgx.Identifier{c.Key}.Sanitize()))
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		keys = append(keys, found...)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	f, err := os.CreateTemp("", "manduo-export-blobs-*")
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		data, err := blobs.Fetch(ctx, key)
		if err != nil {
			return f, err
		}
		if _, err := f.Write(data); err != nil {
			return f, err
		}
		sum := sha256.Sum256(data)
		m.Blobs = append(m.Blobs, BlobExport{Key: key, File: "blobs/" + key, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	}
	return f, nil
}

// importBlob legt eine Datei des Archivs im Objektspeicher ab. Hat diese Instanz keinen, kommt
// der Inhalt zurück in die Spalte und der Schlüssel entfällt.
func importBlob(ctx context.Context, tx pgx.Tx, tenants []uuid.UUID, b BlobExport, r io.Reader) error {
	tenant, kind, ok := blobs.ParseKey(b.Key)
	c, known := blobs.ColumnOf(kind)
	if !ok || !known || !containsTenant(tenants, tenant) || b.Size > maxBlob {
		return fmt.Errorf("%w: blob %s", ErrFormat, b.Key)
	}
	data, err := io.ReadAll(io.LimitReader(r, b.Size+1))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != b.Size || hex.EncodeToString(sum[:]) != b.SHA256 {
		return ErrChecksum
	}
	if store := blobs.Current(); store != nil {
		return store.Put(ctx, b.Key, data, "")
	}
	_, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE public.%s SET %s = $3, %s = NULL WHERE tenant_id = $1 AND %s = $2`,
		pgx.Identifier{c.Table}.Sanitize(), pgx.Identifier{c.Data}.Sanitize(), pgx.Identifier{c.Key}.Sanitize(), pgx.Identifier{c.Key}.Sanitize()),
		tenant, b.Key, data)
	return err
}

func containsTenant(tenants []uuid.UUID, id uuid.UUID) bool {
	for _, t := range tenants {
		if t == id {
			return true
		}
	}
	return false
}
