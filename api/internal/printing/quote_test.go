package printing

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/customers"
)

// Preise wie in PLAN §12a: Tinte 0,05/0,10 € je Seite, Papier 0,15 € je Blatt,
// DIN lang 0,25 €, C4 0,60 €.
func testConfig() quoteConfig {
	inkBw, inkColor, paper := uuid.New(), uuid.New(), uuid.New()
	dl, c4, invS := uuid.New(), uuid.New(), uuid.New()
	envelopes := DefaultEnvelopes()
	envelopes[0].ArticleID = &dl
	envelopes[1].ArticleID = &c4
	return quoteConfig{
		settings: Settings{
			PaperGsm: 80, SheetThicknessUm: 100,
			InkBwArticleID: &inkBw, InkColorArticleID: &inkColor, PaperArticleID: &paper,
			InvoiceArticles: InvoiceArticles{S: &invS},
			Envelopes:       envelopes,
		},
		articles: map[uuid.UUID]articleInfo{
			inkBw: {"Tinte s/w", 5}, inkColor: {"Tinte Farbe", 10}, paper: {"Papier", 15},
			dl: {"Umschlag DIN lang", 25}, c4: {"Umschlag C4", 60}, invS: {"Druckservice (S)", 0},
		},
		rates: currentRates(DefaultPostageRates(), "2026-12-01"),
	}
}

func TestQuotePackages(t *testing.T) {
	cases := []struct {
		name      string
		in        QuoteInput
		size      string
		format    string
		envelope  string
		total     int64
		sheets    int
		invoiceIn string
	}{
		{"3 Seiten s/w", QuoteInput{Pages: 3}, "S", "Standardbrief", "DIN lang mit Fenster", 180, 3, "3 Seiten, s/w, einseitig"},
		{"3 Seiten Farbe", QuoteInput{Pages: 3, Color: true}, "S", "Standardbrief", "DIN lang mit Fenster", 195, 3, "Farbe"},
		{"8 Seiten beidseitig", QuoteInput{Pages: 8, Duplex: true}, "K", "Kompaktbrief", "DIN lang mit Fenster", 235, 4, "beidseitig"},
		{"Einschreiben Einwurf", QuoteInput{Pages: 3, Service: "einschreiben_einwurf"}, "S", "Standardbrief", "DIN lang mit Fenster", 415, 3, "Einschreiben Einwurf"},
		{"10 Blätter gefaltet", QuoteInput{Pages: 10}, "G", "Großbrief", "DIN lang mit Fenster", 50 + 150 + 25 + 180, 10, "Großbrief"},
		{"40 Blätter ungefaltet", QuoteInput{Pages: 40}, "G", "Großbrief", "C4 mit Fenster", 200 + 600 + 60 + 180, 40, "C4"},
		{"150 Blätter Maxibrief", QuoteInput{Pages: 150}, "M", "Maxibrief", "C4 mit Fenster", 750 + 2250 + 60 + 290, 150, "Maxibrief"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, err := computeQuote(tc.in, testConfig())
			if err != nil {
				t.Fatal(err)
			}
			if q.Size != tc.size || q.PostalFormat != tc.format || q.Envelope != tc.envelope || q.TotalCents != tc.total || q.Sheets != tc.sheets {
				t.Fatalf("got size=%s format=%s envelope=%s total=%d sheets=%d weight=%.1fg", q.Size, q.PostalFormat, q.Envelope, q.TotalCents, q.Sheets, q.WeightG)
			}
			if !strings.Contains(q.InvoiceText, tc.invoiceIn) {
				t.Fatalf("invoice text %q lacks %q", q.InvoiceText, tc.invoiceIn)
			}
		})
	}
	q, _ := computeQuote(QuoteInput{Pages: 3}, testConfig())
	if q.InvoiceName != "Druckservice (S)" || q.InvoiceArticleID == nil || q.WeightG != 20 {
		t.Fatalf("unexpected invoice article/weight: %+v", q)
	}
}

func TestQuoteErrors(t *testing.T) {
	cfg := testConfig()
	if _, err := computeQuote(QuoteInput{Pages: 0}, cfg); err == nil {
		t.Fatal("zero pages must fail")
	}
	if _, err := computeQuote(QuoteInput{Pages: 3, Service: "prio"}, cfg); err == nil {
		t.Fatal("unknown service must fail")
	}
	// Mehr als 1.000 g passt in kein Briefformat.
	if _, err := computeQuote(QuoteInput{Pages: 400}, cfg); err == nil {
		t.Fatal("too heavy must fail")
	}
	cfg.settings.PaperArticleID = nil
	_, err := computeQuote(QuoteInput{Pages: 3}, cfg)
	v, ok := err.(customers.ValidationError)
	if !ok || !strings.Contains(v["setup"], "Papier") {
		t.Fatalf("missing paper article must name it, got %v", err)
	}
}

func TestCurrentRatesPicksNewestValid(t *testing.T) {
	rates := append(DefaultPostageRates(), PostageRate{Kind: "letter", Code: "standardbrief", Label: "Standardbrief", Size: ptr("S"),
		MaxWeightG: ptr(20), MinLengthMM: 140, MaxLengthMM: ptr(235), MinWidthMM: 90, MaxWidthMM: ptr(125), MaxHeightMM: ptr(5.0),
		PriceCents: 115, ValidFrom: "2027-01-01"})
	for day, want := range map[string]int64{"2026-12-31": 95, "2027-01-01": 115} {
		for _, r := range currentRates(rates, day) {
			if r.Code == "standardbrief" && r.PriceCents != want {
				t.Fatalf("%s: got %d want %d", day, r.PriceCents, want)
			}
		}
	}
}
