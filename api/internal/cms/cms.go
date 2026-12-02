// Package cms bildet M18 CMS-Addon nach dem EmDash-Modell ab: typisierte Collections,
// Blog/Seiten/Referenzen, Entwurf-/Veröffentlicht-/Geplant-Workflow, Revisionen, Menüs,
// Volltextsuche, RSS 2.0 und ETag-/SWR-gecachte Headless-Delivery-API.
package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("slug already exists")
)

var (
	slugRe      = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	entrySlugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,120}[a-z0-9])?$`)
)

type SchemaField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"` // text|textarea|markdown|number|boolean|date|url|image|select
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type Collection struct {
	ID           uuid.UUID     `json:"id"`
	Slug         string        `json:"slug"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	SingularName string        `json:"singularName"`
	Fields       []SchemaField `json:"fields"`
	HasRSS       bool          `json:"hasRss"`
	EntryCount   int64         `json:"entryCount"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

type CollectionInput struct {
	Slug         string        `json:"slug"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	SingularName string        `json:"singularName"`
	Fields       []SchemaField `json:"fields"`
	HasRSS       *bool         `json:"hasRss"`
}

type Entry struct {
	ID             uuid.UUID      `json:"id"`
	CollectionID   uuid.UUID      `json:"collectionId"`
	CollectionSlug string         `json:"collectionSlug"`
	CollectionName string         `json:"collectionName"`
	Slug           string         `json:"slug"`
	Title          string         `json:"title"`
	Excerpt        string         `json:"excerpt"`
	Body           string         `json:"body"`
	Fields         map[string]any `json:"fields"`
	CoverImageURL  string         `json:"coverImageUrl"`
	AuthorName     string         `json:"authorName"`
	Category       string         `json:"category"`
	Tags           []string       `json:"tags"`
	SEOTitle       string         `json:"seoTitle"`
	SEODescription string         `json:"seoDescription"`
	OGImageURL     string         `json:"ogImageUrl"`
	Status         string         `json:"status"`
	PublishedAt    *time.Time     `json:"publishedAt,omitempty"`
	Revision       int            `json:"revision"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

type EntryInput struct {
	CollectionID   uuid.UUID      `json:"collectionId"`
	Slug           string         `json:"slug"`
	Title          string         `json:"title"`
	Excerpt        string         `json:"excerpt"`
	Body           string         `json:"body"`
	Fields         map[string]any `json:"fields"`
	CoverImageURL  string         `json:"coverImageUrl"`
	AuthorName     string         `json:"authorName"`
	Category       string         `json:"category"`
	Tags           []string       `json:"tags"`
	SEOTitle       string         `json:"seoTitle"`
	SEODescription string         `json:"seoDescription"`
	OGImageURL     string         `json:"ogImageUrl"`
	Status         string         `json:"status"`
	PublishedAt    *string        `json:"publishedAt,omitempty"`
}

type EntryRevision struct {
	ID        uuid.UUID      `json:"id"`
	Revision  int            `json:"revision"`
	Title     string         `json:"title"`
	Excerpt   string         `json:"excerpt"`
	Body      string         `json:"body"`
	Fields    map[string]any `json:"fields"`
	Status    string         `json:"status"`
	CreatedAt time.Time      `json:"createdAt"`
}

type MenuItem struct {
	Label    string `json:"label"`
	Href     string `json:"href"`
	External bool   `json:"external,omitempty"`
}

type Menu struct {
	ID        uuid.UUID  `json:"id"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	Items     []MenuItem `json:"items"`
	Version   int        `json:"version"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type MenuInput struct {
	Slug  string     `json:"slug"`
	Name  string     `json:"name"`
	Items []MenuItem `json:"items"`
}

type PublicEntry struct {
	ID             uuid.UUID      `json:"id"`
	CollectionSlug string         `json:"collectionSlug"`
	Slug           string         `json:"slug"`
	Title          string         `json:"title"`
	Excerpt        string         `json:"excerpt"`
	Body           string         `json:"body"`
	Fields         map[string]any `json:"fields"`
	CoverImageURL  string         `json:"coverImageUrl"`
	AuthorName     string         `json:"authorName"`
	Category       string         `json:"category"`
	Tags           []string       `json:"tags"`
	SEOTitle       string         `json:"seoTitle"`
	SEODescription string         `json:"seoDescription"`
	OGImageURL     string         `json:"ogImageUrl"`
	PublishedAt    time.Time      `json:"publishedAt"`
	Revision       int            `json:"revision"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

type PublicCollectionResponse struct {
	TenantName     string        `json:"tenantName"`
	CollectionSlug string        `json:"collectionSlug"`
	CollectionName string        `json:"collectionName"`
	HasRSS         bool          `json:"hasRss"`
	Items          []PublicEntry `json:"items"`
	ETag           string        `json:"etag"`
}

// EnsureDefaultCollections legt die EmDash-Starter-Collections (Blog, Seiten, Referenzen) bei Bedarf an.
func EnsureDefaultCollections(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM cms_collections WHERE tenant_id = $1`, a.TenantID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	defaults := []struct {
		slug, name, singular, desc string
		hasRSS                     bool
		fields                     []SchemaField
	}{
		{
			slug: "blog", name: "Blog", singular: "Beitrag", desc: "Artikel, Neuigkeiten und Fachbeiträge inkl. RSS-Feed.", hasRSS: true,
			fields: []SchemaField{
				{Key: "readingTimeMinutes", Label: "Lesezeit (Minuten)", Type: "number"},
				{Key: "featured", Label: "Hervorgehoben", Type: "boolean"},
			},
		},
		{
			slug: "pages", name: "Seiten", singular: "Seite", desc: "Einzelne Website-Inhalte, Landingpages und Leistungsseiten.", hasRSS: false,
			fields: []SchemaField{
				{Key: "heroHeadline", Label: "Hero-Überschrift", Type: "text"},
				{Key: "ctaLabel", Label: "CTA-Button Text", Type: "text"},
				{Key: "ctaHref", Label: "CTA-Button Link", Type: "url"},
			},
		},
		{
			slug: "portfolio", name: "Referenzen", singular: "Referenz", desc: "Case Studies und abgeschlossene Kundenprojekte.", hasRSS: true,
			fields: []SchemaField{
				{Key: "clientName", Label: "Kunde", Type: "text"},
				{Key: "industry", Label: "Branche", Type: "text"},
				{Key: "projectUrl", Label: "Projekt-URL", Type: "url"},
			},
		},
	}
	for _, d := range defaults {
		fJSON, _ := json.Marshal(d.fields)
		if _, err := tx.Exec(ctx, `
INSERT INTO cms_collections (tenant_id, slug, name, description, singular_name, fields, has_rss)
VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
ON CONFLICT (tenant_id, slug) DO NOTHING`,
			a.TenantID, d.slug, d.name, d.desc, d.singular, fJSON, d.hasRSS); err != nil {
			return err
		}
	}
	return nil
}

func ListCollections(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Collection, error) {
	if err := EnsureDefaultCollections(ctx, tx, a); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT c.id, c.slug, c.name, c.description, c.singular_name, c.fields, c.has_rss,
       (SELECT COUNT(*) FROM cms_entries e WHERE e.tenant_id = c.tenant_id AND e.collection_id = c.id),
       c.created_at, c.updated_at
FROM cms_collections c
WHERE c.tenant_id = $1
ORDER BY c.created_at ASC, c.name ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		var fRaw []byte
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.SingularName, &fRaw, &c.HasRSS, &c.EntryCount, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Fields = []SchemaField{}
		if len(fRaw) > 0 {
			_ = json.Unmarshal(fRaw, &c.Fields)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func CreateCollection(ctx context.Context, tx pgx.Tx, a database.Actor, in CollectionInput) (Collection, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.SingularName = strings.TrimSpace(in.SingularName)
	hasRSS := true
	if in.HasRSS != nil {
		hasRSS = *in.HasRSS
	}
	v := customers.ValidationError{}
	if !slugRe.MatchString(in.Slug) {
		v["slug"] = "Ungültiger Collection-Slug."
	}
	if in.Name == "" {
		v["name"] = "Name ist erforderlich."
	}
	if len(v) > 0 {
		return Collection{}, v
	}
	if in.Fields == nil {
		in.Fields = []SchemaField{}
	}
	fJSON, _ := json.Marshal(in.Fields)
	var c Collection
	var fRaw []byte
	err := tx.QueryRow(ctx, `
INSERT INTO cms_collections (tenant_id, slug, name, description, singular_name, fields, has_rss)
VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
RETURNING id, slug, name, description, singular_name, fields, has_rss, 0::bigint, created_at, updated_at`,
		a.TenantID, in.Slug, in.Name, in.Description, in.SingularName, fJSON, hasRSS).
		Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.SingularName, &fRaw, &c.HasRSS, &c.EntryCount, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Collection{}, ErrDuplicate
		}
		return Collection{}, err
	}
	c.Fields = in.Fields
	if err := database.Audit(ctx, tx, a, "cms_collection.created", "cms_collection", c.ID); err != nil {
		return Collection{}, err
	}
	return c, nil
}

// UpdateCollection aktualisiert Bezeichnung, RSS-Einstellung und modulare Custom-Felder einer Collection.
func UpdateCollection(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in CollectionInput) (Collection, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.SingularName = strings.TrimSpace(in.SingularName)
	hasRSS := true
	if in.HasRSS != nil {
		hasRSS = *in.HasRSS
	}
	v := customers.ValidationError{}
	if in.Name == "" {
		v["name"] = "Name ist erforderlich."
	}
	if len(v) > 0 {
		return Collection{}, v
	}
	cleanFields := make([]SchemaField, 0, len(in.Fields))
	seenKeys := map[string]bool{}
	for _, f := range in.Fields {
		f.Key = strings.TrimSpace(f.Key)
		f.Label = strings.TrimSpace(f.Label)
		f.Type = strings.ToLower(strings.TrimSpace(f.Type))
		if f.Key == "" || seenKeys[f.Key] {
			continue
		}
		seenKeys[f.Key] = true
		if f.Label == "" {
			f.Label = f.Key
		}
		switch f.Type {
		case "text", "textarea", "markdown", "number", "boolean", "date", "url", "image", "select":
		default:
			f.Type = "text"
		}
		cleanFields = append(cleanFields, f)
	}
	fJSON, _ := json.Marshal(cleanFields)
	var c Collection
	var fRaw []byte
	err := tx.QueryRow(ctx, `
UPDATE cms_collections
SET name = $3, description = $4, singular_name = $5, fields = $6::jsonb, has_rss = $7, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, slug, name, description, singular_name, fields, has_rss,
          (SELECT COUNT(*) FROM cms_entries e WHERE e.tenant_id = cms_collections.tenant_id AND e.collection_id = cms_collections.id),
          created_at, updated_at`,
		a.TenantID, id, in.Name, in.Description, in.SingularName, fJSON, hasRSS).
		Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.SingularName, &fRaw, &c.HasRSS, &c.EntryCount, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Collection{}, ErrNotFound
	}
	if err != nil {
		return Collection{}, err
	}
	c.Fields = cleanFields
	if err := database.Audit(ctx, tx, a, "cms_collection.updated", "cms_collection", c.ID); err != nil {
		return Collection{}, err
	}
	return c, nil
}

func DeleteCollection(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM cms_collections WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "cms_collection.deleted", "cms_collection", id)
}

func scanEntry(row pgx.Row) (Entry, error) {
	var e Entry
	var fRaw []byte
	err := row.Scan(
		&e.ID, &e.CollectionID, &e.CollectionSlug, &e.CollectionName, &e.Slug,
		&e.Title, &e.Excerpt, &e.Body, &fRaw, &e.CoverImageURL, &e.AuthorName,
		&e.Category, &e.Tags, &e.SEOTitle, &e.SEODescription, &e.OGImageURL,
		&e.Status, &e.PublishedAt, &e.Revision, &e.CreatedAt, &e.UpdatedAt,
	)
	if err != nil {
		return Entry{}, err
	}
	e.Fields = map[string]any{}
	if len(fRaw) > 0 {
		_ = json.Unmarshal(fRaw, &e.Fields)
	}
	if e.Tags == nil {
		e.Tags = []string{}
	}
	return e, nil
}

const entrySelect = `
e.id, e.collection_id, c.slug, c.name, e.slug, e.title, e.excerpt, e.body, e.fields,
e.cover_image_url, e.author_name, e.category, e.tags, e.seo_title, e.seo_description,
e.og_image_url, e.status, e.published_at, e.revision, e.created_at, e.updated_at`

func ListEntries(ctx context.Context, tx pgx.Tx, a database.Actor, collectionSlug, status string) ([]Entry, error) {
	if err := EnsureDefaultCollections(ctx, tx, a); err != nil {
		return nil, err
	}
	var colArg, stArg *string
	if s := strings.TrimSpace(collectionSlug); s != "" {
		colArg = &s
	}
	if s := strings.TrimSpace(status); s != "" {
		stArg = &s
	}
	rows, err := tx.Query(ctx, `
SELECT `+entrySelect+`
FROM cms_entries e
JOIN cms_collections c ON c.tenant_id = e.tenant_id AND c.id = e.collection_id
WHERE e.tenant_id = $1
  AND ($2::text IS NULL OR c.slug = lower($2::text))
  AND ($3::text IS NULL OR e.status = $3::text)
ORDER BY e.updated_at DESC, e.id DESC
LIMIT 200`, a.TenantID, colArg, stArg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		item, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func normalizeEntryInput(in *EntryInput) (*time.Time, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Excerpt = strings.TrimSpace(in.Excerpt)
	in.Category = strings.TrimSpace(in.Category)
	in.AuthorName = strings.TrimSpace(in.AuthorName)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "draft"
	}
	v := customers.ValidationError{}
	if in.CollectionID == uuid.Nil {
		v["collectionId"] = "Collection ist erforderlich."
	}
	if !entrySlugRe.MatchString(in.Slug) {
		v["slug"] = "Ungültiger Beitrags-Slug."
	}
	if in.Title == "" {
		v["title"] = "Titel ist erforderlich."
	} else if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Höchstens 200 Zeichen."
	}
	switch in.Status {
	case "draft", "published", "scheduled", "archived":
	default:
		v["status"] = "Erlaubt sind draft, published, scheduled oder archived."
	}
	var pubAt *time.Time
	if in.PublishedAt != nil && strings.TrimSpace(*in.PublishedAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.PublishedAt))
		if err != nil {
			if d, derr := time.Parse(time.DateOnly, strings.TrimSpace(*in.PublishedAt)); derr == nil {
				t = d.UTC()
			} else {
				v["publishedAt"] = "Ungültiges Veröffentlichungsdatum."
			}
		}
		if err == nil || !t.IsZero() {
			pubAt = &t
		}
	}
	if in.Status == "published" && pubAt == nil {
		now := time.Now().UTC()
		pubAt = &now
	}
	if in.Status == "scheduled" && pubAt == nil {
		v["publishedAt"] = "Für geplante Beiträge ist ein Veröffentlichungszeitpunkt erforderlich."
	}
	cleanTags := []string{}
	seen := map[string]bool{}
	for _, t := range in.Tags {
		t = strings.TrimSpace(t)
		if t != "" && !seen[strings.ToLower(t)] {
			seen[strings.ToLower(t)] = true
			cleanTags = append(cleanTags, t)
		}
	}
	in.Tags = cleanTags
	if in.Fields == nil {
		in.Fields = map[string]any{}
	}
	if len(v) > 0 {
		return nil, v
	}
	return pubAt, nil
}

func CreateEntry(ctx context.Context, tx pgx.Tx, a database.Actor, in EntryInput) (Entry, error) {
	pubAt, err := normalizeEntryInput(&in)
	if err != nil {
		return Entry{}, err
	}
	fJSON, _ := json.Marshal(in.Fields)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO cms_entries (
  tenant_id, collection_id, slug, title, excerpt, body, fields,
  cover_image_url, author_name, category, tags, seo_title, seo_description,
  og_image_url, status, published_at
)
VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14,$15,$16)
RETURNING id`,
		a.TenantID, in.CollectionID, in.Slug, in.Title, in.Excerpt, in.Body, fJSON,
		in.CoverImageURL, in.AuthorName, in.Category, in.Tags, in.SEOTitle, in.SEODescription,
		in.OGImageURL, in.Status, pubAt).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Entry{}, ErrDuplicate
		}
		return Entry{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO cms_entry_revisions (tenant_id, entry_id, revision, title, excerpt, body, fields, status, created_by)
VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, $7, $8)`,
		a.TenantID, id, in.Title, in.Excerpt, in.Body, fJSON, in.Status, a.UserID); err != nil {
		return Entry{}, err
	}
	if err := database.Audit(ctx, tx, a, "cms_entry.created", "cms_entry", id); err != nil {
		return Entry{}, err
	}
	if in.Status == "published" {
		if err := database.Audit(ctx, tx, a, "cms_entry.published", "cms_entry", id); err != nil {
			return Entry{}, err
		}
	}
	return GetEntry(ctx, tx, a, id)
}

func GetEntry(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Entry, error) {
	e, err := scanEntry(tx.QueryRow(ctx, `
SELECT `+entrySelect+`
FROM cms_entries e
JOIN cms_collections c ON c.tenant_id = e.tenant_id AND c.id = e.collection_id
WHERE e.tenant_id = $1 AND e.id = $2`, a.TenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

func UpdateEntry(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in EntryInput) (Entry, error) {
	pubAt, err := normalizeEntryInput(&in)
	if err != nil {
		return Entry{}, err
	}
	fJSON, _ := json.Marshal(in.Fields)
	var rev int
	err = tx.QueryRow(ctx, `
UPDATE cms_entries
SET collection_id = $3, slug = $4, title = $5, excerpt = $6, body = $7, fields = $8::jsonb,
    cover_image_url = $9, author_name = $10, category = $11, tags = $12,
    seo_title = $13, seo_description = $14, og_image_url = $15,
    status = $16, published_at = COALESCE($17, published_at),
    revision = revision + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING revision`,
		a.TenantID, id, in.CollectionID, in.Slug, in.Title, in.Excerpt, in.Body, fJSON,
		in.CoverImageURL, in.AuthorName, in.Category, in.Tags,
		in.SEOTitle, in.SEODescription, in.OGImageURL, in.Status, pubAt).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Entry{}, ErrDuplicate
		}
		return Entry{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO cms_entry_revisions (tenant_id, entry_id, revision, title, excerpt, body, fields, status, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)`,
		a.TenantID, id, rev, in.Title, in.Excerpt, in.Body, fJSON, in.Status, a.UserID); err != nil {
		return Entry{}, err
	}
	if err := database.Audit(ctx, tx, a, "cms_entry.updated", "cms_entry", id); err != nil {
		return Entry{}, err
	}
	if in.Status == "published" {
		if err := database.Audit(ctx, tx, a, "cms_entry.published", "cms_entry", id); err != nil {
			return Entry{}, err
		}
	}
	return GetEntry(ctx, tx, a, id)
}

// RestoreRevision stellt eine frühere Revision als neue aktuelle Fassung (revision + 1) wieder her.
func RestoreRevision(ctx context.Context, tx pgx.Tx, a database.Actor, entryID uuid.UUID, revision int) (Entry, error) {
	var title, excerpt, body, status string
	var fieldsRaw []byte
	err := tx.QueryRow(ctx, `
SELECT title, excerpt, body, fields, status
FROM cms_entry_revisions
WHERE tenant_id = $1 AND entry_id = $2 AND revision = $3`, a.TenantID, entryID, revision).
		Scan(&title, &excerpt, &body, &fieldsRaw, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	var newRev int
	err = tx.QueryRow(ctx, `
UPDATE cms_entries
SET title = $3, excerpt = $4, body = $5, fields = $6::jsonb, status = $7,
    published_at = CASE WHEN $7 = 'published' AND published_at IS NULL THEN now() ELSE published_at END,
    revision = revision + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING revision`, a.TenantID, entryID, title, excerpt, body, fieldsRaw, status).Scan(&newRev)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO cms_entry_revisions (tenant_id, entry_id, revision, title, excerpt, body, fields, status, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)`,
		a.TenantID, entryID, newRev, title, excerpt, body, fieldsRaw, status, a.UserID); err != nil {
		return Entry{}, err
	}
	if err := database.Audit(ctx, tx, a, "cms_entry.restored", "cms_entry", entryID); err != nil {
		return Entry{}, err
	}
	if status == "published" {
		if err := database.Audit(ctx, tx, a, "cms_entry.published", "cms_entry", entryID); err != nil {
			return Entry{}, err
		}
	}
	return GetEntry(ctx, tx, a, entryID)
}

func DeleteEntry(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM cms_entries WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "cms_entry.deleted", "cms_entry", id)
}

func ListRevisions(ctx context.Context, tx pgx.Tx, a database.Actor, entryID uuid.UUID) ([]EntryRevision, error) {
	rows, err := tx.Query(ctx, `
SELECT id, revision, title, excerpt, body, fields, status, created_at
FROM cms_entry_revisions
WHERE tenant_id = $1 AND entry_id = $2
ORDER BY revision DESC
LIMIT 50`, a.TenantID, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EntryRevision{}
	for rows.Next() {
		var r EntryRevision
		var fRaw []byte
		if err := rows.Scan(&r.ID, &r.Revision, &r.Title, &r.Excerpt, &r.Body, &fRaw, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Fields = map[string]any{}
		if len(fRaw) > 0 {
			_ = json.Unmarshal(fRaw, &r.Fields)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func ListMenus(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Menu, error) {
	rows, err := tx.Query(ctx, `SELECT id, slug, name, items, version, updated_at FROM cms_menus WHERE tenant_id = $1 ORDER BY slug ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Menu{}
	for rows.Next() {
		var m Menu
		var raw []byte
		if err := rows.Scan(&m.ID, &m.Slug, &m.Name, &raw, &m.Version, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Items = []MenuItem{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &m.Items)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func UpsertMenu(ctx context.Context, tx pgx.Tx, a database.Actor, in MenuInput) (Menu, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	v := customers.ValidationError{}
	if !slugRe.MatchString(in.Slug) {
		v["slug"] = "Ungültiger Menü-Slug."
	}
	if in.Name == "" {
		v["name"] = "Menüname ist erforderlich."
	}
	if len(v) > 0 {
		return Menu{}, v
	}
	if in.Items == nil {
		in.Items = []MenuItem{}
	}
	raw, _ := json.Marshal(in.Items)
	var m Menu
	var outRaw []byte
	err := tx.QueryRow(ctx, `
INSERT INTO cms_menus (tenant_id, slug, name, items)
VALUES ($1, $2, $3, $4::jsonb)
ON CONFLICT (tenant_id, slug) DO UPDATE SET
  name = EXCLUDED.name,
  items = EXCLUDED.items,
  version = cms_menus.version + 1,
  updated_at = now()
RETURNING id, slug, name, items, version, updated_at`, a.TenantID, in.Slug, in.Name, raw).
		Scan(&m.ID, &m.Slug, &m.Name, &outRaw, &m.Version, &m.UpdatedAt)
	if err != nil {
		return Menu{}, err
	}
	m.Items = in.Items
	return m, nil
}

// PublicListEntries liefert veröffentlichte CMS-Einträge inkl. starkem ETag für Edge-/SDK-Caching.
func PublicListEntries(ctx context.Context, pool *pgxpool.Pool, tenantSlug, collectionSlug, tag, category, search string, limit int) (PublicCollectionResponse, error) {
	rows, err := pool.Query(ctx, `SELECT * FROM public_cms_list_entries($1,$2,$3,$4,$5,$6)`,
		tenantSlug, collectionSlug, tag, category, search, limit)
	if err != nil {
		return PublicCollectionResponse{}, err
	}
	defer rows.Close()

	var resp PublicCollectionResponse
	resp.Items = []PublicEntry{}
	foundCollection := false
	h := sha256.New()

	for rows.Next() {
		foundCollection = true
		var (
			entryID  *uuid.UUID
			slug     *string
			title    *string
			excerpt  *string
			body     *string
			fRaw     []byte
			cover    *string
			author   *string
			cat      *string
			tags     []string
			seoTitle *string
			seoDesc  *string
			ogImg    *string
			pubAt    *time.Time
			rev      *int
			updAt    *time.Time
		)
		if err := rows.Scan(
			&resp.TenantName, &resp.CollectionName, &resp.CollectionSlug, &resp.HasRSS,
			&entryID, &slug, &title, &excerpt, &body, &fRaw, &cover, &author, &cat,
			&tags, &seoTitle, &seoDesc, &ogImg, &pubAt, &rev, &updAt,
		); err != nil {
			return PublicCollectionResponse{}, err
		}
		if entryID == nil {
			continue
		}
		e := PublicEntry{
			ID:             *entryID,
			CollectionSlug: resp.CollectionSlug,
			Slug:           *slug,
			Title:          *title,
			Excerpt:        deref(excerpt),
			Body:           deref(body),
			Fields:         map[string]any{},
			CoverImageURL:  deref(cover),
			AuthorName:     deref(author),
			Category:       deref(cat),
			Tags:           tags,
			SEOTitle:       deref(seoTitle),
			SEODescription: deref(seoDesc),
			OGImageURL:     deref(ogImg),
		}
		if e.Tags == nil {
			e.Tags = []string{}
		}
		if len(fRaw) > 0 {
			_ = json.Unmarshal(fRaw, &e.Fields)
		}
		if pubAt != nil {
			e.PublishedAt = *pubAt
		}
		if rev != nil {
			e.Revision = *rev
		}
		if updAt != nil {
			e.UpdatedAt = *updAt
		}
		resp.Items = append(resp.Items, e)
		fmt.Fprintf(h, "%s:%d:%d|", e.ID, e.Revision, e.UpdatedAt.UnixNano())
	}
	if err := rows.Err(); err != nil {
		return PublicCollectionResponse{}, err
	}
	if !foundCollection {
		return PublicCollectionResponse{}, ErrNotFound
	}
	resp.ETag = fmt.Sprintf(`"cms-%s-%s"`, resp.CollectionSlug, hex.EncodeToString(h.Sum(nil))[:16])
	return resp, nil
}

func PublicGetEntry(ctx context.Context, pool *pgxpool.Pool, tenantSlug, collectionSlug, entrySlug string) (PublicEntry, string, error) {
	var e PublicEntry
	var fRaw []byte
	err := pool.QueryRow(ctx, `SELECT * FROM public_cms_get_entry($1,$2,$3)`, tenantSlug, collectionSlug, entrySlug).Scan(
		&e.ID, &e.CollectionSlug, &e.Slug, &e.Title, &e.Excerpt, &e.Body, &fRaw,
		&e.CoverImageURL, &e.AuthorName, &e.Category, &e.Tags,
		&e.SEOTitle, &e.SEODescription, &e.OGImageURL,
		&e.PublishedAt, &e.Revision, &e.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicEntry{}, "", ErrNotFound
	}
	if err != nil {
		return PublicEntry{}, "", err
	}
	e.Fields = map[string]any{}
	if len(fRaw) > 0 {
		_ = json.Unmarshal(fRaw, &e.Fields)
	}
	if e.Tags == nil {
		e.Tags = []string{}
	}
	etag := fmt.Sprintf(`"cms-entry-%s-r%d"`, e.ID.String()[:8], e.Revision)
	return e, etag, nil
}

func PublicGetMenu(ctx context.Context, pool *pgxpool.Pool, tenantSlug, menuSlug string) (Menu, string, error) {
	var m Menu
	var raw []byte
	err := pool.QueryRow(ctx, `SELECT * FROM public_cms_get_menu($1,$2)`, tenantSlug, menuSlug).
		Scan(&m.ID, &m.Slug, &m.Name, &raw, &m.Version, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Menu{}, "", ErrNotFound
	}
	if err != nil {
		return Menu{}, "", err
	}
	m.Items = []MenuItem{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.Items)
	}
	return m, fmt.Sprintf(`"cms-menu-%s-v%d"`, m.Slug, m.Version), nil
}

// RenderRSS erzeugt einen normgerechten RSS-2.0-Feed für eine CMS-Collection (z. B. Blog).
func RenderRSS(resp PublicCollectionResponse, baseURL string) ([]byte, error) {
	type rssItem struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		GUID        string `xml:"guid"`
		Description string `xml:"description"`
		PubDate     string `xml:"pubDate"`
	}
	type rssChannel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Items       []rssItem `xml:"item"`
	}
	type rssRoot struct {
		XMLName xml.Name   `xml:"rss"`
		Version string     `xml:"version,attr"`
		Channel rssChannel `xml:"channel"`
	}
	items := make([]rssItem, 0, len(resp.Items))
	for _, e := range resp.Items {
		link := strings.TrimRight(baseURL, "/") + "/" + resp.CollectionSlug + "/" + e.Slug
		desc := e.Excerpt
		if desc == "" {
			desc = e.Body
		}
		items = append(items, rssItem{
			Title:       e.Title,
			Link:        link,
			GUID:        e.ID.String(),
			Description: desc,
			PubDate:     e.PublishedAt.UTC().Format(time.RFC1123Z),
		})
	}
	doc := rssRoot{
		Version: "2.0",
		Channel: rssChannel{
			Title:       resp.TenantName + " · " + resp.CollectionName,
			Link:        baseURL,
			Description: resp.CollectionName,
			Items:       items,
		},
	}
	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
