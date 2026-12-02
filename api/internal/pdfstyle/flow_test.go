package pdfstyle

import (
	"strings"
	"testing"

	"codeberg.org/go-pdf/fpdf"
)

func lineTexts(lines []flowLine) []string {
	var out []string
	for _, l := range lines {
		var b strings.Builder
		for _, pc := range l.pieces {
			if pc.field != "" {
				b.WriteString("[" + pc.field + "]")
				continue
			}
			b.WriteString(pc.text)
		}
		out = append(out, b.String())
	}
	return out
}

func TestFlowLinesBreakLikeBrowser(t *testing.T) {
	p := fpdf.New("P", "mm", "A4", "")
	RegisterDocumentFonts(p)
	p.AddPage()
	pieces := func(html string) []flowPiece {
		blocks := parseRichBlocks(html, 0, 0, 0)
		return flowPieces(p, blocks[0], 10.5, FlowOptions{FieldWidth: 45})
	}

	// Umbruch nach dem Bindestrich, nicht vor einer Ziffer.
	ps := pieces("<p>Website-Betreuung 2026-11</p>")
	w := 0.0
	for _, pc := range ps[:1] {
		w += pc.w
	}
	lines := lineTexts(flowLines(ps, w+0.5))
	if lines[0] != "Website-" || lines[1] != "Betreuung" || lines[2] != "2026-11" {
		t.Fatalf("unexpected breaks: %q", lines)
	}

	// Formatwechsel ohne Leerzeichen ist keine Umbruchstelle; Leerraum wird zusammengefasst.
	ps = pieces("<p><b>800</b>EUR   pro\n Jahr</p>")
	lines = lineTexts(flowLines(ps, 1000))
	if len(lines) != 1 || lines[0] != "800EUR pro Jahr" {
		t.Fatalf("unexpected line: %q", lines)
	}
	lines = lineTexts(flowLines(ps, 5))
	if lines[0] != "800EUR" {
		t.Fatalf("glued pieces must not break: %q", lines)
	}

	// Ausfüllfelder sind eigene Stücke mit fester Breite.
	ps = pieces("<p>Firma: ⟦firma⟧ GmbH</p>")
	lines = lineTexts(flowLines(ps, 1000))
	if lines[0] != "Firma: [firma] GmbH" {
		t.Fatalf("unexpected field line: %q", lines)
	}
}
