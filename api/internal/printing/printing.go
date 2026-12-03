// Package printing ist der Serverteil des Managed Service „Druckservice“ (PLAN §12a):
// Preise über verknüpfte Artikel, Umschläge, Portotabelle und die automatische Paketbildung.
package printing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Paketgrößen nach Postformat; sie wählen den Rechnungsartikel „Druckservice (S/K/G/M)“.
const (
	SizeStandard = "S"
	SizeKompakt  = "K"
	SizeGross    = "G"
	SizeMaxi     = "M"
)

// InvoiceArticles verknüpft je Paketgröße den Artikel, der auf der Rechnung steht.
type InvoiceArticles struct {
	S *uuid.UUID `json:"S"`
	K *uuid.UUID `json:"K"`
	G *uuid.UUID `json:"G"`
	M *uuid.UUID `json:"M"`
}

func (ia InvoiceArticles) forSize(size string) *uuid.UUID {
	switch size {
	case SizeStandard:
		return ia.S
	case SizeKompakt:
		return ia.K
	case SizeGross:
		return ia.G
	case SizeMaxi:
		return ia.M
	}
	return nil
}

// Envelope ist ein Umschlag mit Maßen, Gewicht und Artikel (Preis je Stück).
type Envelope struct {
	Name       string     `json:"name"`
	LengthMM   int        `json:"lengthMm"`
	WidthMM    int        `json:"widthMm"`
	WeightMg   int        `json:"weightMg"`
	FoldLayers int        `json:"foldLayers"`
	MaxSheets  *int       `json:"maxSheets"`
	ArticleID  *uuid.UUID `json:"articleId"`
}

// PostageRate ist ein Portosatz der Deutschen Post (Format oder Zusatzleistung) ab einem Datum.
type PostageRate struct {
	Kind        string   `json:"kind"` // letter, service
	Code        string   `json:"code"`
	Label       string   `json:"label"`
	Size        *string  `json:"size"`
	MaxWeightG  *int     `json:"maxWeightG"`
	MinLengthMM int      `json:"minLengthMm"`
	MaxLengthMM *int     `json:"maxLengthMm"`
	MinWidthMM  int      `json:"minWidthMm"`
	MaxWidthMM  *int     `json:"maxWidthMm"`
	MaxHeightMM *float64 `json:"maxHeightMm"`
	PriceCents  int64    `json:"priceCents"`
	ValidFrom   string   `json:"validFrom"`
}

// Settings sind die Einstellungen des Druckservice eines Mandanten.
type Settings struct {
	PaperGsm          int             `json:"paperGsm"`
	SheetThicknessUm  int             `json:"sheetThicknessUm"`
	InkBwArticleID    *uuid.UUID      `json:"inkBwArticleId"`
	InkColorArticleID *uuid.UUID      `json:"inkColorArticleId"`
	PaperArticleID    *uuid.UUID      `json:"paperArticleId"`
	InvoiceArticles   InvoiceArticles `json:"invoiceArticles"`
	Envelopes         []Envelope      `json:"envelopes"`
	// DefaultEnvelopes bzw. DefaultPostage: noch nichts gespeichert, es gelten die Vorgaben.
	DefaultEnvelopes bool          `json:"defaultEnvelopes"`
	PostageRates     []PostageRate `json:"postageRates"`
	DefaultPostage   bool          `json:"defaultPostage"`
	// LowCreditCents: Fällt das Guthaben eines Kunden darunter, wird er einmal gewarnt (0: aus).
	LowCreditCents int64 `json:"lowCreditCents"`
}

// SettingsInput ändert Papier, Artikelverknüpfungen und Umschläge (Umschläge werden ersetzt).
type SettingsInput struct {
	PaperGsm          int             `json:"paperGsm"`
	SheetThicknessUm  int             `json:"sheetThicknessUm"`
	InkBwArticleID    *uuid.UUID      `json:"inkBwArticleId"`
	InkColorArticleID *uuid.UUID      `json:"inkColorArticleId"`
	PaperArticleID    *uuid.UUID      `json:"paperArticleId"`
	InvoiceArticles   InvoiceArticles `json:"invoiceArticles"`
	Envelopes         []Envelope      `json:"envelopes"`
	LowCreditCents    int64           `json:"lowCreditCents"`
}

func ptr[T any](v T) *T { return &v }

// DefaultEnvelopes sind übliche Fensterumschläge: DIN lang (dreifach gefaltet) und C4 (ungefaltet).
func DefaultEnvelopes() []Envelope {
	return []Envelope{
		{Name: "DIN lang mit Fenster", LengthMM: 220, WidthMM: 110, WeightMg: 5000, FoldLayers: 3, MaxSheets: ptr(10)},
		{Name: "C4 mit Fenster", LengthMM: 324, WidthMM: 229, WeightMg: 16000, FoldLayers: 1},
	}
}

// DefaultPostageRates sind die Inlandspreise der Deutschen Post, gültig seit 01.01.2025
// (Stand 2026, Quelle: deutschepost.de „Briefe in Deutschland“).
func DefaultPostageRates() []PostageRate {
	const from = "2025-01-01"
	letter := func(code, label, size string, weight, minL, maxL, minW, maxW int, height float64, price int64) PostageRate {
		return PostageRate{
			Kind: "letter", Code: code, Label: label, Size: ptr(size), MaxWeightG: ptr(weight),
			MinLengthMM: minL, MaxLengthMM: ptr(maxL), MinWidthMM: minW, MaxWidthMM: ptr(maxW),
			MaxHeightMM: ptr(height), PriceCents: price, ValidFrom: from,
		}
	}
	service := func(code, label string, price int64) PostageRate {
		return PostageRate{Kind: "service", Code: code, Label: label, PriceCents: price, ValidFrom: from}
	}
	return []PostageRate{
		letter("standardbrief", "Standardbrief", SizeStandard, 20, 140, 235, 90, 125, 5, 95),
		letter("kompaktbrief", "Kompaktbrief", SizeKompakt, 50, 100, 235, 70, 125, 10, 110),
		letter("grossbrief", "Großbrief", SizeGross, 500, 100, 353, 70, 250, 20, 180),
		letter("maxibrief", "Maxibrief", SizeMaxi, 1000, 100, 353, 70, 250, 50, 290),
		service("einschreiben_einwurf", "Einschreiben Einwurf", 235),
		service("einschreiben", "Einschreiben", 265),
		service("einschreiben_rueckschein", "Einschreiben Rückschein", 485),
	}
}

// GetSettings liefert die Einstellungen; ohne gespeicherte Werte gelten die Vorgaben.
func GetSettings(ctx context.Context, tx pgx.Tx, a database.Actor) (Settings, error) {
	s := Settings{PaperGsm: 80, SheetThicknessUm: 100}
	err := tx.QueryRow(ctx, `
SELECT paper_gsm, sheet_thickness_um, ink_bw_article_id, ink_color_article_id, paper_article_id,
       invoice_article_s_id, invoice_article_k_id, invoice_article_g_id, invoice_article_m_id, low_credit_cents
FROM print_settings WHERE tenant_id = $1`, a.TenantID).Scan(
		&s.PaperGsm, &s.SheetThicknessUm, &s.InkBwArticleID, &s.InkColorArticleID, &s.PaperArticleID,
		&s.InvoiceArticles.S, &s.InvoiceArticles.K, &s.InvoiceArticles.G, &s.InvoiceArticles.M, &s.LowCreditCents)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, err
	}

	rows, err := tx.Query(ctx, `
SELECT name, length_mm, width_mm, weight_mg, fold_layers, max_sheets, article_id
FROM print_envelopes WHERE tenant_id = $1 ORDER BY position, id`, a.TenantID)
	if err != nil {
		return Settings{}, err
	}
	s.Envelopes, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (e Envelope, err error) {
		err = row.Scan(&e.Name, &e.LengthMM, &e.WidthMM, &e.WeightMg, &e.FoldLayers, &e.MaxSheets, &e.ArticleID)
		return e, err
	})
	if err != nil {
		return Settings{}, err
	}
	if len(s.Envelopes) == 0 {
		s.Envelopes, s.DefaultEnvelopes = DefaultEnvelopes(), true
	}

	s.PostageRates, err = listPostageRates(ctx, tx, a)
	if err != nil {
		return Settings{}, err
	}
	if len(s.PostageRates) == 0 {
		s.PostageRates, s.DefaultPostage = DefaultPostageRates(), true
	}
	return s, nil
}

func listPostageRates(ctx context.Context, tx pgx.Tx, a database.Actor) ([]PostageRate, error) {
	rows, err := tx.Query(ctx, `
SELECT kind, code, label, size, max_weight_g, min_length_mm, max_length_mm, min_width_mm, max_width_mm,
       max_height_mm::float8, price_cents, valid_from::text
FROM postage_rates WHERE tenant_id = $1
ORDER BY kind, valid_from DESC, max_weight_g NULLS LAST, price_cents, code`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r PostageRate, err error) {
		err = row.Scan(&r.Kind, &r.Code, &r.Label, &r.Size, &r.MaxWeightG, &r.MinLengthMM, &r.MaxLengthMM,
			&r.MinWidthMM, &r.MaxWidthMM, &r.MaxHeightMM, &r.PriceCents, &r.ValidFrom)
		return r, err
	})
}

func validateArticles(ctx context.Context, tx pgx.Tx, a database.Actor, v customers.ValidationError, refs map[string]*uuid.UUID) error {
	for field, id := range refs {
		if id == nil {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM articles WHERE tenant_id = $1 AND id = $2 AND archived_at IS NULL)`,
			a.TenantID, *id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			v[field] = "Artikel nicht gefunden oder archiviert."
		}
	}
	return nil
}

// UpdateSettings speichert Papier, Artikelverknüpfungen und ersetzt die Umschläge.
func UpdateSettings(ctx context.Context, tx pgx.Tx, a database.Actor, in SettingsInput) (Settings, error) {
	v := customers.ValidationError{}
	if in.PaperGsm < 40 || in.PaperGsm > 300 {
		v["paperGsm"] = "Papiergewicht zwischen 40 und 300 g/m²."
	}
	if in.SheetThicknessUm < 40 || in.SheetThicknessUm > 500 {
		v["sheetThicknessUm"] = "Blattstärke zwischen 40 und 500 µm."
	}
	if in.LowCreditCents < 0 || in.LowCreditCents > 100000000 {
		v["lowCreditCents"] = "Warnschwelle zwischen 0 und 1.000.000 €."
	}
	if len(in.Envelopes) == 0 || len(in.Envelopes) > 20 {
		v["envelopes"] = "Mindestens ein und höchstens 20 Umschläge."
	}
	refs := map[string]*uuid.UUID{
		"inkBwArticleId":    in.InkBwArticleID,
		"inkColorArticleId": in.InkColorArticleID,
		"paperArticleId":    in.PaperArticleID,
		"invoiceArticles.S": in.InvoiceArticles.S,
		"invoiceArticles.K": in.InvoiceArticles.K,
		"invoiceArticles.G": in.InvoiceArticles.G,
		"invoiceArticles.M": in.InvoiceArticles.M,
	}
	for i := range in.Envelopes {
		e := &in.Envelopes[i]
		e.Name = strings.TrimSpace(e.Name)
		field := fmt.Sprintf("envelopes.%d", i)
		switch {
		case e.Name == "" || utf8.RuneCountInString(e.Name) > 100:
			v[field] = "Name mit höchstens 100 Zeichen angeben."
		case e.LengthMM < 50 || e.LengthMM > 500 || e.WidthMM < 50 || e.WidthMM > 500:
			v[field] = "Länge und Breite zwischen 50 und 500 mm."
		case e.WeightMg < 0 || e.WeightMg > 200000:
			v[field] = "Gewicht zwischen 0 und 200 g."
		case e.FoldLayers < 1 || e.FoldLayers > 4:
			v[field] = "Faltlagen zwischen 1 und 4."
		case e.MaxSheets != nil && *e.MaxSheets < 1:
			v[field] = "Höchstzahl Blätter muss positiv sein."
		}
		refs[field+".articleId"] = e.ArticleID
	}
	if err := validateArticles(ctx, tx, a, v, refs); err != nil {
		return Settings{}, err
	}
	if len(v) > 0 {
		return Settings{}, v
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO print_settings (tenant_id, paper_gsm, sheet_thickness_um, ink_bw_article_id, ink_color_article_id,
  paper_article_id, invoice_article_s_id, invoice_article_k_id, invoice_article_g_id, invoice_article_m_id, low_credit_cents)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (tenant_id) DO UPDATE SET
  paper_gsm = EXCLUDED.paper_gsm, sheet_thickness_um = EXCLUDED.sheet_thickness_um,
  ink_bw_article_id = EXCLUDED.ink_bw_article_id, ink_color_article_id = EXCLUDED.ink_color_article_id,
  paper_article_id = EXCLUDED.paper_article_id,
  invoice_article_s_id = EXCLUDED.invoice_article_s_id, invoice_article_k_id = EXCLUDED.invoice_article_k_id,
  invoice_article_g_id = EXCLUDED.invoice_article_g_id, invoice_article_m_id = EXCLUDED.invoice_article_m_id,
  low_credit_cents = EXCLUDED.low_credit_cents, updated_at = now()`,
		a.TenantID, in.PaperGsm, in.SheetThicknessUm, in.InkBwArticleID, in.InkColorArticleID, in.PaperArticleID,
		in.InvoiceArticles.S, in.InvoiceArticles.K, in.InvoiceArticles.G, in.InvoiceArticles.M, in.LowCreditCents); err != nil {
		return Settings{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM print_envelopes WHERE tenant_id = $1`, a.TenantID); err != nil {
		return Settings{}, err
	}
	for i, e := range in.Envelopes {
		if _, err := tx.Exec(ctx, `
INSERT INTO print_envelopes (tenant_id, name, length_mm, width_mm, weight_mg, fold_layers, max_sheets, article_id, position)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			a.TenantID, e.Name, e.LengthMM, e.WidthMM, e.WeightMg, e.FoldLayers, e.MaxSheets, e.ArticleID, i); err != nil {
			return Settings{}, err
		}
	}
	if err := database.Audit(ctx, tx, a, "print.settings_updated", "tenant", a.TenantID); err != nil {
		return Settings{}, err
	}
	return GetSettings(ctx, tx, a)
}

// ReplacePostageRates ersetzt die Portotabelle (alle Formate und Zusatzleistungen mit Gültigkeit).
func ReplacePostageRates(ctx context.Context, tx pgx.Tx, a database.Actor, rates []PostageRate) ([]PostageRate, error) {
	v := customers.ValidationError{}
	if len(rates) == 0 || len(rates) > 100 {
		v["items"] = "Mindestens ein und höchstens 100 Portosätze."
	}
	seen := map[string]bool{}
	letters := false
	for i := range rates {
		r := &rates[i]
		r.Code = strings.TrimSpace(r.Code)
		r.Label = strings.TrimSpace(r.Label)
		field := fmt.Sprintf("items.%d", i)
		if _, err := time.Parse("2006-01-02", r.ValidFrom); err != nil {
			v[field] = "Gültig ab als Datum (JJJJ-MM-TT) angeben."
			continue
		}
		key := r.Code + "|" + r.ValidFrom
		switch {
		case r.Kind != "letter" && r.Kind != "service":
			v[field] = "Art ist letter oder service."
		case !validCode(r.Code):
			v[field] = "Kürzel aus Kleinbuchstaben, Ziffern und _."
		case r.Label == "" || utf8.RuneCountInString(r.Label) > 100:
			v[field] = "Bezeichnung mit höchstens 100 Zeichen."
		case r.PriceCents < 0 || r.PriceCents > 100000:
			v[field] = "Preis zwischen 0 und 1.000 €."
		case seen[key]:
			v[field] = "Kürzel und Gültigkeitsdatum sind doppelt."
		case r.Kind == "letter" && (r.Size == nil || !validSize(*r.Size) || r.MaxWeightG == nil || *r.MaxWeightG <= 0 ||
			r.MaxLengthMM == nil || r.MaxWidthMM == nil || r.MaxHeightMM == nil || *r.MaxHeightMM <= 0 ||
			*r.MaxLengthMM < r.MinLengthMM || *r.MaxWidthMM < r.MinWidthMM):
			v[field] = "Briefformate brauchen Paketgröße (S, K, G, M), Höchstgewicht und Abmessungen."
		}
		seen[key] = true
		if r.Kind == "letter" {
			letters = true
		} else {
			r.Size, r.MaxWeightG, r.MaxLengthMM, r.MaxWidthMM, r.MaxHeightMM = nil, nil, nil, nil, nil
			r.MinLengthMM, r.MinWidthMM = 0, 0
		}
	}
	if len(rates) > 0 && !letters {
		v["items"] = "Mindestens ein Briefformat ist nötig."
	}
	if len(v) > 0 {
		return nil, v
	}
	if _, err := tx.Exec(ctx, `DELETE FROM postage_rates WHERE tenant_id = $1`, a.TenantID); err != nil {
		return nil, err
	}
	for _, r := range rates {
		if _, err := tx.Exec(ctx, `
INSERT INTO postage_rates (tenant_id, kind, code, label, size, max_weight_g, min_length_mm, max_length_mm,
  min_width_mm, max_width_mm, max_height_mm, price_cents, valid_from)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			a.TenantID, r.Kind, r.Code, r.Label, r.Size, r.MaxWeightG, r.MinLengthMM, r.MaxLengthMM,
			r.MinWidthMM, r.MaxWidthMM, r.MaxHeightMM, r.PriceCents, r.ValidFrom); err != nil {
			return nil, err
		}
	}
	if err := database.Audit(ctx, tx, a, "print.postage_updated", "tenant", a.TenantID); err != nil {
		return nil, err
	}
	return listPostageRates(ctx, tx, a)
}

func validCode(code string) bool {
	if code == "" || len(code) > 40 || code[0] < 'a' || code[0] > 'z' {
		return false
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func validSize(size string) bool {
	return size == SizeStandard || size == SizeKompakt || size == SizeGross || size == SizeMaxi
}
