package pricing

import (
	"math/bits"
	"slices"
)

// QuoteLine enthält die für Angebotsbeträge benötigten Daten aus der Revision.
type QuoteLine struct {
	QuantityMilli   int64 `json:"quantityMilli"`
	PriceCents      int64 `json:"priceCents"`
	DiscountCents   int64 `json:"discountCents,omitempty"`
	DiscountPercent int64 `json:"discountPercent,omitempty"`
	TaxRate         int64 `json:"taxRate"`
	Optional        bool  `json:"optional"`
}

func (l QuoteLine) Base() int64 {
	return (l.QuantityMilli*l.PriceCents + 500) / 1000
}

func (l QuoteLine) Discount() int64 {
	if l.DiscountPercent > 0 {
		return basisPoints(l.Base(), l.DiscountPercent)
	}
	return l.DiscountCents
}

func (l QuoteLine) Net() int64 { return l.Base() - l.Discount() }

func basisPoints(amount, rate int64) int64 {
	return amount/10000*rate + (amount%10000*rate+5000)/10000
}

// Proportion berechnet einen kaufmännisch gerundeten Anteil ohne Überlauf.
func Proportion(amount, part, total int64) int64 {
	hi, lo := bits.Mul64(uint64(amount), uint64(part))
	cents, remainder := bits.Div64(hi, lo, uint64(total))
	if remainder >= uint64(total+1)/2 {
		cents++
	}
	return int64(cents)
}

func QuoteTotals(lines []QuoteLine, selection []int, discount int64) (net, tax int64) {
	bases := map[int64]int64{}
	for i, line := range lines {
		if line.Optional && !slices.Contains(selection, i) {
			continue
		}
		amount := line.Net()
		net += amount
		bases[line.TaxRate] += amount
	}
	var cumulative, allocated int64
	for _, rate := range []int64{0, 700, 1900} {
		base := bases[rate]
		if discount > 0 {
			cumulative += base
			next := Proportion(cumulative, discount, net)
			base -= next - allocated
			allocated = next
		}
		tax += basisPoints(base, rate)
	}
	return net - discount, tax
}
