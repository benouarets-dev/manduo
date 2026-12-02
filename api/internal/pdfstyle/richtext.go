package pdfstyle

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"codeberg.org/go-pdf/fpdf"
	"github.com/microcosm-cc/bluemonday"
)

type textStyle struct {
	bold          bool
	italic        bool
	underline     bool
	strikethrough bool
	r, g, b       int
}

type textRun struct {
	text  string
	style textStyle
}

type richBlock struct {
	kind  string // "p", "ul-li", "ol-li"
	index int
	align string // "L", "C", "R", "J" (Blocksatz)
	// explicit: Die Ausrichtung stammt aus dem Text, nicht aus der Voreinstellung.
	explicit bool
	// soft: Der Block endet mit einem Zeilenumbruch (<br>), nicht mit einem Absatz.
	soft bool
	runs []textRun
}

var (
	reColorHex = regexp.MustCompile(`(?i)color\s*:\s*(#[0-9a-f]{6})`)
	reColorRGB = regexp.MustCompile(`(?i)color\s*:\s*rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)`)
	reFontClr  = regexp.MustCompile(`(?i)color\s*=\s*["']?(#[0-9a-f]{6})["']?`)
	reAlign    = regexp.MustCompile(`(?i)text-align\s*:\s*(left|center|right|justify)`)
)

// richPolicy erlaubt genau das, was die Editoren erzeugen und der PDF-Renderer versteht. Alles
// andere (Skripte, Event-Handler, Links, Bilder, unbekannte Attribute) fällt weg.
var richPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("b", "strong", "i", "em", "u", "s", "strike", "p", "div", "br", "ul", "ol", "li", "span")
	p.AllowAttrs("color").Matching(regexp.MustCompile(`(?i)^#[0-9a-f]{6}$`)).OnElements("font")
	p.AllowElements("font")
	p.AllowAttrs("data-page-break").Matching(regexp.MustCompile(`^true$`)).OnElements("hr")
	p.AllowElements("hr")
	p.AllowStyles("color", "text-align", "font-weight", "font-style", "text-decoration", "text-decoration-line").Globally()
	return p
}()

// SanitizeRichHTML lässt nur die Formatierungen der Editoren stehen (b, i, u, s, Farben,
// Ausrichtung, Listen, Absätze, Seitenumbrüche). Reiner Text ohne Tags bleibt unverändert.
func SanitizeRichHTML(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "<") {
		return s
	}
	return strings.TrimSpace(richPolicy.Sanitize(s))
}

func containsRichTags(s string) bool {
	lower := strings.ToLower(s)
	for _, marker := range []string{"<b", "<strong", "<i", "<em", "<u", "<s", "<p", "<div", "<br", "<hr", "<ul", "<ol", "<li", "<span", "<font"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func parseRichBlocks(raw string, defR, defG, defB int) []richBlock {
	base := textStyle{r: defR, g: defG, b: defB}
	if !containsRichTags(raw) {
		var blocks []richBlock
		for _, para := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
			blocks = append(blocks, richBlock{
				kind:  "p",
				align: "L",
				runs:  []textRun{{text: html.UnescapeString(para), style: base}},
			})
		}
		return blocks
	}

	var blocks []richBlock
	curBlock := richBlock{kind: "p", align: "L"}
	hasContent := false

	flushBlock := func(force bool) {
		if hasContent || force {
			blocks = append(blocks, curBlock)
		}
		curBlock = richBlock{kind: "p", align: "L"}
		hasContent = false
	}

	styleStack := []textStyle{base}
	listStack := []struct {
		ordered bool
		count   int
	}{}

	currentStyle := func() textStyle {
		return styleStack[len(styleStack)-1]
	}

	s := strings.ReplaceAll(raw, "\r\n", "\n")
	i := 0
	for i < len(s) {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			txt := html.UnescapeString(s[i:])
			if txt != "" {
				curBlock.runs = append(curBlock.runs, textRun{text: txt, style: currentStyle()})
				hasContent = true
			}
			break
		}
		if lt > 0 {
			txt := html.UnescapeString(s[i : i+lt])
			if txt != "" {
				curBlock.runs = append(curBlock.runs, textRun{text: txt, style: currentStyle()})
				hasContent = true
			}
		}
		end := strings.IndexByte(s[i+lt:], '>')
		if end < 0 {
			txt := html.UnescapeString(s[i+lt:])
			if txt != "" {
				curBlock.runs = append(curBlock.runs, textRun{text: txt, style: currentStyle()})
				hasContent = true
			}
			break
		}
		rawTag := strings.TrimSpace(s[i+lt+1 : i+lt+end])
		i = i + lt + end + 1
		if rawTag == "" || strings.HasPrefix(rawTag, "!") {
			continue
		}

		closing := strings.HasPrefix(rawTag, "/")
		if closing {
			rawTag = strings.TrimSpace(rawTag[1:])
		}
		tagName := rawTag
		attrs := ""
		if sp := strings.IndexAny(rawTag, " \t\n\r/"); sp >= 0 {
			tagName = rawTag[:sp]
			attrs = rawTag[sp:]
		}
		tagName = strings.ToLower(strings.TrimSpace(tagName))

		switch tagName {
		case "hr":
			if hasContent {
				flushBlock(false)
			}
			blocks = append(blocks, richBlock{kind: "pagebreak"})
		case "br":
			// Zeilenumbruch innerhalb eines Absatzes: Ausrichtung und Listeneinzug bleiben erhalten.
			prev := curBlock
			curBlock.soft = true
			flushBlock(true)
			curBlock.align, curBlock.explicit = prev.align, prev.explicit
			if prev.kind == "ul-li" || prev.kind == "ol-li" || prev.kind == "li-cont" {
				curBlock.kind = "li-cont"
			}
		case "p", "div":
			if closing {
				flushBlock(false)
			} else {
				if hasContent {
					flushBlock(false)
				}
				if m := reAlign.FindStringSubmatch(attrs); len(m) == 2 {
					curBlock.explicit = true
					switch strings.ToLower(m[1]) {
					case "center":
						curBlock.align = "C"
					case "right":
						curBlock.align = "R"
					case "justify":
						curBlock.align = "J"
					default:
						curBlock.align = "L"
					}
				}
			}
		case "ul":
			if closing {
				if hasContent {
					flushBlock(false)
				}
				if len(listStack) > 0 {
					listStack = listStack[:len(listStack)-1]
				}
			} else {
				if hasContent {
					flushBlock(false)
				}
				listStack = append(listStack, struct {
					ordered bool
					count   int
				}{ordered: false, count: 0})
			}
		case "ol":
			if closing {
				if hasContent {
					flushBlock(false)
				}
				if len(listStack) > 0 {
					listStack = listStack[:len(listStack)-1]
				}
			} else {
				if hasContent {
					flushBlock(false)
				}
				listStack = append(listStack, struct {
					ordered bool
					count   int
				}{ordered: true, count: 0})
			}
		case "li":
			if closing {
				flushBlock(false)
			} else {
				if hasContent {
					flushBlock(false)
				}
				if len(listStack) > 0 {
					top := &listStack[len(listStack)-1]
					top.count++
					if top.ordered {
						curBlock.kind = "ol-li"
						curBlock.index = top.count
					} else {
						curBlock.kind = "ul-li"
					}
				} else {
					curBlock.kind = "ul-li"
				}
			}
		case "b", "strong":
			if closing {
				if len(styleStack) > 1 {
					styleStack = styleStack[:len(styleStack)-1]
				}
			} else {
				next := currentStyle()
				next.bold = true
				styleStack = append(styleStack, next)
			}
		case "i", "em":
			if closing {
				if len(styleStack) > 1 {
					styleStack = styleStack[:len(styleStack)-1]
				}
			} else {
				next := currentStyle()
				next.italic = true
				styleStack = append(styleStack, next)
			}
		case "u":
			if closing {
				if len(styleStack) > 1 {
					styleStack = styleStack[:len(styleStack)-1]
				}
			} else {
				next := currentStyle()
				next.underline = true
				styleStack = append(styleStack, next)
			}
		case "s", "strike", "del":
			if closing {
				if len(styleStack) > 1 {
					styleStack = styleStack[:len(styleStack)-1]
				}
			} else {
				next := currentStyle()
				next.strikethrough = true
				styleStack = append(styleStack, next)
			}
		case "span", "font":
			if closing {
				if len(styleStack) > 1 {
					styleStack = styleStack[:len(styleStack)-1]
				}
			} else {
				next := currentStyle()
				if m := reColorHex.FindStringSubmatch(attrs); len(m) == 2 {
					next.r, next.g, next.b = ParseHexRGB(m[1], next.r, next.g, next.b)
				} else if m := reFontClr.FindStringSubmatch(attrs); len(m) == 2 {
					next.r, next.g, next.b = ParseHexRGB(m[1], next.r, next.g, next.b)
				} else if m := reColorRGB.FindStringSubmatch(attrs); len(m) == 4 {
					rv, _ := strconv.Atoi(m[1])
					gv, _ := strconv.Atoi(m[2])
					bv, _ := strconv.Atoi(m[3])
					next.r, next.g, next.b = clampByte(rv), clampByte(gv), clampByte(bv)
				}
				if strings.Contains(strings.ToLower(attrs), "font-weight") && (strings.Contains(attrs, "bold") || strings.Contains(attrs, "700")) {
					next.bold = true
				}
				if strings.Contains(strings.ToLower(attrs), "font-style") && strings.Contains(strings.ToLower(attrs), "italic") {
					next.italic = true
				}
				if strings.Contains(strings.ToLower(attrs), "underline") {
					next.underline = true
				}
				if strings.Contains(strings.ToLower(attrs), "line-through") {
					next.strikethrough = true
				}
				styleStack = append(styleStack, next)
			}
		}
	}
	if hasContent {
		flushBlock(false)
	}
	return blocks
}

func clampByte(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func applyFontStyle(p *fpdf.Fpdf, st textStyle, fontSize float64) {
	styleStr := ""
	if st.bold {
		styleStr += "B"
	}
	if st.italic {
		styleStr += "I"
	}
	if st.underline {
		styleStr += "U"
	}
	p.SetFont(FontFamily, styleStr, fontSize)
	p.SetTextColor(st.r, st.g, st.b)
}

type styledWord struct {
	text  string
	style textStyle
	w     float64
}

// RenderRichBody rendert sowohl einfachen Text als auch Rich-Text-HTML (Fett, Kursiv, Unterstrichen,
// Durchgestrichen, Farben, Aufzählungen, nummerierte Listen, Ausrichtung) sauber über beliebig viele DIN-5008-Seiten.
func RenderRichBody(p *fpdf.Fpdf, s Stationery, raw string, fontSize, lineH float64) {
	RenderRichBodyWith(p, s, raw, fontSize, lineH, RichOptions{})
}

// RichOptions steuert den Satz von Fließtext, etwa für Verträge.
type RichOptions struct {
	// Justify setzt Absätze ohne eigene Ausrichtung im Blocksatz.
	Justify bool
	// SectionHeadings zentriert kurze Absätze, die mit „§“ beginnen, fett mit Abstand davor.
	SectionHeadings bool
}

var reSectionHeading = regexp.MustCompile(`^§\s*\d+[a-z]?\b`)

func blockText(blk richBlock) string {
	var b strings.Builder
	for _, r := range blk.runs {
		b.WriteString(r.text)
	}
	return strings.TrimSpace(b.String())
}

// RenderRichBodyWith setzt Rich-Text wie RenderRichBody, mit Optionen für Blocksatz und Paragrafen.
func RenderRichBodyWith(p *fpdf.Fpdf, s Stationery, raw string, fontSize, lineH float64, opt RichOptions) {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	blocks := parseRichBlocks(raw, sr, sg, sb)
	if len(blocks) == 0 {
		return
	}
	for i := range blocks {
		blk := &blocks[i]
		if blk.kind != "p" {
			continue
		}
		text := blockText(*blk)
		if opt.SectionHeadings && len([]rune(text)) <= 90 && reSectionHeading.MatchString(text) {
			blk.align, blk.explicit = "C", true
			for r := range blk.runs {
				blk.runs[r].style.bold = true
			}
			blk.kind = "heading"
			continue
		}
		if opt.Justify && !blk.explicit {
			blk.align = "J"
		}
	}

	for bi, blk := range blocks {
		if blk.kind == "pagebreak" {
			p.AddPage()
			p.SetXY(MarginLeft, ContinuationTop)
			continue
		}
		if blk.kind == "heading" {
			// Paragrafen-Überschrift: Abstand davor und nicht allein am Seitenende.
			if bi > 0 {
				p.Ln(lineH * 1.2)
			}
			if p.GetY()+lineH*3 > ContentEnd {
				p.AddPage()
				p.SetXY(MarginLeft, ContinuationTop)
			}
		}
		if p.GetY()+lineH > ContentEnd {
			p.AddPage()
			p.SetXY(MarginLeft, ContinuationTop)
		}

		indent := 0.0
		marker := ""
		if blk.kind == "ul-li" {
			indent = 6.0
			marker = "•"
		} else if blk.kind == "ol-li" {
			indent = 7.0
			marker = fmt.Sprintf("%d.", blk.index)
		}

		// Alle Runs in messbare Tokens (Wörter & Leerzeichen) zerlegen.
		var tokens []styledWord
		for _, run := range blk.runs {
			if run.text == "" {
				continue
			}
			applyFontStyle(p, run.style, fontSize)
			for _, part := range splitKeepSpaces(run.text) {
				tokens = append(tokens, styledWord{
					text:  part,
					style: run.style,
					w:     p.GetStringWidth(part),
				})
			}
		}

		if len(tokens) == 0 {
			// Leerzeile / Absatzabstand
			p.Ln(lineH)
			continue
		}

		maxW := ContentW - indent
		var lines [][]styledWord
		var curLine []styledWord
		curW := 0.0
		for _, tok := range tokens {
			if len(curLine) == 0 && strings.TrimSpace(tok.text) == "" {
				continue
			}
			if len(curLine) > 0 && curW+tok.w > maxW {
				lines = append(lines, curLine)
				curLine = nil
				curW = 0
				if strings.TrimSpace(tok.text) == "" {
					continue
				}
			}
			curLine = append(curLine, tok)
			curW += tok.w
		}
		if len(curLine) > 0 {
			lines = append(lines, curLine)
		}

		for li, line := range lines {
			if p.GetY()+lineH > ContentEnd {
				p.AddPage()
				p.SetXY(MarginLeft, ContinuationTop)
			}
			y := p.GetY()
			if li == 0 && marker != "" {
				p.SetFont(FontFamily, "", fontSize)
				p.SetTextColor(sr, sg, sb)
				p.SetXY(MarginLeft, y)
				p.CellFormat(indent, lineH, marker, "", 0, "L", false, 0, "")
			}

			// Abschließende Leerzeichen zählen nicht zur Zeilenbreite.
			for len(line) > 0 && strings.TrimSpace(line[len(line)-1].text) == "" {
				line = line[:len(line)-1]
			}
			lineWidth := 0.0
			spaces := 0
			for _, tok := range line {
				lineWidth += tok.w
				if strings.TrimSpace(tok.text) == "" {
					spaces++
				}
			}
			startX := MarginLeft + indent
			if blk.align == "C" && lineWidth < maxW {
				startX += (maxW - lineWidth) / 2
			} else if blk.align == "R" && lineWidth < maxW {
				startX += maxW - lineWidth
			}
			// Blocksatz: Restbreite auf die Wortabstände verteilen, außer in der letzten Zeile.
			extra := 0.0
			if blk.align == "J" && li < len(lines)-1 && spaces > 0 && lineWidth < maxW {
				extra = (maxW - lineWidth) / float64(spaces)
			}

			x := startX
			for _, tok := range line {
				if extra > 0 && strings.TrimSpace(tok.text) == "" {
					x += tok.w + extra
					continue
				}
				applyFontStyle(p, tok.style, fontSize)
				p.SetXY(x, y)
				p.CellFormat(tok.w, lineH, tok.text, "", 0, "L", false, 0, "")
				if tok.style.strikethrough && strings.TrimSpace(tok.text) != "" {
					p.SetDrawColor(tok.style.r, tok.style.g, tok.style.b)
					p.SetLineWidth(0.22)
					midY := y + lineH*0.52
					p.Line(x, midY, x+tok.w, midY)
				}
				x += tok.w
			}
			p.SetXY(MarginLeft, y+lineH)
		}

		// Kleiner Absatzabstand bei HTML-Absätzen (nicht bei engen Listenpunkten)
		if bi < len(blocks)-1 && (blk.kind == "p" || blk.kind == "heading") && containsRichTags(raw) {
			p.Ln(1.6)
		}
	}
	p.SetTextColor(sr, sg, sb)
	p.SetFont(FontFamily, "", fontSize)
}

func splitKeepSpaces(s string) []string {
	var out []string
	var cur strings.Builder
	inSpace := false
	for i, r := range s {
		sp := r == ' ' || r == '\t'
		if i > 0 && sp != inSpace {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteRune(r)
		inSpace = sp
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
