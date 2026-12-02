package sales

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// QuoteRecipient enthält die Empfängerdaten für das DIN-5008-Anschriftenfeld.
type QuoteRecipient struct {
	Number      string
	Name        string
	ContactName string
	Street      string
	PostalCode  string
	City        string
	Country     string
}

// QuotePDFWithStationery rendert das Angebot im vollständigen Mandanten-Branding (DIN 5008).
func QuotePDFWithStationery(s pdfstyle.Stationery, rec *QuoteRecipient, offer Offer, isSmallBusiness bool) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	title := quoteLabel(offer.Number, "")
	if offer.Title != "" {
		title = "Angebot · " + offer.Title
	}
	p.SetTitle(title, true)
	p.SetAuthor(s.CompanyName, true)
	pdfstyle.SetupDIN5008(p, s)
	p.AddPage()

	number := "Entwurf"
	if offer.Number != nil {
		number = *offer.Number
	}
	if offer.Status == "draft" {
		if offer.Number != nil {
			number += " (Entwurf)"
		} else if offer.NumberOverride != nil {
			number = *offer.NumberOverride + " (Entwurf)"
		}
	}
	billingLabel := "Festpreis"
	if offer.Billing == "hourly" {
		billingLabel = "Stundenabrechnung"
	}
	valid := offer.ValidUntil
	if date, err := time.Parse(time.DateOnly, valid); err == nil {
		valid = date.Format("02.01.2006")
	}

	recipientLines := []string{offer.Customer}
	customerNum := ""
	if rec != nil {
		customerNum = rec.Number
		name := rec.Name
		if name == "" {
			name = offer.Customer
		}
		country := "Deutschland"
		if rec.Country != "" && rec.Country != "DE" {
			country = rec.Country
		}
		recipientLines = []string{
			name,
			rec.ContactName,
			rec.Street,
			strings.TrimSpace(rec.PostalCode + " " + rec.City),
			country,
		}
	}

	documentDate := offer.Date
	if date, err := time.Parse(time.DateOnly, documentDate); err == nil {
		documentDate = date.Format("02.01.2006")
	}
	meta := [][2]string{
		{"Angebots-Nr.", number},
		{"Fassung", fmt.Sprintf("%d", offer.Revision)},
		{"Angebotsdatum", documentDate},
		{"Gültig bis", valid},
		{"Abrechnung", billingLabel},
	}
	if customerNum != "" {
		meta = append(meta, [2]string{"Ihre Kundennummer", customerNum})
	}
	if s.ContactName != "" {
		meta = append(meta, [2]string{"Ihr Ansprechpartner", s.ContactName})
	}

	pdfstyle.DrawAddressAndMeta(p, s, recipientLines, meta)

	heading := "Angebot"
	if offer.Number != nil && *offer.Number != "" {
		heading = "Angebot Nr. " + *offer.Number
	}
	pdfstyle.DrawHeading(p, s, heading)

	sr, sg, sb := pdfstyle.ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetTextColor(sr, sg, sb)
	if offer.Title != "" {
		p.SetFont(pdfstyle.FontFamily, "B", 10.5)
		p.MultiCell(pdfstyle.ContentW, 5.5, offer.Title, "", "L", false)
		p.Ln(2)
	}
	if strings.TrimSpace(offer.Intro) != "" {
		pdfstyle.RenderRichBody(p, s, strings.TrimSpace(offer.Intro), 9.8, 5.0)
	} else {
		p.SetFont(pdfstyle.FontFamily, "", 9.8)
		p.MultiCell(pdfstyle.ContentW, 5.0, "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihre Anfrage. Gerne unterbreiten wir Ihnen folgendes Angebot:", "", "L", false)
	}
	p.Ln(6)

	cols := []pdfstyle.TableColumn{
		{Title: "Beschreibung", Width: 89, Align: "L"},
		{Title: "Menge", Width: 24, Align: "R"},
		{Title: "Einzelpreis", Width: 26, Align: "R"},
		{Title: "Gesamtpreis", Width: 26, Align: "R"},
	}
	if p.GetY()+18 > pdfstyle.ContentEnd {
		p.AddPage()
	}
	pdfstyle.DrawOpenTableHeader(p, s, cols)

	const numColW = 8.5
	type pdfDescLine struct {
		text   string
		bold   bool
		muted  bool
		italic bool
	}

	printer := message.NewPrinter(language.German)
	euro := func(cents int64) string {
		return fmt.Sprintf("%s,%02d EUR", printer.Sprintf("%d", cents/100), cents%100)
	}

	for i, item := range offer.Items {
		itemTitle, itemDesc := splitQuoteItemTitleDesc(item.Description)
		var descEntries []pdfDescLine
		p.SetFont(pdfstyle.FontFamily, "B", 9.2)
		for _, ln := range p.SplitText(itemTitle, cols[0].Width-numColW-2) {
			descEntries = append(descEntries, pdfDescLine{text: ln, bold: true})
		}
		if item.Optional {
			marker := "Optional · separat"
			if slices.Contains(offer.Selection, i) {
				marker = "Optional · enthalten"
			}
			descEntries = append(descEntries, pdfDescLine{text: marker, italic: true})
		}

		p.SetFont(pdfstyle.FontFamily, "", 9.2)
		qtyLines := p.SplitText(pdfstyle.FormatDocumentQuantity(item.QuantityMilli, pdfQuantity(printer, item.QuantityMilli), item.Unit), cols[1].Width-1.5)
		priceLines := p.SplitText(euro(item.PriceCents), cols[2].Width-1.5)
		totalLines := p.SplitText(euro(item.Net()), cols[3].Width-1.5)
		lineCount := max(len(descEntries), len(qtyLines), len(priceLines), len(totalLines))
		discountRow := -1
		if discount := item.priceLine().Discount(); discount > 0 {
			discountRow = lineCount
			descEntries = append(descEntries, make([]pdfDescLine, lineCount-len(descEntries))...)
			descEntries = append(descEntries, pdfDescLine{text: pdfstyle.PositionDiscountLabel(item.DiscountPercent), muted: true})
			totalLines = append(totalLines, make([]string, lineCount-len(totalLines))...)
			totalLines = append(totalLines, "-"+euro(discount))
			lineCount++
		}
		descSplitIdx := -1
		if itemDesc != "" {
			descSplitIdx = lineCount
			p.SetFont(pdfstyle.FontFamily, "", 8.6)
			descEntries = append(descEntries, make([]pdfDescLine, lineCount-len(descEntries))...)
			for _, line := range p.SplitText(itemDesc, pdfstyle.ContentW-numColW-2) {
				descEntries = append(descEntries, pdfDescLine{text: line, muted: true})
			}
			lineCount = len(descEntries)
		}
		const lineHeight, rowPadding, descGap = 4.6, 5.2, 1.4
		remaining := func(y float64) int {
			return max(0, int((pdfstyle.ContentEnd-y-rowPadding-descGap)/lineHeight))
		}
		if lineCount > remaining(p.GetY()) && lineCount <= remaining(pdfstyle.ContinuationTop+10) {
			p.AddPage()
			pdfstyle.DrawOpenTableHeader(p, s, cols)
		}
		for start := 0; start < lineCount; {
			if remaining(p.GetY()) == 0 {
				p.AddPage()
				pdfstyle.DrawOpenTableHeader(p, s, cols)
			}
			stop := min(lineCount, start+remaining(p.GetY()))
			chunkHasGap := descSplitIdx > 0 && descSplitIdx >= start && descSplitIdx < stop
			extraGap := 0.0
			if chunkHasGap {
				extraGap = descGap
			}
			height := float64(stop-start)*lineHeight + rowPadding + extraGap
			y := p.GetY()
			if start == 0 {
				p.SetFont(pdfstyle.FontFamily, "B", 9.2)
				p.SetTextColor(sr, sg, sb)
				p.SetXY(pdfstyle.MarginLeft, y+1.6)
				p.CellFormat(numColW, lineHeight, fmt.Sprintf("%d.", i+1), "", 0, "L", false, 0, "")
			}
			for line := start; line < min(stop, len(descEntries)); line++ {
				entry := descEntries[line]
				lineY := y + 1.6 + float64(line-start)*lineHeight
				if chunkHasGap && line >= descSplitIdx {
					lineY += descGap
				}
				switch {
				case entry.bold:
					p.SetFont(pdfstyle.FontFamily, "B", 9.2)
					p.SetTextColor(sr, sg, sb)
				case entry.italic:
					p.SetFont(pdfstyle.FontFamily, "I", 8.2)
					p.SetTextColor(100, 116, 139)
				case entry.muted:
					p.SetFont(pdfstyle.FontFamily, "", 8.6)
					p.SetTextColor(75, 85, 99)
				default:
					p.SetFont(pdfstyle.FontFamily, "", 9.2)
					p.SetTextColor(sr, sg, sb)
				}
				p.SetXY(pdfstyle.MarginLeft+numColW, lineY)
				width := cols[0].Width - numColW
				if descSplitIdx >= 0 && line >= descSplitIdx {
					width = pdfstyle.ContentW - numColW
				}
				p.CellFormat(width, lineHeight, entry.text, "", 0, "L", false, 0, "")
			}
			p.SetFont(pdfstyle.FontFamily, "", 9.2)
			p.SetTextColor(sr, sg, sb)
			xQty := pdfstyle.MarginLeft + cols[0].Width
			for line := start; line < min(stop, len(qtyLines)); line++ {
				p.SetXY(xQty, y+1.6+float64(line-start)*lineHeight)
				p.CellFormat(cols[1].Width, lineHeight, qtyLines[line], "", 0, "R", false, 0, "")
			}
			xPrice := xQty + cols[1].Width
			for line := start; line < min(stop, len(priceLines)); line++ {
				p.SetXY(xPrice, y+1.6+float64(line-start)*lineHeight)
				p.CellFormat(cols[2].Width, lineHeight, priceLines[line], "", 0, "R", false, 0, "")
			}
			xTotal := xPrice + cols[2].Width
			for line := start; line < min(stop, len(totalLines)); line++ {
				if line == discountRow {
					p.SetFont(pdfstyle.FontFamily, "", 8.6)
					p.SetTextColor(75, 85, 99)
				}
				p.SetXY(xTotal, y+1.6+float64(line-start)*lineHeight)
				p.CellFormat(cols[3].Width, lineHeight, totalLines[line], "", 0, "R", false, 0, "")
			}
			p.SetXY(pdfstyle.MarginLeft, y+height)
			start = stop
		}
	}

	pdfstyle.DrawTableClosingLine(p)

	summaryHeight := 34.0
	if offer.DiscountCents > 0 {
		summaryHeight += 12
	}
	if p.GetY()+summaryHeight > pdfstyle.ContentEnd {
		p.AddPage()
	}
	p.SetFont(pdfstyle.FontFamily, "", 9.5)
	p.SetTextColor(sr, sg, sb)
	if offer.DiscountCents > 0 {
		p.SetX(pdfstyle.MarginLeft)
		p.CellFormat(pdfstyle.ContentW-36, 6, "Zwischensumme netto", "", 0, "L", false, 0, "")
		p.CellFormat(36, 6, euro(offer.Totals.NetCents+offer.DiscountCents), "", 1, "R", false, 0, "")
		p.SetX(pdfstyle.MarginLeft)
		p.CellFormat(pdfstyle.ContentW-36, 6, "Angebotsrabatt (netto)", "", 0, "L", false, 0, "")
		p.CellFormat(36, 6, "-"+euro(offer.DiscountCents), "", 1, "R", false, 0, "")
	}
	p.SetX(pdfstyle.MarginLeft)
	p.CellFormat(pdfstyle.ContentW-36, 6, "Gesamtbetrag netto", "", 0, "L", false, 0, "")
	p.CellFormat(36, 6, euro(offer.Totals.NetCents), "", 1, "R", false, 0, "")

	if isSmallBusiness {
		p.SetX(pdfstyle.MarginLeft)
		p.CellFormat(pdfstyle.ContentW, 6, pdfstyle.SmallBusinessTaxNote, "", 1, "L", false, 0, "")
	} else {
		p.SetX(pdfstyle.MarginLeft)
		p.CellFormat(pdfstyle.ContentW-36, 6, "Umsatzsteuer", "", 0, "L", false, 0, "")
		p.CellFormat(36, 6, euro(offer.Totals.TaxCents), "", 1, "R", false, 0, "")
	}

	p.SetFont(pdfstyle.FontFamily, "B", 10)
	p.SetX(pdfstyle.MarginLeft)
	p.CellFormat(pdfstyle.ContentW-36, 7, "Gesamtbetrag brutto", "", 0, "L", false, 0, "")
	p.CellFormat(36, 7, euro(offer.Totals.GrossCents), "", 1, "R", false, 0, "")

	p.Ln(6)
	p.SetFont(pdfstyle.FontFamily, "", 9.5)
	p.SetTextColor(sr, sg, sb)
	p.MultiCell(pdfstyle.ContentW, 5, fmt.Sprintf("Dieses Angebot ist gültig bis zum %s.", valid), "", "L", false)
	if footer := strings.TrimSpace(offer.Footer); footer != "" {
		p.Ln(3)
		pdfstyle.RenderRichBody(p, s, footer, 9.5, 5.0)
	}
	p.Ln(4)
	p.SetFont(pdfstyle.FontFamily, "", 9.5)
	p.SetTextColor(sr, sg, sb)
	p.MultiCell(pdfstyle.ContentW, 5, "Mit freundlichen Grüßen", "", "L", false)
	if s.ContactName != "" {
		p.Ln(1.5)
		p.CellFormat(pdfstyle.ContentW, 5, s.ContactName, "", 1, "L", false, 0, "")
	}

	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func splitQuoteItemTitleDesc(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	if idx := strings.IndexByte(trimmed, '\n'); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx+1:])
	}
	if title, rest, ok := strings.Cut(trimmed, " – "); ok && strings.TrimSpace(title) != "" && strings.TrimSpace(rest) != "" {
		return strings.TrimSpace(title), strings.TrimSpace(rest)
	}
	return trimmed, ""
}

func pdfQuantity(p *message.Printer, milli int64) string {
	whole := p.Sprintf("%d", milli/1000)
	if milli%1000 == 0 {
		return whole
	}
	return whole + "," + strings.TrimRight(fmt.Sprintf("%03d", milli%1000), "0")
}

// Unused import guard for strconv if needed later.
var _ = strconv.Itoa
