// Package blobs legt Dateiinhalte im Objektspeicher ab, wenn einer eingerichtet ist (opngw
// `kind: bucket`), sonst wie bisher in PostgreSQL. Jede Spalte mit Dateiinhalt hat eine
// Schlüsselspalte daneben; genau eine der beiden ist gefüllt. Das GoBD-Archiv der Rechnungen
// (invoice_documents) bleibt bewusst in PostgreSQL: dort schützen Trigger und Backups es.
package blobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Store ist der Objektspeicher; S3 erfüllt ihn, Tests ersetzen ihn.
type Store interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string, fn func(Object) error) error
}

// Column ist eine Spalte mit Dateiinhalt und ihre Schlüsselspalte.
type Column struct {
	Kind  string // Teil des Objektschlüssels
	Table string
	Data  string
	Key   string
}

// Columns sind alle Inhalte, die in den Objektspeicher dürfen.
var Columns = []Column{
	{"receipts", "expenses", "receipt_data", "receipt_key"},
	{"expense-dunnings", "expense_dunnings", "file_data", "file_key"},
	{"documents", "document_versions", "content", "content_key"},
	{"letters", "business_letters", "pdf_content", "pdf_key"},
	{"delivery-notes", "delivery_notes", "pdf_content", "pdf_key"},
	{"reminders", "invoice_reminders", "pdf_content", "pdf_key"},
	{"print-uploads", "print_jobs", "content", "content_key"},
	{"print-files", "print_jobs", "print_file", "print_file_key"},
}

// ColumnOf sucht die Spalte zu einer Art.
func ColumnOf(kind string) (Column, bool) {
	for _, c := range Columns {
		if c.Kind == kind {
			return c, true
		}
	}
	return Column{}, false
}

var (
	mu    sync.RWMutex
	store Store
)

// FromEnv richtet den Speicher aus den Variablen ein, die opngw für einen Bucket setzt.
// Ohne S3_BUCKET bleibt alles in PostgreSQL.
func FromEnv() (Store, error) {
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	if bucket == "" {
		return nil, nil
	}
	s := &S3{
		Endpoint:  strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		Bucket:    bucket,
		Region:    strings.TrimSpace(os.Getenv("AWS_REGION")),
		AccessKey: strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretKey: strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		HTTP:      &http.Client{Timeout: 2 * time.Minute},
	}
	if s.Region == "" {
		s.Region = "auto"
	}
	if s.Endpoint == "" || s.AccessKey == "" || s.SecretKey == "" {
		return nil, errors.New("S3_BUCKET needs S3_ENDPOINT, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")
	}
	return s, nil
}

// Use setzt den Speicher (nil: nur PostgreSQL); die Rückgabe stellt den vorherigen wieder her.
func Use(s Store) (restore func()) {
	mu.Lock()
	prev := store
	store = s
	mu.Unlock()
	return func() { Use(prev) }
}

// Current liefert den eingerichteten Speicher oder nil.
func Current() Store {
	mu.RLock()
	defer mu.RUnlock()
	return store
}

// Offload legt data für eine Spalte im Objektspeicher ab und liefert den Schlüssel; data bleibt
// dann leer. Ohne Speicher oder wenn er nicht antwortet, bleibt data in PostgreSQL – der Worker
// zieht es später um.
func Offload(ctx context.Context, tenant uuid.UUID, kind string, data []byte, contentType string) ([]byte, *string) {
	s := Current()
	if s == nil || data == nil {
		return data, nil
	}
	key := NewKey(tenant, kind, data)
	if err := s.Put(ctx, key, data, contentType); err != nil {
		slog.WarnContext(ctx, "blob offload failed, keeping it in the database", "kind", kind, "err", err)
		return data, nil
	}
	return nil, &key
}

// NewKey bildet den Schlüssel <Mandant>/<Art>/<UUID>.<SHA-256>; jede Ablage ist ein eigenes Objekt.
func NewKey(tenant uuid.UUID, kind string, data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%s/%s/%s.%s", tenant, kind, uuid.Must(uuid.NewV7()), hex.EncodeToString(sum[:]))
}

// ErrCorrupt meldet ein Objekt, dessen Inhalt nicht zur Prüfsumme im Schlüssel passt.
var ErrCorrupt = errors.New("blob checksum mismatch")

// Resolve liefert den Inhalt: aus PostgreSQL, sonst aus dem Objektspeicher.
func Resolve(ctx context.Context, data []byte, key *string) ([]byte, error) {
	if data != nil || key == nil || *key == "" {
		return data, nil
	}
	return Fetch(ctx, *key)
}

// Fetch lädt ein Objekt und prüft die Prüfsumme aus dem Schlüssel.
func Fetch(ctx context.Context, key string) ([]byte, error) {
	s := Current()
	if s == nil {
		return nil, fmt.Errorf("blob %s: no object storage configured (S3_BUCKET)", key)
	}
	data, err := s.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("blob %s: %w", key, err)
	}
	if want, ok := keySum(key); ok {
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != want {
			return nil, fmt.Errorf("blob %s: %w", key, ErrCorrupt)
		}
	}
	return data, nil
}

func keySum(key string) (string, bool) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 || len(key)-i-1 != sha256.Size*2 {
		return "", false
	}
	return key[i+1:], true
}

// ParseKey zerlegt einen Schlüssel in Mandant und Art.
func ParseKey(key string) (tenant uuid.UUID, kind string, ok bool) {
	parts := strings.SplitN(key, "/", 3)
	if len(parts) != 3 {
		return uuid.Nil, "", false
	}
	tenant, err := uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, "", false
	}
	return tenant, parts[1], true
}
