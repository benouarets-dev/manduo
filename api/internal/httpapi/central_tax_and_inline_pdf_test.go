package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestCentralTaxProfileSmallBusinessAutoSwitchAndInlinePDF(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// Vollständige Kundendaten für E-Rechnung setzen.
	cust := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"Musterkunde GmbH","email":"fibu@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE","vatId":"DE123456789"}`,
		"If-Match", etag(int(cust["version"].(float64))))

	// 1. Rechnungsprofil zentral auf Kleinunternehmer (§ 19 UStG) stellen.
	smallProfile := `{"name":"Studio Klein GmbH","street":"Beispielstraße 42","postalCode":"10115","city":"Berlin",
		"vatId":"DE136695976","taxNumber":"12/345/67890","contact":"Buchhaltung",
		"email":"rechnung@example.org","phone":"+49301234567","iban":"DE89 3704 0044 0532 0130 00",
		"taxRegime":"small_business"}`
	saved := p.as(200, "PUT", "/billing-profile", smallProfile)
	if saved["taxRegime"] != "small_business" || saved["defaultVatRate"] != float64(0) {
		t.Fatalf("expected small_business profile with 0%% default VAT: %v", saved)
	}
	ts := p.as(200, "GET", "/tax-settings", "")
	if ts["taxRegime"] != "small_business" || ts["locked"] != true {
		t.Fatalf("expected locked small_business tax-settings: %v", ts)
	}

	// 2. Angebot unter Kleinunternehmerregelung erzwingt 0 % USt auch bei übermittelten 19 %.
	quote := p.as(201, "POST", "/quotes", fmt.Sprintf(`{
		"customerId":%q,"title":"Webseite Relaunch","validUntil":"2026-12-31","billing":"fixed",
		"items":[{"description":"Design & Umsetzung","quantityMilli":1000,"unit":"Psch","priceCents":500000,"taxRate":1900,"optional":false}]
	}`, p.customer))
	totals := quote["totals"].(map[string]any)
	if totals["taxCents"] != float64(0) || totals["grossCents"] != float64(500000) {
		t.Fatalf("small_business quote must force 0%% VAT: %v", totals)
	}
	quoteID := quote["id"].(string)

	// Angebots-PDF: ?inline=1 liefert inline-Disposition ohne sandbox-CSP; ohne Parameter bleibt attachment.
	inlineQuotePDF := e.raw("GET", "/v1/quotes/"+quoteID+"/pdf?inline=1", userA, tenantA, "", "", nil)
	if inlineQuotePDF.Code != 200 || !strings.HasPrefix(inlineQuotePDF.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("quote inline pdf failed: %d %q", inlineQuotePDF.Code, inlineQuotePDF.Header().Get("Content-Disposition"))
	}
	if strings.Contains(inlineQuotePDF.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("inline pdf must not send sandbox CSP: %q", inlineQuotePDF.Header().Get("Content-Security-Policy"))
	}
	attachQuotePDF := e.raw("GET", "/v1/quotes/"+quoteID+"/pdf", userA, tenantA, "", "", nil)
	if attachQuotePDF.Code != 200 || !strings.HasPrefix(attachQuotePDF.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("quote download pdf must remain attachment: %d %q", attachQuotePDF.Code, attachQuotePDF.Header().Get("Content-Disposition"))
	}

	// 3. Versehentliches Umstellen auf Regelbesteuerung in der Rechnung wird zentral blockiert (422).
	p.as(422, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Falscher Steuersatz","date":"2026-06-01","serviceDate":"2026-06-01",
		"taxRegime":"standard",
		"items":[{"name":"Beratung","unit":"Psch","quantityMilli":1000,"priceCents":100000,"taxRate":1900}]
	}`, p.customer))

	// 4. Rechnung 1 über 95.000 € netto bleibt innerhalb der 100.000-€-Grenze -> 0 % USt (small_business).
	inv1 := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Großprojekt Phase 1","date":"2026-06-10","serviceDate":"2026-06-10",
		"items":[{"name":"Entwicklung","unit":"Psch","quantityMilli":1000,"priceCents":9500000,"taxRate":0}]
	}`, p.customer))
	if inv1["taxRegime"] != "small_business" || inv1["taxCents"] != float64(0) || inv1["grossCents"] != float64(9500000) {
		t.Fatalf("invoice within 100k limit must remain small_business: %v", inv1)
	}
	inv1ID := inv1["id"].(string)

	// ZUGFeRD / Rechnungs-PDF mit ?inline=1 prüfen.
	inlineInvPDF := e.raw("GET", "/v1/invoices/"+inv1ID+"/pdf?inline=1", userA, tenantA, "", "", nil)
	if inlineInvPDF.Code != 200 || !strings.HasPrefix(inlineInvPDF.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("invoice inline pdf failed: %d %q", inlineInvPDF.Code, inlineInvPDF.Header().Get("Content-Disposition"))
	}
	attachInvPDF := e.raw("GET", "/v1/invoices/"+inv1ID+"/pdf", userA, tenantA, "", "", nil)
	if attachInvPDF.Code != 200 || !strings.HasPrefix(attachInvPDF.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("invoice download pdf must remain attachment: %d %q", attachInvPDF.Code, attachInvPDF.Header().Get("Content-Disposition"))
	}

	// 5. Rechnung 2 über 10.000 € netto reißt die 100.000-€-Sofortgrenze (95.000 + 10.000 = 105.000 €):
	// Nach § 19 Abs. 1 UStG (ab 2025) erfolgt die sofortige Umstellung auf Regelbesteuerung bereits ab DIESER Rechnung!
	inv2 := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Großprojekt Phase 2","date":"2026-07-01","serviceDate":"2026-07-01",
		"taxRegime":"small_business",
		"items":[{"name":"Weiterentwicklung","unit":"Psch","quantityMilli":1000,"priceCents":1000000,"taxRate":0}]
	}`, p.customer))
	if inv2["taxRegime"] != "standard" || inv2["taxCents"] != float64(190000) || inv2["grossCents"] != float64(1190000) {
		t.Fatalf("invoice exceeding 100k cap must immediately switch to standard 19%% VAT: %v", inv2)
	}

	// Profil & TaxSettings müssen nun automatisch auf Regelbesteuerung stehen.
	afterProfile := p.as(200, "GET", "/billing-profile", "")
	if afterProfile["taxRegime"] != "standard" || afterProfile["defaultVatRate"] != float64(1900) {
		t.Fatalf("billing profile must have auto-switched to standard: %v", afterProfile)
	}
	if afterProfile["smallBusinessAutoSwitchedAt"] == nil || !strings.Contains(afterProfile["smallBusinessAutoSwitchReason"].(string), "100.000,00") {
		t.Fatalf("expected auto-switch metadata on billing profile: %v", afterProfile)
	}

	// Nach dem Wechsel darf small_business nicht mehr manuell an einer Rechnung gewählt werden (422).
	p.as(422, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Versuch Rückfall","date":"2026-07-15","serviceDate":"2026-07-15",
		"taxRegime":"small_business",
		"items":[{"name":"Wartung","unit":"Psch","quantityMilli":1000,"priceCents":50000,"taxRate":0}]
	}`, p.customer))

	// 6. Vorjahresgrenze (25.000 €) beim Speichern des Rechnungsprofils auf Mandant B prüfen.
	priorExceededProfile := `{"name":"Vorjahr Über 25k GmbH","street":"Teststraße 1","postalCode":"10115","city":"Berlin",
		"taxNumber":"12/345/67890","contact":"GF","email":"gf@example.org","phone":"+49301234567",
		"iban":"DE89 3704 0044 0532 0130 00","taxRegime":"small_business","priorYearExternalTurnoverCents":2600000}`
	statusB, bodyB := p.do("PUT", "/v1/billing-profile", userB, tenantB, priorExceededProfile)
	if statusB != 200 {
		t.Fatalf("PUT billing-profile tenant B failed: %d %v", statusB, bodyB)
	}
	if bodyB["taxRegime"] != "standard" || !strings.Contains(bodyB["smallBusinessAutoSwitchReason"].(string), "25.000,00") {
		t.Fatalf("prior year > 25.000 € must auto-switch immediately to standard: %v", bodyB)
	}

	// 7. Gründungsjahr-Grenze (25.000 € im Gründungsjahr) prüfen.
	foundingProfile := `{"name":"Gründer 2026 GmbH","street":"Teststraße 2","postalCode":"10115","city":"Berlin",
		"taxNumber":"12/345/67890","contact":"GF","email":"gf@example.org","phone":"+49301234567",
		"iban":"DE89 3704 0044 0532 0130 00","taxRegime":"small_business","foundedYear":2026,"currentYearExternalTurnoverCents":2550000}`
	statusB2, bodyB2 := p.do("PUT", "/v1/billing-profile", userB, tenantB, foundingProfile)
	if statusB2 != 200 {
		t.Fatalf("PUT founding year billing-profile failed: %d %v", statusB2, bodyB2)
	}
	if bodyB2["taxRegime"] != "standard" || !strings.Contains(bodyB2["smallBusinessAutoSwitchReason"].(string), "Gründungsjahr") {
		t.Fatalf("founding year > 25.000 € must auto-switch immediately to standard: %v", bodyB2)
	}
}
