package printing

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// A4 hat 0,06237 m²; das Blattgewicht in mg ist g/m² × 62,37.
const a4AreaMilli = 62.37

// QuoteInput beschreibt einen Druckauftrag für die Preisberechnung.
type QuoteInput struct {
	Pages  int  `json:"pages"`
	Duplex bool `json:"duplex"`
	Color  bool `json:"color"`
	// Service ist optional eine Zusatzleistung aus der Portotabelle, z. B. einschreiben_einwurf.
	Service string `json:"service"`
}

// QuoteLine ist eine interne Kostenposition des Pakets.
type QuoteLine struct {
	Kind       string `json:"kind"` // ink, paper, envelope, postage, service
	Label      string `json:"label"`
	Quantity   int    `json:"quantity"`
	UnitCents  int64  `json:"unitCents"`
	TotalCents int64  `json:"totalCents"`
}

// Quote ist das zusammengestellte Paket: Einzelkosten intern, auf der Rechnung eine Position.
type Quote struct {
	Pages        int         `json:"pages"`
	Sheets       int         `json:"sheets"`
	WeightG      float64     `json:"weightG"`
	HeightMM     float64     `json:"heightMm"`
	Envelope     string      `json:"envelope"`
	PostalFormat string      `json:"postalFormat"`
	Size         string      `json:"size"`
	Lines        []QuoteLine `json:"lines"`
	TotalCents   int64       `json:"totalCents"`
	// InvoiceArticleID ist der Rechnungsartikel der Paketgröße (falls verknüpft).
	InvoiceArticleID *uuid.UUID `json:"invoiceArticleId"`
	InvoiceName      string     `json:"invoiceName"`
	InvoiceText      string     `json:"invoiceText"`
}

type articleInfo struct {
	name  string
	price int64
}

// quoteConfig ist alles, was die Paketbildung braucht – ohne Datenbank, damit sie testbar bleibt.
type quoteConfig struct {
	settings Settings
	articles map[uuid.UUID]articleInfo
	// rates sind die am Stichtag gültigen Sätze (je Kürzel der jüngste).
	rates []PostageRate
	// unpriced: eigene Post der Verwaltung, ohne Artikel und Preise des Druckservice.
	unpriced bool
}

// currentRates wählt je Kürzel den jüngsten Satz, der am Stichtag gilt.
func currentRates(all []PostageRate, day string) []PostageRate {
	best := map[string]PostageRate{}
	var order []string
	for _, r := range all {
		if r.ValidFrom > day {
			continue
		}
		cur, ok := best[r.Code]
		if !ok {
			order = append(order, r.Code)
		}
		if !ok || r.ValidFrom > cur.ValidFrom {
			best[r.Code] = r
		}
	}
	out := make([]PostageRate, 0, len(order))
	for _, code := range order {
		out = append(out, best[code])
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// computeQuote stellt das Paket zusammen: Blätter aus Seiten und Duplex, Gewicht aus Papier und
// Umschlag, dann je Umschlag das günstigste passende Postformat und insgesamt das günstigste Paket.
func computeQuote(in QuoteInput, cfg quoteConfig) (Quote, error) {
	if in.Pages < 1 || in.Pages > 2000 {
		return Quote{}, customers.ValidationError{"pages": "Seitenzahl zwischen 1 und 2.000."}
	}
	s := cfg.settings
	missing := []string{}
	price := func(id *uuid.UUID, label string) (articleInfo, bool) {
		if cfg.unpriced {
			return articleInfo{}, true
		}
		if id == nil {
			missing = append(missing, label)
			return articleInfo{}, false
		}
		info, ok := cfg.articles[*id]
		if !ok {
			missing = append(missing, label)
		}
		return info, ok
	}
	inkID, inkLabel := s.InkBwArticleID, "Druck s/w"
	if in.Color {
		inkID, inkLabel = s.InkColorArticleID, "Druck Farbe"
	}
	ink, _ := price(inkID, inkLabel)
	paper, _ := price(s.PaperArticleID, "Papier")

	var service *PostageRate
	if code := strings.TrimSpace(in.Service); code != "" {
		for i, r := range cfg.rates {
			if r.Kind == "service" && r.Code == code {
				service = &cfg.rates[i]
			}
		}
		if service == nil {
			return Quote{}, customers.ValidationError{"service": "Diese Zusatzleistung gibt es nicht."}
		}
	}

	sheets := in.Pages
	if in.Duplex {
		sheets = (in.Pages + 1) / 2
	}
	sheetMg := int(math.Round(float64(s.PaperGsm) * a4AreaMilli))

	type option struct {
		envelope Envelope
		article  articleInfo
		rate     PostageRate
		weightMg int
		heightUm int
	}
	var best *option
	envelopeArticle := false
	for _, e := range s.Envelopes {
		if e.MaxSheets != nil && sheets > *e.MaxSheets {
			continue
		}
		var art articleInfo
		if !cfg.unpriced {
			if e.ArticleID == nil {
				continue
			}
			var ok bool
			if art, ok = cfg.articles[*e.ArticleID]; !ok {
				continue
			}
		}
		envelopeArticle = true
		weightMg := sheets*sheetMg + e.WeightMg
		heightUm := sheets * s.SheetThicknessUm * e.FoldLayers
		for _, r := range cfg.rates {
			if r.Kind != "letter" || r.MaxWeightG == nil || r.MaxHeightMM == nil || r.MaxLengthMM == nil || r.MaxWidthMM == nil {
				continue
			}
			if weightMg > *r.MaxWeightG*1000 || float64(heightUm) > *r.MaxHeightMM*1000 ||
				e.LengthMM < r.MinLengthMM || e.LengthMM > *r.MaxLengthMM ||
				e.WidthMM < r.MinWidthMM || e.WidthMM > *r.MaxWidthMM {
				continue
			}
			cand := option{envelope: e, article: art, rate: r, weightMg: weightMg, heightUm: heightUm}
			if best == nil || art.price+r.PriceCents < best.article.price+best.rate.PriceCents {
				best = &cand
			}
		}
	}
	if !envelopeArticle {
		missing = append(missing, "Umschlag")
	}
	if len(missing) > 0 {
		return Quote{}, customers.ValidationError{"setup": "Der Druckservice ist noch nicht vollständig eingerichtet. Es fehlen Artikel für: " + strings.Join(missing, ", ") + "."}
	}
	if best == nil {
		return Quote{}, customers.ValidationError{"pages": "Zu viele Seiten für einen Brief: Kein Umschlag und kein Postformat passen zu Gewicht und Höhe."}
	}

	q := Quote{
		Pages:        in.Pages,
		Sheets:       sheets,
		WeightG:      math.Round(float64(best.weightMg)/100) / 10,
		HeightMM:     math.Round(float64(best.heightUm)/100) / 10,
		Envelope:     best.envelope.Name,
		PostalFormat: best.rate.Label,
		Size:         *best.rate.Size,
	}
	add := func(kind, label string, qty int, unit int64) {
		q.Lines = append(q.Lines, QuoteLine{Kind: kind, Label: label, Quantity: qty, UnitCents: unit, TotalCents: unit * int64(qty)})
		q.TotalCents += unit * int64(qty)
	}
	add("ink", inkLabel, in.Pages, ink.price)
	add("paper", "Papier", sheets, paper.price)
	add("envelope", best.envelope.Name, 1, best.article.price)
	add("postage", "Porto "+best.rate.Label, 1, best.rate.PriceCents)
	if service != nil {
		add("service", service.Label, 1, service.PriceCents)
	}

	q.InvoiceArticleID = s.InvoiceArticles.forSize(q.Size)
	q.InvoiceName = "Druckservice (" + q.Size + ")"
	if q.InvoiceArticleID != nil {
		if info, ok := cfg.articles[*q.InvoiceArticleID]; ok && info.name != "" {
			q.InvoiceName = info.name
		}
	}
	mode := "s/w"
	if in.Color {
		mode = "Farbe"
	}
	sides := "einseitig"
	if in.Duplex {
		sides = "beidseitig"
	}
	q.InvoiceText = fmt.Sprintf("%s, %s, %s, Umschlag %s, inkl. Porto %s",
		plural(in.Pages, "Seite", "Seiten"), mode, sides, best.envelope.Name, best.rate.Label)
	if service != nil {
		q.InvoiceText += ", " + service.Label
	}
	return q, nil
}

// QuoteOwnMail bestimmt Umschlag, Postformat und Gewicht für eigene Post der Verwaltung; ohne
// Artikel des Druckservice, Porto zahlt die Verwaltung selbst.
func QuoteOwnMail(ctx context.Context, tx pgx.Tx, a database.Actor, pages int) (Quote, error) {
	settings, err := GetSettings(ctx, tx, a)
	if err != nil {
		return Quote{}, err
	}
	day := time.Now().In(berlin()).Format("2006-01-02")
	return computeQuote(QuoteInput{Pages: pages}, quoteConfig{
		settings: settings,
		rates:    currentRates(settings.PostageRates, day),
		unpriced: true,
	})
}

// QuotePrint berechnet den Preis eines Druckauftrags mit den aktuellen Einstellungen und Artikelpreisen.
func QuotePrint(ctx context.Context, tx pgx.Tx, a database.Actor, in QuoteInput) (Quote, error) {
	settings, err := GetSettings(ctx, tx, a)
	if err != nil {
		return Quote{}, err
	}
	// Nur die im Druckservice verknüpften Artikel; auch im Portal lesbar (print_article_prices).
	articles := map[uuid.UUID]articleInfo{}
	rows, err := tx.Query(ctx, `SELECT id, name, price_cents FROM print_article_prices()`)
	if err != nil {
		return Quote{}, err
	}
	for rows.Next() {
		var (
			id   uuid.UUID
			info articleInfo
		)
		if err := rows.Scan(&id, &info.name, &info.price); err != nil {
			rows.Close()
			return Quote{}, err
		}
		articles[id] = info
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Quote{}, err
	}
	day := time.Now().In(berlin()).Format("2006-01-02")
	return computeQuote(in, quoteConfig{
		settings: settings,
		articles: articles,
		rates:    currentRates(settings.PostageRates, day),
	})
}

func berlin() *time.Location {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return loc
	}
	return time.UTC
}
