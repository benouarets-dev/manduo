package httpapi

import (
	"net/http"
	"testing"
)

func TestCustomerCRMProfileNotesPricesAndAnalytics(t *testing.T) {
	e := setupSales(t)

	st, bp := e.do("PUT", "/v1/billing-profile", userA, tenantA, `{
		"name":"Manduo GmbH",
		"street":"Musterweg 1",
		"postalCode":"10115",
		"city":"Berlin",
		"vatId":"DE123456789",
		"email":"info@manduo.test",
		"iban":"DE89370400440532013000"
	}`)
	e.expect(http.StatusOK, st, bp)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind":"organization",
		"name":"Muster IT GmbH",
		"email":"info@muster-it.de",
		"street":"Hauptstraße 1",
		"postalCode":"10115",
		"city":"Berlin",
		"country":"DE"
	}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)

	// 1) Erweitertes CRM-Profil speichern (Adressen, Kontaktdetails, Zahlungsdaten, Konditionen, eigene Felder, Tags).
	st, crm := e.do("PUT", "/v1/customers/"+custID+"/crm", userA, tenantA, `{
		"profile":{
			"nameAddition":"Zweigniederlassung Nord",
			"customerType":"both",
			"eInvoiceDefault":true,
			"debtorNumber":"10100",
			"creditorNumber":"70100",
			"addresses":[
				{"kind":"billing","street":"Hauptstraße 1","postalCode":"10115","city":"Berlin","country":"DE"},
				{"kind":"shipping","street":"Lagerweg 9","postalCode":"20095","city":"Hamburg","country":"DE"}
			],
			"phones":[{"value":"+49 30 12345","label":"work"},{"value":"+49 170 99999","label":"mobile"}],
			"emails":[{"value":"info@muster-it.de","label":"work"},{"value":"rechnung@muster-it.de","label":"billing"}],
			"websites":[{"value":"https://muster-it.de","label":"work"}],
			"iban":"DE89370400440532013000",
			"bic":"COBADEFFXXX",
			"taxNumber":"220/204/10381",
			"showVatId":true,
			"skontoDays":7,
			"skontoPercent":2,
			"paymentTermDays":14,
			"discountValue":5,
			"discountUnit":"percent",
			"customFields":[{"key":"Vertrags-ID","value":"SLA-2026-01"}],
			"tags":["VIP","SLA"],
			"description":"Langjähriger IT-Partner"
		}
	}`)
	e.expect(http.StatusOK, st, crm)
	prof := crm["profile"].(map[string]any)
	if prof["eInvoiceDefault"] != true || prof["debtorNumber"] != "10100" || prof["paymentTermDays"] != float64(14) {
		t.Fatalf("unexpected CRM profile: %v", prof)
	}
	if len(prof["addresses"].([]any)) != 2 || len(prof["emails"].([]any)) != 2 || len(prof["tags"].([]any)) != 2 {
		t.Fatalf("expected 2 addresses, 2 emails, 2 tags: %v", prof)
	}

	// 2) Verlaufsnotiz hinzufügen.
	st, note := e.do("POST", "/v1/customers/"+custID+"/notes", userA, tenantA, `{"body":"Telefonat wegen neuem Server-Projekt."}`)
	e.expect(http.StatusCreated, st, note)
	noteID := note["id"].(string)

	// 3) Artikel & kundenindividuellen Preis anlegen.
	st, art := e.do("POST", "/v1/articles", userA, tenantA, `{
		"number":"ART-CRM-1",
		"name":"Wartungspaket Pro",
		"unit":"Monat",
		"priceCents":25000,
		"taxRate":1900
	}`)
	e.expect(http.StatusCreated, st, art)
	artID := art["id"].(string)

	st, cp := e.do("POST", "/v1/customers/"+custID+"/prices", userA, tenantA, `{
		"articleId":"`+artID+`",
		"customPriceCents":19900,
		"note":"Rahmenvertrag 2026"
	}`)
	e.expect(http.StatusOK, st, cp)
	if cp["customPriceCents"] != float64(19900) || cp["standardPriceCents"] != float64(25000) {
		t.Fatalf("unexpected customer price: %v", cp)
	}

	// 4) Zwei Rechnungen anlegen (eine bezahlt, eine überfällig) und Kunden-Analytics prüfen.
	st, inv1 := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"title":"Wartung Q1",
		"date":"2026-02-10",
		"dueDate":"2026-02-24",
		"items":[{"articleId":"`+artID+`","name":"Wartungspaket Pro","unit":"Monat","quantityMilli":1000,"priceCents":20000,"taxRate":1900}]
	}`)
	e.expect(http.StatusCreated, st, inv1)
	inv1ID := inv1["id"].(string)

	st, paid := e.do("POST", "/v1/invoices/"+inv1ID+"/payment", userA, tenantA, `{"amountCents":23800}`)
	e.expect(http.StatusOK, st, paid)

	st, inv2 := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"title":"Wartung Q2",
		"date":"2026-05-01",
		"dueDate":"2026-05-15",
		"items":[{"articleId":"`+artID+`","name":"Wartungspaket Pro","unit":"Monat","quantityMilli":2000,"priceCents":20000,"taxRate":1900}]
	}`)
	e.expect(http.StatusCreated, st, inv2)

	st, rep := e.do("GET", "/v1/customers/"+custID+"/analytics?year=2026", userA, tenantA, "")
	e.expect(http.StatusOK, st, rep)

	// Gesamtumsatz netto = 200 € + 400 € = 60.000 Cent; bezahlt = 23.800 Cent; offen = 47.600 Cent.
	if rep["totalRevenueNetCents"] != float64(60000) || rep["paidGrossCents"] != float64(23800) || rep["openGrossCents"] != float64(47600) {
		t.Fatalf("unexpected analytics totals: net=%v paid=%v open=%v", rep["totalRevenueNetCents"], rep["paidGrossCents"], rep["openGrossCents"])
	}
	if rep["invoiceCount"] != float64(2) || rep["openCount"] != float64(1) {
		t.Fatalf("unexpected counts: inv=%v open=%v", rep["invoiceCount"], rep["openCount"])
	}
	if len(rep["topArticles"].([]any)) != 1 {
		t.Fatalf("expected 1 top article, got %v", rep["topArticles"])
	}
	if len(rep["timeline"].([]any)) < 3 {
		t.Fatalf("expected timeline with note + invoices, got %d", len(rep["timeline"].([]any)))
	}

	st, expense := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"title":"Eingangsbeleg",
		"vendor":"Muster IT GmbH",
		"reference":"EB-2026-11",
		"expenseDate":"2026-05-10",
		"netCents":1000,
		"status":"paid"
	}`)
	e.expect(http.StatusCreated, st, expense)
	filesPath := "/v1/customers/" + custID + "/files"
	st, page := e.do("GET", filesPath+"?include=records&limit=2", userA, tenantA, "")
	e.expect(http.StatusOK, st, page)
	items := page["items"].([]any)
	if page["total"] != float64(3) || len(items) != 2 ||
		items[0].(map[string]any)["id"] != expense["id"] ||
		items[1].(map[string]any)["id"] != inv2["id"] {
		t.Fatalf("expected one ordered and paginated list of invoices and expenses: %v", page)
	}
	st, search := e.do("GET", filesPath+"?include=records&kind=expense&search=EB-2026-11", userA, tenantA, "")
	e.expect(http.StatusOK, st, search)
	if search["total"] != float64(1) || search["items"].([]any)[0].(map[string]any)["reference"] != "EB-2026-11" {
		t.Fatalf("expected the expense by type and reference: %v", search)
	}
	st, files := e.do("GET", filesPath, userA, tenantA, "")
	e.expect(http.StatusOK, st, files)
	if files["total"] != float64(0) {
		t.Fatalf("expected the default file list to exclude financial records: %v", files)
	}

	// 5) Notiz löschen prüfen.
	st, del := e.do("DELETE", "/v1/customers/"+custID+"/notes/"+noteID, userA, tenantA, "")
	e.expect(http.StatusNoContent, st, del)
}
