package collab

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// BrandData hängt von der Art ab; unbenutzte Felder bleiben leer.
type BrandData struct {
	Hex        string `json:"hex,omitempty"`
	CMYK       string `json:"cmyk,omitempty"`
	Pantone    string `json:"pantone,omitempty"`
	Weights    string `json:"weights,omitempty"`
	Source     string `json:"source,omitempty"`
	Background string `json:"background,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type BrandInput struct {
	CustomerID uuid.UUID `json:"customerId"`
	Kind       string    `json:"kind"`
	Variant    string    `json:"variant"`
	Name       string    `json:"name"`
	Data       BrandData `json:"data"`
}

type BrandItem struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	Variant    string     `json:"variant"`
	Name       string     `json:"name"`
	Data       BrandData  `json:"data"`
	DocumentID *uuid.UUID `json:"documentId"`
	Filename   *string    `json:"filename"`
	Mime       *string    `json:"mime"`
	Size       *int64     `json:"size"`
	Side       string     `json:"side"`
	Author     string     `json:"author"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type BrandKit struct {
	CustomerID uuid.UUID   `json:"customerId"`
	Customer   string      `json:"customer"`
	Items      []BrandItem `json:"items"`
}

// variants je Art; Bilder, Icons, Vorlagen und Richtlinien sind frei benannt.
var variants = map[string][]string{
	"logo":      {"primary", "secondary", "wordmark", "symbol", "mono"},
	"color":     {"primary", "secondary", "accent", "neutral"},
	"font":      {"heading", "body", "accent"},
	"image":     {""},
	"icon":      {""},
	"template":  {"", "letter", "card", "presentation", "social", "email"},
	"guideline": {""},
}

// formats erlaubt je Art nur passende Dateien.
var formats = map[string][]string{
	"logo":      {".svg", ".png", ".jpg", ".jpeg", ".webp", ".pdf", ".eps", ".ai"},
	"font":      {".woff2", ".woff", ".ttf", ".otf", ".zip"},
	"image":     {".png", ".jpg", ".jpeg", ".webp", ".svg", ".pdf", ".tif", ".tiff", ".psd"},
	"icon":      {".svg", ".png", ".ico", ".zip"},
	"template":  nil,
	"guideline": {".pdf", ".pptx", ".key", ".docx", ".zip"},
}

var hex = regexp.MustCompile(`^#[0-9A-F]{6}$`)

func (in *BrandInput) validate(filename string, content []byte) error {
	v := customers.ValidationError{}
	text(v, "name", &in.Name, 100, true)
	allowed, known := variants[in.Kind]
	if !known {
		v["kind"] = "Unbekannte Art."
		return v
	}
	oneOf(v, "variant", in.Variant, allowed...)
	for field, value := range map[string]*string{"cmyk": &in.Data.CMYK, "pantone": &in.Data.Pantone, "weights": &in.Data.Weights, "notes": &in.Data.Notes} {
		text(v, field, value, 500, false)
	}
	text(v, "source", &in.Data.Source, 500, false)
	if in.Data.Source != "" && !strings.HasPrefix(in.Data.Source, "https://") {
		v["source"] = "Bitte eine Adresse mit https:// angeben."
	}
	if in.Data.Background != "" {
		oneOf(v, "background", in.Data.Background, "light", "dark", "any")
	}
	if in.Kind == "color" {
		in.Data.Hex = strings.ToUpper(strings.TrimSpace(in.Data.Hex))
		if !strings.HasPrefix(in.Data.Hex, "#") {
			in.Data.Hex = "#" + in.Data.Hex
		}
		if !hex.MatchString(in.Data.Hex) {
			v["hex"] = "Bitte als #RRGGBB angeben."
		}
		if len(content) > 0 {
			v["file"] = "Farben haben keine Datei."
		}
	} else {
		in.Data.Hex = ""
		if len(content) == 0 && in.Kind != "font" {
			v["file"] = "Bitte eine Datei auswählen."
		}
		if list := formats[in.Kind]; len(content) > 0 && list != nil {
			ext := strings.ToLower(path.Ext(filename))
			ok := false
			for _, f := range list {
				ok = ok || f == ext
			}
			if !ok {
				v["file"] = "Erlaubt sind " + strings.Join(list, ", ") + "."
			}
		}
	}
	return checked(v)
}

const selectBrand = `
SELECT b.id, b.kind, b.variant, b.name, b.data, b.document_id, v.filename, v.mime, v.size, b.side, b.author, b.created_at
FROM brand_items b
JOIN customers c ON c.tenant_id = b.tenant_id AND c.id = b.customer_id
LEFT JOIN LATERAL (SELECT filename, mime, size FROM document_versions x WHERE x.tenant_id = b.tenant_id AND x.document_id = b.document_id ORDER BY version DESC LIMIT 1) v ON true
WHERE b.tenant_id = $1 AND b.customer_id = $2 AND ` + visible + ` `

// EnableBrandKit öffnet den Brand-Kit-Bereich für einen Kunden durch eine explizite Mitarbeiteraktion.
func EnableBrandKit(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (BrandKit, error) {
	if a.IsPortal() {
		return BrandKit{}, database.ErrNoAccess
	}
	if _, err := customers.Lock(ctx, tx, a, customer); err != nil {
		return BrandKit{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE customers SET brand_kit_enabled = true WHERE tenant_id = $1 AND id = $2 AND NOT brand_kit_enabled`, a.TenantID, customer)
	if err != nil {
		return BrandKit{}, err
	}
	if tag.RowsAffected() > 0 {
		if err := database.Audit(ctx, tx, a, "brand_kit.enabled", "customer", customer); err != nil {
			return BrandKit{}, err
		}
	}
	return GetBrandKit(ctx, tx, a, customer)
}

func GetBrandKit(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (BrandKit, error) {
	kit := BrandKit{CustomerID: target(a, customer)}
	c, err := customers.Get(ctx, tx, a, kit.CustomerID)
	if err != nil {
		return kit, err
	}
	if !c.BrandKitEnabled {
		return kit, customers.ErrNotFound
	}
	kit.Customer = c.DisplayName
	rows, err := tx.Query(ctx, selectBrand+`ORDER BY b.kind, b.position, b.id`, a.TenantID, kit.CustomerID)
	if err != nil {
		return kit, err
	}
	kit.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[BrandItem])
	return kit, err
}

func AddBrandItem(ctx context.Context, tx pgx.Tx, a database.Actor, in BrandInput, filename string, content []byte) (BrandKit, error) {
	in.CustomerID = target(a, in.CustomerID)
	if err := in.validate(filename, content); err != nil {
		return BrandKit{}, err
	}
	if err := lockCustomer(ctx, tx, a, in.CustomerID); err != nil {
		return BrandKit{}, err
	}
	var enabled bool
	if err := tx.QueryRow(ctx, `SELECT brand_kit_enabled FROM customers WHERE tenant_id = $1 AND id = $2`, a.TenantID, in.CustomerID).Scan(&enabled); err != nil {
		return BrandKit{}, err
	}
	if !enabled {
		return BrandKit{}, customers.ErrNotFound
	}
	var document *uuid.UUID
	if len(content) > 0 {
		cid := in.CustomerID
		id, err := insertDocument(ctx, tx, a, "brand", DocumentInput{CustomerID: &cid, Name: in.Name, Visibility: "customer"}, filename, content)
		if err != nil {
			return BrandKit{}, err
		}
		document = &id
	}
	side, name, err := author(ctx, tx, a)
	if err != nil {
		return BrandKit{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO brand_items (tenant_id, customer_id, kind, variant, name, data, document_id, side, author, position)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, (SELECT coalesce(max(position), 0) + 1 FROM brand_items WHERE tenant_id = $1 AND customer_id = $2 AND kind = $3)) RETURNING id`,
		a.TenantID, in.CustomerID, in.Kind, in.Variant, in.Name, in.Data, document, side, name).Scan(&id)
	if err != nil {
		return BrandKit{}, err
	}
	if err := database.Audit(ctx, tx, a, "brand_item.created", "brand_item", id); err != nil {
		return BrandKit{}, err
	}
	return GetBrandKit(ctx, tx, a, in.CustomerID)
}

// DeleteBrandItem: im Portal nur, was der Kunde selbst hochgeladen hat.
func DeleteBrandItem(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (BrandKit, error) {
	var customer uuid.UUID
	var document *uuid.UUID
	var side string
	err := tx.QueryRow(ctx, `SELECT b.customer_id, b.document_id, b.side FROM brand_items b JOIN customers c ON c.tenant_id = b.tenant_id AND c.id = b.customer_id WHERE b.tenant_id = $1 AND b.id = $2 AND `+visible, a.TenantID, id).Scan(&customer, &document, &side)
	if err == pgx.ErrNoRows {
		return BrandKit{}, customers.ErrNotFound
	} else if err != nil {
		return BrandKit{}, err
	}
	if a.IsPortal() && side != "customer" {
		return BrandKit{}, database.ErrNoAccess
	}
	if _, err := tx.Exec(ctx, `DELETE FROM brand_items WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return BrandKit{}, err
	}
	if document != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE tenant_id = $1 AND id = $2 AND kind = 'brand'`, a.TenantID, document); err != nil {
			return BrandKit{}, err
		}
	}
	if err := database.Audit(ctx, tx, a, "brand_item.deleted", "brand_item", id); err != nil {
		return BrandKit{}, err
	}
	return GetBrandKit(ctx, tx, a, customer)
}

var folders = map[string]string{"logo": "Logos", "color": "Farben", "font": "Typografie", "image": "Bildwelt", "icon": "Icons", "template": "Vorlagen", "guideline": "Richtlinien"}

var unsafe = regexp.MustCompile(`[^\pL\pN._ -]+`)

// safe verhindert Pfade und Steuerzeichen in Archivnamen.
func safe(s string) string {
	s = strings.Trim(unsafe.ReplaceAllString(s, "_"), ". ")
	if s == "" {
		return "Datei"
	}
	return s
}

// Archive packt das Brand-Kit nach Art und Variante, Farben als Textdatei.
func Archive(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (File, error) {
	kit, err := GetBrandKit(ctx, tx, a, customer)
	if err != nil {
		return File{}, err
	}
	var total int64
	for _, i := range kit.Items {
		if i.Size != nil {
			total += *i.Size
		}
	}
	if total > 200<<20 {
		return File{}, customers.ValidationError{"file": "Das Brand-Kit ist für einen Download zu groß."}
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	used := map[string]int{}
	var colors strings.Builder
	for _, i := range kit.Items {
		if i.Kind == "color" {
			fmt.Fprintf(&colors, "%s (%s): %s", i.Name, i.Variant, i.Data.Hex)
			for label, value := range map[string]string{"CMYK": i.Data.CMYK, "Pantone": i.Data.Pantone} {
				if value != "" {
					fmt.Fprintf(&colors, ", %s %s", label, value)
				}
			}
			colors.WriteString("\n")
		}
		if i.DocumentID == nil {
			continue
		}
		f, err := Content(ctx, tx, a, *i.DocumentID, 0)
		if err != nil {
			return File{}, err
		}
		dir := folders[i.Kind]
		if i.Variant != "" {
			dir += "/" + safe(i.Variant)
		}
		name := dir + "/" + safe(f.Name)
		if used[name]++; used[name] > 1 {
			ext := path.Ext(name)
			name = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), used[name], ext)
		}
		w, err := z.Create(name)
		if err != nil {
			return File{}, err
		}
		if _, err := w.Write(f.Content); err != nil {
			return File{}, err
		}
	}
	if colors.Len() > 0 {
		w, err := z.Create("Farben/Farben.txt")
		if err != nil {
			return File{}, err
		}
		if _, err := w.Write([]byte(colors.String())); err != nil {
			return File{}, err
		}
	}
	if err := z.Close(); err != nil {
		return File{}, err
	}
	return File{Name: "Brand-Kit " + safe(kit.Customer) + ".zip", Mime: "application/zip", Content: out.Bytes()}, nil
}
