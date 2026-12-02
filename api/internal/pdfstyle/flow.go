package pdfstyle

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
)

// FieldOpen und FieldClose umschließen im Text ein Ausfüllfeld („⟦schluessel⟧“), das beim
// Signieren von der unterzeichnenden Person ausgefüllt wird.
const (
	FieldOpen  = "⟦"
	FieldClose = "⟧"
)

var reFieldMarker = regexp.MustCompile(`⟦([a-z0-9_]+)⟧`)

// FlowOptions steuert den Satz von Vertragstext.
type FlowOptions struct {
	// FieldWidth ist die Breite eines Ausfüllfelds in mm.
	FieldWidth float64
	// OnField meldet die Lage eines Ausfüllfelds (Seite und Rechteck in mm).
	OnField func(key string, page int, x, y, w, h float64)
}

// flowPiece ist ein unteilbares Stück einer Zeile: Wortteil, Leerraum oder Ausfüllfeld.
type flowPiece struct {
	text  string
	style textStyle
	w     float64
	space bool
	field string
	// breakBefore: Vor diesem Stück darf umbrochen werden (wie im Browser).
	breakBefore bool
}

type flowLine struct {
	pieces []flowPiece
	width  float64
	spaces int
}

type flowBlock struct {
	blk    richBlock
	lines  []flowLine
	indent float64
	marker string
	gap    float64 // Abstand vor dem Block
	after  float64 // Abstand nach dem Block
}

func isBreakAfter(prev, next rune) bool {
	// Wie im Browser (UAX 14): nach Bindestrich, Schrägstrich und Halbgeviertstrich darf
	// umbrochen werden, nicht aber vor einer Ziffer.
	switch prev {
	case '-', '/':
		return !unicode.IsDigit(next)
	case '–':
		return true
	}
	return false
}

// flowPieces zerlegt die Runs eines Blocks in Stücke; Leerraum wird wie in HTML zusammengefasst.
func flowPieces(p *fpdf.Fpdf, blk richBlock, fontSize float64, opt FlowOptions) []flowPiece {
	var out []flowPiece
	lastSpace := true // führender Leerraum entfällt
	pendingBreak := false
	for _, run := range blk.runs {
		if run.text == "" {
			continue
		}
		applyFontStyle(p, run.style, fontSize)
		text := run.text
		for text != "" {
			loc := reFieldMarker.FindStringSubmatchIndex(text)
			chunk := text
			if loc != nil {
				chunk = text[:loc[0]]
			}
			var word strings.Builder
			var prev rune
			flushWord := func() {
				if word.Len() == 0 {
					return
				}
				w := word.String()
				out = append(out, flowPiece{text: w, style: run.style, w: p.GetStringWidth(w), breakBefore: pendingBreak || lastSpace})
				word.Reset()
				lastSpace = false
				pendingBreak = false
			}
			for _, r := range chunk {
				if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
					flushWord()
					if !lastSpace {
						out = append(out, flowPiece{text: " ", style: run.style, w: p.GetStringWidth(" "), space: true, breakBefore: true})
						lastSpace = true
					}
					prev = ' '
					continue
				}
				if word.Len() > 0 && isBreakAfter(prev, r) {
					flushWord()
					pendingBreak = true
				}
				word.WriteRune(r)
				prev = r
			}
			flushWord()
			if loc == nil {
				break
			}
			out = append(out, flowPiece{
				field:       text[loc[2]:loc[3]],
				style:       run.style,
				w:           opt.FieldWidth,
				breakBefore: lastSpace || pendingBreak,
			})
			lastSpace, pendingBreak = false, false
			text = text[loc[1]:]
		}
	}
	return out
}

// flowLines bricht Stücke gierig um wie der Browser: Umbruch nur an erlaubten Stellen.
func flowLines(pieces []flowPiece, maxW float64) []flowLine {
	// Unteilbare Einheiten bilden (Stücke ohne Umbruchmöglichkeit dazwischen).
	type unit struct {
		pieces []flowPiece
		w      float64
		space  bool
	}
	var units []unit
	for _, pc := range pieces {
		if len(units) == 0 || pc.breakBefore || pc.space || units[len(units)-1].space {
			units = append(units, unit{space: pc.space})
		}
		u := &units[len(units)-1]
		u.pieces = append(u.pieces, pc)
		u.w += pc.w
	}
	const eps = 0.01
	var lines []flowLine
	var cur []unit
	curW := 0.0
	emit := func() {
		for len(cur) > 0 && cur[len(cur)-1].space {
			cur = cur[:len(cur)-1]
		}
		var l flowLine
		for _, u := range cur {
			l.pieces = append(l.pieces, u.pieces...)
			l.width += u.w
			if u.space {
				l.spaces++
			}
		}
		lines = append(lines, l)
		cur, curW = nil, 0
	}
	for _, u := range units {
		if len(cur) == 0 && u.space {
			continue
		}
		if len(cur) > 0 && curW+u.w > maxW+eps {
			emit()
			if u.space {
				continue
			}
		}
		cur = append(cur, u)
		curW += u.w
	}
	if len(cur) > 0 {
		emit()
	}
	return lines
}

// RenderFlowBody setzt Vertragstext wie der Editor im Browser: Blocksatz, zentrierte
// Paragrafen-Überschriften, Absätze und Listenpunkte werden nicht über Seiten getrennt,
// eine Überschrift bleibt bei ihrem folgenden Absatz. Erwartet Zellenabstand 0.
func RenderFlowBody(p *fpdf.Fpdf, s Stationery, raw string, fontSize, lineH float64, opt FlowOptions) {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	blocks := parseRichBlocks(raw, sr, sg, sb)
	const paraGap = 1.6

	// Leere Blöcke aus Leerraum zwischen Tags verwerfen (wie der Browser).
	var kept []richBlock
	for _, blk := range blocks {
		if blk.kind != "pagebreak" && !blk.soft && strings.TrimSpace(blockText(blk)) == "" && len(blk.runs) > 0 {
			continue
		}
		kept = append(kept, blk)
	}

	laid := make([]flowBlock, 0, len(kept))
	for i, blk := range kept {
		fb := flowBlock{blk: blk}
		switch blk.kind {
		case "ul-li":
			fb.indent, fb.marker = 6.0, "•"
		case "ol-li":
			fb.indent, fb.marker = 7.0, fmt.Sprintf("%d.", blk.index)
		case "li-cont":
			fb.indent = 6.0
		}
		if blk.kind == "p" {
			text := blockText(blk)
			if len([]rune(text)) <= 90 && reSectionHeading.MatchString(text) {
				fb.blk.kind, fb.blk.align = "heading", "C"
				for r := range fb.blk.runs {
					fb.blk.runs[r].style.bold = true
				}
				if i > 0 {
					fb.gap = lineH * 1.2
				}
			} else if !blk.explicit {
				fb.blk.align = "J"
			}
		}
		if blk.kind != "pagebreak" {
			fb.lines = flowLines(flowPieces(p, fb.blk, fontSize, opt), ContentW-fb.indent)
			if (fb.blk.kind == "p" || fb.blk.kind == "heading") && !blk.soft && len(fb.lines) > 0 {
				fb.after = paraGap
			}
		}
		laid = append(laid, fb)
	}
	height := func(fb flowBlock) float64 {
		if len(fb.lines) == 0 {
			return lineH
		}
		return float64(len(fb.lines)) * lineH
	}

	atTop := false
	for i, fb := range laid {
		if fb.blk.kind == "pagebreak" {
			p.AddPage()
			p.SetXY(MarginLeft, ContinuationTop)
			atTop = true
			continue
		}
		gap := fb.gap
		if atTop {
			gap = 0
		}
		// Ein Absatz mit Zeilenumbrüchen (<br>) bildet im Browser einen Block und wird
		// nur gemeinsam umbrochen.
		group := func(j int) (float64, int) {
			h := height(laid[j])
			for laid[j].blk.soft && j+1 < len(laid) && laid[j+1].blk.kind != "pagebreak" {
				j++
				h += height(laid[j])
			}
			return h, j
		}
		need, last := group(i)
		// Überschrift nicht allein am Seitenende: zusammen mit dem folgenden Block umbrechen.
		if fb.blk.kind == "heading" && last+1 < len(laid) && laid[last+1].blk.kind != "pagebreak" {
			next, _ := group(last + 1)
			need += laid[last].after + laid[last+1].gap + next
		}
		continued := i > 0 && laid[i-1].blk.soft
		if !atTop && !continued && p.GetY()+gap+need > ContentEnd+0.01 && need <= ContentEnd-ContinuationTop {
			p.AddPage()
			p.SetXY(MarginLeft, ContinuationTop)
			gap = 0
		}
		p.SetY(p.GetY() + gap)
		atTop = false

		if len(fb.lines) == 0 {
			p.SetY(p.GetY() + lineH)
			continue
		}
		maxW := ContentW - fb.indent
		for li, line := range fb.lines {
			if p.GetY()+lineH > ContentEnd+0.01 {
				// Nur bei Blöcken, die höher als eine ganze Seite sind.
				p.AddPage()
				p.SetXY(MarginLeft, ContinuationTop)
			}
			y := p.GetY()
			if li == 0 && fb.marker != "" {
				p.SetFont(FontFamily, "", fontSize)
				p.SetTextColor(sr, sg, sb)
				p.SetXY(MarginLeft, y)
				p.CellFormat(fb.indent, lineH, fb.marker, "", 0, "L", false, 0, "")
			}
			x := MarginLeft + fb.indent
			switch {
			case fb.blk.align == "C" && line.width < maxW:
				x += (maxW - line.width) / 2
			case fb.blk.align == "R" && line.width < maxW:
				x += maxW - line.width
			}
			extra := 0.0
			if fb.blk.align == "J" && li < len(fb.lines)-1 && line.spaces > 0 && line.width < maxW {
				extra = (maxW - line.width) / float64(line.spaces)
			}
			for _, pc := range line.pieces {
				switch {
				case pc.space:
					x += pc.w + extra
					continue
				case pc.field != "":
					p.SetDrawColor(100, 116, 139)
					p.SetLineWidth(0.25)
					p.Line(x, y+lineH-1.0, x+pc.w, y+lineH-1.0)
					if opt.OnField != nil {
						opt.OnField(pc.field, p.PageNo(), x, y, pc.w, lineH)
					}
				default:
					applyFontStyle(p, pc.style, fontSize)
					p.SetXY(x, y)
					p.CellFormat(pc.w, lineH, pc.text, "", 0, "L", false, 0, "")
					if pc.style.strikethrough {
						p.SetDrawColor(pc.style.r, pc.style.g, pc.style.b)
						p.SetLineWidth(0.22)
						p.Line(x, y+lineH*0.52, x+pc.w, y+lineH*0.52)
					}
				}
				x += pc.w
			}
			p.SetXY(MarginLeft, y+lineH)
		}
		if i < len(laid)-1 {
			p.SetY(p.GetY() + fb.after)
		}
	}
	p.SetTextColor(sr, sg, sb)
	p.SetFont(FontFamily, "", fontSize)
}
