package httpapi

import (
	"fmt"
	"testing"
)

func TestArticleCategoriesAndUnitVariantsWithoutSevdesk(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// 1. Kategorien ohne sevDesk anlegen, Dubletten ablehnen und Mandantentrennung prüfen.
	cat := p.as(201, "POST", "/article-categories", `{"name":"Beratung","description":"IT- und Architekturberatung"}`)
	catID := cat["id"].(string)
	p.as(422, "POST", "/article-categories", `{"name":"beratung"}`)

	// Mandant B sieht Kategorie von Mandant A nicht und kann sie keinem eigenen Artikel zuordnen.
	statusB, listB := p.do("GET", "/v1/article-categories", userB, tenantB, "")
	if statusB != 200 || len(listB["items"].([]any)) != 0 {
		t.Fatalf("tenant B must not see tenant A categories: %d %v", statusB, listB)
	}
	statusCross, _ := p.do("POST", "/v1/articles", userB, tenantB, fmt.Sprintf(`{
		"number":"B-1","name":"Fremd","description":"","unit":"Std.","priceCents":8500,"taxRate":1900,"categoryId":%q
	}`, catID))
	if statusCross != 422 {
		t.Fatalf("cross-tenant category assignment must fail with 422, got %d", statusCross)
	}

	// 2. Artikel anlegen: Standard = Std. 85,00 €; weitere Einheiten: 8 x Standard = 680,00 € (Psch) & 0,5 x = 42,50 € (Stk).
	art := p.as(201, "POST", "/articles", fmt.Sprintf(`{
		"number":"BER-01",
		"name":"Senior Beratung",
		"description":"Beratungsleistung vor Ort oder remote",
		"unit":"Std.",
		"priceCents":8500,
		"taxRate":1900,
		"categoryId":%q,
		"unitVariants":[
			{"unit":"Psch","label":"Tagessatz","multiplierMilli":8000},
			{"unit":"Stk","multiplierMilli":500}
		]
	}`, catID))
	artID := art["id"].(string)
	if art["categoryName"] != "Beratung" {
		t.Fatalf("expected categoryName Beratung: %v", art)
	}
	variants := art["unitVariants"].([]any)
	if len(variants) != 2 {
		t.Fatalf("expected 2 unit variants: %v", variants)
	}
	v0 := variants[0].(map[string]any)
	v1 := variants[1].(map[string]any)
	if v0["unit"] != "Psch" || v0["priceCents"] != float64(68000) {
		t.Fatalf("expected 8 x 85,00 € = 680,00 € (68000 cents): %v", v0)
	}
	if v1["unit"] != "Stk" || v1["priceCents"] != float64(4250) {
		t.Fatalf("expected 0,5 x 85,00 € = 42,50 € (4250 cents): %v", v1)
	}

	// 3. Standardpreis auf 100,00 € ändern -> alle weiteren Einheiten rechnen automatisch mit!
	updated := p.as(200, "PUT", "/articles/"+artID, fmt.Sprintf(`{
		"number":"BER-01",
		"name":"Senior Beratung",
		"description":"Beratungsleistung vor Ort oder remote",
		"unit":"Std.",
		"priceCents":10000,
		"taxRate":1900,
		"categoryId":%q,
		"unitVariants":[
			{"unit":"Psch","label":"Tagessatz","multiplierMilli":8000},
			{"unit":"Stk","multiplierMilli":500}
		]
	}`, catID), "If-Match", etag(int(art["version"].(float64))))
	uVariants := updated["unitVariants"].([]any)
	if uVariants[0].(map[string]any)["priceCents"] != float64(80000) || uVariants[1].(map[string]any)["priceCents"] != float64(5000) {
		t.Fatalf("expected recalculated prices 80000 and 5000: %v", uVariants)
	}

	// 4. Filterung nach Kategorie & Suche nach Kategorienamen prüfen.
	p.as(201, "POST", "/articles", `{"number":"OHNE-1","name":"Sonstiges","description":"","unit":"Stk","priceCents":1000,"taxRate":1900}`)
	filtered := p.as(200, "GET", "/articles?category="+catID, "")
	if len(filtered["items"].([]any)) != 1 {
		t.Fatalf("expected 1 article in category: %v", filtered)
	}
	bySearch := p.as(200, "GET", "/articles?search=Beratung", "")
	if len(bySearch["items"].([]any)) != 1 {
		t.Fatalf("expected category name search to match article: %v", bySearch)
	}

	// 5. Kategorie umbenennen und anschließend löschen -> Artikel bleibt ohne Kategorie erhalten.
	renamed := p.as(200, "PUT", "/article-categories/"+catID, `{"name":"Consulting","description":"Umbenannt"}`)
	if renamed["name"] != "Consulting" || renamed["articleCount"] != float64(1) {
		t.Fatalf("unexpected renamed category: %v", renamed)
	}
	if status, _ := p.do("DELETE", "/v1/article-categories/"+catID, userA, tenantA, ""); status != 204 {
		t.Fatalf("expected 204 on category delete, got %d", status)
	}
	afterDelete := p.as(200, "GET", "/articles?search=BER-01", "")
	items := afterDelete["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["categoryId"] != nil {
		t.Fatalf("article must remain intact with null categoryId after category delete: %v", items)
	}
}
