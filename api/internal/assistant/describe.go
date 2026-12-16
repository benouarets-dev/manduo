package assistant

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// describe fasst eine API-Antwort in einer kurzen Zeile für das Protokoll zusammen, etwa
// „3 Treffer: HMA Bau, …“ oder „Beratung Dezember · 285,00 € netto“.
func describe(out map[string]any) string {
	if out == nil {
		return ""
	}
	// Listen haben items ohne eigene id; Rechnungen und Angebote führen ihre Positionen ebenfalls als items.
	if items, ok := out["items"].([]any); ok && out["id"] == nil {
		if len(items) == 0 {
			return "Keine Treffer"
		}
		names := make([]string, 0, 3)
		for _, raw := range items {
			if m, ok := raw.(map[string]any); ok {
				if n := name(m); n != "" {
					names = append(names, n)
				}
			}
			if len(names) == 3 {
				break
			}
		}
		head := "1 Treffer"
		if len(items) != 1 {
			head = strconv.Itoa(len(items)) + " Treffer"
		}
		if len(names) == 0 {
			return head
		}
		more := ""
		if len(items) > len(names) {
			more = ", …"
		}
		return head + ": " + strings.Join(names, ", ") + more
	}
	parts := []string{}
	if n := name(out); n != "" {
		parts = append(parts, n)
	}
	if cents, ok := amount(out); ok {
		parts = append(parts, euro(cents)+" netto")
	}
	return truncate(strings.Join(parts, " · "), 140)
}

func name(m map[string]any) string {
	for _, key := range []string{"displayName", "title", "subject", "name", "number"} {
		if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
			return truncate(strings.TrimSpace(s), 60)
		}
	}
	return ""
}

func amount(m map[string]any) (int64, bool) {
	if v, ok := number(m["netCents"]); ok {
		return v, true
	}
	if totals, ok := m["totals"].(map[string]any); ok {
		return number(totals["netCents"])
	}
	return 0, false
}

func number(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

// euro formatiert Cent deutsch: 128550 → „1.285,50 €“.
func euro(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%s%s,%02d €", sign, b.String(), cents%100)
}
