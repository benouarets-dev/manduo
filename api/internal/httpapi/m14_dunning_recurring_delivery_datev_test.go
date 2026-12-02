package httpapi

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestM14DunningRecurringDeliveryNotesDATEVAndSEPA(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// 1. Ausstellerprofil inkl. Gläubiger-ID und vollständige Kundendaten setzen.
	profile := `{"name":"BauWerk GmbH","street":"Baustraße 10","postalCode":"10115","city":"Berlin",
		"vatId":"DE136695976","taxNumber":"12/345/67890","contact":"Buchhaltung",
		"email":"fibu@example.org","phone":"+49301234567","iban":"DE89 3704 0044 0532 0130 00",
		"creditorId":"DE98ZZZ09999999999","taxRegime":"standard","defaultVatRate":1900}`
	p.as(200, "PUT", "/billing-profile", profile)
	cust := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"HMA Testbau GmbH","email":"re@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE","vatId":"DE123456789"}`,
		"If-Match", etag(int(cust["version"].(float64))))

	// 2. Überfällige Rechnung anlegen und 3-stufiges Mahnwesen prüfen.
	overdueInv := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Rohbau Abschnitt 1","date":"2026-01-10","dueDate":"2026-01-24","serviceDate":"2026-01-08",
		"items":[{"name":"Maurerarbeiten","unit":"Psch","quantityMilli":1000,"priceCents":100000,"taxRate":1900}]
	}`, p.customer))
	invID := overdueInv["id"].(string)
	invNum := overdueInv["number"].(string)

	// Mahndatum vor Fälligkeit -> 409 (nicht überfällig).
	p.as(409, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-01-20"}`)
	p.as(422, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-02-01","includeDefaultCharge":true}`)

	// Stufe 1: Zahlungserinnerung (ohne Gebühr/Zinsen).
	rem1 := p.as(201, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-02-01","dueDate":"2026-02-08","note":"Freundliche Erinnerung"}`)
	if rem1["level"] != float64(1) || rem1["openCents"] != float64(119000) || rem1["interestCents"] != float64(0) {
		t.Fatalf("unexpected level 1 reminder: %v", rem1)
	}
	rem1ID := rem1["id"].(string)

	// Stufe 2: 1. Mahnung mit optionaler Verzugspauschale.
	p.as(409, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-02-24","expectedLevel":1}`)
	charge := `{"date":"2026-02-24","dueDate":"2026-03-03","expectedLevel":2,"includeDefaultCharge":true}`
	rem2 := p.as(201, "POST", "/invoices/"+invID+"/reminders", charge)
	if rem2["level"] != float64(2) || rem2["feeCents"] != float64(0) ||
		rem2["defaultChargeCents"] != float64(4000) || rem2["interestCents"].(float64) <= 0 ||
		rem2["totalCents"].(float64) != rem2["openCents"].(float64)+4000+rem2["interestCents"].(float64) {
		t.Fatalf("expected level 2 reminder with 40 EUR default charge and interest: %v", rem2)
	}
	p.as(409, "POST", "/invoices/"+invID+"/reminders", charge)
	p.as(422, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-03-10","includeDefaultCharge":true}`)
	items := p.as(200, "GET", "/invoices/"+invID+"/reminders", "")["items"].([]any)
	saved := items[1].(map[string]any)
	if saved["defaultChargeCents"] != rem2["defaultChargeCents"] || saved["totalCents"] != rem2["totalCents"] {
		t.Fatalf("expected stored charge and total: %v", saved)
	}

	// Stufe 3: 2. / Letzte Mahnung; Stufe 4 muss mit 409 abgewiesen werden.
	rem3 := p.as(201, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-03-10","dueDate":"2026-03-17","feeCents":1000,"interestCents":2000}`)
	if rem3["level"] != float64(3) || rem3["totalCents"] != float64(119000+1000+2000) {
		t.Fatalf("unexpected level 3 reminder: %v", rem3)
	}
	p.as(409, "POST", "/invoices/"+invID+"/reminders", `{"date":"2026-03-25"}`)

	// Mahnungs-PDF für Mitarbeiter (?inline=1) und Portal prüfen, Fremdmandant -> 404.
	pdfStaff := e.raw("GET", "/v1/invoices/"+invID+"/reminders/"+rem1ID+"/pdf?inline=1", userA, tenantA, "", "", nil)
	if pdfStaff.Code != 200 || !bytes.HasPrefix(pdfStaff.Body.Bytes(), []byte("%PDF-")) || !strings.HasPrefix(pdfStaff.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("staff reminder pdf failed: %d %q", pdfStaff.Code, pdfStaff.Header().Get("Content-Disposition"))
	}
	pdfPortal := e.raw("GET", "/v1/portal/invoices/"+invID+"/reminders/"+rem1ID+"/pdf", "muster", tenantA, p.customer, "", nil)
	if pdfPortal.Code != 200 || !bytes.HasPrefix(pdfPortal.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("portal reminder pdf failed: %d", pdfPortal.Code)
	}
	pdfOther := e.raw("GET", "/v1/invoices/"+invID+"/reminders/"+rem1ID+"/pdf", userB, tenantB, "", "", nil)
	if pdfOther.Code != 404 {
		t.Fatalf("cross-tenant reminder pdf must be 404, got %d", pdfOther.Code)
	}

	// 3. Wiederkehrende Rechnungen inkl. manueller Ausführung, Worker-Tick, Pause & Löschen.
	rec := p.as(201, "POST", "/recurring-invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Wartungsvertrag Monat","interval":"monthly","dueDays":14,"nextRunDate":"2026-01-15",
		"items":[{"name":"Hosting & Wartung","unit":"Monat","quantityMilli":1000,"priceCents":25000,"taxRate":1900}]
	}`, p.customer))
	recID := rec["id"].(string)

	// Manuelle Ausführung erzeugt Rechnung für 2026-01-15 und setzt nextRunDate auf 2026-02-15.
	gen1 := p.as(201, "POST", "/recurring-invoices/"+recID+"/run", "")
	if gen1["date"] != "2026-01-15" || gen1["grossCents"] != float64(29750) || gen1["taxRegime"] != "standard" {
		t.Fatalf("unexpected generated recurring invoice: %v", gen1)
	}

	// Worker-Tick führt fällige Vorlage (2026-02-15 <= heute) automatisch aus.
	worker := billing.RecurringWorker{Pool: e.app}
	if n := worker.Tick(context.Background()); n != 1 {
		t.Fatalf("expected worker tick to generate 1 due invoice, got %d", n)
	}
	listRec := p.as(200, "GET", "/recurring-invoices", "")
	recItems := listRec["items"].([]any)
	if len(recItems) != 1 || recItems[0].(map[string]any)["nextRunDate"] != "2026-03-15" {
		t.Fatalf("expected nextRunDate advanced to 2026-03-15: %v", recItems)
	}

	// Pausierte Vorlage lehnt Ausführung ab (409).
	p.as(200, "POST", "/recurring-invoices/"+recID+"/toggle", `{"active":false}`)
	p.as(409, "POST", "/recurring-invoices/"+recID+"/run", "")
	if status, _ := p.do("DELETE", "/v1/recurring-invoices/"+recID, userA, tenantA, ""); status != 204 {
		t.Fatalf("expected 204 on delete recurring invoice, got %d", status)
	}

	// 4. Native Lieferscheine (LS-...) inkl. PDF in Verwaltung & Portal.
	dn := p.as(201, "POST", "/delivery-notes", fmt.Sprintf(`{
		"customerId":%q,"invoiceId":%q,"title":"Materiallieferung Baustelle","deliveryDate":"2026-01-08",
		"note":"Am Nordtor abgeladen",
		"items":[{"name":"Ziegelsteine Palette","unit":"Pal","quantityMilli":3500}]
	}`, p.customer, invID))
	dnID := dn["id"].(string)
	if !strings.HasPrefix(dn["number"].(string), "LS-") {
		t.Fatalf("expected LS- prefix on delivery note: %v", dn)
	}
	dnPDFStaff := e.raw("GET", "/v1/delivery-notes/"+dnID+"/pdf?inline=1", userA, tenantA, "", "", nil)
	if dnPDFStaff.Code != 200 || !bytes.HasPrefix(dnPDFStaff.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("staff delivery note pdf failed: %d", dnPDFStaff.Code)
	}
	dnPDFPortal := e.raw("GET", "/v1/portal/delivery-notes/"+dnID+"/pdf", "muster", tenantA, p.customer, "", nil)
	if dnPDFPortal.Code != 200 || !bytes.HasPrefix(dnPDFPortal.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("portal delivery note pdf failed: %d", dnPDFPortal.Code)
	}
	if otherDN := e.raw("GET", "/v1/delivery-notes/"+dnID+"/pdf", userB, tenantB, "", "", nil); otherDN.Code != 404 {
		t.Fatalf("cross-tenant delivery note pdf must be 404, got %d", otherDN.Code)
	}

	// 5. Storno auf eine der Rechnungen für Soll/Haben-Prüfung im DATEV-Export.
	p.as(200, "POST", "/invoices/"+gen1["id"].(string)+"/cancel", "")

	// DATEV EXTF v700 Export (SKR03 & SKR04).
	datev03 := e.raw("GET", "/v1/exports/datev?from=2026-01-01&to=2026-12-31&chart=SKR03&consultant=12345&client=54321", userA, tenantA, "", "", nil)
	if datev03.Code != 200 {
		t.Fatalf("DATEV SKR03 export failed: %d %s", datev03.Code, datev03.Body.String())
	}
	csv03 := datev03.Body.String()
	for _, want := range []string{`"EXTF";700;21;"Buchungsstapel";13`, ";12345;54321;", invNum, ";8400;3;", "1190,00;S;\"EUR\"", "297,50;H;\"EUR\""} {
		if !strings.Contains(csv03, want) {
			t.Fatalf("DATEV SKR03 missing %q:\n%s", want, csv03)
		}
	}
	datev04 := e.raw("GET", "/v1/exports/datev?from=2026-01-01&to=2026-12-31&chart=SKR04", userA, tenantA, "", "", nil)
	if datev04.Code != 200 || !strings.Contains(datev04.Body.String(), ";4400;3;") {
		t.Fatalf("DATEV SKR04 export failed or missing 4400: %d\n%s", datev04.Code, datev04.Body.String())
	}

	// 6. SEPA-Lastschrift-Export (pain.008.001.08): ohne Mandat -> 422, mit Mandat -> gültiges ISO-20022-XML.
	p.as(422, "POST", "/exports/sepa-direct-debit", fmt.Sprintf(`{"invoiceIds":[%q],"collectionDate":"2026-04-01"}`, invID))

	p.as(200, "PUT", "/customers/"+p.customer+"/sepa-mandate",
		`{"iban":"DE02 1203 0000 0000 2020 51","bic":"BYLADEM1001","mandateRef":"MNDT-HMA-001","mandateDate":"2025-11-01"}`)

	sepaRes := e.raw("POST", "/v1/exports/sepa-direct-debit", userA, tenantA, "", "",
		[]byte(fmt.Sprintf(`{"invoiceIds":[%q],"collectionDate":"2026-04-01"}`, invID)))
	if sepaRes.Code != 200 {
		t.Fatalf("SEPA pain.008 export failed: %d %s", sepaRes.Code, sepaRes.Body.String())
	}
	var parsed any
	if err := xml.Unmarshal(sepaRes.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid SEPA XML: %v\n%s", err, sepaRes.Body.String())
	}
	sepaXML := sepaRes.Body.String()
	for _, want := range []string{
		"urn:iso:std:iso:20022:tech:xsd:pain.008.001.08",
		"<CtrlSum>1190.00</CtrlSum>",
		"<NbOfTxs>1</NbOfTxs>",
		"<MndtId>MNDT-HMA-001</MndtId>",
		"<Id>DE98ZZZ09999999999</Id>",
		"<IBAN>DE02120300000000202051</IBAN>",
	} {
		if !strings.Contains(sepaXML, want) {
			t.Fatalf("SEPA XML missing %q:\n%s", want, sepaXML)
		}
	}
}
