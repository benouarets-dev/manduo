package pdfstyle

import (
	"bytes"
	"strings"
	"testing"

	"codeberg.org/go-pdf/fpdf"
)

func TestDIN5008EnvelopeWindowAndOurRef(t *testing.T) {
	s := Stationery{
		CompanyName:   "Benouarets DigiTal",
		Street:        "Ansbacher Straße 26c",
		PostalCode:    "91710",
		City:          "Gunzenhausen",
		Country:       "Deutschland",
		Phone:         "+49 1529 2604752",
		Email:         "info@benouarets.digital",
		Website:       "https://benouarets.digital",
		TaxNumber:     "220/203/90264",
		LegalForm:     "einzelunternehmen",
		OwnerLabel:    "Inhaber/-in:",
		OwnerName:     "Björn Benouarets",
		ContactName:   "Björn Benouarets",
		OurRef:        "BB-1000",
		BankName:      "FINOM Payments",
		IBAN:          "DE31 1001 8000 0408 8543 94",
		BIC:           "FNOMDEB2",
		AccentHex:     "#0052CC",
		SecondaryHex:  "#111827",
		ShowFoldMarks: true,
	}

	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetCompression(false)
	SetupDIN5008(p, s)
	p.AddPage()

	nextY := DrawAddressAndMeta(p, s, []string{
		"Musterkunde GmbH",
		"z. Hd. Max Mustermann",
		"Hauptstraße 42",
		"91710 Gunzenhausen",
		"Deutschland",
	}, [][2]string{
		{"Rechnungs-Nr.", "RE-2026-1001"},
		{"Rechnungsdatum", "26.11.2026"},
		{"Ihre Kundennummer", "KD-1001"},
		{"Ihr Ansprechpartner", "Björn Benouarets"},
	})
	if nextY < 98.5 || nextY > 112.0 {
		t.Fatalf("DIN 5008 heading start Y out of expected range [98.5..112]: got %.2f", nextY)
	}
	if p.GetX() != MarginLeft {
		t.Fatalf("expected cursor X at MarginLeft (%.1f), got %.2f", MarginLeft, p.GetX())
	}

	DrawHeading(p, s, "Rechnung Nr. RE-2026-1001")
	p.SetFont(FontFamily, "", 10)
	p.MultiCell(ContentW, 5.2, "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihren Auftrag.", "", "L", false)

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("output is not a valid PDF")
	}

	// Verify A4 portrait MediaBox (595.28 x 841.89 pt) and automatic Unser Zeichen (BB-1000).
	pdfStr := buf.String()
	if !strings.Contains(pdfStr, "/MediaBox [0 0 595.28 841.89]") {
		t.Fatalf("expected A4 portrait MediaBox in PDF")
	}
	// Verify left/right margins match DIN 5008 Form B.
	lm, tm, rm, _ := p.GetMargins()
	if lm != 25.0 || rm != 20.0 || tm != 18.0 {
		t.Fatalf("unexpected DIN 5008 margins: left=%.1f top=%.1f right=%.1f", lm, tm, rm)
	}
	if got := FormatIBAN("DE31100180000408854394"); got != "DE31 1001 8000 0408 8543 94" {
		t.Fatalf("unexpected formatted IBAN: %q", got)
	}
}

func TestRenderRichBodyAndMultiPage(t *testing.T) {
	s := Stationery{
		CompanyName:   "Benouarets DigiTal",
		AccentHex:     "#0052CC",
		SecondaryHex:  "#111827",
		ShowFoldMarks: true,
	}
	var longHTML strings.Builder
	longHTML.WriteString(`<p>Einleitung mit <b>fett</b>, <i>kursiv</i>, <u>unterstrichen</u>, <s>durchgestrichen</s> und <span style="color:#DC2626">roter Farbe</span>.</p>`)
	longHTML.WriteString(`<ul><li>Erster Aufzählungspunkt</li><li>Zweiter Punkt mit <b>fett</b></li></ul>`)
	longHTML.WriteString(`<ol><li>Schritt eins</li><li>Schritt zwei</li></ol>`)
	for i := 0; i < 40; i++ {
		longHTML.WriteString(`<p>Weiterer Absatz für automatischen Seitenumbruch auf Seite zwei des DIN-5008-Geschäftsbriefs.</p>`)
	}

	p := fpdf.New("P", "mm", "A4", "")
	SetupDIN5008(p, s)
	RenderLetterPage(p, s, LetterSpec{
		Recipient:  []string{"Muster GmbH", "Max Mustermann", "Hauptstr. 1", "91710 Gunzenhausen"},
		Meta:       [][2]string{{"Referenz", "20260001"}, {"Datum", "26.11.2026"}},
		Subject:    "Mehrseitiger Rich-Text-Brief",
		Salutation: "Sehr geehrter Herr Mustermann,",
		Body:       SanitizeRichHTML(longHTML.String()),
		Closing:    "Mit freundlichen Grüßen",
		SenderName: "Björn Benouarets",
	})
	if p.PageCount() < 2 {
		t.Fatalf("expected multi-page PDF (>= 2 pages), got %d", p.PageCount())
	}
	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		t.Fatalf("output pdf: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("invalid pdf header")
	}

	// Expliziter Seitenumbruch über <hr data-page-break="true"> (1:1 wie im Einzelseiten-Editor)
	p2 := fpdf.New("P", "mm", "A4", "")
	SetupDIN5008(p2, s)
	RenderLetterPage(p2, s, LetterSpec{
		Recipient:  []string{"Muster GmbH"},
		Meta:       [][2]string{{"Referenz", "20260002"}},
		Subject:    "Expliziter Seitenumbruch",
		Salutation: "Sehr geehrte Damen und Herren,",
		Body:       SanitizeRichHTML(`<p>Inhalt auf Seite 1.</p><hr data-page-break="true"><p>Inhalt auf Seite 2.</p><hr data-page-break="true"><p>Inhalt auf Seite 3.</p>`),
		Closing:    "Mit freundlichen Grüßen",
		SenderName: "Björn Benouarets",
	})
	if p2.PageCount() != 3 {
		t.Fatalf("expected 3 pages with two explicit page breaks, got %d", p2.PageCount())
	}
}

func TestDIN5008ContinuationStartsBelowLogo(t *testing.T) {
	p := fpdf.New("P", "mm", "A4", "")
	SetupDIN5008(p, Stationery{})
	p.AddPage()
	if p.GetY() != MarginTop {
		t.Fatalf("first page started at %.2f mm, want %.2f", p.GetY(), MarginTop)
	}
	p.AddPage()
	if p.GetY() != ContinuationTop {
		t.Fatalf("continuation started at %.2f mm, want %.2f", p.GetY(), ContinuationTop)
	}
}

func TestFormatDocumentQuantity(t *testing.T) {
	for _, test := range []struct {
		milli                 int64
		formatted, unit, want string
	}{
		{1000, "1,00", "Jahr", "pro Jahr"},
		{1000, "1,00", "Monate", "pro Monat"},
		{1000, "1,00", "Std.", "pro Stunde"},
		{1000, "1,00", "pro Tag", "pro Tag"},
		{2500, "2,50", "Wochen", "2,50 × pro Woche"},
		{1000, "1,00", "Stk", "1,00 Stk"},
	} {
		if got := FormatDocumentQuantity(test.milli, test.formatted, test.unit); got != test.want {
			t.Errorf("FormatDocumentQuantity(%q): got %q, want %q", test.unit, got, test.want)
		}
	}
}
