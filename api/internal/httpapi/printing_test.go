package httpapi

import (
	"fmt"
	"net/http"
	"testing"
)

func TestPrintServiceSettingsAndQuote(t *testing.T) {
	p, _ := setupPortal(t)
	e := p.env

	// Ohne Einstellungen gelten Vorgaben: Porto 2026 und zwei Umschläge.
	st, settings := e.do("GET", "/v1/print/settings", userA, tenantA, "")
	if st != http.StatusOK || settings["defaultPostage"] != true || settings["defaultEnvelopes"] != true {
		t.Fatalf("defaults: %d %v", st, settings)
	}
	if rates := settings["postageRates"].([]any); len(rates) != 7 {
		t.Fatalf("expected 7 default postage rates, got %v", rates)
	}

	// Noch nicht eingerichtet: Preisberechnung nennt die fehlenden Artikel.
	st, res := e.do("POST", "/v1/print/quote", userA, tenantA, `{"pages":3}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("unconfigured quote: %d %v", st, res)
	}

	article := func(number, name string, cents int) string {
		st, a := e.do("POST", "/v1/articles", userA, tenantA, fmt.Sprintf(
			`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))
		if st != http.StatusCreated {
			t.Fatalf("article %s: %d %v", number, st, a)
		}
		return a["id"].(string)
	}
	inkBw := article("DR-SW", "Tinte s/w", 5)
	inkColor := article("DR-FA", "Tinte Farbe", 10)
	paper := article("DR-PA", "Papier", 15)
	dl := article("DR-DL", "Umschlag DIN lang", 25)
	c4 := article("DR-C4", "Umschlag C4", 60)
	invS := article("DR-S", "Druckservice (S)", 0)

	body := fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "inkColorArticleId": %q, "paperArticleId": %q,
		"invoiceArticles": {"S": %q},
		"envelopes": [
			{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q},
			{"name":"C4 mit Fenster","lengthMm":324,"widthMm":229,"weightMg":16000,"foldLayers":1,"articleId":%q}
		]
	}`, inkBw, inkColor, paper, invS, dl, c4)
	st, settings = e.do("PUT", "/v1/print/settings", userA, tenantA, body)
	if st != http.StatusOK || settings["defaultEnvelopes"] != false || len(settings["envelopes"].([]any)) != 2 {
		t.Fatalf("save settings: %d %v", st, settings)
	}

	// Ein Artikel eines anderen Mandanten wird abgewiesen, die Einstellungen sind getrennt.
	st, other := e.do("POST", "/v1/articles", userB, tenantB, `{"number":"X-1","name":"Fremd","unit":"Stk","priceCents":1,"taxRate":1900}`)
	if st != http.StatusCreated {
		t.Fatalf("foreign article: %d %v", st, other)
	}
	st, _ = e.do("PUT", "/v1/print/settings", userA, tenantA, fmt.Sprintf(
		`{"paperGsm":80,"sheetThicknessUm":100,"paperArticleId":%q,"envelopes":[{"name":"DL","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3}]}`, other["id"]))
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("foreign article must be rejected, got %d", st)
	}
	st, foreign := e.do("GET", "/v1/print/settings", userB, tenantB, "")
	if st != http.StatusOK || foreign["paperArticleId"] != nil || foreign["defaultEnvelopes"] != true {
		t.Fatalf("tenant B must not see tenant A settings: %v", foreign)
	}

	// Preisberechnung in Verwaltung und Portal: 3 Seiten s/w = 1,80 € als Druckservice (S).
	st, q := e.do("POST", "/v1/print/quote", userA, tenantA, `{"pages":3}`)
	if st != http.StatusOK || q["totalCents"] != float64(180) || q["size"] != "S" || q["invoiceName"] != "Druckservice (S)" {
		t.Fatalf("staff quote: %d %v", st, q)
	}
	st, q = p.portal("POST", "/print/quote", "muster", `{"pages":8,"duplex":true}`)
	if st != http.StatusOK || q["totalCents"] != float64(235) || q["size"] != "K" || q["postalFormat"] != "Kompaktbrief" {
		t.Fatalf("portal quote: %d %v", st, q)
	}
	st, q = p.portal("POST", "/print/quote", "muster", `{"pages":3,"service":"einschreiben_einwurf"}`)
	if st != http.StatusOK || q["totalCents"] != float64(415) {
		t.Fatalf("portal quote with Einschreiben: %d %v", st, q)
	}

	// Das Portal darf Einstellungen und Porto nicht ändern.
	if response := e.raw("PUT", "/v1/portal/print/settings", "muster", tenantA, p.customer, body, nil); response.Code == http.StatusOK {
		t.Fatal("portal must not change print settings")
	}

	// Neue Portosätze mit Gültigkeitsdatum: ab 2027 greift der neue Preis, heute noch der alte.
	st, rates := e.do("PUT", "/v1/print/postage-rates", userA, tenantA, `{"items":[
		{"kind":"letter","code":"standardbrief","label":"Standardbrief","size":"S","maxWeightG":20,"minLengthMm":140,"maxLengthMm":235,"minWidthMm":90,"maxWidthMm":125,"maxHeightMm":5,"priceCents":95,"validFrom":"2025-01-01"},
		{"kind":"letter","code":"standardbrief","label":"Standardbrief","size":"S","maxWeightG":20,"minLengthMm":140,"maxLengthMm":235,"minWidthMm":90,"maxWidthMm":125,"maxHeightMm":5,"priceCents":115,"validFrom":"2099-01-01"},
		{"kind":"service","code":"einschreiben","label":"Einschreiben","priceCents":265,"validFrom":"2025-01-01"}
	]}`)
	if st != http.StatusOK || len(rates["items"].([]any)) != 3 {
		t.Fatalf("postage rates: %d %v", st, rates)
	}
	st, q = e.do("POST", "/v1/print/quote", userA, tenantA, `{"pages":3}`)
	if st != http.StatusOK || q["totalCents"] != float64(180) {
		t.Fatalf("future rate must not apply yet: %d %v", st, q)
	}
	st, _ = e.do("PUT", "/v1/print/postage-rates", userA, tenantA, `{"items":[{"kind":"letter","code":"x","label":"X","priceCents":1,"validFrom":"2025-01-01"}]}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("letter without limits must be rejected, got %d", st)
	}
}
