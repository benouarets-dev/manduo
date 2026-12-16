package assistant

import "testing"

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		in   map[string]any
		want string
	}{
		{map[string]any{"items": []any{}}, "Keine Treffer"},
		{map[string]any{"items": []any{map[string]any{"displayName": "HMA Bau"}}}, "1 Treffer: HMA Bau"},
		{map[string]any{"items": []any{map[string]any{"name": "A"}, map[string]any{"name": "B"}, map[string]any{"name": "C"}, map[string]any{"name": "D"}}}, "4 Treffer: A, B, C, …"},
		{map[string]any{"title": "Beratung Dezember", "netCents": float64(128550)}, "Beratung Dezember · 1.285,50 € netto"},
		{map[string]any{"title": "Angebot", "totals": map[string]any{"netCents": float64(9900)}}, "Angebot · 99,00 € netto"},
		{map[string]any{"id": "x", "title": "Beratung Dezember", "netCents": float64(28500), "items": []any{map[string]any{"name": "IT-Beratung"}}}, "Beratung Dezember · 285,00 € netto"},
		{nil, ""},
	} {
		if got := describe(c.in); got != c.want {
			t.Errorf("describe(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
