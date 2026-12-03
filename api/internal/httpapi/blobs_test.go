package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
)

func TestFilesInObjectStorage(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	receipt := func(id string) []byte {
		t.Helper()
		req := httptest.NewRequest("GET", "/v1/expenses/"+id+"/receipt", nil)
		req.Header.Set("X-Dev-Subject", userA)
		req.Header.Set("X-Manduo-Tenant", tenantA)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("Beleg %s: %d %s", id, rec.Code, rec.Body)
		}
		return rec.Body.Bytes()
	}
	expense := func(title string) string {
		t.Helper()
		st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{"voucherType":"expense","title":"`+title+`","vendor":"Hetzner","category":"Hosting & Cloud",
"expenseDate":"2026-11-15","items":[{"category":"Hosting, Domains & Cloud","accountCode":"6806","description":"Server","netCents":1000,"taxRate":1900}]}`)
		e.expect(http.StatusCreated, st, exp)
		return exp["id"].(string)
	}

	// Ohne Bucket bleibt der Beleg in PostgreSQL.
	before := expense("Vorher")
	if st, res := uploadMultipartJSON(t, e.h, "PUT", "/v1/expenses/"+before+"/receipt", userA, tenantA, "alt.pdf", "application/pdf", []byte("%PDF-alt")); st != http.StatusOK {
		t.Fatalf("Upload ohne Bucket: %d %v", st, res)
	}

	store := blobs.NewMemory()
	defer blobs.Use(store)()
	after := expense("Nachher")
	if st, res := uploadMultipartJSON(t, e.h, "PUT", "/v1/expenses/"+after+"/receipt", userA, tenantA, "neu.pdf", "application/pdf", []byte("%PDF-neu")); st != http.StatusOK || res["hasReceipt"] != true {
		t.Fatalf("Upload mit Bucket: %d %v", st, res)
	}
	if n := e.count(`SELECT count(*) FROM expenses WHERE id = '` + after + `' AND receipt_data IS NULL AND receipt_key LIKE '` + tenantA + `/receipts/%'`); n != 1 {
		t.Fatal("neuer Beleg liegt nicht im Bucket")
	}
	if got := receipt(after); !bytes.Equal(got, []byte("%PDF-neu")) {
		t.Fatalf("Beleg aus dem Bucket: %q", got)
	}

	// Der Worker zieht den alten Beleg um; das Dokument einer unveränderlichen Tabelle auch.
	if _, err := e.owner.Exec(ctx, `INSERT INTO documents (tenant_id, kind, name, visibility) VALUES ($1, 'document', 'Vertrag', 'internal')`, tenantA); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(ctx, `
INSERT INTO document_versions (tenant_id, document_id, version, filename, mime, size, sha256, content, side, author)
SELECT tenant_id, id, 1, 'vertrag.pdf', 'application/pdf', 7, sha256('%PDF-v1'::bytea), '%PDF-v1'::bytea, 'staff', 'Test' FROM documents WHERE name = 'Vertrag'`); err != nil {
		t.Fatal(err)
	}
	w := blobs.Worker{Pool: e.app, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w.Migrate(ctx)
	if n := e.count(`SELECT count(*) FROM expenses WHERE receipt_data IS NOT NULL`) + e.count(`SELECT count(*) FROM document_versions WHERE content IS NOT NULL`); n != 0 {
		t.Fatalf("%d Inhalte noch in PostgreSQL", n)
	}
	if got := receipt(before); !bytes.Equal(got, []byte("%PDF-alt")) {
		t.Fatalf("umgezogener Beleg: %q", got)
	}
	if len(store.Keys()) != 3 {
		t.Fatalf("Objekte: %v", store.Keys())
	}

	// Gelöschte Ausgabe: Ihr Objekt verschwindet beim Aufräumen, aber erst nach einem Tag.
	if st, _ := e.do("DELETE", "/v1/expenses/"+after, userA, tenantA, ""); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("Ausgabe löschen: %d", st)
	}
	w.Sweep(ctx)
	if len(store.Keys()) != 3 {
		t.Fatal("frisches Objekt zu früh gelöscht")
	}
	store.Age(25 * time.Hour)
	w.Sweep(ctx)
	if len(store.Keys()) != 2 {
		t.Fatalf("nach dem Aufräumen: %v", store.Keys())
	}
	if got := receipt(before); !bytes.Equal(got, []byte("%PDF-alt")) {
		t.Fatalf("Beleg nach dem Aufräumen: %q", got)
	}
}
