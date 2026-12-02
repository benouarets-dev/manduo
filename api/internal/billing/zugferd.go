package billing

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

var (
	// ErrExternalZUGFeRDUnavailable wird zurückgegeben, wenn ein externer Beleg ohne Manduo-ZUGFeRD angefordert wird.
	ErrExternalZUGFeRDUnavailable = errors.New("zugferd only available for native invoices")
	srgbICCProfile                = buildMinimalSRGBICC()
)

// buildMinimalSRGBICC erzeugt ein kompaktes, valides ICC-v2.1-sRGB-Farbprofil für PDF/A-3b OutputIntents.
func buildMinimalSRGBICC() []byte {
	putU32 := func(b []byte, off int, v uint32) { binary.BigEndian.PutUint32(b[off:off+4], v) }
	putU16 := func(b []byte, off int, v uint16) { binary.BigEndian.PutUint16(b[off:off+2], v) }
	pad4 := func(n int) int { return (n + 3) &^ 3 }

	xyzTag := func(x, y, z uint32) []byte {
		out := make([]byte, 20)
		copy(out[0:4], "XYZ ")
		putU32(out, 8, x)
		putU32(out, 12, y)
		putU32(out, 16, z)
		return out
	}
	descText := "sRGB IEC61966-2.1\x00"
	desc := make([]byte, 12+len(descText)+4+4+2+1+67)
	copy(desc[0:4], "desc")
	putU32(desc, 8, uint32(len(descText)))
	copy(desc[12:], descText)

	cprtText := "Public Domain\x00"
	cprt := make([]byte, 8+len(cprtText))
	copy(cprt[0:4], "text")
	copy(cprt[8:], cprtText)

	trc := make([]byte, 14)
	copy(trc[0:4], "curv")
	putU32(trc, 8, 1)
	putU16(trc, 12, 0x0233) // Gamma 2.2 im u8Fixed8Number-Format

	type tagDef struct {
		sig  string
		data []byte
	}
	unique := []tagDef{
		{"desc", desc},
		{"cprt", cprt},
		{"wtpt", xyzTag(0x0000F6D6, 0x00010000, 0x0000D32D)},
		{"rXYZ", xyzTag(0x00006FA2, 0x000038F5, 0x00000390)},
		{"gXYZ", xyzTag(0x00006299, 0x0000B785, 0x000018DA)},
		{"bXYZ", xyzTag(0x000024A0, 0x00000F84, 0x0000B6CF)},
		{"rTRC", trc},
	}
	const tagCount = 9
	tableEnd := 128 + 4 + tagCount*12
	offsets := map[string]int{}
	sizes := map[string]int{}
	cursor := tableEnd
	for _, t := range unique {
		offsets[t.sig] = cursor
		sizes[t.sig] = len(t.data)
		cursor += pad4(len(t.data))
	}
	total := cursor
	buf := make([]byte, total)
	putU32(buf, 0, uint32(total))
	putU32(buf, 8, 0x02100000) // Version 2.1.0
	copy(buf[12:16], "mntr")
	copy(buf[16:20], "RGB ")
	copy(buf[20:24], "XYZ ")
	putU16(buf, 24, 2026)
	putU16(buf, 26, 1)
	putU16(buf, 28, 1)
	copy(buf[36:40], "acsp")
	putU32(buf, 68, 0x0000F6D6)
	putU32(buf, 72, 0x00010000)
	putU32(buf, 76, 0x0000D32D)

	putU32(buf, 128, tagCount)
	entries := []struct {
		sig    string
		target string
	}{
		{"desc", "desc"}, {"cprt", "cprt"}, {"wtpt", "wtpt"},
		{"rXYZ", "rXYZ"}, {"gXYZ", "gXYZ"}, {"bXYZ", "bXYZ"},
		{"rTRC", "rTRC"}, {"gTRC", "rTRC"}, {"bTRC", "rTRC"},
	}
	for i, e := range entries {
		off := 132 + i*12
		copy(buf[off:off+4], e.sig)
		putU32(buf, off+4, uint32(offsets[e.target]))
		putU32(buf, off+8, uint32(sizes[e.target]))
	}
	for _, t := range unique {
		copy(buf[offsets[t.sig]:], t.data)
	}
	return buf
}

func xmlEscapeText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func buildZUGFeRDXMP(title, author string, ts time.Time) []byte {
	iso := ts.UTC().Format("2006-01-02T15:04:05Z")
	escapedTitle := xmlEscapeText(title)
	escapedAuthor := xmlEscapeText(author)
	return fmt.Appendf(nil, `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description rdf:about=""
      xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"
      xmlns:dc="http://purl.org/dc/elements/1.1/"
      xmlns:xmp="http://ns.adobe.com/xap/1.0/"
      xmlns:pdf="http://ns.adobe.com/pdf/1.3/"
      xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/"
      xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#"
      xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#"
      xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#">
      <pdfaid:part>3</pdfaid:part>
      <pdfaid:conformance>B</pdfaid:conformance>
      <dc:title><rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt></dc:title>
      <dc:creator><rdf:Seq><rdf:li>%s</rdf:li></rdf:Seq></dc:creator>
      <xmp:CreatorTool>Manduo</xmp:CreatorTool>
      <xmp:CreateDate>%s</xmp:CreateDate>
      <xmp:ModifyDate>%s</xmp:ModifyDate>
      <pdf:Producer>Manduo ZUGFeRD 2.3 PDF/A-3b</pdf:Producer>
      <pdfaExtension:schemas>
        <rdf:Bag>
          <rdf:li rdf:parseType="Resource">
            <pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema>
            <pdfaSchema:namespaceURI>urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#</pdfaSchema:namespaceURI>
            <pdfaSchema:prefix>fx</pdfaSchema:prefix>
            <pdfaSchema:property>
              <rdf:Seq>
                <rdf:li rdf:parseType="Resource">
                  <pdfaProperty:name>DocumentFileName</pdfaProperty:name>
                  <pdfaProperty:valueType>Text</pdfaProperty:valueType>
                  <pdfaProperty:category>external</pdfaProperty:category>
                  <pdfaProperty:description>The name of the embedded xml invoice file</pdfaProperty:description>
                </rdf:li>
                <rdf:li rdf:parseType="Resource">
                  <pdfaProperty:name>DocumentType</pdfaProperty:name>
                  <pdfaProperty:valueType>Text</pdfaProperty:valueType>
                  <pdfaProperty:category>external</pdfaProperty:category>
                  <pdfaProperty:description>The type of the hybrid document in capital letters, e.g. INVOICE</pdfaProperty:description>
                </rdf:li>
                <rdf:li rdf:parseType="Resource">
                  <pdfaProperty:name>Version</pdfaProperty:name>
                  <pdfaProperty:valueType>Text</pdfaProperty:valueType>
                  <pdfaProperty:category>external</pdfaProperty:category>
                  <pdfaProperty:description>The actual version of the standard applying to the embedded XML document</pdfaProperty:description>
                </rdf:li>
                <rdf:li rdf:parseType="Resource">
                  <pdfaProperty:name>ConformanceLevel</pdfaProperty:name>
                  <pdfaProperty:valueType>Text</pdfaProperty:valueType>
                  <pdfaProperty:category>external</pdfaProperty:category>
                  <pdfaProperty:description>The conformance level of the embedded XML document</pdfaProperty:description>
                </rdf:li>
              </rdf:Seq>
            </pdfaSchema:property>
          </rdf:li>
        </rdf:Bag>
      </pdfaExtension:schemas>
      <fx:DocumentType>INVOICE</fx:DocumentType>
      <fx:DocumentFileName>factur-x.xml</fx:DocumentFileName>
      <fx:Version>1.0</fx:Version>
      <fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>
    </rdf:Description>
  </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`, escapedTitle, escapedAuthor, iso, iso)
}

func invoiceTypeHeading(t string) string {
	switch t {
	case "advance":
		return "Abschlagsrechnung"
	case "partial":
		return "Teilrechnung"
	case "installment":
		return "Ratenrechnung"
	case "final":
		return "Schlussrechnung"
	case "cancellation":
		return "Stornorechnung"
	case "credit_note":
		return "Gutschrift"
	default:
		return "Rechnung"
	}
}

func formatGermanDate(iso string) string {
	if d, err := time.Parse(time.DateOnly, iso); err == nil {
		return d.Format("02.01.2006")
	}
	return iso
}

func formatGermanEuro(printer *message.Printer, cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%s,%02d EUR", sign, printer.Sprintf("%d", cents/100), cents%100)
}

func formatGermanQuantity(printer *message.Printer, milli int64) string {
	whole := printer.Sprintf("%d", milli/1000)
	frac := milli % 1000
	if frac%10 == 0 {
		return fmt.Sprintf("%s,%02d", whole, frac/10)
	}
	return fmt.Sprintf("%s,%03d", whole, frac)
}

func formatGermanQuantityUnit(printer *message.Printer, milli int64, unit string) string {
	u := strings.TrimSpace(unit)
	if (strings.EqualFold(u, "pauschal") || strings.EqualFold(u, "Pauschale")) && milli == 1000 {
		return "pauschal"
	}
	return pdfstyle.FormatDocumentQuantity(milli, formatGermanQuantity(printer, milli), u)
}

// renderZUGFeRDPDF erzeugt eine PDF/A-3b-Datei mit visuellem Beleg und eingebetteter factur-x.xml (ZUGFeRD 2.3 EN 16931).
func renderZUGFeRDPDF(e electronicInvoice) ([]byte, []byte, error) {
	ciiXML, err := marshalFacturXCII(e)
	if err != nil {
		return nil, nil, err
	}
	inv := e.Invoice
	heading := invoiceTypeHeading(inv.Type)
	title := fmt.Sprintf("%s %s", heading, inv.Number)
	seller := e.Parties.Seller
	buyer := e.Parties.Buyer
	ts := time.Now().UTC().Truncate(time.Second)
	if d, err := time.Parse(time.DateOnly, inv.Date); err == nil {
		ts = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.UTC)
	}

	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle(title, true)
	p.SetAuthor(seller.Name, true)
	p.SetCreator("Manduo", true)
	p.SetProducer("Manduo ZUGFeRD 2.3 PDF/A-3b", true)
	p.SetCreationDate(ts)
	p.SetModificationDate(ts)
	p.AddOutputIntent(fpdf.OutputIntentType{
		SubtypeIdent:              fpdf.OutputIntent_GTS_PDFA1,
		OutputConditionIdentifier: "sRGB IEC61966-2.1",
		Info:                      "sRGB IEC61966-2.1",
		ICCProfile:                srgbICCProfile,
	})
	p.SetXmpMetadata(buildZUGFeRDXMP(title, seller.Name, ts))
	p.SetAttachments([]fpdf.Attachment{{
		Filename:    "factur-x.xml",
		Description: "ZUGFeRD 2.3 / Factur-X EN 16931 XML",
		Content:     ciiXML,
	}})

	// Eingefrorene Ausstellerdaten des Belegs haben Vorrang für rechtssichere Archivierung,
	// kombiniert mit dem Mandanten-Branding (Logo, Farben, Bankname, BIC, Web, Falzmarken).
	s := e.Stationery
	if seller.Name != "" {
		s.CompanyName = seller.Name
	}
	if seller.Street != "" {
		s.Street = seller.Street
	}
	if seller.PostalCode != "" {
		s.PostalCode = seller.PostalCode
	}
	if seller.City != "" {
		s.City = seller.City
	}
	if seller.VATID != "" {
		s.VATID = seller.VATID
	}
	if seller.TaxNumber != "" {
		s.TaxNumber = seller.TaxNumber
	}
	if seller.Contact != "" {
		s.ContactName = seller.Contact
		if s.OwnerName == "" {
			s.OwnerName = seller.Contact
		}
	}
	if seller.Email != "" {
		s.Email = seller.Email
	}
	if seller.Phone != "" {
		s.Phone = seller.Phone
	}
	if seller.IBAN != "" {
		s.IBAN = seller.IBAN
	}
	if s.Country == "" {
		s.Country = "Deutschland"
	}

	pdfstyle.SetupDIN5008(p, s)
	p.AddPage()

	country := "Deutschland"
	if buyer.Country != "" && buyer.Country != "DE" {
		country = buyer.Country
	}
	recipientLines := []string{
		e.Parties.BuyerName,
		e.Parties.BuyerContact,
		buyer.Street,
		strings.TrimSpace(buyer.PostalCode + " " + buyer.City),
		country,
	}
	// Die USt-IdNr. des Kunden gehört nicht ins Anschriftenfeld; bei Reverse Charge steht sie im Steuerhinweis.
	if buyer.LeitwegID != "" {
		recipientLines = append(recipientLines, "Leitweg-ID: "+buyer.LeitwegID)
	}

	dateLabel := "Rechnungsdatum"
	if inv.Type == "credit_note" {
		dateLabel = "Gutschriftdatum"
	}
	displayNumber := inv.Number
	if inv.Status == "draft" {
		displayNumber = "Entwurf"
		if inv.NumberOverride != "" {
			displayNumber = inv.NumberOverride + " (Entwurf)"
		}
	}
	meta := [][2]string{
		{"Rechnungs-Nr.", displayNumber},
		{dateLabel, formatGermanDate(inv.Date)},
	}
	if inv.DueDate != nil && *inv.DueDate != "" {
		meta = append(meta, [2]string{"Fällig am", formatGermanDate(*inv.DueDate)})
	}
	if inv.ServiceDate != nil && *inv.ServiceDate != "" {
		meta = append(meta, [2]string{"Lieferdatum", formatGermanDate(*inv.ServiceDate)})
	}
	if inv.AdvanceReceivedOn != nil && *inv.AdvanceReceivedOn != "" {
		meta = append(meta, [2]string{"Vereinnahmt am", formatGermanDate(*inv.AdvanceReceivedOn)})
	}

	if e.ReferenceNumber != "" {
		meta = append(meta, [2]string{"Bezugsrechnung", e.ReferenceNumber})
	}
	if inv.QuoteNumber != "" {
		meta = append(meta, [2]string{"Angebots-Nr.", inv.QuoteNumber})
	}
	if inv.ExternalReference != "" {
		meta = append(meta, [2]string{"Ihre Referenz", inv.ExternalReference})
	}
	if inv.InstallmentAgreementTitle != "" {
		meta = append(meta, [2]string{"Ratenvereinbarung", inv.InstallmentAgreementTitle})
	}
	if buyer.Number != "" {
		meta = append(meta, [2]string{"Ihre Kundennummer", buyer.Number})
	}
	if s.ContactName != "" {
		meta = append(meta, [2]string{"Ihr Ansprechpartner", s.ContactName})
	}

	displayNum := inv.Number
	if strings.TrimSpace(displayNum) == "" {
		displayNum = "Entwurf"
	}
	pdfstyle.DrawAddressAndMeta(p, s, recipientLines, meta)
	pdfstyle.DrawHeading(p, s, fmt.Sprintf("%s Nr. %s", heading, displayNum))

	sr, sg, sb := pdfstyle.ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetTextColor(sr, sg, sb)
	p.SetFont(pdfstyle.FontFamily, "", 9.8)
	if !e.IsCreditNote {
		p.MultiCell(pdfstyle.ContentW, 5.0, "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihren Auftrag und das damit verbundene Vertrauen!\nHiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:", "", "L", false)
	} else {
		p.MultiCell(pdfstyle.ContentW, 5.0, "Sehr geehrte Damen und Herren,\n\nnachfolgend erhalten Sie den Korrekturbeleg zu den aufgeführten Leistungen:", "", "L", false)
	}
	if inv.Title != "" {
		p.Ln(2)
		p.SetFont(pdfstyle.FontFamily, "B", 9.8)
		p.MultiCell(pdfstyle.ContentW, 5.0, inv.Title, "", "L", false)
	}
	p.Ln(5)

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
		text  string
		bold  bool
		muted bool
	}
	printer := message.NewPrinter(language.German)
	var invoiceDiscount int64
	for idx, it := range inv.Items {
		if it.Optional {
			continue
		}
		qtyStr := formatGermanQuantityUnit(printer, absInt64(it.QuantityMilli), it.Unit)
		priceStr := formatGermanEuro(printer, it.PriceCents)
		invoiceDiscount += it.InvoiceDiscountCents
		lineNet := it.NetCents + it.InvoiceDiscountCents
		if e.IsCreditNote {
			lineNet = it.NetCents - it.InvoiceDiscountCents
		}
		totalStr := formatGermanEuro(printer, lineNet)

		var descEntries []pdfDescLine
		p.SetFont(pdfstyle.FontFamily, "B", 9.2)
		for _, ln := range p.SplitText(strings.TrimSpace(it.Name), cols[0].Width-numColW-2) {
			descEntries = append(descEntries, pdfDescLine{text: ln, bold: true})
		}

		p.SetFont(pdfstyle.FontFamily, "", 9.2)
		qtyLines := p.SplitText(qtyStr, cols[1].Width-1.5)
		priceLines := p.SplitText(priceStr, cols[2].Width-1.5)
		totalLines := p.SplitText(totalStr, cols[3].Width-1.5)

		lineCount := max(len(descEntries), len(qtyLines), len(priceLines), len(totalLines))
		discountRow := -1
		if it.DiscountCents > 0 {
			discountRow = lineCount
			descEntries = append(descEntries, make([]pdfDescLine, lineCount-len(descEntries))...)
			descEntries = append(descEntries, pdfDescLine{text: pdfstyle.PositionDiscountLabel(it.DiscountPercent), muted: true})
			totalLines = append(totalLines, make([]string, lineCount-len(totalLines))...)
			cents := -it.DiscountCents
			if e.IsCreditNote {
				cents = it.DiscountCents
			}
			totalLines = append(totalLines, formatGermanEuro(printer, cents))
			lineCount++
		}
		descSplitIdx := -1
		if text := strings.TrimSpace(it.Text); text != "" {
			descSplitIdx = lineCount
			p.SetFont(pdfstyle.FontFamily, "", 8.6)
			descEntries = append(descEntries, make([]pdfDescLine, lineCount-len(descEntries))...)
			for _, line := range p.SplitText(text, pdfstyle.ContentW-numColW-2) {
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
			// Positionsnummer in eigener linker Spalte (bündige Textkante für Titel & Beschreibung)
			if start == 0 {
				p.SetFont(pdfstyle.FontFamily, "B", 9.2)
				p.SetTextColor(sr, sg, sb)
				p.SetXY(pdfstyle.MarginLeft, y+1.6)
				p.CellFormat(numColW, lineHeight, fmt.Sprintf("%d.", idx+1), "", 0, "L", false, 0, "")
			}
			for line := start; line < min(stop, len(descEntries)); line++ {
				entry := descEntries[line]
				lineY := y + 1.6 + float64(line-start)*lineHeight
				if chunkHasGap && line >= descSplitIdx {
					lineY += descGap
				}
				if entry.bold {
					p.SetFont(pdfstyle.FontFamily, "B", 9.2)
					p.SetTextColor(sr, sg, sb)
				} else if entry.muted {
					p.SetFont(pdfstyle.FontFamily, "", 8.6)
					p.SetTextColor(75, 85, 99)
				} else {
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
	if p.GetY()+48 > pdfstyle.ContentEnd {
		p.AddPage()
	}

	signFactor := int64(1)
	if e.IsCreditNote {
		signFactor = -1
	}
	type summaryRow struct {
		label string
		cents int64
		bold  bool
		note  bool
	}
	var summaryRows []summaryRow
	if invoiceDiscount > 0 {
		summaryRows = append(summaryRows,
			summaryRow{"Zwischensumme netto", inv.NetCents + signFactor*invoiceDiscount, false, false},
			summaryRow{"Rechnungsrabatt (netto)", -signFactor * invoiceDiscount, false, false},
		)
	}
	summaryRows = append(summaryRows, summaryRow{"Gesamtbetrag netto", inv.NetCents, false, false})
	balanceLabel := "Restbetrag brutto"
	if e.TaxRegime == TaxSmallBusiness {
		balanceLabel = "Restbetrag"
	}
	switch e.TaxRegime {
	case TaxSmallBusiness:
		summaryRows = append(summaryRows, summaryRow{pdfstyle.SmallBusinessTaxNote, 0, false, true})
	case TaxReverseCharge:
		summaryRows = append(summaryRows, summaryRow{"Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG)." + buyerVATNote(buyer.VATID), 0, false, true})
	case TaxEUB2B:
		summaryRows = append(summaryRows, summaryRow{"Steuerfreie innergemeinschaftliche Leistung (EU-B2B, Reverse Charge)." + buyerVATNote(buyer.VATID), 0, false, true})
	default:
		for _, sub := range e.TaxSubtotals {
			summaryRows = append(summaryRows, summaryRow{
				label: fmt.Sprintf("Umsatzsteuer %d %% (Basis %s)", sub.Rate/100, formatGermanEuro(printer, signFactor*sub.BaseCents)),
				cents: signFactor * sub.TaxCents,
			})
		}
	}
	summaryRows = append(summaryRows, summaryRow{"Gesamtbetrag brutto", inv.GrossCents, true, false})

	if !e.IsCreditNote && inv.FinalSettlement != nil && len(inv.FinalSettlement.Advances) > 0 {
		for _, adv := range inv.FinalSettlement.Advances {
			detail := formatGermanDate(adv.Date)
			if adv.TaxCents != 0 {
				detail += ", inkl. " + formatGermanEuro(printer, adv.TaxCents) + " USt"
			}
			summaryRows = append(summaryRows, summaryRow{
				label: fmt.Sprintf("Abzgl. Abschlag %s (%s)", adv.Number, detail),
				cents: -adv.GrossCents,
			})
		}
		summaryRows = append(summaryRows, summaryRow{balanceLabel, inv.FinalSettlement.RemainingGrossCents, true, false})
		if inv.FinalSettlement.WithholdingTaxCents > 0 {
			summaryRows = append(summaryRows,
				struct {
					label string
					cents int64
					bold  bool
					note  bool
				}{"Einbehalt Bauabzugsteuer (15 %, § 48 EStG)", -inv.FinalSettlement.WithholdingTaxCents, false, false},
				struct {
					label string
					cents int64
					bold  bool
					note  bool
				}{"Überweisungsbetrag", inv.FinalSettlement.NetTransferCents, true, false},
			)
		}
	}
	if !e.IsCreditNote && inv.PaidCents > 0 {
		summaryRows = append(summaryRows,
			struct {
				label string
				cents int64
				bold  bool
				note  bool
			}{"Bereits bezahlt", -inv.PaidCents, false, false},
			struct {
				label string
				cents int64
				bold  bool
				note  bool
			}{"Offener Betrag", inv.GrossCents - inv.PaidCents, true, false},
		)
	}

	for _, row := range summaryRows {
		p.SetTextColor(sr, sg, sb)
		p.SetX(pdfstyle.MarginLeft)
		if row.note {
			p.SetFont(pdfstyle.FontFamily, "", 9.4)
			p.CellFormat(pdfstyle.ContentW, 5.8, row.label, "", 1, "L", false, 0, "")
		} else {
			p.SetFont(pdfstyle.FontFamily, "", 9.5)
			p.CellFormat(pdfstyle.ContentW-38, 6.2, row.label, "", 0, "L", false, 0, "")
			if row.bold {
				p.SetFont(pdfstyle.FontFamily, "B", 9.6)
			}
			p.CellFormat(38, 6.2, formatGermanEuro(printer, row.cents), "", 1, "R", false, 0, "")
		}
	}

	p.Ln(7)
	p.SetFont(pdfstyle.FontFamily, "", 9.3)
	p.SetTextColor(sr, sg, sb)
	if inv.FinalSettlement != nil && inv.FinalSettlement.ConstructionWork {
		if inv.FinalSettlement.ExemptionApplied {
			until := ""
			if inv.FinalSettlement.ExemptionValidUntil != nil {
				until = formatGermanDate(*inv.FinalSettlement.ExemptionValidUntil)
			}
			p.MultiCell(pdfstyle.ContentW, 5, fmt.Sprintf("Hinweis Bauleistung: Freistellungsbescheinigung nach § 48b EStG liegt vor (Nr. %s, gültig bis %s) – kein Steuerabzug nach § 48 EStG.", inv.FinalSettlement.ExemptionCertNumber, until), "", "L", false)
			p.Ln(2)
		} else if inv.FinalSettlement.WithholdingTaxCents > 0 {
			p.MultiCell(pdfstyle.ContentW, 5, fmt.Sprintf("Hinweis Bauabzugsteuer (§ 48 EStG): 15 %% (%s) sind einzubehalten und an das zuständige Finanzamt abzuführen; verbleibender Überweisungsbetrag: %s.", formatGermanEuro(printer, inv.FinalSettlement.WithholdingTaxCents), formatGermanEuro(printer, inv.FinalSettlement.NetTransferCents)), "", "L", false)
			p.Ln(2)
		}
	}
	if !e.IsCreditNote {
		if strings.TrimSpace(inv.PaymentTerms) != "" {
			p.MultiCell(pdfstyle.ContentW, 5, strings.TrimSpace(inv.PaymentTerms), "", "L", false)
			p.Ln(3)
		}
		instructions := "Bitte überweisen Sie den Rechnungsbetrag unter Angabe der Rechnungsnummer auf das unten angegebene Konto."
		if inv.SubscriptionInvoice && !inv.SEPATransferAllowed {
			instructions = "Bitte bezahlen Sie diese Abonnementrechnung online im Kundenportal."
		}
		if inv.DueDate != nil && *inv.DueDate != "" {
			instructions += fmt.Sprintf("\nDer Rechnungsbetrag ist bis zum %s fällig.", formatGermanDate(*inv.DueDate))
		}
		p.MultiCell(pdfstyle.ContentW, 5, instructions, "", "L", false)
	}

	p.Ln(5)
	p.CellFormat(pdfstyle.ContentW, 5, "Mit freundlichen Grüßen", "", 1, "L", false, 0, "")
	if s.ContactName != "" {
		p.CellFormat(pdfstyle.ContentW, 5, s.ContactName, "", 1, "L", false, 0, "")
	}

	var raw bytes.Buffer
	if err := p.Output(&raw); err != nil {
		return nil, nil, err
	}
	pdfBytes, err := finalizePDFA3ZUGFeRD(raw.Bytes(), ts)
	if err != nil {
		return nil, nil, err
	}
	return pdfBytes, ciiXML, nil
}

var (
	reEmbeddedFile = regexp.MustCompile(`<< /Type /EmbeddedFile /Length (\d+) /Filter /FlateDecode /Params << /CheckSum <([0-9a-fA-F]+)> /Size (\d+) >> >>`)
	reFilespec     = regexp.MustCompile(`(\d+) 0 obj\n<< /Type /Filespec /F \(\) /UF .*? /EF << /F (\d+) 0 R >> /Desc .*?\n>>`)
	reObjHeader    = regexp.MustCompile(`(?m)^(\d+) 0 obj\r?\n`)
)

// finalizePDFA3ZUGFeRD ergänzt die von fpdf erzeugte PDF-Struktur um normgerechte
// PDF/A-3b- & ZUGFeRD/Factur-X-Felder (/Subtype /text#2Fxml, /AFRelationship /Alternative,
// /AF im Catalog, /ModDate, Trailer-/ID) und berechnet die xref-Tabelle exakt neu.
func finalizePDFA3ZUGFeRD(raw []byte, ts time.Time) ([]byte, error) {
	xrefIdx := bytes.LastIndex(raw, []byte("\nxref\n"))
	if xrefIdx < 0 {
		return nil, errors.New("pdf missing xref table")
	}
	body := raw[:xrefIdx+1]
	trailerSection := raw[xrefIdx+1:]

	// 1. EmbeddedFile-Stream: /Subtype /text#2Fxml + /ModDate ergänzen.
	modDate := "D:" + ts.UTC().Format("20060102150405Z")
	body = reEmbeddedFile.ReplaceAll(body, []byte(
		"<< /Type /EmbeddedFile /Subtype /text#2Fxml /Length $1 /Filter /FlateDecode /Params << /CheckSum <$2> /Size $3 /ModDate ("+modDate+") >> >>",
	))

	// 2. Filespec-Objekt finden und normgerecht umschreiben (/F, /UF, /AFRelationship /Alternative, /EF /F & /UF).
	fsMatch := reFilespec.FindSubmatch(body)
	if len(fsMatch) != 3 {
		return nil, errors.New("pdf missing factur-x filespec object")
	}
	filespecObjID := string(fsMatch[1])
	streamObjID := string(fsMatch[2])
	replacementFS := fmt.Sprintf(
		"%s 0 obj\n<< /Type /Filespec /F (factur-x.xml) /UF (factur-x.xml) /AFRelationship /Alternative /EF << /F %s 0 R /UF %s 0 R >> /Desc (ZUGFeRD 2.3 / Factur-X EN 16931 XML) >>",
		filespecObjID, streamObjID, streamObjID,
	)
	body = reFilespec.ReplaceAll(body, []byte(replacementFS))

	// 3. Name-Tree-Schlüssel (Attachement1) -> (factur-x.xml) + /AF [filespecObjID 0 R] im Catalog.
	body = bytes.Replace(body, []byte("(Attachement1) "), []byte("(factur-x.xml) "), 1)
	catalogMarker := []byte("/Type /Catalog\n")
	if !bytes.Contains(body, catalogMarker) {
		return nil, errors.New("pdf missing catalog")
	}
	body = bytes.Replace(body, catalogMarker,
		[]byte(fmt.Sprintf("/Type /Catalog\n/AF [%s 0 R]\n", filespecObjID)), 1)

	// 4. PDF-Version auf 1.7 anheben (Standard für PDF/A-3).
	if bytes.HasPrefix(body, []byte("%PDF-1.")) {
		body[7] = '7'
	}

	// 5. Alle Objekt-Offsets neu bestimmen und xref + trailer mit /ID schreiben.
	matches := reObjHeader.FindAllSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return nil, errors.New("pdf contains no objects")
	}
	maxObj := 0
	offsets := map[int]int{}
	for _, m := range matches {
		num, err := strconv.Atoi(string(body[m[2]:m[3]]))
		if err != nil {
			return nil, err
		}
		offsets[num] = m[0]
		if num > maxObj {
			maxObj = num
		}
	}

	trailerStart := bytes.Index(trailerSection, []byte("trailer\n<<"))
	trailerEnd := bytes.Index(trailerSection, []byte(">>\nstartxref"))
	if trailerStart < 0 || trailerEnd < 0 {
		return nil, errors.New("pdf missing trailer dictionary")
	}
	trailerDict := string(trailerSection[trailerStart+len("trailer\n<<") : trailerEnd])
	fileHash := sha256.Sum256(body)
	fileID := strings.ToUpper(hex.EncodeToString(fileHash[:16]))

	var out bytes.Buffer
	out.Write(body)
	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", maxObj+1)
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxObj; i++ {
		off, ok := offsets[i]
		if !ok {
			out.WriteString("0000000000 65535 f \n")
			continue
		}
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<<%s/ID [<%s> <%s>]\n>>\nstartxref\n%d\n%%%%EOF\n",
		trailerDict, fileID, fileID, xrefOffset)
	return RepairInfoReference(out.Bytes()), nil
}

var reInfoRef = regexp.MustCompile(`/Info \d+ 0 R`)

// RepairInfoReference korrigiert den Verweis /Info im Trailer. fpdf fügt das ICC-Profil des
// OutputIntent nach dem Info-Objekt ein und verweist dann auf das Profil statt auf die
// Dokumentinfo; strenge Prüfer wie pdfcpu lehnen solche PDFs ab. Der Trailer steht hinter der
// xref-Tabelle, Offsets bleiben daher gültig.
func RepairInfoReference(pdf []byte) []byte {
	xref := bytes.LastIndex(pdf, []byte("\nxref\n"))
	if xref < 0 {
		return pdf
	}
	headers := reObjHeader.FindAllSubmatchIndex(pdf[:xref], -1)
	info := ""
	for i, m := range headers {
		end := xref
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		head := bytes.TrimLeft(pdf[m[1]:min(end, m[1]+200)], " \r\n")
		if bytes.HasPrefix(head, []byte("<<")) && bytes.Contains(head, []byte("/Producer")) {
			info = string(pdf[m[2]:m[3]])
		}
	}
	if info == "" {
		return pdf
	}
	trailer := reInfoRef.ReplaceAll(pdf[xref:], []byte("/Info "+info+" 0 R"))
	return append(bytes.Clone(pdf[:xref]), trailer...)
}

// ExtractFacturXXML extrahiert und dekomprimiert die eingebettete factur-x.xml aus einem ZUGFeRD-PDF.
func ExtractFacturXXML(pdf []byte) ([]byte, error) {
	idx := bytes.Index(pdf, []byte("/Type /EmbeddedFile /Subtype /text#2Fxml"))
	if idx < 0 {
		return nil, errors.New("no embedded factur-x xml stream found")
	}
	rest := pdf[idx:]
	streamStart := bytes.Index(rest, []byte("stream\n"))
	if streamStart < 0 {
		return nil, errors.New("embedded stream header missing")
	}
	dataStart := streamStart + len("stream\n")
	streamEnd := bytes.Index(rest[dataStart:], []byte("\nendstream"))
	if streamEnd < 0 {
		return nil, errors.New("embedded stream trailer missing")
	}
	zr, err := zlib.NewReader(bytes.NewReader(rest[dataStart : dataStart+streamEnd]))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// archiveNativeDocuments erzeugt und archiviert ZUGFeRD-PDF/A-3 und XRechnung-XML revisionssicher
// in der nur anfügbaren Tabelle invoice_documents.
func archiveNativeDocuments(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) ([]byte, error) {
	e, err := loadElectronicInvoice(ctx, tx, a, id)
	if err != nil {
		return nil, err
	}
	pdfBytes, _, err := renderZUGFeRDPDF(e)
	if err != nil {
		return nil, err
	}
	ublBytes, err := marshalXRechnungUBL(e)
	if err != nil {
		return nil, err
	}
	pdfSum := sha256.Sum256(pdfBytes)
	if _, err := tx.Exec(ctx, `
INSERT INTO invoice_documents (tenant_id, invoice_id, sha256, content, format)
VALUES ($1, $2, $3, $4, 'zugferd_pdf')
ON CONFLICT DO NOTHING`, a.TenantID, id, pdfSum[:], pdfBytes); err != nil {
		return nil, err
	}
	xmlSum := sha256.Sum256(ublBytes)
	if _, err := tx.Exec(ctx, `
INSERT INTO invoice_documents (tenant_id, invoice_id, sha256, content, format)
VALUES ($1, $2, $3, $4, 'xrechnung_xml')
ON CONFLICT DO NOTHING`, a.TenantID, id, xmlSum[:], ublBytes); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET document_hash = $3 WHERE tenant_id = $1 AND id = $2 AND document_hash IS NULL`,
		a.TenantID, id, pdfSum[:]); err != nil {
		return nil, err
	}
	return pdfBytes, nil
}

// ReissueDocuments archiviert ZUGFeRD-PDF und XRechnung einer ausgestellten Manduo-Rechnung
// neu, etwa nach einer Korrektur der Darstellung. Die bisherigen Fassungen bleiben im nur
// anfügbaren Archiv; ausgeliefert wird die neueste.
func ReissueDocuments(ctx context.Context, tx pgx.Tx, a database.Actor, number string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT id FROM invoices
WHERE tenant_id = $1 AND number = $2 AND kind IN ('invoice', 'credit_note') AND issuer = 'manduo' AND status <> 'draft'`,
		a.TenantID, number).Scan(&id)
	if err != nil {
		return id, err
	}
	e, err := loadElectronicInvoice(ctx, tx, a, id)
	if err != nil {
		return id, err
	}
	pdfBytes, _, err := renderZUGFeRDPDF(e)
	if err != nil {
		return id, err
	}
	ublBytes, err := marshalXRechnungUBL(e)
	if err != nil {
		return id, err
	}
	pdfSum, xmlSum := sha256.Sum256(pdfBytes), sha256.Sum256(ublBytes)
	if _, err := tx.Exec(ctx, `
INSERT INTO invoice_documents (tenant_id, invoice_id, sha256, content, format)
VALUES ($1, $2, $3, $4, 'zugferd_pdf'), ($1, $2, $5, $6, 'xrechnung_xml')
ON CONFLICT DO NOTHING`,
		a.TenantID, id, pdfSum[:], pdfBytes, xmlSum[:], ublBytes); err != nil {
		return id, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET document_hash = $3 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, pdfSum[:]); err != nil {
		return id, err
	}
	return id, database.Audit(ctx, tx, a, "invoice.documents_reissued", "invoice", id)
}

// GenerateZUGFeRDPDF liefert das archivierte ZUGFeRD-PDF/A-3 einer Manduo-Rechnung
// oder erzeugt es bei Altbelegen deterministisch aus den gespeicherten Rechnungsdaten.
func GenerateZUGFeRDPDF(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (filename string, data []byte, err error) {
	inv, err := GetInvoice(ctx, tx, a, id)
	if err != nil {
		return "", nil, err
	}
	if inv.Issuer != "manduo" {
		return "", nil, ErrExternalZUGFeRDUnavailable
	}
	var archived []byte
	err = tx.QueryRow(ctx, `
SELECT content FROM invoice_documents
WHERE tenant_id = $1 AND invoice_id = $2 AND format = 'zugferd_pdf'
ORDER BY id DESC LIMIT 1`, a.TenantID, id).Scan(&archived)
	if err == nil {
		return inv.Number + "-zugferd.pdf", archived, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}
	e, err := loadElectronicInvoice(ctx, tx, a, id)
	if err != nil {
		return "", nil, err
	}
	pdfBytes, _, err := renderZUGFeRDPDF(e)
	if err != nil {
		return "", nil, err
	}
	return inv.Number + "-zugferd.pdf", pdfBytes, nil
}

// buyerVATNote: § 14a UStG verlangt bei Reverse Charge die USt-IdNr. des Leistungsempfängers.
func buyerVATNote(vatID string) string {
	if vatID = strings.TrimSpace(vatID); vatID == "" {
		return ""
	}
	return " USt-IdNr. des Leistungsempfängers: " + vatID
}
