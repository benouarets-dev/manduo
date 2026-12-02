package collab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// ContractDraft speichert die bearbeitbare Struktur eines direkt in Manduo verfassten Vertrags.
type ContractDraft struct {
	Kind               string `json:"kind"` // "contract"
	Title              string `json:"title"`
	Subtitle           string `json:"subtitle"`
	ContractNumber     string `json:"contractNumber"`
	ContractDate       string `json:"contractDate"`
	EffectiveDate      string `json:"effectiveDate"`
	ValidUntil         string `json:"validUntil"`
	Place              string `json:"place"`
	PartiesIntro       string `json:"partiesIntro"`
	Body               string `json:"body"`
	ShowSignatureBlock bool   `json:"showSignatureBlock"`
	ProviderRoleLabel  string `json:"providerRoleLabel"`
	ProviderSignerName string `json:"providerSignerName"`
	CustomerRoleLabel  string `json:"customerRoleLabel"`
	CustomerSignerName string `json:"customerSignerName"`
	ShowFoldMarks      bool   `json:"showFoldMarks"`
	// FooterStyle: "compact" (Vertragsnummer, Datum und Seitenzahl) oder "stationery"
	// (Fußzeile wie bei Rechnungen).
	FooterStyle string `json:"footerStyle"`
	// IsTemplate: Mustervertrag, aus dem Verträge für einzelne Kunden erzeugt werden.
	IsTemplate bool `json:"isTemplate"`
	// Variables sind eigene Platzhalter wie {{preis}}.
	Variables []ContractVariable `json:"variables"`

	// stamps sind Vermerke elektronischer Unterschriften ("provider", "customer").
	stamps map[string]string
}

// ComposeDocumentInput erstellt oder aktualisiert einen direkt in Manduo geschriebenen Vertrag
// inklusive gerendertem Arial-DIN-A4-PDF, Versionierung und optionaler Signaturvorbereitung.
type ComposeDocumentInput struct {
	DocumentInput
	ContractDraft
}

var nonFileSlug = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func contractFilename(title, number string) string {
	base := strings.TrimSpace(title)
	if number != "" && !strings.Contains(strings.ToLower(base), strings.ToLower(number)) {
		base = number + "-" + base
	}
	repl := strings.NewReplacer(
		"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
		"Ä", "Ae", "Ö", "Oe", "Ü", "Ue",
		" ", "-", "/", "-", "\\", "-",
	)
	slug := nonFileSlug.ReplaceAllString(repl.Replace(base), "-")
	slug = strings.Trim(slug, "-.")
	if slug == "" {
		slug = "vertrag"
	}
	if len(slug) > 120 {
		slug = slug[:120]
	}
	return slug + ".pdf"
}

func formatGermanDate(iso string) string {
	iso = strings.TrimSpace(iso)
	if iso == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("02.01.2006")
	}
	return iso
}

type contractCustomerInfo struct {
	Number      string
	Name        string
	ContactName string
	Street      string
	PostalCode  string
	City        string
	Country     string
}

func loadContractCustomer(ctx context.Context, tx pgx.Tx, tenantID, customerID uuid.UUID) (contractCustomerInfo, error) {
	var c contractCustomerInfo
	err := tx.QueryRow(ctx, `
SELECT coalesce(c.number, ''), c.display_name, `+primaryContactSQL+`,
       coalesce(c.street, ''), coalesce(c.postal_code, ''), coalesce(c.city, ''), coalesce(c.country, 'DE')
FROM customers c
WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, customerID).Scan(
		&c.Number, &c.Name, &c.ContactName, &c.Street, &c.PostalCode, &c.City, &c.Country,
	)
	return c, err
}

func normalizeContractDraft(d *ContractDraft) error {
	v := customers.ValidationError{}
	d.Kind = "contract"
	d.Title = strings.TrimSpace(d.Title)
	d.Subtitle = strings.TrimSpace(d.Subtitle)
	d.ContractNumber = strings.TrimSpace(d.ContractNumber)
	d.ContractDate = strings.TrimSpace(d.ContractDate)
	d.EffectiveDate = strings.TrimSpace(d.EffectiveDate)
	d.ValidUntil = strings.TrimSpace(d.ValidUntil)
	d.Place = strings.TrimSpace(d.Place)
	d.PartiesIntro = strings.TrimSpace(d.PartiesIntro)
	d.ProviderRoleLabel = strings.TrimSpace(d.ProviderRoleLabel)
	d.ProviderSignerName = strings.TrimSpace(d.ProviderSignerName)
	d.CustomerRoleLabel = strings.TrimSpace(d.CustomerRoleLabel)
	d.CustomerSignerName = strings.TrimSpace(d.CustomerSignerName)
	d.Body = pdfstyle.SanitizeRichHTML(d.Body)

	if d.Title == "" || utf8.RuneCountInString(d.Title) > 200 {
		v["title"] = "Ein Vertragstitel mit höchstens 200 Zeichen ist erforderlich."
	}
	if utf8.RuneCountInString(d.Subtitle) > 240 {
		v["subtitle"] = "Der Untertitel darf höchstens 240 Zeichen haben."
	}
	if utf8.RuneCountInString(d.ContractNumber) > 80 {
		v["contractNumber"] = "Die Vertragsnummer darf höchstens 80 Zeichen haben."
	}
	if strings.TrimSpace(d.Body) == "" || utf8.RuneCountInString(d.Body) > 120000 {
		v["body"] = "Bitte gib den Vertragstext ein (maximal 120.000 Zeichen)."
	}
	for field, raw := range map[string]string{
		"contractDate":  d.ContractDate,
		"effectiveDate": d.EffectiveDate,
		"validUntil":    d.ValidUntil,
	} {
		if raw != "" {
			if _, err := time.Parse("2006-01-02", raw); err != nil {
				v[field] = "Bitte ein gültiges Datum (JJJJ-MM-TT) angeben."
			}
		}
	}
	if d.ContractDate == "" {
		d.ContractDate = time.Now().Format("2006-01-02")
	}
	if d.ProviderRoleLabel == "" {
		d.ProviderRoleLabel = "Anbieter"
	}
	if d.CustomerRoleLabel == "" {
		d.CustomerRoleLabel = "Kunde"
	}
	if d.FooterStyle != "stationery" {
		d.FooterStyle = "compact"
	}
	// Feldmarker sind dem Renderer vorbehalten.
	d.Body = reFieldMarkerCh.Replace(d.Body)
	if len(d.Variables) > 30 {
		v["variables"] = "Höchstens 30 eigene Platzhalter."
	}
	seen := map[string]bool{}
	for i := range d.Variables {
		vr := &d.Variables[i]
		vr.Key = strings.TrimSpace(vr.Key)
		vr.Label = strings.TrimSpace(vr.Label)
		vr.Value = strings.TrimSpace(vr.Value)
		field := fmt.Sprintf("variables.%d", i)
		switch {
		case !reVariableKey.MatchString(vr.Key):
			v[field] = "Platzhalter-Namen bestehen aus Kleinbuchstaben, Ziffern und Unterstrichen (z. B. preis)."
		case isBuiltinPlaceholder(vr.Key):
			v[field] = "{{" + vr.Key + "}} ist bereits ein eingebauter Platzhalter."
		case seen[vr.Key]:
			v[field] = "{{" + vr.Key + "}} ist doppelt vergeben."
		}
		seen[vr.Key] = true
		if vr.Label == "" {
			vr.Label = vr.Key
		}
		if utf8.RuneCountInString(vr.Label) > 80 || utf8.RuneCountInString(vr.Value) > 500 {
			v[field] = "Bezeichnung höchstens 80, Wert höchstens 500 Zeichen."
		}
		if vr.FillBy != "signer" {
			vr.FillBy = "sender"
		}
		if vr.FillBy == "signer" {
			vr.Value = ""
		}
	}
	return checked(v)
}

// ContractVariable ist ein eigener Platzhalter wie {{preis}}. Er wird entweder vor dem Versand
// festgelegt (sender) oder von der unterzeichnenden Person beim Signieren ausgefüllt (signer).
type ContractVariable struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	FillBy string `json:"fillBy"`
}

var (
	reVariableKey   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	rePlaceholder   = regexp.MustCompile(`\{\{([a-z0-9_]+)\}\}`)
	reFieldMarkerCh = strings.NewReplacer(pdfstyle.FieldOpen, "", pdfstyle.FieldClose, "")
)

// contractPlaceholder beschreibt einen eingebauten Platzhalter mit Anzeigename.
type contractPlaceholder struct {
	key, label, value string
}

func builtinPlaceholders(draft ContractDraft, s pdfstyle.Stationery, cust *contractCustomerInfo) []contractPlaceholder {
	var c contractCustomerInfo
	if cust != nil {
		c = *cust
	}
	place := draft.Place
	if place == "" {
		place = s.City
	}
	join := func(parts ...string) string { return strings.Join(nonEmpty(parts...), ", ") }
	providerSigner := draft.ProviderSignerName
	if providerSigner == "" {
		providerSigner = s.ContactName
	}
	return []contractPlaceholder{
		{"kunde", "Kundenname", c.Name},
		{"kundennummer", "Kunden-Nr.", c.Number},
		{"kunde_ansprechpartner", "Ansprechpartner", c.ContactName},
		{"kunde_strasse", "Straße des Kunden", c.Street},
		{"kunde_plz", "PLZ des Kunden", c.PostalCode},
		{"kunde_ort", "Ort des Kunden", c.City},
		{"kunde_land", "Land des Kunden", c.Country},
		{"kunde_adresse", "Kundenadresse", join(c.Street, strings.TrimSpace(c.PostalCode+" "+c.City))},
		{"anbieter", "Unternehmen", s.CompanyName},
		{"anbieter_strasse", "Eigene Straße", s.Street},
		{"anbieter_plz", "Eigene PLZ", s.PostalCode},
		{"anbieter_ort", "Eigener Ort", s.City},
		{"anbieter_adresse", "Eigene Adresse", join(s.Street, strings.TrimSpace(s.PostalCode+" "+s.City))},
		{"anbieter_email", "Eigene E-Mail", s.Email},
		{"anbieter_telefon", "Eigene Telefonnummer", s.Phone},
		{"anbieter_website", "Eigene Website", s.Website},
		{"anbieter_vertreter", "Unterzeichner", providerSigner},
		{"rolle_anbieter", "Rolle Anbieter", draft.ProviderRoleLabel},
		{"rolle_kunde", "Rolle Kunde", draft.CustomerRoleLabel},
		{"datum", "Vertragsdatum", formatGermanDate(draft.ContractDate)},
		{"vertragsbeginn", "Vertragsbeginn", formatGermanDate(draft.EffectiveDate)},
		{"vertragsende", "Vertragsende", formatGermanDate(draft.ValidUntil)},
		{"vertragsnummer", "Vertrags-Nr.", draft.ContractNumber},
		{"ort", "Ort", place},
	}
}

func isBuiltinPlaceholder(key string) bool {
	for _, p := range builtinPlaceholders(ContractDraft{}, pdfstyle.Stationery{}, nil) {
		if p.key == key {
			return true
		}
	}
	return false
}

// interpolateContractText ersetzt Platzhalter wie {{kunde}} oder eigene wie {{preis}}.
// Im Vertragstext (body) werden Werte HTML-maskiert und Signatur-Platzhalter zu Ausfüllfeldern;
// leere Werte erscheinen als „[Bezeichnung]“, damit Lücken sichtbar bleiben.
func interpolateContractText(raw string, draft ContractDraft, s pdfstyle.Stationery, cust *contractCustomerInfo, body bool) string {
	builtins := builtinPlaceholders(draft, s, cust)
	return rePlaceholder.ReplaceAllStringFunc(raw, func(token string) string {
		key := token[2 : len(token)-2]
		value, label, found := "", "", false
		for _, p := range builtins {
			if p.key == key {
				value, label, found = p.value, p.label, true
				if value == "" && !draft.IsTemplate {
					// Ohne Muster bleiben fehlende Stammdaten wie bisher leer.
					return ""
				}
				break
			}
		}
		if !found {
			for _, v := range draft.Variables {
				if v.Key != key {
					continue
				}
				if v.FillBy == "signer" {
					if body {
						return pdfstyle.FieldOpen + key + pdfstyle.FieldClose
					}
					return "[" + v.Label + "]"
				}
				value, label, found = v.Value, v.Label, true
				break
			}
		}
		if !found {
			return token
		}
		if value == "" {
			value = "[" + label + "]"
		}
		if body {
			return html.EscapeString(value)
		}
		return value
	})
}

// contractLayout ist das Ergebnis eines Vertragssatzes: PDF-Seiten und Lage der Felder.
type contractLayout struct {
	sigPage int
	sigYPct float64
	// fields sind die Ausfüllfelder für die unterzeichnende Person.
	fields []SignatureField
}

// contractFieldWidth ist die Breite eines Ausfüllfelds im Vertragstext (mm).
const contractFieldWidth = 45.0

// buildContractPDF setzt den Vertrag. Text 10,5 pt, Zeilenhöhe 5,6 mm: dieselben Maße nutzt
// der Editor im Browser, damit Umbrüche und Seiten übereinstimmen.
func buildContractPDF(s pdfstyle.Stationery, draft ContractDraft, cust *contractCustomerInfo) (*fpdf.Fpdf, contractLayout, error) {
	// fpdf richtet „{nb}“ vor dem Ersetzen aus; die Seitenzahl rechts stünde sonst versetzt.
	// Deshalb zweimal setzen: erst Seiten zählen, dann mit fester Gesamtzahl.
	first, _, err := buildContractPages(s, draft, cust, 0)
	if err != nil {
		return nil, contractLayout{}, err
	}
	return buildContractPages(s, draft, cust, first.PageNo())
}

func buildContractPages(s pdfstyle.Stationery, draft ContractDraft, cust *contractCustomerInfo, total int) (*fpdf.Fpdf, contractLayout, error) {
	stationery := s
	stationery.ShowFoldMarks = draft.ShowFoldMarks
	text := func(raw string) string { return interpolateContractText(raw, draft, stationery, cust, false) }
	layout := contractLayout{sigPage: 1, sigYPct: 76}

	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle(text(draft.Title), true)
	p.SetAuthor(stationery.CompanyName, true)
	pdfstyle.SetupDIN5008(p, stationery)
	// Ohne Zellenabstand beginnt Text exakt am Rand, wie im Editor.
	p.SetCellMargin(0)

	sr, sg, sb := pdfstyle.ParseHexRGB(stationery.SecondaryHex, 17, 24, 39)

	// Fußzeile: wie bei Rechnungen (Briefpapier) oder schlicht mit Vertragsnummer, Datum und Seitenzahl.
	if draft.FooterStyle != "stationery" {
		p.SetFooterFunc(func() {
			p.SetFont(pdfstyle.FontFamily, "", 8)
			p.SetTextColor(100, 116, 139)
			y := 278.0
			var left []string
			if draft.ContractNumber != "" {
				left = append(left, "Vertrag "+draft.ContractNumber)
			}
			if d := formatGermanDate(draft.ContractDate); d != "" {
				left = append(left, d)
			}
			for i, line := range left {
				p.SetXY(pdfstyle.MarginLeft, y+float64(i)*4)
				p.CellFormat(pdfstyle.ContentW/2, 4, line, "", 0, "L", false, 0, "")
			}
			p.SetXY(pdfstyle.MarginLeft+pdfstyle.ContentW/2, y)
			p.CellFormat(pdfstyle.ContentW/2, 4, fmt.Sprintf("Seite %d von %d", p.PageNo(), max(total, p.PageNo())), "", 0, "R", false, 0, "")
		})
	}

	p.AddPage()
	// 36 mm: unterhalb des Logos (maximal bis 34 mm), wie im Editor.
	p.SetXY(pdfstyle.MarginLeft, 36)

	centered := func(value string, style string, size, lineH float64) {
		if strings.TrimSpace(value) == "" {
			return
		}
		p.SetFont(pdfstyle.FontFamily, style, size)
		p.SetTextColor(sr, sg, sb)
		p.SetX(pdfstyle.MarginLeft)
		p.MultiCell(pdfstyle.ContentW, lineH, value, "", "C", false)
	}

	// Titel und Vertragsparteien, zentriert („zwischen … und …“).
	centered(text(draft.Title), "B", 16.5, 8)
	if draft.Subtitle != "" {
		p.Ln(1)
		centered(text(draft.Subtitle), "", 10.5, 5.4)
	}
	p.Ln(6)

	providerLine := strings.Join(nonEmpty(stationery.CompanyName, stationery.Street,
		strings.TrimSpace(stationery.PostalCode+" "+stationery.City)), ", ")
	customerLine := ""
	if cust != nil {
		customerLine = strings.Join(nonEmpty(cust.Name, cust.Street,
			strings.TrimSpace(cust.PostalCode+" "+cust.City)), ", ")
	} else if strings.TrimSpace(draft.PartiesIntro) != "" {
		customerLine = text(draft.PartiesIntro)
	}
	if customerLine == "" {
		customerLine = "______________________________"
	}
	centered("zwischen", "", 10.5, 5.4)
	p.Ln(2.5)
	centered(providerLine, "B", 10.5, 5.4)
	p.Ln(1)
	centered("(nachfolgend „"+draft.ProviderRoleLabel+"“)", "I", 10.5, 5.4)
	p.Ln(3.5)
	centered("und", "", 10.5, 5.4)
	p.Ln(2.5)
	centered(customerLine, "B", 10.5, 5.4)
	p.Ln(1)
	centered("(nachfolgend „"+draft.CustomerRoleLabel+"“)", "I", 10.5, 5.4)
	p.Ln(10)

	// Vertragstext: Blocksatz, Paragrafen („§ 1 …“) zentriert und fett, Ausfüllfelder als Linie.
	counts := map[string]int{}
	labels := map[string]string{}
	for _, v := range draft.Variables {
		labels[v.Key] = v.Label
	}
	pdfstyle.RenderFlowBody(p, stationery, interpolateContractText(draft.Body, draft, stationery, cust, true), 10.5, 5.6, pdfstyle.FlowOptions{
		FieldWidth: contractFieldWidth,
		OnField: func(key string, page int, x, y, w, h float64) {
			counts[key]++
			id := "var-" + key
			if counts[key] > 1 {
				id = fmt.Sprintf("var-%s-%d", key, counts[key])
			}
			layout.fields = append(layout.fields, SignatureField{
				ID: id, Key: key, Type: "text", Label: labels[key], Role: draft.CustomerRoleLabel,
				Page: page, XPct: x / 210 * 100, YPct: y / 297 * 100, WPct: w / 210 * 100, HPct: h / 297 * 100,
				Required: true,
			})
		},
	})

	// Unterschriftenblock: Datum, Platz für die Unterschrift, Linie und Name darunter.
	if draft.ShowSignatureBlock {
		const blockH = 50.0
		if p.GetY()+blockH > pdfstyle.ContentEnd {
			p.AddPage()
			p.SetXY(pdfstyle.MarginLeft, pdfstyle.ContinuationTop)
		} else {
			p.Ln(8)
		}
		if d := formatGermanDate(draft.ContractDate); d != "" {
			dateLine := d
			if draft.Place != "" {
				dateLine = draft.Place + ", " + d
			}
			p.SetFont(pdfstyle.FontFamily, "", 10.5)
			p.SetTextColor(sr, sg, sb)
			p.SetX(pdfstyle.MarginLeft)
			p.CellFormat(pdfstyle.ContentW, 5.6, dateLine, "", 1, "L", false, 0, "")
		}
		layout.sigPage = p.PageNo()
		blockY := p.GetY() + 4
		layout.sigYPct = min((blockY+2)/297.0*100.0, 84)

		colGap := 20.0
		colW := (pdfstyle.ContentW - colGap) / 2.0
		leftX := pdfstyle.MarginLeft
		rightX := pdfstyle.MarginLeft + colW + colGap
		linePosY := blockY + 22.0
		p.SetDrawColor(100, 116, 139)
		p.SetLineWidth(0.3)
		p.Line(leftX, linePosY, leftX+colW, linePosY)
		p.Line(rightX, linePosY, rightX+colW, linePosY)

		// Vermerk über der Linie, sobald elektronisch unterschrieben wurde.
		p.SetFont(pdfstyle.FontFamily, "", 7)
		p.SetTextColor(100, 116, 139)
		for side, x := range map[string]float64{"provider": leftX, "customer": rightX} {
			if stamp := draft.stamps[side]; stamp != "" {
				p.SetXY(x, linePosY-8)
				p.MultiCell(colW, 3.2, stamp, "", "L", false)
			}
		}

		providerSigner := draft.ProviderSignerName
		if providerSigner == "" {
			providerSigner = stationery.ContactName
		}
		if providerSigner == "" {
			providerSigner = stationery.CompanyName
		}
		customerSigner := draft.CustomerSignerName
		if customerSigner == "" && cust != nil {
			customerSigner = cust.ContactName
			if customerSigner == "" {
				customerSigner = cust.Name
			}
		}
		p.SetFont(pdfstyle.FontFamily, "B", 10.5)
		p.SetTextColor(sr, sg, sb)
		p.SetXY(leftX, linePosY+3)
		p.MultiCell(colW, 5.2, text(providerSigner), "", "L", false)
		p.SetXY(rightX, linePosY+3)
		p.MultiCell(colW, 5.2, text(customerSigner), "", "L", false)
	}
	return p, layout, p.Error()
}

func renderContractPDF(s pdfstyle.Stationery, draft ContractDraft, cust *contractCustomerInfo) ([]byte, contractLayout, error) {
	p, layout, err := buildContractPDF(s, draft, cust)
	if err != nil {
		return nil, contractLayout{}, err
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, contractLayout{}, err
	}
	return out.Bytes(), layout, nil
}

func nonEmpty(values ...string) []string {
	out := []string{}
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// contractSignatureFields sind die vom Vertrag erzeugten Felder: Unterschriften beider
// Parteien und die Ausfüllfelder eigener Platzhalter.
func contractSignatureFields(draft ContractDraft, layout contractLayout) []SignatureField {
	var fields []SignatureField
	if draft.ShowSignatureBlock {
		page := max(layout.sigPage, 1)
		fields = append(fields,
			SignatureField{
				ID: "sig-provider", Type: "signature", Label: "Unterschrift " + draft.ProviderRoleLabel,
				Role: draft.ProviderRoleLabel, Page: page, XPct: 12, YPct: layout.sigYPct, WPct: 34, HPct: 6.5, Required: true,
			},
			SignatureField{
				ID: "sig-customer", Type: "signature", Label: "Unterschrift " + draft.CustomerRoleLabel,
				Role: draft.CustomerRoleLabel, Page: page, XPct: 56, YPct: layout.sigYPct, WPct: 34, HPct: 6.5, Required: true,
			},
		)
	}
	return append(fields, layout.fields...)
}

// generatedField erkennt Felder, die der Vertrag selbst erzeugt (und bei jeder Version neu setzt).
func generatedField(f SignatureField) bool {
	return f.ID == "sig-provider" || f.ID == "sig-customer" || strings.HasPrefix(f.ID, "var-")
}

func storeContractFields(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, existing []SignatureField, generated []SignatureField) error {
	fields := []SignatureField{}
	for _, f := range existing {
		if !generatedField(f) {
			fields = append(fields, f)
		}
	}
	fields = append(fields, generated...)
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE documents SET signature_fields = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, raw)
	return err
}

// ComposeDocument erzeugt direkt in Manduo einen geschriebenen Vertrag als versioniertes Arial-PDF-Dokument.
func ComposeDocument(ctx context.Context, tx pgx.Tx, a database.Actor, in ComposeDocumentInput) (Document, error) {
	if err := normalizeContractDraft(&in.ContractDraft); err != nil {
		return Document{}, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = in.Title
	}
	if err := in.DocumentInput.validate(a, "internal"); err != nil {
		return Document{}, err
	}

	if in.IsTemplate {
		// Ein Mustervertrag gehört keinem Kunden und verbraucht keine Vertragsnummer.
		in.CustomerID, in.Signable, in.Visibility, in.ContractNumber = nil, false, "internal", ""
	} else {
		resolvedNum, err := database.ResolveNumber(ctx, tx, a, "contract", in.ContractNumber)
		if err != nil {
			return Document{}, err
		}
		in.ContractNumber = resolvedNum
	}

	var cust *contractCustomerInfo
	if in.CustomerID != nil {
		if err := lockCustomer(ctx, tx, a, *in.CustomerID); err != nil {
			return Document{}, err
		}
		loaded, err := loadContractCustomer(ctx, tx, a.TenantID, *in.CustomerID)
		if err != nil {
			return Document{}, err
		}
		cust = &loaded
	}

	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	pdfBytes, layout, err := renderContractPDF(stationery, in.ContractDraft, cust)
	if err != nil {
		return Document{}, err
	}

	filename := contractFilename(in.Title, in.ContractNumber)
	id, err := insertDocument(ctx, tx, a, "document", in.DocumentInput, filename, pdfBytes)
	if err != nil {
		return Document{}, err
	}

	sourceJSON, err := json.Marshal(in.ContractDraft)
	if err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET source_data = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, sourceJSON); err != nil {
		return Document{}, err
	}

	if in.Signable {
		if err := storeContractFields(ctx, tx, a, id, nil, contractSignatureFields(in.ContractDraft, layout)); err != nil {
			return Document{}, err
		}
	}

	if err := database.Audit(ctx, tx, a, "document.composed", "document", id); err != nil {
		return Document{}, err
	}
	return GetDocument(ctx, tx, a, id)
}

// UpdateComposedDocument speichert Änderungen an einem in Manduo geschriebenen Vertrag als neue PDF-Version.
func UpdateComposedDocument(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ComposeDocumentInput) (Document, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return Document{}, err
	}
	if d.ArchivedAt != nil {
		return Document{}, ErrArchived
	}
	if err := normalizeContractDraft(&in.ContractDraft); err != nil {
		return Document{}, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = in.Title
	}
	if err := in.DocumentInput.validate(a, d.Visibility); err != nil {
		return Document{}, err
	}
	if in.Retention < d.Retention {
		return Document{}, customers.ValidationError{"retention": "Die Aufbewahrung kann nur verlängert werden."}
	}
	if in.IsTemplate {
		in.CustomerID, in.Signable, in.Visibility = nil, false, "internal"
	}

	var cust *contractCustomerInfo
	if in.CustomerID != nil {
		if d.CustomerID == nil || *in.CustomerID != *d.CustomerID {
			if err := lockCustomer(ctx, tx, a, *in.CustomerID); err != nil {
				return Document{}, err
			}
		}
		loaded, err := loadContractCustomer(ctx, tx, a.TenantID, *in.CustomerID)
		if err != nil {
			return Document{}, err
		}
		cust = &loaded
	}
	if in.Folder != "" {
		if err := ensureFolderPath(ctx, tx, a.TenantID, in.Folder); err != nil {
			return Document{}, err
		}
	}

	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	pdfBytes, layout, err := renderContractPDF(stationery, in.ContractDraft, cust)
	if err != nil {
		return Document{}, err
	}

	sourceJSON, err := json.Marshal(in.ContractDraft)
	if err != nil {
		return Document{}, err
	}
	_, err = tx.Exec(ctx, `
UPDATE documents
SET customer_id = $3, name = $4, folder = $5, visibility = $6, retention = $7, project_id = $8, signable = $9, source_data = $10
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.CustomerID, in.Name, in.Folder, in.Visibility, in.Retention, in.ProjectID, in.Signable, sourceJSON)
	if err != nil {
		return Document{}, refError(err)
	}

	filename := contractFilename(in.Title, in.ContractNumber)
	if err := addVersion(ctx, tx, a, in.CustomerID, id, filename, pdfBytes); err != nil {
		return Document{}, err
	}

	// Vom Vertrag erzeugte Felder folgen jeder neuen Version; selbst platzierte bleiben.
	var generated []SignatureField
	if in.Signable {
		generated = contractSignatureFields(in.ContractDraft, layout)
	}
	if err := storeContractFields(ctx, tx, a, id, d.SignatureFields, generated); err != nil {
		return Document{}, err
	}

	if err := database.Audit(ctx, tx, a, "document.recomposed", "document", id); err != nil {
		return Document{}, err
	}
	return GetDocument(ctx, tx, a, id)
}

// ContractFromTemplateInput erzeugt aus einem Mustervertrag einen Vertrag für einen Kunden.
type ContractFromTemplateInput struct {
	CustomerID     uuid.UUID         `json:"customerId"`
	Name           string            `json:"name"`
	Folder         string            `json:"folder"`
	ContractNumber string            `json:"contractNumber"`
	ContractDate   string            `json:"contractDate"`
	EffectiveDate  string            `json:"effectiveDate"`
	ValidUntil     string            `json:"validUntil"`
	Values         map[string]string `json:"values"`
}

// CreateContractFromTemplate füllt die vor dem Versand festzulegenden Platzhalter eines
// Mustervertrags und speichert das Ergebnis als signierbaren Vertrag des Kunden. Platzhalter
// für die unterzeichnende Person bleiben Ausfüllfelder.
func CreateContractFromTemplate(ctx context.Context, tx pgx.Tx, a database.Actor, templateID uuid.UUID, in ContractFromTemplateInput) (Document, error) {
	tpl, err := GetDocument(ctx, tx, a, templateID)
	if err != nil {
		return Document{}, err
	}
	if tpl.SourceData == nil || !tpl.SourceData.IsTemplate {
		return Document{}, customers.ValidationError{"template": "Das Dokument ist kein Mustervertrag."}
	}
	v := customers.ValidationError{}
	if in.CustomerID == uuid.Nil {
		v["customerId"] = "Bitte einen Kunden wählen."
	}
	draft := *tpl.SourceData
	draft.IsTemplate = false
	draft.ContractNumber = strings.TrimSpace(in.ContractNumber)
	if in.ContractDate != "" {
		draft.ContractDate = in.ContractDate
	} else {
		draft.ContractDate = time.Now().Format("2006-01-02")
	}
	draft.EffectiveDate = in.EffectiveDate
	draft.ValidUntil = in.ValidUntil
	draft.CustomerSignerName = ""
	draft.PartiesIntro = ""
	draft.Variables = append([]ContractVariable(nil), tpl.SourceData.Variables...)
	for i := range draft.Variables {
		vr := &draft.Variables[i]
		if vr.FillBy == "signer" {
			continue
		}
		if value, ok := in.Values[vr.Key]; ok {
			vr.Value = strings.TrimSpace(value)
		}
		if vr.Value == "" {
			v["values."+vr.Key] = "Bitte „" + vr.Label + "“ ausfüllen."
		}
	}
	if len(v) > 0 {
		return Document{}, v
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = draft.Title
	}
	folder := strings.TrimSpace(in.Folder)
	if folder == "" {
		folder = tpl.Folder
	}
	customerID := in.CustomerID
	doc, err := ComposeDocument(ctx, tx, a, ComposeDocumentInput{
		DocumentInput: DocumentInput{
			CustomerID: &customerID,
			Name:       name,
			Folder:     folder,
			Visibility: "internal",
			Retention:  tpl.Retention,
			Signable:   true,
		},
		ContractDraft: draft,
	})
	if err != nil {
		return Document{}, err
	}
	if err := database.Audit(ctx, tx, a, "document.created_from_template", "document", doc.ID); err != nil {
		return Document{}, err
	}
	return doc, nil
}

// signedContractPDF setzt einen in Manduo geschriebenen Vertrag mit den beim Signieren
// eingetragenen Werten und Unterschriftsvermerken neu. ok ist false, wenn das Dokument kein
// geschriebener Vertrag ist oder die signierte Version nicht der Vertragsfassung entspricht.
func signedContractPDF(ctx context.Context, tx pgx.Tx, a database.Actor, documentID uuid.UUID, version int, signers []ProviderSigner) (*fpdf.Fpdf, bool, error) {
	// Direkt gelesen: Im Portal blendet GetDocument die Vertragsquelle aus.
	var (
		raw        []byte
		customerID *uuid.UUID
		latest     int
	)
	err := tx.QueryRow(ctx, `
SELECT d.source_data, d.customer_id,
       (SELECT coalesce(max(v.version), 0) FROM document_versions v WHERE v.tenant_id = d.tenant_id AND v.document_id = d.id)
FROM documents d WHERE d.tenant_id = $1 AND d.id = $2`, a.TenantID, documentID).Scan(&raw, &customerID, &latest)
	if err != nil {
		return nil, false, err
	}
	var draft ContractDraft
	if len(raw) == 0 || json.Unmarshal(raw, &draft) != nil || draft.Title == "" || latest != version {
		return nil, false, nil
	}
	values := map[string]string{}
	stamps := map[string]string{}
	for _, s := range signers {
		for k, v := range s.FieldValues {
			values[k] = v
		}
		if s.SignedAt == nil {
			continue
		}
		side := "customer"
		if strings.EqualFold(strings.TrimSpace(s.Role), draft.ProviderRoleLabel) {
			side = "provider"
		}
		stamp := "Elektronisch signiert von " + s.Name + "\n" +
			s.SignedAt.In(berlin()).Format("02.01.2006 15:04") + " Uhr"
		if len(s.SignatureHash) >= 12 {
			stamp += " · Siegel " + s.SignatureHash[:12]
		}
		stamps[side] = stamp
	}
	draft.Variables = append([]ContractVariable(nil), draft.Variables...)
	for i := range draft.Variables {
		if draft.Variables[i].FillBy == "signer" {
			draft.Variables[i].FillBy = "sender"
			draft.Variables[i].Value = values[draft.Variables[i].Key]
		}
	}
	draft.stamps = stamps
	var cust *contractCustomerInfo
	if customerID != nil {
		loaded, err := loadContractCustomer(ctx, tx, a.TenantID, *customerID)
		if err != nil {
			return nil, false, err
		}
		cust = &loaded
	}
	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	p, _, err := buildContractPDF(stationery, draft, cust)
	if err != nil {
		return nil, false, err
	}
	return p, true, nil
}

func berlin() *time.Location {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return loc
	}
	return time.UTC
}
