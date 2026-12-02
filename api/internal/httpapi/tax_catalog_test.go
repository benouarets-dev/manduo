package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// TestM5SteuerTestkatalog bildet den vollständigen Steuer-Testkatalog aus
// docs/compliance/steuer-testkatalog.md (TK-01 bis TK-10) als automatisierten
// End-to-End-Test über die echte Go-API, PostgreSQL und E-Rechnungsgenerierung ab.
func TestM5SteuerTestkatalog(t *testing.T) {
	e := setup(t)

	setProfile := func(tenant, user, regime string, defaultRate int64, foundedYear *int) {
		t.Helper()
		extra := ""
		if foundedYear != nil {
			extra = `,"foundedYear":2026`
		}
		st, body := e.do("PUT", "/v1/billing-profile", user, tenant, `{
			"name": "Benouarets DigITal",
			"street": "Digitalweg 5",
			"postalCode": "50667",
			"city": "Köln",
			"vatId": "DE123456789",
			"taxNumber": "215/5000/1234",
			"contact": "Buchhaltung",
			"email": "rechnung@benouarets.digital",
			"phone": "+49 221 123456",
			"iban": "DE89370400440532013000",
			"taxRegime": "`+regime+`",
			"defaultVatRate": `+itoa64(defaultRate)+extra+`
		}`)
		if st != http.StatusOK {
			t.Fatalf("set billing profile (%s): %d %v", regime, st, body)
		}
	}

	setProfile(tenantA, userA, "standard", 1900, nil)

	// B2B-Inlandskunde (DE)
	st, deCust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind": "organization",
		"name": "HMA Bau GmbH",
		"email": "rechnungen@hma-bau.de",
		"street": "Baustraße 10",
		"postalCode": "50667",
		"city": "Köln",
		"country": "DE",
		"vatId": "DE987654321"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create DE customer: %d %v", st, deCust)
	}
	deCustID := deCust["id"].(string)

	// B2B-EU-Kunde (AT)
	st, euCust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind": "organization",
		"name": "Alpenbau GmbH",
		"email": "finance@alpenbau.at",
		"street": "Ringstraße 1",
		"postalCode": "1010",
		"city": "Wien",
		"country": "AT",
		"vatId": "ATU12345678"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create EU customer: %d %v", st, euCust)
	}
	euCustID := euCust["id"].(string)

	var tk01ID string

	t.Run("TK-01_Regelbesteuerung_19_Prozent", func(t *testing.T) {
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-01 Standard 19%",
			"serviceDate": "2026-11-20",
			"items": [{"name": "Beratung", "unit": "Psch", "quantityMilli": 1000, "priceCents": 100000, "taxRate": 1900}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-01 create: %d %v", st, inv)
		}
		assertInvoiceCents(t, inv, 100000, 19000, 119000)
		tk01ID = inv["id"].(string)

		// XRechnung UBL + ZUGFeRD PDF/A-3b abrufbar.
		xr := e.raw("GET", "/v1/invoices/"+tk01ID+"/xrechnung", userA, tenantA, "", "", nil)
		if xr.Code != http.StatusOK || !strings.Contains(xr.Body.String(), "<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>") {
			t.Fatalf("TK-01 xrechnung unexpected: %d", xr.Code)
		}
		zf := e.raw("GET", "/v1/invoices/"+tk01ID+"/zugferd", userA, tenantA, "", "", nil)
		if zf.Code != http.StatusOK || !bytes.HasPrefix(zf.Body.Bytes(), []byte("%PDF-")) {
			t.Fatalf("TK-01 zugferd unexpected: %d", zf.Code)
		}
	})

	t.Run("TK-02_Gemischte_Steuersaetze_Rundung_je_Satz", func(t *testing.T) {
		// 3 * 33,33 € (19%) = 99,99 € -> USt 19,00 €
		// 2 * 14,29 € (7%)  = 28,58 € -> USt 2,00 € (exakt 2,0006 € -> 2,00 €)
		// 1 * 50,00 € (0%)  = 50,00 € -> USt 0,00 €
		// Summe: Netto 178,57 € | USt 21,00 € | Brutto 199,57 €
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-02 Gemischte Steuersätze",
			"serviceDate": "2026-11-20",
			"items": [
				{"name": "Dienstleistung 19%", "unit": "Stk", "quantityMilli": 3000, "priceCents": 3333, "taxRate": 1900},
				{"name": "Fachbuch 7%", "unit": "Stk", "quantityMilli": 2000, "priceCents": 1429, "taxRate": 700},
				{"name": "Auslage 0%", "unit": "Stk", "quantityMilli": 1000, "priceCents": 5000, "taxRate": 0}
			]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-02 create: %d %v", st, inv)
		}
		assertInvoiceCents(t, inv, 17857, 2100, 19957)
	})

	t.Run("TK-03_Kleinbetragsrechnung_33_UStDV", func(t *testing.T) {
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-03 Kleinbetrag",
			"serviceDate": "2026-11-20",
			"items": [{"name": "Kurzberatung", "unit": "Psch", "quantityMilli": 1000, "priceCents": 15000, "taxRate": 1900}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-03 create: %d %v", st, inv)
		}
		assertInvoiceCents(t, inv, 15000, 2850, 17850)
	})

	t.Run("TK-04_und_TK-05_Kleinunternehmer_19_UStG_und_AutoSwitch", func(t *testing.T) {
		// Separater Mandant B für saubere § 19-Umsatzprüfung.
		setProfile(tenantB, userB, "small_business", 0, nil)
		st, custB := e.do("POST", "/v1/customers", userB, tenantB, `{
			"kind": "person",
			"firstName": "Lena",
			"lastName": "Privat",
			"email": "lena@example.de",
			"street": "Testweg 2",
			"postalCode": "10115",
			"city": "Berlin",
			"country": "DE"
		}`)
		if st != http.StatusCreated {
			t.Fatalf("create tenantB customer: %d %v", st, custB)
		}
		custBID := custB["id"].(string)

		// TK-04: Unterhalb der Grenze -> 0% USt, small_business.
		st, invKU := e.do("POST", "/v1/invoices", userB, tenantB, `{
			"customerId": "`+custBID+`",
			"title": "TK-04 Kleinunternehmer",
			"serviceDate": "2026-11-20",
			"taxRegime": "small_business",
			"items": [{"name": "Designpaket", "unit": "Psch", "quantityMilli": 1000, "priceCents": 50000, "taxRate": 0}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-04 create: %d %v", st, invKU)
		}
		assertInvoiceCents(t, invKU, 50000, 0, 50000)

		// TK-05: Überschreitung der 100.000-€-Grenze im laufenden Jahr -> sofortige Regelbesteuerung!
		st, invSwitch := e.do("POST", "/v1/invoices", userB, tenantB, `{
			"customerId": "`+custBID+`",
			"title": "TK-05 Großauftrag über 100k",
			"serviceDate": "2026-11-21",
			"taxRegime": "small_business",
			"items": [{"name": "Großprojekt", "unit": "Psch", "quantityMilli": 1000, "priceCents": 10000100, "taxRate": 0}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-05 create: %d %v", st, invSwitch)
		}
		assertInvoiceCents(t, invSwitch, 10000100, 1900019, 11900119)
		if invSwitch["taxRegime"] != "standard" {
			t.Fatalf("TK-05 expected auto-switch to standard, got %v", invSwitch["taxRegime"])
		}
	})

	t.Run("TK-06_Reverse_Charge_13b_UStG", func(t *testing.T) {
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-06 Bauleistung § 13b",
			"serviceDate": "2026-11-20",
			"taxRegime": "reverse_charge",
			"items": [{"name": "Rohbauarbeiten", "unit": "Psch", "quantityMilli": 1000, "priceCents": 250000, "taxRate": 0}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-06 create: %d %v", st, inv)
		}
		assertInvoiceCents(t, inv, 250000, 0, 250000)
		xr := e.raw("GET", "/v1/invoices/"+inv["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		if xr.Code != http.StatusOK || !strings.Contains(xr.Body.String(), "<cbc:ID>AE</cbc:ID>") {
			t.Fatalf("TK-06 expected AE tax category in XRechnung: %d", xr.Code)
		}
	})

	t.Run("TK-07_EU_B2B_Innergemeinschaftlich", func(t *testing.T) {
		st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
			"customerId": "`+euCustID+`",
			"title": "TK-07 EU B2B",
			"serviceDate": "2026-11-20",
			"taxRegime": "eu_b2b",
			"items": [{"name": "Softwareentwicklung EU", "unit": "Psch", "quantityMilli": 1000, "priceCents": 400000, "taxRate": 0}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-07 create: %d %v", st, inv)
		}
		assertInvoiceCents(t, inv, 400000, 0, 400000)
		xr := e.raw("GET", "/v1/invoices/"+inv["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		if xr.Code != http.StatusOK || !strings.Contains(xr.Body.String(), "ATU12345678") {
			t.Fatalf("TK-07 expected EU VAT ID in XRechnung: %d", xr.Code)
		}
	})

	t.Run("TK-08_Gutschrift_mit_Bezugsrechnung", func(t *testing.T) {
		st, cn := e.do("POST", "/v1/credit-notes", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"invoiceId": "`+tk01ID+`",
			"title": "TK-08 Teilgutschrift",
			"serviceDate": "2026-11-21",
			"items": [{"name": "Kulanzgutschrift", "unit": "Psch", "quantityMilli": 1000, "priceCents": 20000, "taxRate": 1900}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-08 credit note: %d %v", st, cn)
		}
		assertInvoiceCents(t, cn, -20000, -3800, -23800)
		xr := e.raw("GET", "/v1/invoices/"+cn["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		if xr.Code != http.StatusOK || !strings.Contains(xr.Body.String(), "<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>") {
			t.Fatalf("TK-08 expected CreditNote 381 in XRechnung: %d", xr.Code)
		}
	})

	t.Run("TK-09_Stornorechnung", func(t *testing.T) {
		st, cancel := e.do("POST", "/v1/invoices/"+tk01ID+"/cancel", userA, tenantA, "")
		if st != http.StatusOK && st != http.StatusCreated {
			t.Fatalf("TK-09 cancel: %d %v", st, cancel)
		}
		xr := e.raw("GET", "/v1/invoices/"+cancel["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		if xr.Code != http.StatusOK || !strings.Contains(xr.Body.String(), "<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>") {
			t.Fatalf("TK-09 expected CreditNote 381 in XRechnung: %d", xr.Code)
		}
	})

	t.Run("TK-10_Bauabzugsteuer_48_48b_EStG", func(t *testing.T) {
		// Ohne § 48b Freistellungsbescheinigung: 15% Einbehalt auf Brutto 11.900,00 € = 1.785,00 €.
		st, withoutCert := e.do("POST", "/v1/invoices/final", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-10a Schlussrechnung ohne § 48b",
			"serviceDate": "2026-11-22",
			"constructionWork": true,
			"items": [{"name": "Bauleistung gesamt", "unit": "Psch", "quantityMilli": 1000, "priceCents": 1000000, "taxRate": 1900}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-10a final without cert: %d %v", st, withoutCert)
		}
		fsA := withoutCert["finalSettlement"].(map[string]any)
		if int64(fsA["withholdingTaxCents"].(float64)) != 178500 || int64(fsA["netTransferCents"].(float64)) != 1011500 {
			t.Fatalf("TK-10a expected 178500 withholding / 1011500 transfer cents, got %+v", fsA)
		}

		// Mit gültiger § 48b-Bescheinigung: 0,00 € Einbehalt.
		st, withCert := e.do("POST", "/v1/invoices/final", userA, tenantA, `{
			"customerId": "`+deCustID+`",
			"title": "TK-10b Schlussrechnung mit § 48b",
			"serviceDate": "2026-11-22",
			"constructionWork": true,
			"exemptionCertNumber": "48B-2026-998877",
			"exemptionValidUntil": "2028-12-31",
			"items": [{"name": "Bauleistung gesamt", "unit": "Psch", "quantityMilli": 1000, "priceCents": 1000000, "taxRate": 1900}]
		}`)
		if st != http.StatusCreated {
			t.Fatalf("TK-10b final with cert: %d %v", st, withCert)
		}
		fsB := withCert["finalSettlement"].(map[string]any)
		if int64(fsB["withholdingTaxCents"].(float64)) != 0 || fsB["exemptionApplied"] != true {
			t.Fatalf("TK-10b expected 0 withholding cents with valid § 48b cert, got %+v", fsB)
		}
	})
}

func assertInvoiceCents(t *testing.T, inv map[string]any, wantNet, wantTax, wantGross int64) {
	t.Helper()
	gotNet := int64(inv["netCents"].(float64))
	gotTax := int64(inv["taxCents"].(float64))
	gotGross := int64(inv["grossCents"].(float64))
	if gotNet != wantNet || gotTax != wantTax || gotGross != wantGross {
		t.Fatalf("unexpected totals: got net=%d tax=%d gross=%d, want net=%d tax=%d gross=%d",
			gotNet, gotTax, gotGross, wantNet, wantTax, wantGross)
	}
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [32]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
