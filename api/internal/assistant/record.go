package assistant

import (
	"strconv"
	"strings"
)

// Record ist die Kurzfassung eines Entwurfs für die Ergebniskarte im Panel.
type Record struct {
	Type       string       `json:"type"`
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Number     string       `json:"number,omitempty"`
	Customer   string       `json:"customer,omitempty"`
	Status     string       `json:"status,omitempty"`
	Version    int64        `json:"version,omitempty"`
	Items      []RecordItem `json:"items"`
	More       int          `json:"more,omitempty"`
	NetCents   int64        `json:"netCents"`
	GrossCents int64        `json:"grossCents"`
}

// RecordItem ist eine Position der Ergebniskarte.
type RecordItem struct {
	Name     string `json:"name"`
	Quantity string `json:"quantity"`
	Unit     string `json:"unit,omitempty"`
	Price    int64  `json:"priceCents"`
	Net      int64  `json:"netCents"`
}

// Change ist eine Zeile im Vorher/Nachher eines geänderten Entwurfs.
type Change struct {
	Label  string `json:"label"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

const recordItems = 8

// record liest Rechnungen und Angebote aus einer API-Antwort.
func record(kind string, out map[string]any) *Record {
	if inv, ok := out["invoice"].(map[string]any); ok && out["id"] == nil {
		out = inv
	}
	id, _ := out["id"].(string)
	if kind == "" || id == "" {
		return nil
	}
	r := &Record{Type: kind, ID: id}
	r.Title, _ = out["title"].(string)
	r.Number, _ = out["number"].(string)
	r.Customer, _ = out["customer"].(string)
	r.Status, _ = out["status"].(string)
	r.Version, _ = number(out["version"])
	if totals, ok := out["totals"].(map[string]any); ok {
		r.NetCents, _ = number(totals["netCents"])
		r.GrossCents, _ = number(totals["grossCents"])
	} else {
		r.NetCents, _ = number(out["netCents"])
		r.GrossCents, _ = number(out["grossCents"])
	}
	list, _ := out["items"].([]any)
	r.Items = []RecordItem{}
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if len(r.Items) == recordItems {
			r.More++
			continue
		}
		it := RecordItem{Unit: str(m["unit"])}
		it.Name = str(m["name"])
		if it.Name == "" {
			it.Name = strings.SplitN(str(m["description"]), "\n", 2)[0]
		}
		milli, _ := number(m["quantityMilli"])
		it.Quantity = quantity(milli)
		it.Price, _ = number(m["priceCents"])
		if n, ok := number(m["netCents"]); ok {
			it.Net = n
		} else {
			it.Net = it.Price * milli / 1000
		}
		it.Name = truncate(strings.TrimSpace(it.Name), 120)
		r.Items = append(r.Items, it)
	}
	return r
}

// quantity formatiert Tausendstel deutsch: 2500 → „2,5“.
func quantity(milli int64) string {
	s := strconv.FormatFloat(float64(milli)/1000, 'f', -1, 64)
	return strings.Replace(s, ".", ",", 1)
}

type line struct{ name, qty, unit, price string }

func lines(r *Record) []line {
	out := make([]line, 0, len(r.Items))
	for _, it := range r.Items {
		out = append(out, line{it.Name, it.Quantity, it.Unit, euro(it.Price)})
	}
	return out
}

func (l line) String() string {
	s := l.name + " · " + l.qty
	if l.unit != "" {
		s += " " + l.unit
	}
	return s + " × " + l.price
}

// changes vergleicht zwei Stände eines Entwurfs und nennt nur, was sich geändert hat.
func changes(before, after *Record) []Change {
	if before == nil || after == nil {
		return nil
	}
	out := []Change{}
	if before.Title != after.Title {
		out = append(out, Change{Label: "Titel", Before: before.Title, After: after.Title})
	}
	if before.Customer != after.Customer {
		out = append(out, Change{Label: "Kunde", Before: before.Customer, After: after.Customer})
	}
	a, b := lines(before), lines(after)
	// Positionen nach Bezeichnung zuordnen, damit eine eingefügte Zeile nicht alles verschiebt.
	used := make([]bool, len(b))
	for _, old := range a {
		match := -1
		for i, nw := range b {
			if !used[i] && nw.name == old.name {
				match = i
				break
			}
		}
		if match < 0 {
			out = append(out, Change{Label: "Position entfernt", Before: old.String()})
			continue
		}
		used[match] = true
		nw := b[match]
		var parts, was []string
		if old.qty != nw.qty || old.unit != nw.unit {
			was = append(was, "Menge "+strings.TrimSpace(old.qty+" "+old.unit))
			parts = append(parts, "Menge "+strings.TrimSpace(nw.qty+" "+nw.unit))
		}
		if old.price != nw.price {
			was = append(was, old.price)
			parts = append(parts, nw.price)
		}
		if len(parts) > 0 {
			out = append(out, Change{Label: truncate(old.name, 60), Before: strings.Join(was, ", "), After: strings.Join(parts, ", ")})
		}
	}
	for i, nw := range b {
		if !used[i] {
			out = append(out, Change{Label: "Neue Position", After: nw.String()})
		}
	}
	if before.NetCents != after.NetCents {
		out = append(out, Change{Label: "Summe netto", Before: euro(before.NetCents), After: euro(after.NetCents)})
	}
	if len(out) > 12 {
		out = append(out[:11], Change{Label: "Weitere Änderungen", After: strconv.Itoa(len(out)-11) + " weitere"})
	}
	return out
}
