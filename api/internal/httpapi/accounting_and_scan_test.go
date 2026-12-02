package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccountingMasterDataBankScoreAndReceiptScan(t *testing.T) {
	e := setupSales(t)

	// 1) Zahlungskonten & Zahlungsmethoden werden automatisch geseeded.
	st, accList := e.do("GET", "/v1/payment-accounts", userA, tenantA, "")
	e.expect(http.StatusOK, st, accList)
	accounts := accList["items"].([]any)
	if len(accounts) < 3 {
		t.Fatalf("expected seeded default payment accounts, got %d", len(accounts))
	}
	defaultAccID := accounts[0].(map[string]any)["id"].(string)

	st, customAcc := e.do("POST", "/v1/payment-accounts", userA, tenantA, `{
		"name":"Steuern",
		"accountType":"online",
		"openingBalanceCents":100000
	}`)
	e.expect(http.StatusCreated, st, customAcc)
	customAccID := customAcc["id"].(string)

	st, defAcc := e.do("POST", "/v1/payment-accounts/"+customAccID+"/default", userA, tenantA, "")
	e.expect(http.StatusOK, st, defAcc)
	if defAcc["isDefault"] != true {
		t.Fatalf("expected custom account to become default: %v", defAcc)
	}

	st, pmList := e.do("GET", "/v1/payment-methods", userA, tenantA, "")
	e.expect(http.StatusOK, st, pmList)
	if len(pmList["items"].([]any)) < 6 {
		t.Fatalf("expected seeded default payment methods, got %d", len(pmList["items"].([]any)))
	}

	// 2) Kostenstelle anlegen.
	st, cc := e.do("POST", "/v1/cost-centers", userA, tenantA, `{"name":"IT-Infrastruktur","number":"KST-100"}`)
	e.expect(http.StatusCreated, st, cc)
	ccID := cc["id"].(string)

	// 3) Kunde anlegen und Debitoren-/Kreditorennummer pflegen.
	st, bp := e.do("PUT", "/v1/billing-profile", userA, tenantA, `{
		"name":"Manduo GmbH",
		"street":"Musterweg 1",
		"postalCode":"10115",
		"city":"Berlin",
		"vatId":"DE123456789",
		"email":"info@manduo.test",
		"iban":"DE89370400440532013000",
		"registryCourt":"Amtsgericht Berlin",
		"commercialRegisterNumber":"HRB 123456",
		"profitMethod":"eur",
		"estimatedProfitTaxBps":3000,
		"chartOfAccounts":"SKR04",
		"priceInputMode":"gross"
	}`)
	e.expect(http.StatusOK, st, bp)
	if bp["chartOfAccounts"] != "SKR04" || bp["profitMethod"] != "eur" || bp["priceInputMode"] != "gross" || bp["estimatedProfitTaxBps"] != float64(3000) {
		t.Fatalf("unexpected accounting settings on billing profile: %v", bp)
	}

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind":"organization",
		"name":"HMA Bau GmbH",
		"email":"bau@hma.test",
		"street":"Bauweg 5",
		"postalCode":"80331",
		"city":"München",
		"country":"DE"
	}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)

	st, party := e.do("PUT", "/v1/accounting/parties/"+custID, userA, tenantA, `{
		"debtorNumber":"10042",
		"creditorNumber":"70042",
		"isVendor":true
	}`)
	e.expect(http.StatusOK, st, party)
	if party["debtorNumber"] != "10042" || party["creditorNumber"] != "70042" || party["isVendor"] != true {
		t.Fatalf("unexpected accounting party: %v", party)
	}

	// 4) Rechnung erstellen (für Top-Kunden, Top-Produkte & Bank-Zuordnung).
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"title":"Website-Relaunch",
		"date":"2026-11-10",
		"dueDate":"2026-11-24",
		"items":[
			{"name":"Professionelle Website","unit":"Stk","quantityMilli":1000,"priceCents":67500,"taxRate":1900}
		]
	}`)
	e.expect(http.StatusCreated, st, inv)
	invID := inv["id"].(string)

	// 5) Beleg-Scan (XRechnung UBL XML) über multipart/form-data testen.
	xrechnungXML := `<?xml version="1.0" encoding="UTF-8"?>
<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
         xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
         xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2">
  <cbc:ID>HETZ-2026-991</cbc:ID>
  <cbc:IssueDate>2026-11-15</cbc:IssueDate>
  <cbc:DueDate>2026-11-29</cbc:DueDate>
  <cac:AccountingSupplierParty>
    <cac:Party>
      <cac:PartyName><cbc:Name>Hetzner Online GmbH</cbc:Name></cac:PartyName>
    </cac:Party>
  </cac:AccountingSupplierParty>
  <cac:TaxTotal>
    <cbc:TaxAmount currencyID="EUR">19.00</cbc:TaxAmount>
    <cac:TaxSubtotal>
      <cac:TaxCategory><cbc:Percent>19</cbc:Percent></cac:TaxCategory>
    </cac:TaxSubtotal>
  </cac:TaxTotal>
  <cac:LegalMonetaryTotal>
    <cbc:TaxExclusiveAmount currencyID="EUR">100.00</cbc:TaxExclusiveAmount>
    <cbc:PayableAmount currencyID="EUR">119.00</cbc:PayableAmount>
  </cac:LegalMonetaryTotal>
</Invoice>`

	scanStatus, scanRes := uploadMultipartJSON(t, e.h, "POST", "/v1/expenses/scan", userA, tenantA, "hetzner-invoice.xml", "application/xml", []byte(xrechnungXML))
	if scanStatus != http.StatusOK {
		t.Fatalf("expected 200 on scan, got %d: %v", scanStatus, scanRes)
	}
	if scanRes["source"] != "xml" || scanRes["reference"] != "HETZ-2026-991" || scanRes["vendor"] != "Hetzner Online GmbH" || scanRes["grossCents"] != float64(11900) {
		t.Fatalf("unexpected receipt scan result: %v", scanRes)
	}

	// 6) Mehrzeiligen Beleg mit Kostenstelle anlegen & Belegdatei anhängen + abrufen.
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"voucherType":"expense",
		"title":"Cloud-Server November",
		"vendor":"Hetzner Online GmbH",
		"category":"Hosting & Cloud",
		"expenseDate":"2026-11-15",
		"costCenterId":"`+ccID+`",
		"paymentAccountId":"`+defaultAccID+`",
		"tags":["Server","Q4"],
		"items":[
			{"category":"Hosting, Domains & Cloud","accountCode":"6806","description":"Dedicated Server","netCents":10000,"taxRate":1900}
		],
		"status":"paid",
		"reference":"HETZ-2026-991"
	}`)
	e.expect(http.StatusCreated, st, exp)
	expID := exp["id"].(string)

	upStatus, upRes := uploadMultipartJSON(t, e.h, "PUT", "/v1/expenses/"+expID+"/receipt", userA, tenantA, "hetzner-invoice.xml", "application/xml", []byte(xrechnungXML))
	if upStatus != http.StatusOK || upRes["hasReceipt"] != true {
		t.Fatalf("expected receipt upload 200 with hasReceipt=true, got %d: %v", upStatus, upRes)
	}

	// Belegdatei herunterladen.
	req := httptest.NewRequest("GET", "/v1/expenses/"+expID+"/receipt", nil)
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("HETZ-2026-991")) {
		t.Fatalf("unexpected receipt download: status=%d len=%d", rec.Code, rec.Body.Len())
	}

	// 7) Zwei Bank-Transaktionen anlegen, eine zuordnen -> Buchhaltungsscore = 50 %.
	st, tx1 := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{
		"paymentAccountId":"`+defaultAccID+`",
		"bookingDate":"2026-11-16",
		"counterparty":"HMA Bau GmbH",
		"purpose":"Zahlung Website",
		"amountCents":80325
	}`)
	e.expect(http.StatusCreated, st, tx1)
	tx1ID := tx1["id"].(string)

	st, tx2 := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{
		"paymentAccountId":"`+defaultAccID+`",
		"bookingDate":"2026-11-16",
		"counterparty":"Hetzner Online GmbH",
		"purpose":"Serverrechnung",
		"amountCents":-11900
	}`)
	e.expect(http.StatusCreated, st, tx2)

	st, matched := e.do("POST", "/v1/bank-transactions/"+tx1ID+"/match", userA, tenantA, `{"invoiceId":"`+invID+`"}`)
	e.expect(http.StatusOK, st, matched)
	if matched["matched"] != true {
		t.Fatalf("expected matched=true: %v", matched)
	}

	// 8) Finanz-Dashboard mit period=12m & widgetRange=year prüfen.
	st, dash := e.do("GET", "/v1/dashboard/finance?year=2026&period=12m&widgetRange=year", userA, tenantA, "")
	e.expect(http.StatusOK, st, dash)
	if dash["accountingScorePercent"] != float64(50) || dash["unmatchedTransactionsCount"] != float64(1) {
		t.Fatalf("expected 50%% score and 1 unmatched tx, got score=%v unmatched=%v", dash["accountingScorePercent"], dash["unmatchedTransactionsCount"])
	}
	if len(dash["topCustomers"].([]any)) == 0 {
		t.Fatalf("expected non-empty topCustomers")
	}
	if len(dash["topExpenseCategories"].([]any)) == 0 {
		t.Fatalf("expected non-empty topExpenseCategories")
	}
	if len(dash["topProducts"].([]any)) == 0 {
		t.Fatalf("expected non-empty topProducts")
	}
	if len(dash["activities"].([]any)) == 0 {
		t.Fatalf("expected non-empty activities")
	}
}

func uploadMultipartJSON(t *testing.T, h http.Handler, method, path, subject, tenant, filename, mimeType string, data []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Dev-Subject", subject)
	req.Header.Set("X-Manduo-Tenant", tenant)
	_ = mimeType
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestCustomerPaymentMethod(t *testing.T) {
	e := setup(t)
	status, customer := e.do(http.MethodPost, "/v1/customers", userA, tenantA, org)
	e.expect(http.StatusCreated, status, customer)
	customerPath := "/v1/customers/" + customer["id"].(string)
	if customer["paymentMethodId"] != nil {
		t.Fatalf("new customer has a payment method: %v", customer["paymentMethodId"])
	}
	status, method := e.do(http.MethodPost, "/v1/payment-methods", userA, tenantA, `{"name":"Auf Rechnung"}`)
	e.expect(http.StatusCreated, status, method)
	methodID := method["id"].(string)
	status, foreignMethod := e.do(http.MethodPost, "/v1/payment-methods", userB, tenantB, `{"name":"Andere Überweisung"}`)
	e.expect(http.StatusCreated, status, foreignMethod)

	put := func(want int, body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, customerPath+"/payment-method", bytes.NewBufferString(body))
		req.Header.Set("X-Dev-Subject", userA)
		req.Header.Set("X-Manduo-Tenant", tenantA)
		res := httptest.NewRecorder()
		e.h.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("PUT payment-method: got %d, want %d: %s", res.Code, want, res.Body)
		}
	}
	assertMethod := func(want any) {
		t.Helper()
		status, details := e.do(http.MethodGet, customerPath+"/crm", userA, tenantA, "")
		e.expect(http.StatusOK, status, details)
		if got := details["customer"].(map[string]any)["paymentMethodId"]; got != want {
			t.Fatalf("paymentMethodId = %v, want %v", got, want)
		}
	}
	put(http.StatusNoContent, `{"paymentMethodId":"`+methodID+`"}`)
	assertMethod(methodID)
	put(http.StatusUnprocessableEntity, `{"paymentMethodId":"`+foreignMethod["id"].(string)+`"}`)
	put(http.StatusUnprocessableEntity, `{}`)
	assertMethod(methodID)
	put(http.StatusNoContent, `{"paymentMethodId":null}`)
	assertMethod(nil)

	put(http.StatusNoContent, `{"paymentMethodId":"`+methodID+`"}`)
	req := httptest.NewRequest(http.MethodDelete, "/v1/payment-methods/"+methodID, nil)
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	res := httptest.NewRecorder()
	e.h.ServeHTTP(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("DELETE payment method: %d %s", res.Code, res.Body)
	}
	assertMethod(nil)
}

func TestEstimatedProfitTaxSetting(t *testing.T) {
	e := setup(t)
	const path = "/v1/billing-profile"
	st, invalid := e.do("PUT", path, userA, tenantA, `{"estimatedProfitTaxBps":10001}`)
	e.expect(http.StatusUnprocessableEntity, st, invalid)
	st, configured := e.do("PUT", path, userA, tenantA, `{"estimatedProfitTaxBps":3050}`)
	e.expect(http.StatusOK, st, configured)
	st, preserved := e.do("PUT", path, userA, tenantA, `{"name":"Neuer Firmenname"}`)
	e.expect(http.StatusOK, st, preserved)
	if preserved["estimatedProfitTaxBps"] != float64(3050) {
		t.Fatalf("profit tax rate not preserved: %v", preserved)
	}
	st, disabled := e.do("PUT", path, userA, tenantA, `{"estimatedProfitTaxBps":0}`)
	e.expect(http.StatusOK, st, disabled)
	if disabled["estimatedProfitTaxBps"] != float64(0) {
		t.Fatalf("profit tax rate not disabled: %v", disabled)
	}
}

func TestContactRelationshipViews(t *testing.T) {
	e := setup(t)
	status, combined := e.do("POST", "/v1/customers", userA, tenantA,
		`{"kind":"organization","name":"Kontakttest unzulässig","customerType":"both"}`)
	e.expect(http.StatusUnprocessableEntity, status, combined)

	for _, kind := range []string{"customer", "supplier", "lead"} {
		status, contact := e.do("POST", "/v1/customers", userA, tenantA,
			`{"kind":"organization","name":"Kontakttest `+kind+`","customerType":"`+kind+`"}`)
		e.expect(http.StatusCreated, status, contact)
		if contact["customerType"] != kind {
			t.Fatalf("expected relation %s: %v", kind, contact)
		}
	}

	// Kombinierte Beziehungen aus Bestandsdaten bleiben in beiden Ansichten auffindbar.
	status, legacy := e.do("POST", "/v1/customers", userA, tenantA,
		`{"kind":"organization","name":"Kontakttest Bestand"}`)
	e.expect(http.StatusCreated, status, legacy)
	status, profile := e.do("PUT", "/v1/customers/"+legacy["id"].(string)+"/crm", userA, tenantA,
		`{"profile":{"customerType":"both"}}`)
	e.expect(http.StatusOK, status, profile)
	for _, check := range []struct {
		filter string
		total  float64
	}{{"customer,both", 2}, {"supplier,both", 2}, {"lead", 1}} {
		status, page := e.do("GET", "/v1/customers?search=Kontakttest&customerType="+check.filter, userA, tenantA, "")
		e.expect(http.StatusOK, status, page)
		if page["total"] != check.total {
			t.Fatalf("filter %s: %v", check.filter, page)
		}
	}
}

func TestSaveEstimatedProfitTaxIndependently(t *testing.T) {
	e := setup(t)
	const profilePath = "/v1/billing-profile"
	path := profilePath + "/profit-tax"
	st, profile := e.do(http.MethodPut, profilePath, userA, tenantA, `{"name":"Firma Test","taxRegime":"standard","defaultVatRate":700}`)
	e.expect(http.StatusOK, st, profile)

	save := func(body string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, path, bytes.NewBufferString(body))
		req.Header.Set("X-Dev-Subject", userA)
		req.Header.Set("X-Manduo-Tenant", tenantA)
		res := httptest.NewRecorder()
		e.h.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("save estimate: got %d, want %d: %s", res.Code, want, res.Body)
		}
	}
	save(`{"estimatedProfitTaxBps":3000}`, http.StatusNoContent)
	save(`{}`, http.StatusUnprocessableEntity)
	save(`{"estimatedProfitTaxBps":10001}`, http.StatusUnprocessableEntity)

	st, settings := e.do(http.MethodGet, "/v1/tax-settings", userA, tenantA, "")
	e.expect(http.StatusOK, st, settings)
	saved := settings["profile"].(map[string]any)
	if saved["estimatedProfitTaxBps"] != float64(3000) ||
		saved["name"] != "Firma Test" || saved["defaultVatRate"] != float64(700) {
		t.Fatalf("saving estimate changed the invoice profile: %v", saved)
	}

	save(`{"estimatedProfitTaxBps":0}`, http.StatusNoContent)
	st, profile = e.do(http.MethodGet, profilePath, userA, tenantA, "")
	e.expect(http.StatusOK, st, profile)
	if profile["estimatedProfitTaxBps"] != float64(0) {
		t.Fatalf("expected estimate to reset to zero: %v", profile)
	}
}
