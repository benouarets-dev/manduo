package collab

import (
	"math"
	"slices"
	"testing"
)

func TestCleanFieldOptions(t *testing.T) {
	got := cleanFieldOptions([]string{" Ja ", "", "Nein", "Ja", "  "})
	if !slices.Equal(got, []string{"Ja", "Nein"}) {
		t.Fatalf("Optionen = %q", got)
	}
}

func TestDocusealFieldsCarryOptions(t *testing.T) {
	fields := []SignatureField{
		{ID: "a", Type: "select", Label: "Paket", Role: "Partei 1", Page: 1, WPct: 20, HPct: 5, Options: []string{"S", "M"}},
		{ID: "b", Type: "stamp", Label: "Stempel", Role: "partei 1", Page: 2, WPct: 20, HPct: 10, Options: []string{"weg"}},
		{ID: "c", Type: "unbekannt", Label: "Alt", Role: "Partei 1", Page: 1, WPct: 20, HPct: 5},
	}
	out := docusealFields(fields, []string{"Partei 1"})
	if len(out) != 3 {
		t.Fatalf("%d Felder, erwartet 3", len(out))
	}
	if out[0].Type != "select" || !slices.Equal(out[0].Options, []string{"S", "M"}) {
		t.Fatalf("Auswahl = %+v", out[0])
	}
	if out[1].Type != "stamp" || out[1].Options != nil || out[1].Role != "Partei 1" {
		t.Fatalf("Stempel = %+v", out[1])
	}
	if out[2].Type != "text" {
		t.Fatalf("unbekannter Typ wird %q statt text", out[2].Type)
	}
}

func TestDocusealFieldsSplitChoicesAndLocation(t *testing.T) {
	fields := []SignatureField{
		{ID: "r", Type: "radio", Label: "Paket", Role: "Partei 1", Page: 1, YPct: 10, WPct: 20, HPct: 10, Options: []string{"S", "M"}},
		{ID: "o", Type: "location", Label: "Ort", Role: "Partei 1", Page: 1, WPct: 20, HPct: 5},
	}
	out := docusealFields(fields, []string{"Partei 1"})
	radio := out[0]
	if len(radio.Areas) != 2 || radio.Areas[1].Option != "M" || math.Abs(radio.Areas[1].Y-0.15) > 1e-9 || radio.Options != nil {
		t.Fatalf("Radio = %+v", radio)
	}
	if out[1].Type != "text" {
		t.Fatalf("Ort wird %q statt text", out[1].Type)
	}
}

func TestOptionAreasFollowOptions(t *testing.T) {
	options, areas := cleanOptionAreas([]string{"A", " ", "B", "A"}, []FieldArea{{Page: 1}, {Page: 2}, {Page: 3}, {Page: 4}})
	if !slices.Equal(options, []string{"A", "B"}) || len(areas) != 2 || areas[1].Page != 3 {
		t.Fatalf("Optionen %q, Bereiche %+v", options, areas)
	}
	out := docusealFields([]SignatureField{{
		ID: "r", Type: "radio", Label: "Laufzeit", Role: "Partei 1", Page: 1, WPct: 5, HPct: 5,
		Options:     []string{"12 Monate", "24 Monate"},
		OptionAreas: []FieldArea{{Page: 1, XPct: 10, YPct: 50, WPct: 3, HPct: 2}, {Page: 2, XPct: 10, YPct: 54, WPct: 3, HPct: 2}},
	}}, []string{"Partei 1"})
	if a := out[0].Areas; len(a) != 2 || a[1].Page != 2 || a[1].Option != "24 Monate" || a[0].Y != 0.5 {
		t.Fatalf("Bereiche = %+v", a)
	}
	sel := docusealFields([]SignatureField{{
		ID: "s", Type: "select", Label: "Paket", Role: "Partei 1", Page: 1, WPct: 5, HPct: 5,
		Options: []string{"S"}, OptionAreas: []FieldArea{{Page: 1, XPct: 1, YPct: 1, WPct: 3, HPct: 2}},
	}}, []string{"Partei 1"})
	if sel[0].Type != "radio" || sel[0].Areas[0].Option != "S" || sel[0].Options != nil {
		t.Fatalf("Auswahl = %+v", sel[0])
	}
}
