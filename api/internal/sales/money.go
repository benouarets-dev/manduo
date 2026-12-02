package sales

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/pricing"
)

// Item ist eine Angebotsposition. Beträge sind Cent, Mengen Tausendstel, Steuersätze Hundertstel Prozent.
type Item struct {
	ArticleID       *uuid.UUID `json:"articleId,omitempty"`
	Description     string     `json:"description"`
	Unit            string     `json:"unit"`
	QuantityMilli   int64      `json:"quantityMilli"`
	PriceCents      int64      `json:"priceCents"`
	DiscountCents   int64      `json:"discountCents,omitempty"`
	DiscountPercent int64      `json:"discountPercent,omitempty"`
	TaxRate         int64      `json:"taxRate"`
	Optional        bool       `json:"optional"`
}

type Totals struct {
	NetCents   int64 `json:"netCents"`
	TaxCents   int64 `json:"taxCents"`
	GrossCents int64 `json:"grossCents"`
}

const (
	maxItems    = 100
	maxQuantity = 1_000_000_000 // 1 Mio. Einheiten
	maxPrice    = 1_000_000_000 // 10 Mio. €
)

func (i Item) priceLine() pricing.QuoteLine {
	return pricing.QuoteLine{
		QuantityMilli: i.QuantityMilli, PriceCents: i.PriceCents,
		DiscountCents: i.DiscountCents, DiscountPercent: i.DiscountPercent,
		TaxRate: i.TaxRate, Optional: i.Optional,
	}
}

func (i Item) Net() int64 { return i.priceLine().Net() }

// Sum rechnet Pflichtpositionen und ausgewählte optionale Positionen.
func Sum(items []Item, selection []int, discount int64) Totals {
	lines := make([]pricing.QuoteLine, len(items))
	for index, item := range items {
		lines[index] = item.priceLine()
	}
	net, tax := pricing.QuoteTotals(lines, selection, discount)
	return Totals{NetCents: net, TaxCents: tax, GrossCents: net + tax}
}

// normalize sortiert die Auswahl und lehnt alles ab, was keine optionale Position ist.
func normalize(items []Item, selection []int) ([]int, error) {
	out := slices.Clone(selection)
	slices.Sort(out)
	out = slices.Compact(out)
	for _, index := range out {
		if index < 0 || index >= len(items) || !items[index].Optional {
			return nil, customers.ValidationError{"selection": "Ungültige Auswahl."}
		}
	}
	if out == nil {
		out = []int{}
	}
	return out, nil
}

func checkItems(v customers.ValidationError, items []Item) {
	if len(items) == 0 {
		v["items"] = "Mindestens eine Position ist nötig."
	}
	if len(items) > maxItems {
		v["items"] = "Höchstens 100 Positionen."
		return
	}
	for index := range items {
		item := &items[index]
		item.Description, item.Unit = strings.TrimSpace(item.Description), strings.TrimSpace(item.Unit)
		switch {
		case item.Description == "" || !validText(item.Description, 1000):
			v["items"] = "Jede Position braucht eine Beschreibung mit höchstens 1000 Zeichen."
		case !validText(item.Unit, 20):
			v["items"] = "Einheiten haben höchstens 20 Zeichen."
		case item.QuantityMilli <= 0 || item.QuantityMilli > maxQuantity:
			v["items"] = "Mengen müssen größer als 0 sein und höchstens 1.000.000 betragen."
		case item.PriceCents < 0 || item.PriceCents > maxPrice:
			v["items"] = "Preise müssen zwischen 0 € und 10 Mio. € liegen."
		case item.DiscountCents < 0 || item.DiscountCents > item.priceLine().Base() ||
			item.DiscountPercent < 0 || item.DiscountPercent > 10000 ||
			(item.DiscountCents > 0 && item.DiscountPercent > 0):
			v["items"] = "Positionsrabatt als Betrag bis zum Positionswert oder bis 100 % angeben."
		case item.TaxRate != 0 && item.TaxRate != 700 && item.TaxRate != 1900:
			v["items"] = "Erlaubt sind 0 %, 7 % und 19 %."
		}
	}
}

func validText(s string, limit int) bool {
	return utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0)
}
