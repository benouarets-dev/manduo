package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

func TestInvoiceExternalReferenceAndQuoteFooterAndBoldItems(t *testing.T) {
	e := setupSales(t)

	// Vollständigen Kunden mit Anschrift anlegen (erforderlich für native ZUGFeRD-Rechnung).
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind":"organization",
		"name":"Kunde Test GmbH",
		"email":"kunde@test.de",
		"street":"Kundenweg 5",
		"postalCode":"80331",
		"city":"München",
		"country":"DE"
	}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)

	// 1) Angebot mit Kopf- & Fußtext sowie getrenntem Artikeltitel + Beschreibung anlegen.
	st, quote := e.do("POST", "/v1/quotes", userA, tenantA, `{
		"customerId":"`+custID+`",
		"title":"Website Relaunch",
		"intro":"Sehr geehrte Damen und Herren,\n\nanbei unser Angebot.",
		"footer":"Für Rückfragen stehen wir jederzeit gerne zur Verfügung.",
		"validUntil":"2027-01-31",
		"billing":"fixed",
		"items":[
			{"description":"Designpaket\nInkl. Entwurf und 2 Korrekturschleifen","unit":"pauschal","quantityMilli":1000,"priceCents":120000,"taxRate":1900,"optional":false}
		]
	}`)
	e.expect(http.StatusCreated, st, quote)
	if quote["footer"] != "Für Rückfragen stehen wir jederzeit gerne zur Verfügung." {
		t.Fatalf("expected quote footer persisted, got %v", quote["footer"])
	}
	quoteID := quote["id"].(string)

	// Angebots-PDF rendern (fetter Titel + abgesetzte Beschreibung + Fußtext).
	rec := e.raw("GET", "/v1/quotes/"+quoteID+"/pdf", userA, tenantA, "", "", nil)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid quote PDF, got %d (%d bytes)", rec.Code, rec.Body.Len())
	}

	// 2) Rechnungsprofil für native Rechnungen + ZUGFeRD/XRechnung hinterlegen.
	st, bp := e.do("PUT", "/v1/billing-profile", userA, tenantA, `{
		"name":"Manduo Test GmbH",
		"street":"Musterstraße 1",
		"postalCode":"10115",
		"city":"Berlin",
		"vatId":"DE123456789",
		"email":"billing@manduo.test",
		"iban":"DE89370400440532013000"
	}`)
	e.expect(http.StatusOK, st, bp)

	// 3) Rechnungsentwurf mit externer Referenz und Angebotsnummer anlegen & aktualisieren.
	st, draft := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"quoteId":"`+quoteID+`",
		"quoteNumber":"AN-2026-0042",
		"externalReference":"PO-2026-991",
		"paymentTerms":"Zahlungsbedingungen: Zahlung innerhalb von 21 Tagen ab Rechnungseingang ohne Abzüge.",
		"title":"Projektphase 1",
		"date":"2026-11-27",
		"dueDate":"2026-12-18",
		"draft":true,
		"items":[
			{"name":"Professionelles Design","text":"Gestaltung inklusive Feedbackrunde.","unit":"pauschal","quantityMilli":1000,"priceCents":17000,"taxRate":1900}
		]
	}`)
	e.expect(http.StatusCreated, st, draft)
	if draft["externalReference"] != "PO-2026-991" {
		t.Fatalf("expected externalReference PO-2026-991, got %v", draft["externalReference"])
	}
	invID := draft["id"].(string)

	// Entwurf aktualisieren (externe Referenz ändern) und verbindlich ausstellen.
	st, updated := e.do("PUT", "/v1/invoices/"+invID, userA, tenantA, `{
		"customerId":"`+custID+`",
		"type":"invoice",
		"quoteId":"`+quoteID+`",
		"quoteNumber":"AN-2026-0042",
		"externalReference":"BESTELL-2026-777",
		"paymentTerms":"Zahlungsbedingungen: Zahlung innerhalb von 21 Tagen ab Rechnungseingang ohne Abzüge.",
		"title":"Projektphase 1",
		"date":"2026-11-27",
		"dueDate":"2026-12-18",
		"items":[
			{"name":"Professionelles Design","text":"Gestaltung inklusive Feedbackrunde.","unit":"pauschal","quantityMilli":1000,"priceCents":17000,"taxRate":1900}
		]
	}`)
	e.expect(http.StatusOK, st, updated)
	if updated["externalReference"] != "BESTELL-2026-777" {
		t.Fatalf("expected updated externalReference BESTELL-2026-777, got %v", updated["externalReference"])
	}

	st, sent := e.do("POST", "/v1/invoices/"+invID+"/send", userA, tenantA, "")
	e.expect(http.StatusOK, st, sent)

	// ZUGFeRD-PDF & XRechnung prüfen (externe Referenz als BuyerReference).
	pdfRec := e.raw("GET", "/v1/invoices/"+invID+"/zugferd", userA, tenantA, "", "", nil)
	if pdfRec.Code != http.StatusOK || !bytes.HasPrefix(pdfRec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid ZUGFeRD PDF, got %d (%d bytes)", pdfRec.Code, pdfRec.Body.Len())
	}
	xmlRec := e.raw("GET", "/v1/invoices/"+invID+"/xrechnung", userA, tenantA, "", "", nil)
	if xmlRec.Code != http.StatusOK || !strings.Contains(xmlRec.Body.String(), "BESTELL-2026-777") {
		t.Fatalf("expected XRechnung to contain external reference BESTELL-2026-777, status=%d", xmlRec.Code)
	}
}
