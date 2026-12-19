package billing

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ReceiptScanResult enthält automatisch aus XML (XRechnung/ZUGFeRD), PDF oder Bild (OCR) erkannte Belegdaten.
type ReceiptScanResult struct {
	Source      string `json:"source"` // xml | zugferd | mistral | pdf_text | ocr | filename
	Title       string `json:"title"`
	Vendor      string `json:"vendor"`
	Reference   string `json:"reference"`
	ExpenseDate string `json:"expenseDate"`
	DueDate     string `json:"dueDate"`
	NetCents    int64  `json:"netCents"`
	TaxRate     int64  `json:"taxRate"`
	TaxCents    int64  `json:"taxCents"`
	GrossCents  int64  `json:"grossCents"`
	Category    string `json:"category"`
	IBAN        string `json:"iban,omitempty"`
	Confidence  string `json:"confidence"` // high | medium | low
	RawPreview  string `json:"rawPreview,omitempty"`
	// Warning erklärt, warum eine bevorzugte Erkennung (z. B. Mistral) nicht genutzt wurde.
	Warning string `json:"warning,omitempty"`
	// DocumentKind: invoice, dunning (Mahnung/Zahlungserinnerung), credit_note oder receipt.
	DocumentKind string `json:"documentKind,omitempty"`
	// PaymentTermDays: Zahlungsziel in Tagen („zahlbar innerhalb von 14 Tagen“); DueDate wird
	// daraus berechnet, wenn kein Datum genannt ist.
	PaymentTermDays int `json:"paymentTermDays,omitempty"`
	// DiscountRate: Skonto in Basispunkten (200 = 2 %), DiscountUntil der letzte Tag dafür.
	DiscountRate  int64  `json:"discountRate,omitempty"`
	DiscountUntil string `json:"discountUntil,omitempty"`
	// Bei Mahnungen: gemahnte Rechnungsnummer, Mahnstufe und Mahngebühren.
	DunnedReference string `json:"dunnedReference,omitempty"`
	DunningLevel    int    `json:"dunningLevel,omitempty"`
	DunningFeeCents int64  `json:"dunningFeeCents,omitempty"`
}

// completeTerms ergänzt aus Frist-Angaben in Tagen die Daten: Fälligkeit und Skontofrist zählen
// ab dem Belegdatum.
func completeTerms(res *ReceiptScanResult, discountDays int) {
	base, err := time.Parse(time.DateOnly, res.ExpenseDate)
	if err != nil {
		return
	}
	if res.DueDate == "" && res.PaymentTermDays > 0 && res.PaymentTermDays <= 365 {
		res.DueDate = base.AddDate(0, 0, res.PaymentTermDays).Format(time.DateOnly)
	}
	if res.DiscountRate > 0 && res.DiscountUntil == "" && discountDays > 0 && discountDays <= 365 {
		res.DiscountUntil = base.AddDate(0, 0, discountDays).Format(time.DateOnly)
	}
	if res.DiscountRate <= 0 || res.DiscountRate > 2000 {
		res.DiscountRate, res.DiscountUntil = 0, ""
	}
}

// ScanReceipt analysiert hochgeladene Belege (.xml, .pdf, .png, .jpg, .jpeg) und extrahiert
// Belegnummer, Datum, Fälligkeit, Lieferant, Beträge, Steuersatz und Kategorie.
func ScanReceipt(ctx context.Context, filename, mimeType string, data []byte) ReceiptScanResult {
	lowerName := strings.ToLower(strings.TrimSpace(filename))
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))

	// 1) Direktes XML (XRechnung UBL oder ZUGFeRD/Factur-X CII).
	if strings.HasSuffix(lowerName, ".xml") || strings.Contains(lowerMime, "xml") || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		if res, ok := parseInvoiceXML(data, "xml"); ok {
			return res
		}
	}

	// 2) PDF: Zuerst eingebettetes ZUGFeRD/Factur-X-XML suchen, danach Text-Layer auslesen.
	if strings.HasSuffix(lowerName, ".pdf") || strings.Contains(lowerMime, "pdf") || bytes.HasPrefix(data, []byte("%PDF-")) {
		if embeddedXML := extractEmbeddedXMLFromPDF(data); len(embeddedXML) > 0 {
			if res, ok := parseInvoiceXML(embeddedXML, "zugferd"); ok {
				return res
			}
		}
		if text := extractTextFromPDF(data); strings.TrimSpace(text) != "" {
			res := parseFreeTextReceipt(text, filename, "pdf_text")
			if res.GrossCents > 0 || res.Reference != "" || res.ExpenseDate != "" {
				return res
			}
		}
	}

	// 3) Bilder (PNG, JPEG, WebP) über lokales Tesseract-OCR (falls verfügbar).
	if strings.HasPrefix(lowerMime, "image/") || strings.HasSuffix(lowerName, ".png") || strings.HasSuffix(lowerName, ".jpg") || strings.HasSuffix(lowerName, ".jpeg") || strings.HasSuffix(lowerName, ".webp") {
		if ocrText := runTesseractOCR(ctx, lowerName, data); strings.TrimSpace(ocrText) != "" {
			return parseFreeTextReceipt(ocrText, filename, "ocr")
		}
	}

	// 4) Fallback aus Dateiname (immer sauber, kein Fehler).
	return parseFreeTextReceipt(filename, filename, "filename")
}

// scanStructured liest XRechnung oder eingebettetes ZUGFeRD/Factur-X exakt aus; diese Daten
// sind genauer als jede Texterkennung.
func scanStructured(filename, mimeType string, data []byte) (ReceiptScanResult, bool) {
	lowerName := strings.ToLower(strings.TrimSpace(filename))
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
	if strings.HasSuffix(lowerName, ".xml") || strings.Contains(lowerMime, "xml") || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		if res, ok := parseInvoiceXML(data, "xml"); ok {
			return res, true
		}
	}
	if strings.HasSuffix(lowerName, ".pdf") || strings.Contains(lowerMime, "pdf") || bytes.HasPrefix(data, []byte("%PDF-")) {
		if embeddedXML := extractEmbeddedXMLFromPDF(data); len(embeddedXML) > 0 {
			if res, ok := parseInvoiceXML(embeddedXML, "zugferd"); ok {
				return res, true
			}
		}
	}
	return ReceiptScanResult{}, false
}

// parseInvoiceXML liest UBL 2.1 (XRechnung) und UN/CEFACT CII (ZUGFeRD/Factur-X) Belege mit hoher Präzision.
func parseInvoiceXML(data []byte, source string) (ReceiptScanResult, bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var (
		stack      []string
		res        = ReceiptScanResult{Source: source, TaxRate: 1900, Confidence: "high"}
		inSeller   bool
		inPayee    bool
		inHeader   bool
		inSummary  bool
		inDueDate  bool
		inIssue    bool
		taxPctSeen bool
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			stack = append(stack, name)
			switch name {
			case "accountingsupplierparty", "sellertradeparty":
				inSeller = true
			case "payeeparty":
				inPayee = true
			case "exchangeddocument", "invoice", "creditnote":
				inHeader = true
			case "legalmonetarytotal", "specifiedtradesettlementheadersummary", "specifiedtradesettlementheadermonetarysummation":
				inSummary = true
			case "duedatedatetime", "duedate":
				inDueDate = true
			case "issuedatetime", "issuedate":
				inIssue = true
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			switch name {
			case "accountingsupplierparty", "sellertradeparty":
				inSeller = false
			case "payeeparty":
				inPayee = false
			case "legalmonetarytotal", "specifiedtradesettlementheadersummary", "specifiedtradesettlementheadermonetarysummation":
				inSummary = false
			case "duedatedatetime", "duedate":
				inDueDate = false
			case "issuedatetime", "issuedate":
				inIssue = false
			}
		case xml.CharData:
			val := strings.TrimSpace(string(t))
			if val == "" || len(stack) == 0 {
				continue
			}
			cur := stack[len(stack)-1]
			parent := ""
			if len(stack) >= 2 {
				parent = stack[len(stack)-2]
			}
			switch cur {
			case "id":
				if res.Reference == "" && (parent == "invoice" || parent == "creditnote" || parent == "exchangeddocument") && inHeader {
					res.Reference = val
				}
			case "name", "registrationname":
				if inSeller && res.Vendor == "" && !inPayee {
					res.Vendor = val
				}
			case "issuedate":
				if res.ExpenseDate == "" {
					res.ExpenseDate = normalizeXMLDate(val)
				}
			case "duedate":
				if res.DueDate == "" {
					res.DueDate = normalizeXMLDate(val)
				}
			case "datetimestring":
				d := normalizeXMLDate(val)
				if inIssue && res.ExpenseDate == "" {
					res.ExpenseDate = d
				}
				if inDueDate && res.DueDate == "" {
					res.DueDate = d
				}
			case "taxexclusiveamount", "taxbasistotalamount", "linetotalamount":
				if inSummary && res.NetCents == 0 {
					if c, ok := parseEuroCents(val); ok {
						res.NetCents = c
					}
				}
			case "taxinclusiveamount", "grandtotalamount", "payableamount", "duepayableamount":
				if inSummary && res.GrossCents == 0 {
					if c, ok := parseEuroCents(val); ok {
						res.GrossCents = c
					}
				}
			case "taxamount", "taxtotalamount":
				if res.TaxCents == 0 {
					if c, ok := parseEuroCents(val); ok {
						res.TaxCents = c
					}
				}
			case "percent", "rateapplicablepercent":
				if !taxPctSeen {
					if f, err := strconv.ParseFloat(strings.ReplaceAll(val, ",", "."), 64); err == nil {
						pct := int64(f*100 + 0.5)
						if pct == 0 || pct == 700 || pct == 1900 {
							res.TaxRate = pct
							taxPctSeen = true
						}
					}
				}
			case "ibanid":
				if res.IBAN == "" {
					res.IBAN = val
				}
			}
		}
	}

	if res.GrossCents == 0 && res.NetCents == 0 && res.Reference == "" && res.Vendor == "" {
		return ReceiptScanResult{}, false
	}
	if res.NetCents == 0 && res.GrossCents > 0 {
		if res.TaxCents > 0 && res.GrossCents >= res.TaxCents {
			res.NetCents = res.GrossCents - res.TaxCents
		} else {
			res.NetCents = (res.GrossCents*10000 + (10000+res.TaxRate)/2) / (10000 + res.TaxRate)
			res.TaxCents = res.GrossCents - res.NetCents
		}
	} else if res.GrossCents == 0 && res.NetCents > 0 {
		res.TaxCents = taxOn(res.NetCents, res.TaxRate)
		res.GrossCents = res.NetCents + res.TaxCents
	} else if res.TaxCents == 0 && res.GrossCents >= res.NetCents {
		res.TaxCents = res.GrossCents - res.NetCents
	}
	if !taxPctSeen && res.NetCents > 0 {
		ratio := (res.TaxCents * 10000) / res.NetCents
		switch {
		case ratio >= 1500:
			res.TaxRate = 1900
		case ratio >= 400:
			res.TaxRate = 700
		default:
			res.TaxRate = 0
		}
	}
	res.Category = guessExpenseCategory(res.Vendor + " " + res.Reference)
	if res.Vendor != "" {
		res.Title = res.Vendor
		if res.Reference != "" {
			res.Title += " · " + res.Reference
		}
	} else if res.Reference != "" {
		res.Title = "Beleg " + res.Reference
	}
	// XRechnung kodiert Skonto in den Zahlungsbedingungen als „#SKONTO#TAGE=10#PROZENT=2.00#“.
	discountDays := 0
	if m := reXRechnungSkonto.FindSubmatch(data); m != nil {
		discountDays, _ = strconv.Atoi(string(m[1]))
		res.DiscountRate = percentToBasisPoints(string(m[2]))
	}
	completeTerms(&res, discountDays)
	return res, true
}

var reXRechnungSkonto = regexp.MustCompile(`#SKONTO#TAGE=(\d{1,3})#PROZENT=(\d{1,2}(?:\.\d{1,2})?)#`)

func normalizeXMLDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		return raw[:10]
	}
	if len(raw) == 8 {
		if _, err := time.Parse("20060102", raw); err == nil {
			return raw[0:4] + "-" + raw[4:6] + "-" + raw[6:8]
		}
	}
	return ""
}

func extractEmbeddedXMLFromPDF(data []byte) []byte {
	// Direkt unkomprimiertes eingebettetes XML suchen.
	for _, marker := range []string{"<rsm:CrossIndustryInvoice", "<CrossIndustryInvoice", "<ubl:Invoice", "<Invoice "} {
		if idx := bytes.Index(data, []byte(marker)); idx >= 0 {
			endMarkers := []string{"</rsm:CrossIndustryInvoice>", "</CrossIndustryInvoice>", "</ubl:Invoice>", "</Invoice>"}
			for _, em := range endMarkers {
				if eIdx := bytes.Index(data[idx:], []byte(em)); eIdx >= 0 {
					return data[idx : idx+eIdx+len(em)]
				}
			}
		}
	}
	// Komprimierte FlateDecode-Streams im PDF nach eingebettetem XML durchsuchen.
	for _, stream := range extractFlateStreams(data) {
		for _, marker := range []string{"<rsm:CrossIndustryInvoice", "<CrossIndustryInvoice", "<ubl:Invoice", "<Invoice "} {
			if bytes.Contains(stream, []byte(marker)) {
				return stream
			}
		}
	}
	return nil
}

func extractFlateStreams(data []byte) [][]byte {
	var out [][]byte
	pos := 0
	for len(out) < 40 {
		sIdx := bytes.Index(data[pos:], []byte("stream"))
		if sIdx < 0 {
			break
		}
		start := pos + sIdx + len("stream")
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		eIdx := bytes.Index(data[start:], []byte("endstream"))
		if eIdx < 0 {
			break
		}
		rawStream := bytes.TrimSpace(data[start : start+eIdx])
		pos = start + eIdx + len("endstream")
		if len(rawStream) < 8 || len(rawStream) > 4<<20 {
			continue
		}
		zr, err := zlib.NewReader(bytes.NewReader(rawStream))
		if err != nil {
			continue
		}
		decoded, err := io.ReadAll(io.LimitReader(zr, 2<<20))
		_ = zr.Close()
		if err == nil && len(decoded) > 0 {
			out = append(out, decoded)
		}
	}
	return out
}

var pdfParenTextRe = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)`)

func extractTextFromPDF(data []byte) string {
	var b strings.Builder
	streams := extractFlateStreams(data)
	streams = append(streams, data)
	for _, st := range streams {
		matches := pdfParenTextRe.FindAllSubmatch(st, 600)
		for _, m := range matches {
			txt := string(m[1])
			txt = strings.ReplaceAll(txt, `\(`, "(")
			txt = strings.ReplaceAll(txt, `\)`, ")")
			txt = strings.ReplaceAll(txt, `\\`, `\`)
			txt = strings.TrimSpace(txt)
			if len(txt) > 0 && isMostlyPrintable(txt) {
				b.WriteString(txt)
				b.WriteByte(' ')
			}
		}
		if b.Len() > 16000 {
			break
		}
	}
	return b.String()
}

func isMostlyPrintable(s string) bool {
	good := 0
	total := 0
	for _, r := range s {
		total++
		if r >= 32 && r != 127 {
			good++
		}
	}
	return total > 0 && good*10 >= total*8
}

func runTesseractOCR(ctx context.Context, lowerName string, data []byte) string {
	bin, err := exec.LookPath("tesseract")
	if err != nil || bin == "" {
		return ""
	}
	ext := filepath.Ext(lowerName)
	if ext == "" {
		ext = ".png"
	}
	tmp, err := os.CreateTemp("", "manduo-receipt-*"+ext)
	if err != nil {
		return ""
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return ""
	}
	_ = tmp.Close()

	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Zuerst Deutsch+Englisch probieren, bei fehlendem deu-Sprachpaket Fallback auf Englisch.
	for _, lang := range []string{"deu+eng", "eng"} {
		cmd := exec.CommandContext(runCtx, bin, tmpPath, "stdout", "-l", lang, "--psm", "6")
		out, err := cmd.Output()
		if err == nil && len(bytes.TrimSpace(out)) > 0 {
			return string(out)
		}
	}
	return ""
}

var (
	reRefNum     = regexp.MustCompile(`(?i)(?:rechnungs?(?:-?nr\.?|nummer)|beleg(?:-?nr\.?|nummer)|invoice\s*(?:no\.?|number|#))\s*[:#]?\s*([A-Z0-9][A-Z0-9\-/._]{2,32})`)
	reGermanDate = regexp.MustCompile(`\b(\d{2})\.(\d{2})\.(20\d{2})\b`)
	reISODate    = regexp.MustCompile(`\b(20\d{2})-(\d{2})-(\d{2})\b`)
	reDueContext = regexp.MustCompile(`(?i)(?:f[äa]llig(?:\s+am|\s+bis)?|zahlungsziel|due\s*date|sp[äa]testens|(?:zahlen|überweisen|begleichen)\s+sie[^0-9]{0,30}\bbis(?:\s+zum)?)[^0-9]{0,20}(\d{2}\.\d{2}\.20\d{2}|20\d{2}-\d{2}-\d{2})`)
	reGrossLine  = regexp.MustCompile(`(?i)(?:gesamtbetrag(?:\s+brutto)?|endbetrag|rechnungsbetrag|zu\s+zahlen|total(?:\s+amount)?|brutto)[^0-9]{0,24}(\d{1,3}(?:[.,]\d{3})*[.,]\d{2})`)
	reNetLine    = regexp.MustCompile(`(?i)(?:gesamtbetrag\s+netto|nettobetrag|zwischensumme|subtotal|netto)[^0-9]{0,24}(\d{1,3}(?:[.,]\d{3})*[.,]\d{2})`)
	reAnyAmount  = regexp.MustCompile(`(\d{1,3}(?:\.\d{3})*,\d{2})\s*(?:€|EUR)?`)
	reIBAN       = regexp.MustCompile(`\b([A-Z]{2}\d{2}(?:\s?[A-Z0-9]{4}){3,7})\b`)

	// Skonto: „2 % Skonto bei Zahlung innerhalb von 10 Tagen“ bzw. „bis 12.12.2026“ oder
	// „innerhalb von 10 Tagen 2 % Skonto“.
	reSkontoRateFirst = regexp.MustCompile(`(?i)(\d{1,2}(?:[.,]\d{1,2})?)\s*%\s*skonto[^0-9%]{0,40}(?:(\d{1,3})\s*tag|(\d{2}\.\d{2}\.20\d{2}))`)
	reSkontoDaysFirst = regexp.MustCompile(`(?i)(?:innerhalb|binnen)\s+(?:von\s+)?(\d{1,3})\s*tag\w*[^0-9%]{0,20}(\d{1,2}(?:[.,]\d{1,2})?)\s*%\s*skonto`)
	// Zahlungsziel in Tagen: „zahlbar innerhalb von 14 Tagen“, „30 Tage netto“, „Zahlungsziel: 14 Tage“.
	reTermDays = regexp.MustCompile(`(?i)(?:(?:zahlbar\s+)?(?:innerhalb|binnen)\s+(?:von\s+)?(\d{1,3})\s*tag|(\d{1,3})\s*tage\s+netto|zahlungsziel[:\s]+(\d{1,3})\s*tag|within\s+(\d{1,3})\s*days)`)
	// Mahnungen.
	// Eindeutige Begriffe überall („Zahlungserinnerung“, „2. Mahnung“); das bloße Wort „Mahnung“
	// nur am Zeilenanfang, damit Hinweise wie „bei Zahlungsverzug erfolgt eine Mahnung“ eine
	// Rechnung nicht zur Mahnung machen. Die PDF-Texterkennung trennt Textstücke nur mit Leerzeichen.
	reDunning      = regexp.MustCompile(`(?im)(?:\b(zahlungserinnerung|letzte[ \t]+mahnung|payment[ \t]+reminder)\b|\b(\d)\.[ \t]*mahnung\b|^[ \t]*(?:betreff:?[ \t]*)?mahnung\b)`)
	reDunningFee   = regexp.MustCompile(`(?i)mahngeb[üu]hr(?:en)?[^0-9]{0,24}(\d{1,3}(?:[.,]\d{3})*[.,]\d{2})`)
	reDunnedInvRef = regexp.MustCompile(`(?i)(?:unsere[rn]?\s+)?rechnung(?:s-?nr\.?|snummer|\s+nr\.?)?\s*[:#]?\s*([A-Z0-9][A-Z0-9\-/._]{2,32})\s+vom`)
)

// parseTermsText liest Zahlungsziel, Skonto und Mahnungsangaben aus Freitext. Zurück kommt die
// Skontofrist in Tagen (0, wenn ein Datum genannt war oder nichts gefunden wurde).
func parseTermsText(text string, res *ReceiptScanResult) int {
	discountDays := 0
	rest := text
	if m := reSkontoRateFirst.FindStringSubmatchIndex(text); m != nil {
		res.DiscountRate = percentToBasisPoints(text[m[2]:m[3]])
		if m[4] >= 0 {
			discountDays, _ = strconv.Atoi(text[m[4]:m[5]])
		} else if m[6] >= 0 {
			res.DiscountUntil = parseAnyDateString(text[m[6]:m[7]])
		}
		rest = text[:m[0]] + " " + text[m[1]:]
	} else if m := reSkontoDaysFirst.FindStringSubmatchIndex(text); m != nil {
		discountDays, _ = strconv.Atoi(text[m[2]:m[3]])
		res.DiscountRate = percentToBasisPoints(text[m[4]:m[5]])
		rest = text[:m[0]] + " " + text[m[1]:]
	}
	if m := reTermDays.FindStringSubmatch(rest); m != nil {
		for _, g := range m[1:] {
			if n, err := strconv.Atoi(g); err == nil && n > 0 {
				res.PaymentTermDays = n
				break
			}
		}
	}
	if m := reDunning.FindStringSubmatch(text); m != nil {
		res.DocumentKind = "dunning"
		res.DunningLevel = 1
		if m[2] != "" {
			res.DunningLevel, _ = strconv.Atoi(m[2])
		} else if strings.HasPrefix(strings.ToLower(m[1]), "letzte") {
			res.DunningLevel = 3
		}
		if fm := reDunningFee.FindStringSubmatch(text); len(fm) > 1 {
			if c, ok := parseEuroCents(fm[1]); ok {
				res.DunningFeeCents = c
			}
		}
		if rm := reDunnedInvRef.FindStringSubmatch(text); len(rm) > 1 {
			res.DunnedReference = strings.TrimSpace(rm[1])
		} else {
			res.DunnedReference = res.Reference
		}
	}
	return discountDays
}

// percentToBasisPoints wandelt „2“, „2,5“ oder „2.5“ in Basispunkte (200, 250).
func percentToBasisPoints(raw string) int64 {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(raw), ",", "."), 64)
	if err != nil || f <= 0 || f > 20 {
		return 0
	}
	return int64(f*100 + 0.5)
}

func parseFreeTextReceipt(text, filename, source string) ReceiptScanResult {
	res := ReceiptScanResult{
		Source:     source,
		TaxRate:    1900,
		Confidence: "low",
	}
	clean := strings.TrimSpace(text)
	if len(clean) > 400 {
		res.RawPreview = clean[:400]
	} else {
		res.RawPreview = clean
	}

	if m := reRefNum.FindStringSubmatch(clean); len(m) > 1 {
		res.Reference = strings.TrimSpace(m[1])
	}
	if m := reDueContext.FindStringSubmatch(clean); len(m) > 1 {
		res.DueDate = parseAnyDateString(m[1])
	}
	discountDays := parseTermsText(clean, &res)
	if m := reGermanDate.FindStringSubmatch(clean); len(m) == 4 {
		res.ExpenseDate = m[3] + "-" + m[2] + "-" + m[1]
	} else if m := reISODate.FindStringSubmatch(clean); len(m) == 4 {
		res.ExpenseDate = m[1] + "-" + m[2] + "-" + m[3]
	}
	if m := reIBAN.FindStringSubmatch(clean); len(m) > 1 {
		res.IBAN = strings.TrimSpace(m[1])
	}

	// Steuersatz-Hinweis im Text erkennen.
	lower := strings.ToLower(clean)
	switch {
	case strings.Contains(lower, "§ 19") || strings.Contains(lower, "§19") || strings.Contains(lower, "kleinunternehmer") || strings.Contains(lower, "0 %") || strings.Contains(lower, "0%"):
		if !strings.Contains(lower, "19 %") && !strings.Contains(lower, "19%") && !strings.Contains(lower, "7 %") && !strings.Contains(lower, "7%") {
			res.TaxRate = 0
		}
	case (strings.Contains(lower, "7 %") || strings.Contains(lower, "7%")) && !strings.Contains(lower, "19 %") && !strings.Contains(lower, "19%"):
		res.TaxRate = 700
	}

	if m := reGrossLine.FindStringSubmatch(clean); len(m) > 1 {
		if c, ok := parseEuroCents(m[1]); ok {
			res.GrossCents = c
		}
	}
	if m := reNetLine.FindStringSubmatch(clean); len(m) > 1 {
		if c, ok := parseEuroCents(m[1]); ok {
			res.NetCents = c
		}
	}
	if res.GrossCents == 0 && res.NetCents == 0 {
		var maxAmt int64
		for _, m := range reAnyAmount.FindAllStringSubmatch(clean, 30) {
			if c, ok := parseEuroCents(m[1]); ok && c > maxAmt && c < 100_000_000 {
				maxAmt = c
			}
		}
		res.GrossCents = maxAmt
	}

	if res.NetCents == 0 && res.GrossCents > 0 {
		res.NetCents = (res.GrossCents*10000 + (10000+res.TaxRate)/2) / (10000 + res.TaxRate)
		res.TaxCents = res.GrossCents - res.NetCents
	} else if res.GrossCents == 0 && res.NetCents > 0 {
		res.TaxCents = taxOn(res.NetCents, res.TaxRate)
		res.GrossCents = res.NetCents + res.TaxCents
	} else if res.GrossCents >= res.NetCents {
		res.TaxCents = res.GrossCents - res.NetCents
	}

	// Lieferantenname aus ersten aussagekräftigen Zeilen erraten.
	for _, line := range strings.Split(clean, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 3 || len(line) > 80 {
			continue
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "rechnung") || strings.HasPrefix(low, "datum") || strings.HasPrefix(low, "seite") {
			continue
		}
		res.Vendor = line
		break
	}
	if res.Vendor == "" {
		base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		res.Vendor = strings.ReplaceAll(strings.ReplaceAll(base, "_", " "), "-", " ")
	}
	res.Category = guessExpenseCategory(clean + " " + filename)
	res.Title = res.Vendor
	if res.Reference != "" && !strings.Contains(res.Title, res.Reference) {
		res.Title = strings.TrimSpace(res.Vendor + " · " + res.Reference)
	}
	if res.GrossCents > 0 && (res.Reference != "" || res.ExpenseDate != "") {
		res.Confidence = "medium"
	}
	completeTerms(&res, discountDays)
	return res
}

func parseAnyDateString(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		return s
	}
	if len(s) == 10 && s[2] == '.' && s[5] == '.' {
		return s[6:10] + "-" + s[3:5] + "-" + s[0:2]
	}
	return ""
}

func parseEuroCents(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "€", "")
	s = strings.ReplaceAll(s, "EUR", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	// Deutsches Format (1.234,56) vs englisches Format (1,234.56) erkennen.
	lastComma := strings.LastIndexByte(s, ',')
	lastDot := strings.LastIndexByte(s, '.')
	if lastComma > lastDot {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int64(f*100 + 0.5), true
}

func guessExpenseCategory(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "hetzner") || strings.Contains(low, "cloudflare") || strings.Contains(low, "aws") || strings.Contains(low, "hosting") || strings.Contains(low, "server") || strings.Contains(low, "domain"):
		return "Hosting & Cloud"
	case strings.Contains(low, "microsoft") || strings.Contains(low, "adobe") || strings.Contains(low, "github") || strings.Contains(low, "apple") || strings.Contains(low, "google") || strings.Contains(low, "lizenz") || strings.Contains(low, "software"):
		return "Software & Lizenzen"
	case strings.Contains(low, "deutsche post") || strings.Contains(low, "dhl") || strings.Contains(low, "dpd") || strings.Contains(low, "ups") || strings.Contains(low, "porto") || strings.Contains(low, "versand"):
		return "Porto"
	case strings.Contains(low, "aral") || strings.Contains(low, "shell") || strings.Contains(low, "total") || strings.Contains(low, "tankstelle") || strings.Contains(low, "kfz") || strings.Contains(low, "werkstatt"):
		return "Laufende KFZ-Betriebskosten"
	case strings.Contains(low, "telekom") || strings.Contains(low, "vodafone") || strings.Contains(low, "o2") || strings.Contains(low, "mobilfunk") || strings.Contains(low, "internet"):
		return "Telefon & Internet"
	case strings.Contains(low, "bahn") || strings.Contains(low, "hotel") || strings.Contains(low, "lufthansa") || strings.Contains(low, "reise"):
		return "Reise & Fahrtkosten"
	case strings.Contains(low, "miete") || strings.Contains(low, "strom") || strings.Contains(low, "nebenkosten"):
		return "Miete & Nebenkosten"
	case strings.Contains(low, "versicherung") || strings.Contains(low, "ihk") || strings.Contains(low, "beitrag"):
		return "Versicherung & Beiträge"
	case strings.Contains(low, "meta") || strings.Contains(low, "ads") || strings.Contains(low, "marketing") || strings.Contains(low, "werbung"):
		return "Marketing & Werbung"
	case strings.Contains(low, "büro") || strings.Contains(low, "amazon") || strings.Contains(low, "staples") || strings.Contains(low, "papier"):
		return "Büro & Material"
	default:
		return "Sonstiges"
	}
}
