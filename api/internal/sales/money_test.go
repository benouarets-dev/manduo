package sales

import "testing"

func TestSum(t *testing.T) {
	for _, tt := range []struct {
		name      string
		items     []Item
		selection []int
		want      Totals
	}{
		{"rounds half up", []Item{{QuantityMilli: 500, PriceCents: 1, TaxRate: 1900}}, nil, Totals{1, 0, 1}},
		{"tax per rate, not per item", []Item{
			{QuantityMilli: 1000, PriceCents: 3, TaxRate: 1900}, {QuantityMilli: 1000, PriceCents: 3, TaxRate: 1900}, {QuantityMilli: 1000, PriceCents: 3, TaxRate: 1900},
		}, nil, Totals{9, 2, 11}},
		{"mixed rates", []Item{{QuantityMilli: 2500, PriceCents: 10000, TaxRate: 1900}, {QuantityMilli: 1000, PriceCents: 1000, TaxRate: 700}, {QuantityMilli: 1000, PriceCents: 500}}, nil, Totals{26500, 4820, 31320}},
		{"optional only when selected", []Item{{QuantityMilli: 1000, PriceCents: 100, TaxRate: 1900}, {QuantityMilli: 1000, PriceCents: 100, TaxRate: 1900, Optional: true}}, nil, Totals{100, 19, 119}},
		{"selected", []Item{{QuantityMilli: 1000, PriceCents: 100, TaxRate: 1900}, {QuantityMilli: 1000, PriceCents: 100, TaxRate: 1900, Optional: true}}, []int{1}, Totals{200, 38, 238}},
		{"largest values", []Item{{QuantityMilli: maxQuantity, PriceCents: maxPrice, TaxRate: 1900}}, nil, Totals{1_000_000_000_000_000, 190_000_000_000_000, 1_190_000_000_000_000}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sum(tt.items, tt.selection, 0); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
