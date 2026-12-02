package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
	"github.com/benouarets-dev/manduo/api/internal/syncer"
)

type m6FakeSevdesk struct {
	mu               sync.Mutex
	invoices         []map[string]any
	orders           []map[string]any
	contacts         []map[string]any
	invoicePositions []map[string]any
	orderPositions   []map[string]any
	xmlByInvoice     map[string]string
	createdCount     int
	cancelCount      int
	bookedPayments   []map[string]any
	dropAfterWrite   bool
	overrideGross    string
	nextID           int
}

func newM6FakeSevdesk() *m6FakeSevdesk {
	client := map[string]any{"id": "88", "objectName": "SevClient"}
	return &m6FakeSevdesk{
		nextID: 500,
		contacts: []map[string]any{
			{"id": "10", "sevClient": client, "category": map[string]any{"id": "3"}, "customerNumber": "1001", "name": "HMA Bau GmbH", "vatNumber": "DE123456789"},
			{"id": "11", "sevClient": client, "category": map[string]any{"id": "3"}, "customerNumber": "1001", "surename": "Max", "familyname": "Muster", "parent": ref("10")},
		},
		invoices: []map[string]any{
			{
				"id": "101", "sevClient": client, "invoiceNumber": "RE-SD-101", "invoiceType": "RE", "status": "200",
				"contact": ref("10"), "invoiceDate": "2026-11-05T00:00:00+01:00", "timeToPay": "14",
				"header": "sevDesk Rechnung", "currency": "EUR", "sumNet": "100.00", "sumTax": "19.00", "sumGross": "119.00", "paidAmount": "0.00",
				"taxRule": map[string]any{"id": "1"}, "contactPerson": map[string]any{"id": "55"},
			},
			{
				"id": "102", "sevClient": client, "invoiceNumber": "GS-SD-102", "invoiceType": "GS", "status": "200",
				"contact": ref("10"), "invoiceDate": "2026-11-06T00:00:00+01:00", "timeToPay": "0",
				"header": "sevDesk Gutschrift", "currency": "EUR", "sumNet": "-50.00", "sumTax": "-9.50", "sumGross": "-59.50", "paidAmount": "0.00",
				"taxRule": map[string]any{"id": "1"}, "contactPerson": map[string]any{"id": "55"},
			},
		},
		invoicePositions: []map[string]any{
			{"id": "1", "invoice": ref("101"), "positionNumber": "0", "name": "Beratung", "quantity": "1", "priceNet": "100.00", "taxRate": "19", "sumNet": "100.00"},
		},
		orders: []map[string]any{
			{"id": "201", "sevClient": client, "orderNumber": "AB-2026-01", "orderType": "AB", "status": "500", "contact": ref("10"), "orderDate": "2026-11-03T00:00:00+01:00", "header": "Auftragsbestätigung Bau", "currency": "EUR", "sumNet": "1000.00", "sumTax": "190.00", "sumGross": "1190.00"},
			{"id": "202", "sevClient": client, "orderNumber": "LI-2026-01", "orderType": "LI", "status": "500", "contact": ref("10"), "orderDate": "2026-11-04T00:00:00+01:00", "header": "Lieferschein Material", "currency": "EUR", "sumNet": "0.00", "sumTax": "0.00", "sumGross": "0.00"},
		},
		orderPositions: []map[string]any{
			{"id": "10", "order": ref("201"), "positionNumber": "0", "name": "Rohbau", "quantity": "1", "priceNet": "1000.00", "taxRate": "19", "sumNet": "1000.00"},
		},
		xmlByInvoice: map[string]string{
			"101": `<?xml version="1.0" encoding="UTF-8"?><rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"><rsm:ExchangedDocument><ram:ID>RE-SD-101</ram:ID></rsm:ExchangedDocument></rsm:CrossIndustryInvoice>`,
		},
	}
}

func (f *m6FakeSevdesk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 3 && parts[2] == "getPdf":
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{
			"content": base64.StdEncoding.EncodeToString([]byte("%PDF-1.5 " + parts[0] + "-" + parts[1])),
		}})
	case len(parts) == 3 && parts[0] == "Invoice" && parts[2] == "getXml":
		xmlDoc, ok := f.xmlByInvoice[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{
			"content": base64.StdEncoding.EncodeToString([]byte(xmlDoc)),
		}})
	case parts[0] == "StaticCountry":
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": []map[string]any{{"id": "1", "code": "de"}}})
	case parts[0] == "Unity":
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": []map[string]any{{"id": "9", "name": "Std", "translationCode": "UNITY_HOUR"}}})
	case r.Method == http.MethodPost && r.URL.Path == "/Invoice/Factory/saveInvoice":
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		inv := in["invoice"].(map[string]any)
		f.nextID++
		f.createdCount++
		id := strconv.Itoa(f.nextID)
		gross := "119.00"
		if f.overrideGross != "" {
			gross = f.overrideGross
		}
		f.invoices = append(f.invoices, map[string]any{
			"id": id, "sevClient": map[string]any{"id": "88", "objectName": "SevClient"},
			"invoiceNumber": "RE-SD-" + id, "invoiceType": "RE", "status": "200",
			"contact": inv["contact"], "invoiceDate": "2026-11-25T00:00:00+01:00", "timeToPay": "14",
			"header": inv["header"], "currency": "EUR", "sumNet": "100.00", "sumTax": "19.00", "sumGross": gross, "paidAmount": "0.00",
			"customerInternalNote": inv["customerInternalNote"],
			"taxRule":              map[string]any{"id": "1"}, "contactPerson": map[string]any{"id": "55"},
		})
		if f.dropAfterWrite {
			f.dropAfterWrite = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{"id": id}})
	case r.Method == http.MethodPost && len(parts) == 3 && parts[0] == "Invoice" && parts[2] == "cancelInvoice":
		origID := parts[1]
		f.nextID++
		f.cancelCount++
		stornoID := strconv.Itoa(f.nextID)
		f.invoices = append(f.invoices, map[string]any{
			"id": stornoID, "sevClient": map[string]any{"id": "88", "objectName": "SevClient"},
			"invoiceNumber": "ST-SD-" + stornoID, "invoiceType": "SR", "status": "1000",
			"contact": ref("10"), "origin": map[string]any{"id": origID, "objectName": "Invoice"},
			"invoiceDate": "2026-11-25T00:00:00+01:00", "header": "Storno", "currency": "EUR",
			"sumNet": "-100.00", "sumTax": "-19.00", "sumGross": "-119.00", "paidAmount": "0.00",
		})
		if f.dropAfterWrite {
			f.dropAfterWrite = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{"id": stornoID}})
	case r.Method == http.MethodPut && len(parts) == 3 && parts[0] == "Invoice" && parts[2] == "bookAmount":
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		in["invoiceId"] = parts[1]
		f.bookedPayments = append(f.bookedPayments, in)
		for _, inv := range f.invoices {
			if inv["id"] == parts[1] {
				inv["paidAmount"] = fmt.Sprintf("%.2f", in["amount"].(float64))
				inv["status"] = "1000"
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{}})
	default:
		var list []map[string]any
		switch parts[0] {
		case "Contact":
			list = f.contacts
		case "Invoice":
			list = f.invoices
		case "InvoicePos":
			list = f.invoicePositions
		case "Order":
			list = f.orders
		case "OrderPos":
			list = f.orderPositions
		default:
			list = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total": len(list), "objects": list})
	}
}

func TestM6SevdeskCommandsXMLCreditNotesPaymentsDocsAndCutover(t *testing.T) {
	e := setup(t)
	fk := newM6FakeSevdesk()
	srv := httptest.NewServer(fk)
	defer srv.Close()

	s := &syncer.Syncer{
		Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Client: func(tok string) *sevdesk.Client { return sevdesk.New(srv.URL, tok).WithRetry(0) },
	}

	// 1. sevDesk verbinden und Erstabgleich ausführen.
	st, impact := e.do("GET", "/v1/integrations/sevdesk/impact", userA, tenantA, "")
	e.expect(200, st, impact)
	st, conn := e.do("PUT", "/v1/integrations/sevdesk", userA, tenantA, fmt.Sprintf(`{"token":%q,"confirm":%q}`, token, impact["confirm"]))
	e.expect(200, st, conn)
	if worked, err := s.Once(context.Background()); err != nil || !worked {
		t.Fatalf("initial sync failed: worked=%v err=%v", worked, err)
	}

	// Native Rechnungsstellung ist bei sevDesk-Führung gesperrt (409 billing_managed_externally).
	st, custList := e.do("GET", "/v1/customers", userA, tenantA, "")
	e.expect(200, st, custList)
	custID := custList["items"].([]any)[0].(map[string]any)["id"].(string)
	st, blocked := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Blockiert","items":[{"name":"Test","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, custID))
	if st != http.StatusConflict || blocked["code"] != "billing_managed_externally" {
		t.Fatalf("native invoice must be blocked under sevDesk: %d %v", st, blocked)
	}

	// 2. Gutschrift (GS) & authentisches E-Rechnungs-XML aus sevDesk prüfen.
	st, invPage := e.do("GET", "/v1/invoices", userA, tenantA, "")
	e.expect(200, st, invPage)
	var inv101ID, gs102ID string
	for _, raw := range invPage["items"].([]any) {
		m := raw.(map[string]any)
		if m["number"] == "RE-SD-101" {
			inv101ID = m["id"].(string)
		}
		if m["number"] == "GS-SD-102" {
			gs102ID = m["id"].(string)
			if m["type"] != "credit_note" {
				t.Fatalf("sevDesk GS must map to credit_note, got %v", m["type"])
			}
		}
	}
	if inv101ID == "" || gs102ID == "" {
		t.Fatalf("expected RE-SD-101 and GS-SD-102, got %v", invPage)
	}
	rXML := e.raw("GET", "/v1/invoices/"+inv101ID+"/xrechnung", userA, tenantA, "", "", nil)
	if rXML.Code != http.StatusOK || !strings.Contains(rXML.Body.String(), "CrossIndustryInvoice") || !strings.Contains(rXML.Body.String(), "RE-SD-101") {
		t.Fatalf("expected archived sevDesk XML for RE-SD-101: %d %s", rXML.Code, rXML.Body.String())
	}

	// 3. Auftragsbestätigungen (AB) & Lieferscheine (LI) inkl. PDF & Mandantentrennung prüfen.
	st, extDocs := e.do("GET", "/v1/external-documents", userA, tenantA, "")
	e.expect(200, st, extDocs)
	if len(extDocs["items"].([]any)) != 2 {
		t.Fatalf("expected 2 external documents (AB + LI), got %v", extDocs)
	}
	abDocID := extDocs["items"].([]any)[0].(map[string]any)["id"].(string)
	rDocPDF := e.raw("GET", "/v1/external-documents/"+abDocID+"/pdf", userA, tenantA, "", "", nil)
	if rDocPDF.Code != http.StatusOK || !bytes.HasPrefix(rDocPDF.Body.Bytes(), []byte("%PDF-1.5 Order-")) {
		t.Fatalf("expected archived AB/LI PDF, got %d %q", rDocPDF.Code, rDocPDF.Body.String())
	}
	if rOther := e.raw("GET", "/v1/external-documents/"+abDocID+"/pdf", userB, tenantB, "", "", nil); rOther.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant external doc PDF must be 404, got %d", rOther.Code)
	}

	// 4. Rechnung über sevDesk mit simuliertem 502-Timeout nach dem Schreiben -> Wiederholung erzeugt KEINE Doppelrechnung!
	fk.mu.Lock()
	fk.dropAfterWrite = true
	fk.mu.Unlock()
	st, cmdCreate := e.do("POST", "/v1/integrations/sevdesk/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Projektphase 1","date":"2026-11-25","taxRegime":"standard","items":[{"name":"Entwicklung","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]}`, custID))
	e.expect(202, st, cmdCreate)
	// Erster Lauf: sevDesk legt an, wirft 502 -> Auftrag bleibt pending (attempts=1).
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("first command run err: %v", err)
	}
	// Backoff im Test auf sofort fällig setzen und zweiten Lauf ausführen -> sucht zuerst per Marker, findet bestehende Rechnung!
	if _, err := e.owner.Exec(context.Background(), `UPDATE sevdesk_commands SET next_attempt_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("retry command run err: %v", err)
	}
	if fk.createdCount != 1 {
		t.Fatalf("timeout + retry must NEVER create duplicate invoice in sevDesk, got createdCount=%d", fk.createdCount)
	}
	st, cmds := e.do("GET", "/v1/integrations/sevdesk/commands", userA, tenantA, "")
	e.expect(200, st, cmds)
	if cmds["items"].([]any)[0].(map[string]any)["status"] != "synced" {
		t.Fatalf("expected command status synced after idempotent retry: %v", cmds)
	}
	newExternalID := cmds["items"].([]any)[0].(map[string]any)["externalId"].(string)

	// 5. Steuerabweichung zwischen Manduo-Vorschau und sevDesk -> Vorgang stoppt mit status=conflict!
	fk.mu.Lock()
	fk.overrideGross = "199.00"
	fk.mu.Unlock()
	st, cmdConflict := e.do("POST", "/v1/integrations/sevdesk/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Abweichung","date":"2026-11-25","taxRegime":"standard","items":[{"name":"Test","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]}`, custID))
	e.expect(202, st, cmdConflict)
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("conflict run err: %v", err)
	}
	st, cmds = e.do("GET", "/v1/integrations/sevdesk/commands", userA, tenantA, "")
	if cmds["items"].([]any)[0].(map[string]any)["status"] != "conflict" {
		t.Fatalf("expected conflict when sevDesk gross diverges from preview: %v", cmds)
	}
	fk.mu.Lock()
	fk.overrideGross = ""
	fk.mu.Unlock()

	// 6. Bidirektionaler Zahlungsstatus: Online-Zahlung auf Verrechnungskonto "4711" -> genau einmal nach sevDesk gemeldet.
	st, prov := e.do("PUT", "/v1/payment-providers", userA, tenantA,
		`{"provider":"stripe","apiKey":"sk_test_m6","webhookSecret":"whsec_m6_secret","clearingAccount":"4711"}`)
	e.expect(200, st, prov)
	st, checkout := e.do("POST", "/v1/invoices/"+inv101ID+"/checkout", userA, tenantA, `{"provider":"stripe","amountCents":11900}`)
	e.expect(201, st, checkout)
	payload := fmt.Sprintf(`{"eventType":"payment.succeeded","externalId":%q,"feeCents":250}`, checkout["externalId"])
	req := httptest.NewRequest("POST", "/v1/webhooks/payments/stripe/"+tenantA, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Payment-Signature", billing.SignPaymentWebhook("whsec_m6_secret", []byte(payload)))
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("payment webhook failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("payment sync failed: %v", err)
	}
	// Zweiter Lauf darf NICHT doppelt buchen!
	st, _ = e.do("POST", "/v1/integrations/sevdesk/sync", userA, tenantA, "")
	e.expect(200, st, nil)
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if len(fk.bookedPayments) != 1 || fk.bookedPayments[0]["checkAccount"].(map[string]any)["id"] != "4711" {
		t.Fatalf("expected exactly 1 clearing-account payment booking to sevDesk, got %v", fk.bookedPayments)
	}

	// 7. Die bezahlte Rechnung bleibt erhalten. Die neue offene Rechnung kann storniert werden.
	st, paidCancel := e.do("POST", "/v1/integrations/sevdesk/invoices/"+inv101ID+"/cancel", userA, tenantA, "")
	e.expect(http.StatusConflict, st, paidCancel)
	st, afterSync := e.do("GET", "/v1/invoices", userA, tenantA, "")
	e.expect(http.StatusOK, st, afterSync)
	var unpaidID, queuedID, queuedExternalID string
	for _, item := range afterSync["items"].([]any) {
		invoice := item.(map[string]any)
		number := invoice["number"].(string)
		if invoice["status"] != "open" || !strings.HasPrefix(number, "RE-SD-") {
			continue
		}
		if number == "RE-SD-"+newExternalID {
			unpaidID = invoice["id"].(string)
		} else {
			queuedID = invoice["id"].(string)
			queuedExternalID = strings.TrimPrefix(number, "RE-SD-")
		}
	}
	if unpaidID == "" {
		t.Fatalf("expected synced unpaid invoice RE-SD-%s", newExternalID)
	}
	// Simulierter 502-Timeout nach dem Schreiben führt zu keiner Doppelstornierung.
	fk.mu.Lock()
	fk.dropAfterWrite = true
	fk.mu.Unlock()
	st, cmdCancel := e.do("POST", "/v1/integrations/sevdesk/invoices/"+unpaidID+"/cancel", userA, tenantA, "")
	e.expect(202, st, cmdCancel)
	// Offener Auftrag blockiert Stichtagswechsel!
	st, cutoverBlocked := e.do("POST", "/v1/integrations/sevdesk/cutover", userA, tenantA, `{"targetMaster":"manduo","cutoverDate":"2026-12-01","numberPrefix":"MRE"}`)
	if st != http.StatusConflict || cutoverBlocked["code"] != "cutover_blockers_present" {
		t.Fatalf("pending sevDesk command must block cutover: %d %v", st, cutoverBlocked)
	}
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("cancel first run err: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE sevdesk_commands SET next_attempt_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("cancel retry run err: %v", err)
	}
	if fk.cancelCount != 1 {
		t.Fatalf("timeout + retry must NEVER duplicate cancellation in sevDesk, got cancelCount=%d", fk.cancelCount)
	}
	if queuedID == "" {
		t.Fatal("expected another open invoice for the queued cancellation")
	}
	st, queued := e.do("POST", "/v1/integrations/sevdesk/invoices/"+queuedID+"/cancel", userA, tenantA, "")
	e.expect(http.StatusAccepted, st, queued)
	fk.mu.Lock()
	for _, invoice := range fk.invoices {
		if invoice["id"] == queuedExternalID {
			invoice["status"] = "1000"
			break
		}
	}
	fk.mu.Unlock()
	if _, err := s.Once(context.Background()); err != nil {
		t.Fatalf("cancel after payment run err: %v", err)
	}
	st, cmds = e.do("GET", "/v1/integrations/sevdesk/commands", userA, tenantA, "")
	e.expect(http.StatusOK, st, cmds)
	latest := cmds["items"].([]any)[0].(map[string]any)
	if fk.cancelCount != 1 || latest["id"] != queued["id"] || latest["status"] != "rejected" {
		t.Fatalf("expected queued cancellation for a now-paid invoice to be rejected: %v", latest)
	}

	// 8. Stichtagswechsel in beide Richtungen: sevDesk -> Manduo (neuer Nummernkreis MRE, ohne Datenverlust) -> sevDesk.
	st, cutStatus := e.do("GET", "/v1/integrations/sevdesk/cutover", userA, tenantA, "")
	e.expect(200, st, cutStatus)
	if cutStatus["ready"] != true || cutStatus["currentMaster"] != "sevdesk" {
		t.Fatalf("expected cutover ready after resolving pending commands: %v", cutStatus)
	}
	st, toManduo := e.do("POST", "/v1/integrations/sevdesk/cutover", userA, tenantA,
		`{"targetMaster":"manduo","cutoverDate":"2026-12-01","numberPrefix":"MRE"}`)
	e.expect(200, st, toManduo)
	if toManduo["currentMaster"] != "manduo" || toManduo["invoicePrefix"] != "MRE" {
		t.Fatalf("unexpected cutover to manduo: %v", toManduo)
	}
	// Neue native Manduo-Rechnung nutzt den neuen Nummernkreis MRE-YYYY-NNNN; alte sevDesk-Belege bleiben erhalten!
	st, nativeInv := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Nach Stichtag","date":"2026-12-02","taxRegime":"standard","items":[{"name":"Support","quantityMilli":1000,"priceCents":20000,"taxRate":1900}]}`, custID))
	e.expect(201, st, nativeInv)
	if !strings.HasPrefix(nativeInv["number"].(string), "MRE-") {
		t.Fatalf("expected new invoice prefix MRE-, got %v", nativeInv["number"])
	}
	// Wechsel zurück nach sevDesk (ohne Wipe historischer Manduo-Belege!).
	st, backToSev := e.do("POST", "/v1/integrations/sevdesk/cutover", userA, tenantA,
		fmt.Sprintf(`{"targetMaster":"sevdesk","cutoverDate":"2026-12-15","token":%q}`, token))
	e.expect(200, st, backToSev)
	if backToSev["currentMaster"] != "sevdesk" || len(backToSev["history"].([]any)) != 2 {
		t.Fatalf("expected bidirectional cutover history with 2 entries: %v", backToSev)
	}
}
