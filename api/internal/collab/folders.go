package collab

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type DocumentFolderInput struct {
	Path string `json:"path"`
}

type DocumentFolder struct {
	ID            *uuid.UUID `json:"id"`
	Path          string     `json:"path"`
	Name          string     `json:"name"`
	ParentPath    string     `json:"parentPath"`
	DocumentCount int        `json:"documentCount"`
	CanDelete     bool       `json:"canDelete"`
}

// normalizeFolderPath bereinigt Slashes und Leerzeichen (z. B. " /Verträge / 2026/ " -> "Verträge/2026").
func normalizeFolderPath(raw string) string {
	raw = strings.ReplaceAll(raw, `\`, "/")
	parts := strings.Split(raw, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		cleaned = append(cleaned, p)
	}
	return strings.Join(cleaned, "/")
}

func folderAncestors(p string) []string {
	if p == "" {
		return nil
	}
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for i := 1; i <= len(parts); i++ {
		out = append(out, strings.Join(parts[:i], "/"))
	}
	return out
}

func ensureFolderPath(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, rawPath string) error {
	norm := normalizeFolderPath(rawPath)
	if norm == "" {
		return nil
	}
	for _, anc := range folderAncestors(norm) {
		if _, err := tx.Exec(ctx, `
INSERT INTO document_folders (tenant_id, path)
VALUES ($1, $2)
ON CONFLICT (tenant_id, lower(path)) DO NOTHING`, tenantID, anc); err != nil {
			return err
		}
	}
	return nil
}

// ListDocumentFolders liefert alle expliziten und impliziten Ordner im Mandanten
// inkl. Elternpfaden und direkter Dokumentanzahl für den Explorer-Baum.
func ListDocumentFolders(ctx context.Context, tx pgx.Tx, a database.Actor) ([]DocumentFolder, error) {
	type entry struct {
		id           *uuid.UUID
		path         string
		directCount  int
		subtreeCount int
		hasChildren  bool
	}
	byKey := map[string]*entry{}
	ensure := func(p string) *entry {
		key := strings.ToLower(p)
		if existing, ok := byKey[key]; ok {
			return existing
		}
		e := &entry{path: p}
		byKey[key] = e
		return e
	}

	// 1) Explizit angelegte Ordner
	rows, err := tx.Query(ctx, `SELECT id, path FROM document_folders WHERE tenant_id = $1 ORDER BY lower(path)`, a.TenantID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			return nil, err
		}
		norm := normalizeFolderPath(p)
		if norm == "" {
			continue
		}
		for _, anc := range folderAncestors(norm) {
			e := ensure(anc)
			if strings.EqualFold(anc, norm) {
				idCopy := id
				e.id = &idCopy
				e.path = norm
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// 2) Implizite Ordner aus aktiven Dokumenten
	docRows, err := tx.Query(ctx, `
SELECT d.folder, COUNT(*)::int
FROM documents d
LEFT JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE d.tenant_id = $1 AND d.kind = 'document' AND d.archived_at IS NULL AND d.folder <> ''
  AND (d.customer_id IS NULL OR `+visible+`)
GROUP BY d.folder`, a.TenantID)
	if err != nil {
		return nil, err
	}
	for docRows.Next() {
		var f string
		var cnt int
		if err := docRows.Scan(&f, &cnt); err != nil {
			docRows.Close()
			return nil, err
		}
		norm := normalizeFolderPath(f)
		if norm == "" {
			continue
		}
		ancs := folderAncestors(norm)
		for idx, anc := range ancs {
			e := ensure(anc)
			e.subtreeCount += cnt
			if idx == len(ancs)-1 {
				e.directCount += cnt
			}
		}
	}
	if err := docRows.Err(); err != nil {
		return nil, err
	}
	docRows.Close()

	// Prüfen, welche Ordner Unterordner haben
	for _, e := range byKey {
		if idx := strings.LastIndex(e.path, "/"); idx > 0 {
			parentKey := strings.ToLower(e.path[:idx])
			if parent, ok := byKey[parentKey]; ok {
				parent.hasChildren = true
			}
		}
	}

	out := make([]DocumentFolder, 0, len(byKey))
	for _, e := range byKey {
		parent := ""
		name := e.path
		if idx := strings.LastIndex(e.path, "/"); idx > 0 {
			parent = e.path[:idx]
			name = e.path[idx+1:]
		}
		out = append(out, DocumentFolder{
			ID:            e.id,
			Path:          e.path,
			Name:          name,
			ParentPath:    parent,
			DocumentCount: e.directCount,
			CanDelete:     e.id != nil && e.subtreeCount == 0 && !e.hasChildren,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path)
	})
	return out, nil
}

func CreateDocumentFolder(ctx context.Context, tx pgx.Tx, a database.Actor, in DocumentFolderInput) (DocumentFolder, error) {
	norm := normalizeFolderPath(in.Path)
	v := customers.ValidationError{}
	if norm == "" || utf8.RuneCountInString(norm) > 200 || strings.ContainsRune(norm, 0) {
		v["path"] = "Gib einen gültigen Ordnernamen an (max. 200 Zeichen)."
	}
	if err := checked(v); err != nil {
		return DocumentFolder{}, err
	}
	if err := ensureFolderPath(ctx, tx, a.TenantID, norm); err != nil {
		return DocumentFolder{}, err
	}
	var id uuid.UUID
	var savedPath string
	if err := tx.QueryRow(ctx, `SELECT id, path FROM document_folders WHERE tenant_id = $1 AND lower(path) = lower($2)`, a.TenantID, norm).Scan(&id, &savedPath); err != nil {
		return DocumentFolder{}, err
	}
	if err := database.Audit(ctx, tx, a, "document_folder.created", "document_folder", id); err != nil {
		return DocumentFolder{}, err
	}
	parent := ""
	name := savedPath
	if idx := strings.LastIndex(savedPath, "/"); idx > 0 {
		parent = savedPath[:idx]
		name = savedPath[idx+1:]
	}
	return DocumentFolder{
		ID:            &id,
		Path:          savedPath,
		Name:          name,
		ParentPath:    parent,
		DocumentCount: 0,
		CanDelete:     true,
	}, nil
}

func DeleteDocumentFolder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var folderPath string
	err := tx.QueryRow(ctx, `SELECT path FROM document_folders WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&folderPath)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	prefix := strings.ToLower(folderPath) + "/%"
	var inUse bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM documents
  WHERE tenant_id = $1 AND kind = 'document'
    AND (lower(folder) = lower($2) OR lower(folder) LIKE $3)
) OR EXISTS (
  SELECT 1 FROM document_folders
  WHERE tenant_id = $1 AND id <> $4 AND lower(path) LIKE $3
)`, a.TenantID, folderPath, prefix, id).Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return ErrInUse
	}
	tag, err := tx.Exec(ctx, `DELETE FROM document_folders WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "document_folder.deleted", "document_folder", id)
}
