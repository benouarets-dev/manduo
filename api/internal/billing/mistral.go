package billing

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/config"
)

// Mistral Document AI liest Belege per OCR und strukturierter Extraktion (document annotation).
// Der Zugang gilt für die ganze Anwendung (MANDUO_MISTRAL_API_KEY, optional MANDUO_MISTRAL_MODEL);
// ohne Schlüssel oder bei einem Fehler greift die lokale Erkennung.

const mistralScanTimeout = 25 * time.Second

// Mistral ist der anwendungsweite Zugang zu Mistral Document AI.
type Mistral struct {
	APIKey string
	Model  string
	// BaseURL und HTTP sind in Tests ersetzbar.
	BaseURL string
	HTTP    *http.Client
}

// MistralFromEnv liest den Zugang aus der Umgebung.
func MistralFromEnv() Mistral {
	model := config.Env("MANDUO_MISTRAL_MODEL")
	if model == "" {
		model = "mistral-ocr-latest"
	}
	return Mistral{
		APIKey:  config.Env("MANDUO_MISTRAL_API_KEY"),
		Model:   model,
		BaseURL: "https://api.mistral.ai",
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

var (
	mistralMu sync.RWMutex
	mistral   = MistralFromEnv()
)

// UseMistral ersetzt den Zugang, etwa in Tests; die Rückgabe stellt den vorherigen wieder her.
func UseMistral(m Mistral) (restore func()) {
	mistralMu.Lock()
	prev := mistral
	mistral = m
	mistralMu.Unlock()
	return func() {
		mistralMu.Lock()
		mistral = prev
		mistralMu.Unlock()
	}
}

func currentMistral() Mistral {
	mistralMu.RLock()
	defer mistralMu.RUnlock()
	return mistral
}

// errMistralNoData: Mistral hat geantwortet, aber keine verwertbaren Belegdaten geliefert.
var errMistralNoData = errors.New("mistral: no usable document annotation")

// mistralError ist eine Fehlerantwort von Mistral.
type mistralError struct {
	Status  int
	Message string
}

func (e *mistralError) Error() string {
	return fmt.Sprintf("mistral: HTTP %d: %s", e.Status, e.Message)
}

func describeMistral(err error) string {
	var mErr *mistralError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &mErr) && (mErr.Status == 401 || mErr.Status == 403):
		return "Mistral hat den API-Schlüssel der Anwendung abgelehnt."
	case errors.Is(err, errMistralNoData):
		return "Mistral konnte aus dem Beleg keine Daten auslesen."
	case errors.Is(err, context.DeadlineExceeded):
		return "Mistral hat nicht rechtzeitig geantwortet."
	case errors.As(err, &mErr) && mErr.Status == 402:
		return "Für den Mistral-Account ist kein Abrechnungsplan bzw. API-Budget eingerichtet."
	case errors.As(err, &mErr) && mErr.Status == 429:
		return "Mistral-Limit erreicht. Bitte später erneut versuchen."
	case errors.As(err, &mErr):
		msg := mErr.Message
		if utf8.RuneCountInString(msg) > 200 {
			msg = string([]rune(msg)[:200])
		}
		return "Mistral-Fehler: " + msg
	default:
		return "Mistral ist nicht erreichbar."
	}
}

func mistralDo(ctx context.Context, m Mistral, method, path string, in, out any) error {
	base, client, key := m.BaseURL, m.HTTP, m.APIKey
	if client == nil {
		client = http.DefaultClient
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Message any    `json:"message"`
			Detail  any    `json:"detail"`
			Error   string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		msg := strings.TrimSpace(fmt.Sprint(firstNonNil(e.Message, e.Detail, e.Error)))
		return &mistralError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func firstNonNil(values ...any) any {
	for _, v := range values {
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		if v != nil {
			return v
		}
	}
	return ""
}

var expenseCategories = []string{
	"Hosting & Cloud", "Software & Lizenzen", "Porto", "Laufende KFZ-Betriebskosten", "Telefon & Internet",
	"Reise & Fahrtkosten", "Miete & Nebenkosten", "Versicherung & Beiträge", "Marketing & Werbung",
	"Büro & Material", "Sonstiges",
}

// receiptSchema beschreibt die Felder, die Mistral aus dem Beleg liest. Beträge in Euro.
func receiptSchema() map[string]any {
	str := func(desc string) map[string]any {
		return map[string]any{"type": []string{"string", "null"}, "description": desc}
	}
	num := func(desc string) map[string]any {
		return map[string]any{"type": []string{"number", "null"}, "description": desc}
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"vendor":        str("Name des Ausstellers bzw. Lieferanten"),
			"title":         str("Kurze Bezeichnung der Leistung oder Ware, z. B. „Webhosting Dezember“"),
			"invoiceNumber": str("Rechnungs- oder Belegnummer"),
			"invoiceDate":   str("Rechnungsdatum im Format YYYY-MM-DD"),
			"dueDate":       str("Fälligkeitsdatum im Format YYYY-MM-DD, nur wenn ein Datum genannt ist"),
			"documentKind": map[string]any{
				"type": []string{"string", "null"}, "enum": []any{"invoice", "dunning", "credit_note", "receipt", nil},
				"description": "Art des Belegs: invoice (Rechnung), dunning (Mahnung oder Zahlungserinnerung), credit_note (Gutschrift), receipt (Kassenbon/Quittung)",
			},
			"paymentTermDays":     num("Zahlungsziel in Tagen ab Rechnungsdatum, z. B. 14 bei „zahlbar innerhalb von 14 Tagen“ oder 30 bei „30 Tage netto“"),
			"discountPercent":     num("Skonto in Prozent, z. B. 2 bei „2 % Skonto“"),
			"discountDays":        num("Skontofrist in Tagen ab Rechnungsdatum"),
			"discountUntil":       str("Letzter Tag für Skonto im Format YYYY-MM-DD, nur wenn ein Datum genannt ist"),
			"dunnedInvoiceNumber": str("Bei Mahnungen: Nummer der gemahnten Rechnung"),
			"dunningLevel":        num("Bei Mahnungen: Mahnstufe, 1 für Zahlungserinnerung oder 1. Mahnung, 2 für 2. Mahnung usw."),
			"dunningFee":          num("Bei Mahnungen: Mahngebühren und Verzugszinsen zusammen in Euro, ohne den Rechnungsbetrag"),
			"netAmount":           num("Nettobetrag in Euro"),
			"taxRatePercent":      num("Umsatzsteuersatz in Prozent, z. B. 19 oder 7; 0 bei steuerfreien Belegen"),
			"taxAmount":           num("Umsatzsteuerbetrag in Euro"),
			"grossAmount":         num("Gesamtbetrag (brutto) in Euro"),
			"currency":            str("Währung als ISO-Code, z. B. EUR"),
			"iban":                str("IBAN des Zahlungsempfängers, falls angegeben"),
			"category": map[string]any{
				"type": []string{"string", "null"}, "enum": append(append([]any{}, toAny(expenseCategories)...), nil),
				"description": "Passende Ausgabenkategorie",
			},
		},
		"required": []string{"vendor", "title", "invoiceNumber", "invoiceDate", "dueDate", "netAmount",
			"taxRatePercent", "taxAmount", "grossAmount", "currency", "iban", "category",
			"documentKind", "paymentTermDays", "discountPercent", "discountDays", "discountUntil",
			"dunnedInvoiceNumber", "dunningLevel", "dunningFee"},
		"additionalProperties": false,
	}
}

func toAny(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// mistralReceipt nimmt die Felder tolerant an: Mistral liefert Beträge mitunter als Text
// („0,95“) und Texte mitunter als Zahl.
type mistralReceipt struct {
	Vendor         flexString `json:"vendor"`
	Title          flexString `json:"title"`
	InvoiceNumber  flexString `json:"invoiceNumber"`
	InvoiceDate    flexString `json:"invoiceDate"`
	DueDate        flexString `json:"dueDate"`
	NetAmount      flexNumber `json:"netAmount"`
	TaxRatePercent flexNumber `json:"taxRatePercent"`
	TaxAmount      flexNumber `json:"taxAmount"`
	GrossAmount    flexNumber `json:"grossAmount"`
	Currency       flexString `json:"currency"`
	IBAN           flexString `json:"iban"`
	Category       flexString `json:"category"`
	DocumentKind   flexString `json:"documentKind"`
	TermDays       flexNumber `json:"paymentTermDays"`
	DiscountPct    flexNumber `json:"discountPercent"`
	DiscountDays   flexNumber `json:"discountDays"`
	DiscountUntil  flexString `json:"discountUntil"`
	DunnedInvoice  flexString `json:"dunnedInvoiceNumber"`
	DunningLevel   flexNumber `json:"dunningLevel"`
	DunningFee     flexNumber `json:"dunningFee"`
}

// whole liefert eine ganze Zahl (Tage, Stufe) oder 0.
func whole(n flexNumber) int {
	if n.v == nil || math.IsNaN(*n.v) || *n.v < 0 || *n.v > 1000 {
		return 0
	}
	return int(math.Round(*n.v))
}

type flexString string

func (f *flexString) UnmarshalJSON(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		*f = flexString(strings.TrimSpace(x))
	case float64:
		*f = flexString(strconv.FormatFloat(x, 'f', -1, 64))
	}
	return nil
}

// flexNumber ist nil, wenn Mistral keinen Wert erkannt hat.
type flexNumber struct{ v *float64 }

func (f *flexNumber) UnmarshalJSON(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		f.v = &x
	case string:
		clean := strings.NewReplacer("€", "", "EUR", "", "%", "", " ", "", "\u00a0", "").Replace(x)
		if c, ok := parseEuroCents(clean); ok {
			n := float64(c) / 100
			f.v = &n
		}
	}
	return nil
}

func deref(s flexString) string { return strings.TrimSpace(string(s)) }

func cents(n flexNumber) int64 {
	if n.v == nil || math.IsNaN(*n.v) || math.IsInf(*n.v, 0) {
		return 0
	}
	return int64(math.Round(*n.v * 100))
}

// scanWithMistral schickt PDF oder Bild an Mistral Document AI und übernimmt die extrahierten Felder.
func scanWithMistral(ctx context.Context, m Mistral, filename, mimeType string, data []byte) (ReceiptScanResult, error) {
	lower := strings.ToLower(filename)
	mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	var document map[string]any
	switch {
	case strings.Contains(mimeType, "pdf") || strings.HasSuffix(lower, ".pdf") || bytes.HasPrefix(data, []byte("%PDF-")):
		document = map[string]any{"type": "document_url", "document_url": "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(data)}
	case strings.HasPrefix(mimeType, "image/"):
		document = map[string]any{"type": "image_url", "image_url": "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)}
	default:
		guess := http.DetectContentType(data)
		if !strings.HasPrefix(guess, "image/") {
			return ReceiptScanResult{}, errors.New("mistral: unsupported file type")
		}
		document = map[string]any{"type": "image_url", "image_url": "data:" + guess + ";base64," + base64.StdEncoding.EncodeToString(data)}
	}
	req := map[string]any{
		"model":    m.Model,
		"document": document,
		"document_annotation_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "receipt",
				"schema": receiptSchema(),
				"strict": true,
			},
		},
		"document_annotation_prompt": "Lies die Rechnungs- bzw. Belegdaten dieses deutschen Geschäftsbelegs aus. Unbekannte Felder sind null.",
		"include_image_base64":       false,
	}
	var resp struct {
		Pages []struct {
			Markdown string `json:"markdown"`
		} `json:"pages"`
		DocumentAnnotation json.RawMessage `json:"document_annotation"`
	}
	if err := mistralDo(ctx, m, http.MethodPost, "/v1/ocr", req, &resp); err != nil {
		return ReceiptScanResult{}, err
	}
	// document_annotation ist laut API ein JSON-String; manche Antworten liefern ein Objekt.
	raw := resp.DocumentAnnotation
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		raw = json.RawMessage(asString)
	}
	var r mistralReceipt
	if len(raw) == 0 || string(raw) == "null" {
		return ReceiptScanResult{}, errMistralNoData
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return ReceiptScanResult{}, fmt.Errorf("%w: %v", errMistralNoData, err)
	}
	var text strings.Builder
	for _, p := range resp.Pages {
		text.WriteString(p.Markdown)
		text.WriteString("\n")
	}
	res := ReceiptScanResult{
		Source:      "mistral",
		Title:       deref(r.Title),
		Vendor:      deref(r.Vendor),
		Reference:   deref(r.InvoiceNumber),
		ExpenseDate: parseAnyDateString(deref(r.InvoiceDate)),
		DueDate:     parseAnyDateString(deref(r.DueDate)),
		NetCents:    cents(r.NetAmount),
		TaxCents:    cents(r.TaxAmount),
		GrossCents:  cents(r.GrossAmount),
		IBAN:        strings.ReplaceAll(deref(r.IBAN), " ", ""),
		Category:    deref(r.Category),
		Confidence:  "high",

		DocumentKind:    deref(r.DocumentKind),
		PaymentTermDays: whole(r.TermDays),
		DiscountUntil:   parseAnyDateString(deref(r.DiscountUntil)),
	}
	if r.TaxRatePercent.v != nil {
		res.TaxRate = int64(math.Round(*r.TaxRatePercent.v * 100))
	} else {
		res.TaxRate = 1900
	}
	// Fehlende Beträge aus den übrigen ableiten.
	switch {
	case res.GrossCents == 0 && res.NetCents > 0:
		res.GrossCents = res.NetCents + res.TaxCents
	case res.NetCents == 0 && res.GrossCents > 0 && res.TaxCents > 0:
		res.NetCents = res.GrossCents - res.TaxCents
	case res.NetCents == 0 && res.GrossCents > 0:
		res.NetCents = int64(math.Round(float64(res.GrossCents) * 10000 / float64(10000+res.TaxRate)))
		res.TaxCents = res.GrossCents - res.NetCents
	}
	if res.Category == "" {
		res.Category = guessExpenseCategory(text.String())
	}
	if res.Title == "" {
		res.Title = res.Vendor
	}
	if res.GrossCents == 0 && res.ExpenseDate == "" {
		res.Confidence = "medium"
	}
	switch res.DocumentKind {
	case "invoice", "dunning", "credit_note", "receipt":
	default:
		res.DocumentKind = ""
	}
	if r.DiscountPct.v != nil {
		res.DiscountRate = int64(math.Round(*r.DiscountPct.v * 100))
	}
	if res.DocumentKind == "dunning" {
		res.DunnedReference = deref(r.DunnedInvoice)
		if res.DunnedReference == "" {
			res.DunnedReference = res.Reference
		}
		res.DunningLevel = max(1, min(9, whole(r.DunningLevel)))
		res.DunningFeeCents = max(0, cents(r.DunningFee))
	}
	// Was Mistral bei Fristen und Skonto auslässt, ergänzt die Texterkennung aus dem OCR-Text.
	var fromText ReceiptScanResult
	fromText.Reference = res.Reference
	textDiscountDays := parseTermsText(text.String(), &fromText)
	discountDays := whole(r.DiscountDays)
	if res.PaymentTermDays == 0 {
		res.PaymentTermDays = fromText.PaymentTermDays
	}
	if res.DiscountRate == 0 && fromText.DiscountRate > 0 {
		res.DiscountRate, res.DiscountUntil, discountDays = fromText.DiscountRate, fromText.DiscountUntil, textDiscountDays
	}
	completeTerms(&res, discountDays)
	if preview := []rune(strings.TrimSpace(text.String())); len(preview) > 0 {
		res.RawPreview = string(preview[:min(400, len(preview))])
	}
	return res, nil
}

// ScanReceiptWithAI liest einen Beleg aus: XRechnung/ZUGFeRD exakt aus den Daten, sonst mit
// Mistral Document AI (falls konfiguriert) und bei einem Fehler mit der lokalen Erkennung;
// Warning erklärt dann, warum Mistral nicht genutzt werden konnte.
func ScanReceiptWithAI(ctx context.Context, filename, mimeType string, data []byte) ReceiptScanResult {
	if exact, ok := scanStructured(filename, mimeType, data); ok {
		return exact
	}
	m := currentMistral()
	if m.APIKey == "" {
		return ScanReceipt(ctx, filename, mimeType, data)
	}
	// Unter dem Schreib-Timeout des Servers (30 s) bleiben, damit die lokale Erkennung noch antwortet.
	mistralCtx, cancel := context.WithTimeout(ctx, mistralScanTimeout)
	defer cancel()
	res, err := scanWithMistral(mistralCtx, m, filename, mimeType, data)
	if err == nil {
		return res
	}
	slog.WarnContext(ctx, "mistral receipt scan failed", "file", filename, "mime", mimeType, "err", err)
	fallback := ScanReceipt(ctx, filename, mimeType, data)
	fallback.Warning = describeMistral(err) + " Die lokale Erkennung wurde verwendet."
	return fallback
}
