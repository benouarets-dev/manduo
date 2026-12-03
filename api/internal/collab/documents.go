package collab

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// MaxUpload begrenzt eine Datei.
const MaxUpload = 25 << 20

// SignatureField beschreibt ein im Dokumenten-Builder platziertes Signatur- oder Formularfeld.
type SignatureField struct {
	ID   string `json:"id"`
	Type string `json:"type"` // siehe SignatureFieldTypes
	// Key verbindet ein Ausfüllfeld mit seinem Platzhalter im Vertrag (z. B. "firma").
	Key      string  `json:"key,omitempty"`
	Label    string  `json:"label"`
	Role     string  `json:"role"`
	Page     int     `json:"page"`
	XPct     float64 `json:"xPct"`
	YPct     float64 `json:"yPct"`
	WPct     float64 `json:"wPct"`
	HPct     float64 `json:"hPct"`
	Required bool    `json:"required"`
	// Options sind die Auswahlmöglichkeiten von multiple, radio und select.
	Options []string `json:"options,omitempty"`
	// OptionAreas legt bei radio, multiple und select je Option einen eigenen Bereich fest (gleiche
	// Reihenfolge wie Options); das Feld selbst umfasst dann alle Bereiche.
	OptionAreas []FieldArea `json:"optionAreas,omitempty"`
	// AutoDate trägt bei Datumsfeldern das Datum der Unterschrift ein, statt es abzufragen.
	AutoDate bool `json:"autoDate,omitempty"`
}

// FieldArea ist ein Bereich auf einer Seite, in Prozent der Seite.
type FieldArea struct {
	Page int     `json:"page"`
	XPct float64 `json:"xPct"`
	YPct float64 `json:"yPct"`
	WPct float64 `json:"wPct"`
	HPct float64 `json:"hPct"`
}

func (a FieldArea) valid() bool {
	return a.Page >= 1 && a.XPct >= 0 && a.XPct <= 98 && a.YPct >= 0 && a.YPct <= 98 &&
		a.WPct > 0 && a.WPct <= 100 && a.HPct > 0 && a.HPct <= 100
}

// optionsWithAreas meldet Feldtypen, deren Optionen je einen eigenen Bereich haben.
func optionsWithAreas(typ string) bool {
	return signatureFieldHasOptions(typ)
}

// ValueKey ist der Schlüssel des Werts beim Signieren: der Platzhalter oder sonst die Feld-ID.
func (f SignatureField) ValueKey() string {
	if f.Key != "" {
		return f.Key
	}
	return f.ID
}

// SignatureFieldTypes sind die Feldtypen des Builders, benannt wie bei DocuSeal.
var SignatureFieldTypes = []string{
	"text", "signature", "initials", "date", "number", "image", "checkbox",
	"multiple", "file", "radio", "select", "cells", "stamp", "location",
}

// signatureFieldHasOptions meldet Feldtypen, die eine Auswahlliste brauchen.
func signatureFieldHasOptions(typ string) bool {
	return typ == "multiple" || typ == "radio" || typ == "select"
}

// DefaultSignatureRole ist die Rolle von Feldern ohne Rollenangabe.
const DefaultSignatureRole = "Partei 1"

type DocumentInput struct {
	CustomerID *uuid.UUID `json:"customerId,omitempty"`
	ProjectID  *uuid.UUID `json:"projectId"`
	TicketID   *uuid.UUID `json:"ticketId"`
	Name       string     `json:"name"`
	Folder     string     `json:"folder"`
	Visibility string     `json:"visibility"`
	Retention  int        `json:"retention"`
	Signable   bool       `json:"signable"`
}

type Document struct {
	ID uuid.UUID `json:"id"`
	DocumentInput
	SignatureFields []SignatureField `json:"signatureFields"`
	SourceData      *ContractDraft   `json:"sourceData,omitempty"`
	Customer        string           `json:"customer"`
	Project         *string          `json:"project"`
	Version         int              `json:"version"`
	Filename        string           `json:"filename"`
	Mime            string           `json:"mime"`
	Size            int64            `json:"size"`
	Side            string           `json:"side"`
	Author          string           `json:"author"`
	UpdatedAt       time.Time        `json:"updatedAt"`
	ArchivedAt      *time.Time       `json:"archivedAt"`
	RetainedUntil   *string          `json:"retainedUntil"`
}

type File struct {
	Name    string
	Mime    string
	Content []byte
	key     *string
}

const selectDocument = `
SELECT d.id, d.customer_id, d.project_id, d.ticket_id, d.name, d.folder, d.visibility, CASE WHEN app_customer_id() IS NULL THEN d.retention ELSE 0 END,
       d.signable, d.signature_fields, CASE WHEN app_customer_id() IS NULL THEN d.source_data END,
       COALESCE(c.display_name, ''), p.title, v.version, v.filename, v.mime, v.size, v.side, v.author, v.created_at, d.archived_at,
       CASE WHEN app_customer_id() IS NULL AND d.retention > 0 THEN make_date(extract(year FROM d.created_at AT TIME ZONE 'Europe/Berlin')::int + d.retention, 12, 31)::text END
FROM documents d
LEFT JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
LEFT JOIN projects p ON p.tenant_id = d.tenant_id AND p.id = d.project_id
JOIN LATERAL (SELECT version, filename, mime, size, side, author, created_at FROM document_versions x WHERE x.tenant_id = d.tenant_id AND x.document_id = d.id ORDER BY version DESC LIMIT 1) v ON true
WHERE d.tenant_id = $1 AND d.kind = 'document' AND (d.customer_id IS NULL OR ` + visible + `) `

func scanDocument(row pgx.CollectableRow) (d Document, err error) {
	var fieldsRaw []byte
	var sourceRaw []byte
	err = row.Scan(&d.ID, &d.CustomerID, &d.ProjectID, &d.TicketID, &d.Name, &d.Folder, &d.Visibility, &d.Retention,
		&d.Signable, &fieldsRaw, &sourceRaw,
		&d.Customer, &d.Project, &d.Version,
		&d.Filename, &d.Mime, &d.Size, &d.Side, &d.Author, &d.UpdatedAt, &d.ArchivedAt, &d.RetainedUntil)
	if err != nil {
		return d, err
	}
	if len(fieldsRaw) > 0 {
		_ = json.Unmarshal(fieldsRaw, &d.SignatureFields)
	}
	if d.SignatureFields == nil {
		d.SignatureFields = []SignatureField{}
	}
	if len(sourceRaw) > 0 {
		var draft ContractDraft
		if json.Unmarshal(sourceRaw, &draft) == nil && draft.Title != "" {
			d.SourceData = &draft
		}
	}
	return d, nil
}

func ListDocuments(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Document], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: selectDocument, After: "d.id < $%d", Order: "d.id DESC",
		Search: []string{"d.name", "d.folder", "v.filename", "COALESCE(c.display_name, '')"},
		Filters: map[string]string{
			"customer": "d.customer_id::text", "project": "d.project_id::text", "ticket": "d.ticket_id::text", "visibility": "d.visibility", "folder": "d.folder", "side": "v.side",
			"archived": "(d.archived_at IS NOT NULL)::text", "type": typeExpr("v.mime"),
			"unassigned": "(d.customer_id IS NULL)::text", "rootOnly": "(d.folder = '')::text",
		},
		Defaults: map[string]string{"archived": "false"},
	}, []any{a.TenantID}, scanDocument, func(d Document) uuid.UUID { return d.ID })
}

func typeExpr(column string) string {
	return `CASE WHEN ` + column + ` LIKE 'image/%' THEN 'image' WHEN ` + column + ` = 'application/pdf' THEN 'pdf' ELSE 'other' END`
}

func GetDocument(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Document, error) {
	rows, err := tx.Query(ctx, selectDocument+`AND d.id = $2`, a.TenantID, id)
	return one(rows, err, scanDocument)
}

func (in *DocumentInput) validate(a database.Actor, currentVisibility string) error {
	v := customers.ValidationError{}
	text(v, "name", &in.Name, 200, true)
	in.Folder = normalizeFolderPath(in.Folder)
	text(v, "folder", &in.Folder, 200, false)
	if in.CustomerID != nil && *in.CustomerID == uuid.Nil {
		in.CustomerID = nil
	}
	if a.IsPortal() {
		cid := a.CustomerID
		in.CustomerID = &cid
		in.Visibility, in.Retention, in.Signable = "customer", 0, false
	}
	// Kundenunabhängige Dokumente bleiben immer intern (ohne Projekt/Ticket-Zuordnung).
	if in.CustomerID == nil {
		in.Visibility = "internal"
		in.ProjectID = nil
		in.TicketID = nil
	}
	// Signierbare Dokumente sind immer intern und werden erst per aktiver/abgeschlossener Signaturanfrage
	// für freigabeberechtigte Kontakte sichtbar.
	if in.Signable {
		in.Visibility = "internal"
	}
	if in.Visibility == "" {
		in.Visibility = currentVisibility
	}
	if in.Visibility != "contacts" || currentVisibility != "contacts" {
		oneOf(v, "visibility", in.Visibility, "internal", "customer")
	}
	if in.Retention != 0 && in.Retention != 6 && in.Retention != 8 && in.Retention != 10 {
		v["retention"] = "Erlaubt sind 0, 6, 8 und 10 Jahre."
	}
	return checked(v)
}

// sniff verlässt sich nie auf die Angabe des Browsers.
func sniff(name string, content []byte) string {
	mime := http.DetectContentType(content)
	switch strings.ToLower(path.Ext(name)) {
	case ".svg":
		if strings.HasPrefix(mime, "text/") {
			return "image/svg+xml"
		}
	case ".woff2", ".woff", ".ttf", ".otf":
		if strings.HasPrefix(mime, "font/") || mime == "application/octet-stream" {
			return "font/" + strings.ToLower(path.Ext(name)[1:])
		}
	}
	mime, _, _ = strings.Cut(mime, ";")
	if strings.HasPrefix(mime, "text/") {
		return "text/plain"
	}
	return mime
}

func addVersion(ctx context.Context, tx pgx.Tx, a database.Actor, customer *uuid.UUID, document uuid.UUID, filename string, content []byte) error {
	v := customers.ValidationError{}
	filename = path.Base(strings.ReplaceAll(filename, `\`, "/"))
	text(v, "file", &filename, 200, true)
	if len(content) == 0 || len(content) > MaxUpload {
		v["file"] = "Dateien müssen zwischen 1 Byte und 25 MB groß sein."
	}
	if err := checked(v); err != nil {
		return err
	}
	if err := scan(ctx, content); err != nil {
		return err
	}
	side, name, err := author(ctx, tx, a)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(content)
	mime := sniff(filename, content)
	data, key := blobs.Offload(ctx, a.TenantID, "documents", content, mime)
	_, err = tx.Exec(ctx, `
INSERT INTO document_versions (tenant_id, customer_id, document_id, version, filename, mime, size, sha256, content, content_key, side, author)
VALUES ($1, $2, $3, (SELECT coalesce(max(version), 0) + 1 FROM document_versions WHERE tenant_id = $1 AND document_id = $3), $4, $5, $6, $7, $8, $9, $10, $11)`,
		a.TenantID, customer, document, filename, mime, len(content), sum[:], data, key, side, name)
	return err
}

func insertDocument(ctx context.Context, tx pgx.Tx, a database.Actor, kind string, in DocumentInput, filename string, content []byte) (id uuid.UUID, err error) {
	if kind == "document" && in.Folder != "" && !a.IsPortal() {
		if err := ensureFolderPath(ctx, tx, a.TenantID, in.Folder); err != nil {
			return id, err
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO documents (tenant_id, customer_id, project_id, ticket_id, kind, name, folder, visibility, retention, signable) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		a.TenantID, in.CustomerID, in.ProjectID, in.TicketID, kind, in.Name, in.Folder, in.Visibility, in.Retention, in.Signable).Scan(&id)
	if err != nil {
		return id, refError(err)
	}
	return id, addVersion(ctx, tx, a, in.CustomerID, id, filename, content)
}

func CreateDocument(ctx context.Context, tx pgx.Tx, a database.Actor, in DocumentInput, filename string, content []byte) (Document, error) {
	if a.IsPortal() {
		cid := a.CustomerID
		in.CustomerID = &cid
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = filename
	}
	if err := in.validate(a, "internal"); err != nil {
		return Document{}, err
	}
	if in.CustomerID != nil {
		if err := lockCustomer(ctx, tx, a, *in.CustomerID); err != nil {
			return Document{}, err
		}
	}
	id, err := insertDocument(ctx, tx, a, "document", in, filename, content)
	if err != nil {
		return Document{}, err
	}
	if err := database.Audit(ctx, tx, a, "document.created", "document", id); err != nil {
		return Document{}, err
	}
	return GetDocument(ctx, tx, a, id)
}

func lockDocument(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Document, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM documents WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return Document{}, err
	}
	return GetDocument(ctx, tx, a, id)
}

// AddVersion ersetzt nie: frühere Versionen bleiben abrufbar.
func AddVersion(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, filename string, content []byte) (Document, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return d, err
	}
	if d.ArchivedAt != nil {
		return d, ErrArchived
	}
	if err := addVersion(ctx, tx, a, d.CustomerID, id, filename, content); err != nil {
		return d, err
	}
	if err := database.Audit(ctx, tx, a, "document.version_added", "document", id); err != nil {
		return d, err
	}
	return GetDocument(ctx, tx, a, id)
}

// UpdateDocument: die Aufbewahrung lässt sich nur verlängern.
func UpdateDocument(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in DocumentInput) (Document, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return d, err
	}
	// Bestehende Kundenzuordnung beibehalten, wenn kein neuer Wert geschickt wird.
	if in.CustomerID == nil {
		in.CustomerID = d.CustomerID
	}
	if err := in.validate(a, d.Visibility); err != nil {
		return d, err
	}
	if in.CustomerID != nil && (d.CustomerID == nil || *in.CustomerID != *d.CustomerID) {
		if err := lockCustomer(ctx, tx, a, *in.CustomerID); err != nil {
			return d, err
		}
	}
	if in.Retention < d.Retention {
		return d, customers.ValidationError{"retention": "Die Aufbewahrung kann nur verlängert werden."}
	}
	if in.Folder != "" {
		if err := ensureFolderPath(ctx, tx, a.TenantID, in.Folder); err != nil {
			return d, err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE documents SET customer_id = $3, name = $4, folder = $5, visibility = $6, retention = $7, project_id = $8, signable = $9 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.CustomerID, in.Name, in.Folder, in.Visibility, in.Retention, in.ProjectID, in.Signable)
	if err != nil {
		return d, refError(err)
	}
	if d.Visibility == "contacts" && in.Visibility != "contacts" {
		if _, err := tx.Exec(ctx, `DELETE FROM document_access WHERE tenant_id = $1 AND document_id = $2`, a.TenantID, id); err != nil {
			return d, err
		}
	}
	if err := database.Audit(ctx, tx, a, "document.updated", "document", id); err != nil {
		return d, err
	}
	return GetDocument(ctx, tx, a, id)
}

// cleanFieldOptions kürzt Optionen, entfernt leere und doppelte.
func cleanFieldOptions(options []string) []string {
	var out []string
	for _, o := range options {
		o = strings.TrimSpace(o)
		if o == "" || slices.Contains(out, o) {
			continue
		}
		if utf8.RuneCountInString(o) > 100 {
			o = string([]rune(o)[:100])
		}
		out = append(out, o)
	}
	return out
}

// cleanOptionAreas bereinigt Optionen wie cleanFieldOptions und behält dabei die Bereiche bei.
func cleanOptionAreas(options []string, areas []FieldArea) ([]string, []FieldArea) {
	var outOptions []string
	var outAreas []FieldArea
	for i, o := range options {
		cleaned := cleanFieldOptions([]string{o})
		if len(cleaned) == 0 || slices.Contains(outOptions, cleaned[0]) {
			continue
		}
		outOptions = append(outOptions, cleaned[0])
		outAreas = append(outAreas, areas[i])
	}
	return outOptions, outAreas
}

// UpdateSignatureFields speichert die im Dokumenten-Builder platzierten Signatur- und Formularfelder.
func UpdateSignatureFields(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, fields []SignatureField) (Document, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return Document{}, err
	}
	if d.ArchivedAt != nil {
		return Document{}, ErrArchived
	}
	if len(fields) > 80 {
		return Document{}, customers.ValidationError{"fields": "Maximal 80 Felder pro Dokument."}
	}
	v := customers.ValidationError{}
	cleaned := make([]SignatureField, 0, len(fields))
	for i, f := range fields {
		f.ID = strings.TrimSpace(f.ID)
		if f.ID == "" {
			f.ID = fmt.Sprintf("f-%d", i+1)
		}
		f.Type = strings.ToLower(strings.TrimSpace(f.Type))
		if !slices.Contains(SignatureFieldTypes, f.Type) {
			v[fmt.Sprintf("fields.%d.type", i)] = "Unbekannter Feldtyp."
		}
		if f.Type != "date" {
			f.AutoDate = false
		}
		if optionsWithAreas(f.Type) && len(f.OptionAreas) == len(f.Options) {
			f.Options, f.OptionAreas = cleanOptionAreas(f.Options, f.OptionAreas)
			for _, area := range f.OptionAreas {
				if !area.valid() {
					v[fmt.Sprintf("fields.%d.optionAreas", i)] = "Bereich einer Option liegt außerhalb der Seite."
					break
				}
			}
		} else {
			f.Options, f.OptionAreas = cleanFieldOptions(f.Options), nil
		}
		if !signatureFieldHasOptions(f.Type) {
			f.Options = nil
		} else if len(f.Options) == 0 {
			v[fmt.Sprintf("fields.%d.options", i)] = "Bitte mindestens eine Option angeben."
		} else if len(f.Options) > 50 {
			v[fmt.Sprintf("fields.%d.options", i)] = "Höchstens 50 Optionen."
		}
		f.Label = strings.TrimSpace(f.Label)
		if utf8.RuneCountInString(f.Label) > 100 {
			v[fmt.Sprintf("fields.%d.label", i)] = "Bezeichnung zu lang."
		}
		f.Role = strings.TrimSpace(f.Role)
		if f.Role == "" {
			f.Role = DefaultSignatureRole
		}
		if utf8.RuneCountInString(f.Role) > 60 {
			v[fmt.Sprintf("fields.%d.role", i)] = "Rolle zu lang."
		}
		if f.Page < 1 {
			f.Page = 1
		}
		if f.XPct < 0 || f.XPct > 98 || f.YPct < 0 || f.YPct > 98 {
			v[fmt.Sprintf("fields.%d.position", i)] = "Position muss zwischen 0 % und 98 % liegen."
		}
		if f.WPct <= 0 || f.WPct > 100 {
			f.WPct = 24
		}
		if f.HPct <= 0 || f.HPct > 100 {
			f.HPct = 6
		}
		cleaned = append(cleaned, f)
	}
	if len(v) > 0 {
		return Document{}, v
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET signature_fields = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, raw); err != nil {
		return Document{}, err
	}
	if err := database.Audit(ctx, tx, a, "document.signature_fields_updated", "document", id); err != nil {
		return Document{}, err
	}
	return GetDocument(ctx, tx, a, id)
}

func ArchiveDocument(archived bool) func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (Document, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Document, error) {
		if _, err := lockDocument(ctx, tx, a, id); err != nil {
			return Document{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET archived_at = CASE WHEN $3 THEN now() END WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, archived); err != nil {
			return Document{}, err
		}
		action := "document.restored"
		if archived {
			action = "document.archived"
		}
		if err := database.Audit(ctx, tx, a, action, "document", id); err != nil {
			return Document{}, err
		}
		return GetDocument(ctx, tx, a, id)
	}
}

func DeleteDocument(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (struct{}, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return struct{}{}, err
	}
	if d.ArchivedAt == nil {
		return struct{}{}, ErrNotArchived
	}
	// Die Frist prüft die Datenbank.
	tag, err := tx.Exec(ctx, `DELETE FROM documents WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return struct{}{}, err
	}
	if tag.RowsAffected() == 0 {
		return struct{}{}, ErrRetained
	}
	return struct{}{}, database.Audit(ctx, tx, a, "document.deleted", "document", id)
}

const visibleVersion = ` FROM document_versions v
JOIN documents d ON d.tenant_id = v.tenant_id AND d.id = v.document_id
LEFT JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE v.tenant_id = $1 AND v.document_id = $2 AND ($3 = 0 OR v.version = $3) AND (d.customer_id IS NULL OR ` + visible + `) ORDER BY v.version DESC LIMIT 1`

// ResolveVersion bestimmt die sichtbare Fassung, ohne den Dateiinhalt zu laden.
func ResolveVersion(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int) (int, error) {
	rows, err := tx.Query(ctx, `SELECT v.version`+visibleVersion, a.TenantID, id, version)
	return one(rows, err, pgx.RowTo[int])
}

// Content liefert eine Version, ohne Angabe die neueste; auch Dateien des Brand-Kits.
func Content(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int) (File, error) {
	rows, err := tx.Query(ctx, `SELECT v.filename, v.mime, v.content, v.content_key`+visibleVersion, a.TenantID, id, version)
	f, err := one(rows, err, func(r pgx.CollectableRow) (File, error) {
		var f File
		var key *string
		if err := r.Scan(&f.Name, &f.Mime, &f.Content, &key); err != nil {
			return f, err
		}
		f.key = key
		return f, nil
	})
	if err != nil {
		return f, err
	}
	f.Content, err = blobs.Resolve(ctx, f.Content, f.key)
	return f, err
}

type VersionInfo struct {
	Version   int       `json:"version"`
	Filename  string    `json:"filename"`
	Size      int64     `json:"size"`
	Side      string    `json:"side"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

func ListVersions(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, p database.Paging) (database.List[VersionInfo], error) {
	if _, err := GetDocument(ctx, tx, a, id); err != nil {
		return database.List[VersionInfo]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `SELECT version, filename, size, side, author, created_at FROM document_versions WHERE tenant_id = $1 AND document_id = $2`, Order: "version DESC",
	}, []any{a.TenantID, id}, pgx.RowToStructByPos[VersionInfo], nil)
}
