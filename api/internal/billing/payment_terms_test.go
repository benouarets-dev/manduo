package billing

import "testing"

func TestPaymentTermsFromText(t *testing.T) {
	invoice := parseFreeTextReceipt(`Muster GmbH
Rechnungsnummer RE-100
Datum 01.12.2026
Zahlbar innerhalb von 14 Tagen ohne Abzug. Bei Zahlung innerhalb von 7 Tagen 2 % Skonto.
Gesamtbetrag 119,00 €
Bei Zahlungsverzug erfolgt eine Mahnung.`, "re.pdf", "pdf_text")
	if invoice.PaymentTermDays != 14 || invoice.DueDate != "2026-12-15" {
		t.Fatalf("term: %d %q", invoice.PaymentTermDays, invoice.DueDate)
	}
	if invoice.DiscountRate != 200 || invoice.DiscountUntil != "2026-12-08" {
		t.Fatalf("skonto: %d %q", invoice.DiscountRate, invoice.DiscountUntil)
	}
	if invoice.DocumentKind != "" {
		t.Fatalf("Hinweis auf Mahnung macht keine Mahnung: %q", invoice.DocumentKind)
	}

	dated := parseFreeTextReceipt("Rechnung vom 03.12.2026\n2,5 % Skonto bis 10.12.2026, 30 Tage netto\nSumme 50,00 €", "x.pdf", "pdf_text")
	if dated.DiscountRate != 250 || dated.DiscountUntil != "2026-12-10" || dated.PaymentTermDays != 30 || dated.DueDate != "2027-01-02" {
		t.Fatalf("dated: %+v", dated)
	}

	// Ein genanntes Fälligkeitsdatum geht der Frist in Tagen vor.
	explicit := parseFreeTextReceipt("Datum 01.12.2026\nFällig am 20.12.2026\nZahlbar innerhalb von 14 Tagen\nBrutto 10,00 €", "x.pdf", "pdf_text")
	if explicit.DueDate != "2026-12-20" {
		t.Fatalf("explicit due: %q", explicit.DueDate)
	}

	dunning := parseFreeTextReceipt(`Muster GmbH
2. Mahnung
Datum: 10.12.2026
Unsere Rechnung RE-2026-77 vom 01.11.2026 ist noch offen.
Mahngebühren: 5,00 €
Bitte zahlen Sie den offenen Betrag bis zum 20.12.2026.
Gesamtbetrag 124,00 €`, "mahnung.pdf", "pdf_text")
	if dunning.DocumentKind != "dunning" || dunning.DunningLevel != 2 || dunning.DunningFeeCents != 500 ||
		dunning.DunnedReference != "RE-2026-77" || dunning.DueDate != "2026-12-20" || dunning.ExpenseDate != "2026-12-10" {
		t.Fatalf("dunning: %+v", dunning)
	}

	reminder := parseFreeTextReceipt("Zahlungserinnerung\nRechnungsnummer 4711\nDatum 05.12.2026", "z.pdf", "pdf_text")
	if reminder.DocumentKind != "dunning" || reminder.DunningLevel != 1 || reminder.DunnedReference != "4711" {
		t.Fatalf("reminder: %+v", reminder)
	}
}

func TestXRechnungSkonto(t *testing.T) {
	xml := `<?xml version="1.0"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"><cbc:ID>X-1</cbc:ID><cbc:IssueDate>2026-12-01</cbc:IssueDate><cac:PaymentTerms><cbc:Note>#SKONTO#TAGE=10#PROZENT=3.00#
</cbc:Note></cac:PaymentTerms><cac:AccountingSupplierParty><cac:Party><cac:PartyName><cbc:Name>Lieferant GmbH</cbc:Name></cac:PartyName></cac:Party></cac:AccountingSupplierParty><cac:LegalMonetaryTotal><cbc:TaxExclusiveAmount>10.00</cbc:TaxExclusiveAmount><cbc:PayableAmount>11.90</cbc:PayableAmount></cac:LegalMonetaryTotal></Invoice>`
	res, ok := parseInvoiceXML([]byte(xml), "xml")
	if !ok || res.DiscountRate != 300 || res.DiscountUntil != "2026-12-11" {
		t.Fatalf("xrechnung skonto: %v %+v", ok, res)
	}
}

func TestDunningInFlatPDFText(t *testing.T) {
	// Die PDF-Texterkennung liefert eine Zeile ohne Umbrüche.
	flat := parseFreeTextReceipt("Druckerei Weber GmbH Zahlungserinnerung Datum 12.12.2026 Unsere Rechnung RE-2026-77 vom 01.11.2026 Gesamtbetrag 119,00 €", "m.pdf", "pdf_text")
	if flat.DocumentKind != "dunning" || flat.DunningLevel != 1 || flat.DunnedReference != "RE-2026-77" {
		t.Fatalf("flat: %+v", flat)
	}
	notice := parseFreeTextReceipt("Muster GmbH Rechnung Datum 01.12.2026 Bei Zahlungsverzug erfolgt eine Mahnung. Gesamtbetrag 10,00 €", "r.pdf", "pdf_text")
	if notice.DocumentKind != "" {
		t.Fatalf("notice: %+v", notice)
	}
}
