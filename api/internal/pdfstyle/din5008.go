// Package pdfstyle stellt ein einheitliches DIN-5008-Geschäftspapier für alle Manduo-PDFs
// (Rechnungen, Angebote, Mahnungen, Lieferscheine, persönliche Briefe und Massenbriefe) bereit.
package pdfstyle

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
	"strings"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// Exakte DIN-5008-Form-B-Ränder (25 mm links für Lochrand & DIN-lang-Umschlagfenster, 20 mm rechts).
	MarginLeft      = 25.0
	MarginRight     = 20.0
	MarginTop       = 18.0
	ContinuationTop = 48.0                             // Unterhalb des Logos, das bis maximal 34 mm reicht.
	ContentW        = 210.0 - MarginLeft - MarginRight // 165 mm
	ContentEnd      = 256.0                            // Platz für 4-spaltige Fußzeile ab 264 mm
)

const SmallBusinessTaxNote = "Umsatzsteuer nicht erhoben gemäß §19UStG."

// Stationery bündelt Branding- und Ausstellerangaben für das DIN-5008-Geschäftspapier.
type Stationery struct {
	CompanyName        string
	Street             string
	PostalCode         string
	City               string
	Country            string
	Phone              string
	Email              string
	Website            string
	TaxNumber          string
	VATID              string
	LegalForm          string
	OwnerLabel         string
	OwnerName          string
	CommercialRegister string
	RegisterCourt      string
	ContactName        string
	OurRef             string // Externes Mitarbeiterzeichen (z. B. BB-1000)
	BankName           string
	IBAN               string
	BIC                string
	AccentHex          string
	SecondaryHex       string
	LogoData           []byte
	LogoMIME           string
	SenderLine         string
	ShowFoldMarks      bool
}

// OwnerLabelForLegalForm leitet die passende Pflichtbezeichnung für die Fußzeile aus der Rechtsform ab.
func OwnerLabelForLegalForm(legalForm string) string {
	switch strings.ToLower(strings.TrimSpace(legalForm)) {
	case "gmbh", "ug", "gmbh_co_kg":
		return "Geschäftsführung:"
	case "ag":
		return "Vorstand:"
	case "gbr", "ohg", "kg", "partg":
		return "Gesellschafter:"
	case "verein":
		return "Vorstand:"
	default:
		return "Inhaber/-in:"
	}
}

type billingProfileJSON struct {
	Name       string `json:"name"`
	Street     string `json:"street"`
	PostalCode string `json:"postalCode"`
	City       string `json:"city"`
	VATID      string `json:"vatId"`
	TaxNumber  string `json:"taxNumber"`
	Contact    string `json:"contact"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	IBAN       string `json:"iban"`
}

// LoadStationery lädt Mandanten-Branding und Rechnungsprofil in einer Abfrage.
func LoadStationery(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) Stationery {
	s := Stationery{
		Country:       "Deutschland",
		AccentHex:     "#0052CC",
		SecondaryHex:  "#111827",
		OwnerLabel:    "Inhaber/-in:",
		ShowFoldMarks: true,
	}
	var (
		tenantName string
		profileRaw []byte
		accent     string
		secondary  string
		ownerLabel string
		showMarks  bool
	)
	err := tx.QueryRow(ctx, `
SELECT name, billing_profile, brand_accent, brand_secondary, brand_logo_data, brand_logo_mime,
       brand_website, brand_bank_name, brand_bic, brand_legal_form, brand_owner_label, brand_owner_name,
       brand_commercial_register, brand_register_court, brand_sender_line, brand_show_fold_marks
FROM tenants
WHERE id = $1`, tenantID).Scan(
		&tenantName, &profileRaw, &accent, &secondary, &s.LogoData, &s.LogoMIME,
		&s.Website, &s.BankName, &s.BIC, &s.LegalForm, &ownerLabel, &s.OwnerName,
		&s.CommercialRegister, &s.RegisterCourt, &s.SenderLine, &showMarks,
	)
	if err != nil {
		return s
	}
	s.CompanyName = strings.TrimSpace(tenantName)
	s.ShowFoldMarks = showMarks
	if strings.TrimSpace(accent) != "" {
		s.AccentHex = strings.TrimSpace(accent)
	}
	if strings.TrimSpace(secondary) != "" {
		s.SecondaryHex = strings.TrimSpace(secondary)
	}
	if strings.TrimSpace(ownerLabel) != "" {
		s.OwnerLabel = strings.TrimSpace(ownerLabel)
	} else {
		s.OwnerLabel = OwnerLabelForLegalForm(s.LegalForm)
	}
	if len(profileRaw) > 0 {
		var bp billingProfileJSON
		if json.Unmarshal(profileRaw, &bp) == nil {
			if bp.Name != "" {
				s.CompanyName = bp.Name
			}
			s.Street = bp.Street
			s.PostalCode = bp.PostalCode
			s.City = bp.City
			s.VATID = bp.VATID
			s.TaxNumber = bp.TaxNumber
			s.ContactName = bp.Contact
			s.Email = bp.Email
			s.Phone = bp.Phone
			s.IBAN = bp.IBAN
		}
	}
	if s.OwnerName == "" {
		s.OwnerName = s.ContactName
	}
	if s.ContactName == "" {
		s.ContactName = s.OwnerName
	}
	return s
}

// LoadStationeryForActor lädt Mandanten-Stationery inkl. externem Zeichen (z. B. BB-1000) des Bearbeiters.
func LoadStationeryForActor(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID) Stationery {
	s := LoadStationery(ctx, tx, tenantID)
	if userID == uuid.Nil {
		return s
	}
	var extRef, displayName string
	if err := tx.QueryRow(ctx, `
SELECT coalesce(m.external_ref, ''), coalesce(u.display_name, '')
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = $1 AND m.user_id = $2`, tenantID, userID).Scan(&extRef, &displayName); err == nil {
		if strings.TrimSpace(extRef) != "" {
			s.OurRef = strings.TrimSpace(extRef)
		}
		if s.ContactName == "" && strings.TrimSpace(displayName) != "" {
			s.ContactName = strings.TrimSpace(displayName)
		}
	}
	return s
}

// ParseHexRGB wandelt #RRGGBB in RGB-Komponenten um.
func ParseHexRGB(hexStr string, defR, defG, defB int) (int, int, int) {
	hexStr = strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(hexStr) != 6 {
		return defR, defG, defB
	}
	r, err1 := strconv.ParseInt(hexStr[0:2], 16, 32)
	g, err2 := strconv.ParseInt(hexStr[2:4], 16, 32)
	b, err3 := strconv.ParseInt(hexStr[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return defR, defG, defB
	}
	return int(r), int(g), int(b)
}

func (s Stationery) ReturnAddressLine() string {
	if strings.TrimSpace(s.SenderLine) != "" {
		return strings.TrimSpace(s.SenderLine)
	}
	var parts []string
	if s.CompanyName != "" {
		parts = append(parts, s.CompanyName)
	}
	if s.Street != "" {
		parts = append(parts, s.Street)
	}
	if s.PostalCode != "" || s.City != "" {
		parts = append(parts, strings.TrimSpace(s.PostalCode+" "+s.City))
	}
	return strings.Join(parts, ", ")
}

// SetupDIN5008 richtet Schriften, Seitenränder, DIN-5008-Falz-/Lochmarken, Logo rechts oben
// sowie die 4-spaltige Marken-Fußzeile samt Seitenzähler ein.
func SetupDIN5008(p *fpdf.Fpdf, s Stationery) {
	p.SetMargins(MarginLeft, MarginTop, MarginRight)
	p.SetAutoPageBreak(true, 36)
	RegisterDocumentFonts(p)
	p.AliasNbPages("")

	ar, ag, ab := ParseHexRGB(s.AccentHex, 0, 82, 204)
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)

	// Optional hochgeladenes PNG/JPEG-Logo für fpdf registrieren.
	logoRegistered := ""
	var logoW, logoH float64
	if len(s.LogoData) > 0 {
		imgType := ""
		switch strings.ToLower(strings.TrimSpace(s.LogoMIME)) {
		case "image/png":
			imgType = "PNG"
		case "image/jpeg", "image/jpg":
			imgType = "JPG"
		}
		if imgType != "" {
			if cfg, _, err := image.DecodeConfig(bytes.NewReader(s.LogoData)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
				logoName := "manduo_brand_logo"
				opts := fpdf.ImageOptions{ImageType: imgType, ReadDpi: false}
				p.RegisterImageOptionsReader(logoName, opts, bytes.NewReader(s.LogoData))
				if p.Ok() {
					logoRegistered = logoName
					maxW, maxH := 42.0, 18.0
					aspect := float64(cfg.Width) / float64(cfg.Height)
					logoH = maxH
					logoW = logoH * aspect
					if logoW > maxW {
						logoW = maxW
						logoH = logoW / aspect
					}
				}
			}
		}
	}

	p.SetHeaderFuncMode(func() {
		if s.ShowFoldMarks {
			p.SetDrawColor(75, 85, 99)
			p.SetLineWidth(0.25)
			// DIN 5008 Form B: Falzmarke 1 (105 mm), Lochmarke (148,5 mm), Falzmarke 2 (210 mm)
			p.Line(0, 105, 5.0, 105)
			p.Line(0, 148.5, 8.0, 148.5)
			p.Line(0, 210, 5.0, 210)
		}
		if logoRegistered != "" {
			// Logo vertikal exakt mittig zwischen oberem Seitenrand (0 mm) und Info-Block (50 mm)
			logoY := (50.0 - logoH) / 2.0
			p.ImageOptions(logoRegistered, 210-MarginRight-logoW, logoY, logoW, logoH, false, fpdf.ImageOptions{}, 0, "")
		}
		if p.PageNo() > 1 {
			p.SetXY(MarginLeft, ContinuationTop)
		}
	}, false)

	p.SetFooterFunc(func() {
		// 1. Seitenzahl rechtsbündig ÜBER der Fußzeile (ohne Trennlinie)
		const (
			pageNumY    = 258.5
			footBottomY = 282.5
			lineH       = 3.8
		)
		p.SetFont(FontFamily, "", 8)
		p.SetTextColor(sr, sg, sb)
		p.SetXY(210-MarginRight-20, pageNumY)
		p.CellFormat(20, 4.2, fmt.Sprintf("%d/{nb}", p.PageNo()), "", 0, "R", false, 0, "")

		// 2. 4-spaltige Marken-Fußzeile (unten bündig ausgerichtet wie im DIN-5008-Muster)
		p.SetFont(FontFamily, "", 7.1)
		p.SetTextColor(ar, ag, ab)

		col1 := compactLines(
			s.CompanyName,
			s.Street,
			strings.TrimSpace(s.PostalCode+" "+s.City),
			s.Country,
		)
		col2 := compactLines(
			prefixIf("Tel.: ", s.Phone),
			prefixIf("E-Mail: ", s.Email),
			prefixIf("Web: ", strings.TrimSpace(s.Website)),
		)
		var col3Lines []string
		if strings.TrimSpace(s.TaxNumber) != "" {
			col3Lines = append(col3Lines, "Steuer-Nr.: "+strings.TrimSpace(s.TaxNumber))
		}
		if strings.TrimSpace(s.VATID) != "" {
			col3Lines = append(col3Lines, "USt-IdNr.: "+strings.TrimSpace(s.VATID))
		}
		if strings.TrimSpace(s.OwnerName) != "" {
			col3Lines = append(col3Lines, strings.TrimSpace(s.OwnerLabel), strings.TrimSpace(s.OwnerName))
		}
		if strings.TrimSpace(s.CommercialRegister) != "" {
			reg := strings.TrimSpace(s.CommercialRegister)
			if strings.TrimSpace(s.RegisterCourt) != "" {
				reg = strings.TrimSpace(s.RegisterCourt) + " · " + reg
			}
			col3Lines = append(col3Lines, reg)
		}
		col3 := compactLines(col3Lines...)
		col4 := compactLines(
			prefixIf("Bank: ", s.BankName),
			prefixIf("IBAN: ", FormatIBAN(s.IBAN)),
			prefixIf("BIC: ", s.BIC),
		)

		cols := []struct {
			x, w  float64
			lines string
		}{
			{MarginLeft, 33.5, col1},
			{MarginLeft + 36.0, 43.0, col2},
			{MarginLeft + 81.5, 34.0, col3},
			{MarginLeft + 118.0, 47.0, col4},
		}
		for _, c := range cols {
			if c.lines == "" {
				continue
			}
			wrapped := 0
			for _, rawLine := range strings.Split(c.lines, "\n") {
				parts := p.SplitText(rawLine, c.w)
				if len(parts) == 0 {
					wrapped++
				} else {
					wrapped += len(parts)
				}
			}
			startY := footBottomY - float64(wrapped)*lineH
			if startY < 264.0 {
				startY = 264.0
			}
			p.SetXY(c.x, startY)
			p.MultiCell(c.w, lineH, c.lines, "", "L", false)
		}
	})
}

// FormatIBAN gruppiert eine IBAN lesbar in 4er-Blöcke (z. B. DE31 1001 8000 0408 8543 94).
func FormatIBAN(iban string) string {
	compact := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(iban), " ", ""))
	if compact == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range compact {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func prefixIf(prefix, val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	return prefix + val
}

func compactLines(items ...string) string {
	var out []string
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return strings.Join(out, "\n")
}

// DrawAddressAndMeta zeichnet das normgerechte DIN-5008-Form-B-Anschriftenfeld (passend für
// DIN-lang-, C6/5- und C5-Fensterbriefumschläge nach DIN 680: Fenster X=20..110 mm, Y=45..90 mm)
// sowie den rechten Informationsblock (X=125..190 mm).
// Gibt die Y-Position für die Dokumentüberschrift (ab 98,5 mm) zurück.
func DrawAddressAndMeta(p *fpdf.Fpdf, s Stationery, recipient []string, meta [][2]string) float64 {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)

	// DIN 5008 Form B Anschriftenfeld (DIN-680-Fenster: X=20..110 mm, Y=45..90 mm bzw. 50..95 mm bei Spiel im DIN-lang-Umschlag):
	// X = 25 mm (5 mm linker Schutzrand), Breite = 80 mm (bis 105 mm, 5 mm rechter Schutzrand).
	// Rücksendezeile bei Y = 53,5 mm (ohne Trennlinie), Empfängeranschrift kompakt ab Y = 59,0 mm (endet <= 85 mm).
	const (
		addrX      = MarginLeft // 25.0 mm
		addrW      = 80.0       // 25..105 mm (sicher im 20..110-mm-Fenster)
		returnY    = 53.5       // Rücksendezeile sicher unterhalb des oberen Fensterrands
		recipientY = 59.0       // Empfängeranschrift mit kompaktem Abstand direkt darunter
	)

	// 1. Rücksendezeile (einzeilig, ohne Trennlinie, skaliert bei langen Firmennamen sauber auf <= 80 mm)
	if ret := s.ReturnAddressLine(); ret != "" {
		fontSize := 6.8
		p.SetFont(FontFamily, "", fontSize)
		for fontSize > 5.2 && p.GetStringWidth(ret) > addrW {
			fontSize -= 0.3
			p.SetFont(FontFamily, "", fontSize)
		}
		if p.GetStringWidth(ret) > addrW {
			runes := []rune(ret)
			for len(runes) > 3 && p.GetStringWidth(string(runes)+"…") > addrW {
				runes = runes[:len(runes)-1]
			}
			ret = string(runes) + "…"
		}
		p.SetTextColor(75, 85, 99)
		p.SetXY(addrX, returnY)
		p.CellFormat(addrW, 3.8, ret, "", 0, "L", false, 0, "")
	}

	// 2. Empfängeranschrift exakt in der Anschriftenzone (bleibt immer innerhalb Y <= 85 mm)
	cleanRecipient := compactLines(recipient...)
	if cleanRecipient != "" {
		lines := strings.Split(cleanRecipient, "\n")
		lineH := 4.4
		startY := recipientY
		if len(lines) > 5 {
			lineH = 4.0
			startY = 58.0
		}
		p.SetFont(FontFamily, "", 9.8)
		p.SetTextColor(sr, sg, sb)
		p.SetXY(addrX, startY)
		p.MultiCell(addrW, lineH, cleanRecipient, "", "L", false)
	}
	leftEndY := p.GetY()

	// 3. Rechter Informationsblock (DIN 5008 Form B: X = 125..190 mm, bündig mit MarginRight = 20 mm)
	// Ergänzt automatisch „Unser Zeichen“ aus dem externen Mitarbeiterzeichen (z. B. BB-1000).
	hasOurRef := false
	for _, kv := range meta {
		if strings.EqualFold(strings.TrimSpace(kv[0]), "Unser Zeichen") && strings.TrimSpace(kv[1]) != "" {
			hasOurRef = true
			break
		}
	}
	if !hasOurRef && strings.TrimSpace(s.OurRef) != "" {
		meta = append(meta, [2]string{"Unser Zeichen", strings.TrimSpace(s.OurRef)})
	}

	const (
		metaX  = 125.0
		labelW = 31.0
		valW   = 210.0 - MarginRight - metaX - labelW // 34.0 mm (125..190 mm)
		metaY  = 50.0
	)
	p.SetXY(metaX, metaY)
	p.SetFont(FontFamily, "", 8.2)
	for _, kv := range meta {
		if strings.TrimSpace(kv[1]) == "" {
			continue
		}
		y := p.GetY()
		p.SetXY(metaX, y)
		p.SetTextColor(75, 85, 99)
		p.CellFormat(labelW, 4.7, kv[0], "", 0, "L", false, 0, "")
		p.SetTextColor(sr, sg, sb)
		p.SetXY(metaX+labelW, y)
		p.MultiCell(valW, 4.7, kv[1], "", "R", false)
	}
	rightEndY := p.GetY()

	// Textbeginn nach DIN 5008 Form B ab 98,5 mm
	nextY := max(leftEndY, rightEndY) + 8.5
	if nextY < 98.5 {
		nextY = 98.5
	}
	p.SetXY(MarginLeft, nextY)
	return nextY
}

// DrawHeading zeichnet die klare, ruhige Dokumentüberschrift (z. B. „Rechnung Nr. RE-1015“).
func DrawHeading(p *fpdf.Fpdf, s Stationery, heading string) {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetFont(FontFamily, "B", 15)
	p.SetTextColor(sr, sg, sb)
	p.MultiCell(ContentW, 7.5, heading, "", "L", false)
	p.Ln(5)
}

// TableColumn beschreibt eine Spalte der offenen, minimalistischen Positionstabelle.
type TableColumn struct {
	Title string
	Width float64
	Align string
}

// DrawOpenTableHeader zeichnet den offenen Tabellenkopf ohne farbige Hintergrundbox
// mit feiner Trennlinie darunter (wie im DIN-5008-Geschäftspapier).
func DrawOpenTableHeader(p *fpdf.Fpdf, s Stationery, cols []TableColumn) {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetFont(FontFamily, "", 9.2)
	p.SetTextColor(sr, sg, sb)
	p.SetX(MarginLeft)
	for _, c := range cols {
		p.CellFormat(c.Width, 7, c.Title, "", 0, c.Align, false, 0, "")
	}
	p.Ln(7)
	p.SetDrawColor(55, 65, 81)
	p.SetLineWidth(0.3)
	y := p.GetY()
	p.Line(MarginLeft, y, MarginLeft+ContentW, y)
	p.Ln(3)
}

// PositionDiscountLabel zeigt bei prozentualen Rabatten auch den vereinbarten Satz.
func PositionDiscountLabel(basisPoints int64) string {
	if basisPoints <= 0 {
		return "Positionsrabatt"
	}
	rate := strconv.FormatFloat(float64(basisPoints)/100, 'f', -1, 64)
	return "Positionsrabatt (" + strings.ReplaceAll(rate, ".", ",") + " %)"
}

// DrawTableClosingLine zeichnet die feine Abschlusslinie unterhalb der Positionen.
func DrawTableClosingLine(p *fpdf.Fpdf) {
	p.SetDrawColor(55, 65, 81)
	p.SetLineWidth(0.3)
	y := p.GetY()
	p.Line(MarginLeft, y, MarginLeft+ContentW, y)
	p.Ln(3.5)
}

// LetterSpec enthält den Inhalt eines DIN-5008-Geschäftsbriefs (Einzel- oder Massenbrief).
type LetterSpec struct {
	Recipient  []string
	Meta       [][2]string
	Subject    string
	Salutation string
	Body       string
	Closing    string
	SenderName string
}

// RenderLetterPage fügt dem PDF eine vollständige DIN-5008-Briefseite hinzu (inkl. Umbruch bei langem Text).
func RenderLetterPage(p *fpdf.Fpdf, s Stationery, l LetterSpec) {
	sr, sg, sb := ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.AddPage()
	DrawAddressAndMeta(p, s, l.Recipient, l.Meta)
	DrawHeading(p, s, l.Subject)

	p.SetFont(FontFamily, "", 10)
	p.SetTextColor(sr, sg, sb)
	if strings.TrimSpace(l.Salutation) != "" {
		p.MultiCell(ContentW, 5.2, strings.TrimSpace(l.Salutation), "", "L", false)
		p.Ln(4)
	}

	RenderRichBody(p, s, l.Body, 10, 5.2)

	if p.GetY()+24 > ContentEnd {
		p.AddPage()
		p.SetXY(MarginLeft, ContinuationTop)
	}
	p.Ln(4)
	if strings.TrimSpace(l.Closing) != "" {
		p.MultiCell(ContentW, 5.2, strings.TrimSpace(l.Closing), "", "L", false)
	}
	sender := strings.TrimSpace(l.SenderName)
	if sender == "" {
		sender = s.ContactName
	}
	if sender != "" {
		p.Ln(2)
		p.MultiCell(ContentW, 5.2, sender, "", "L", false)
	}
}
