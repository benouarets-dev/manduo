package httpapi

import (
	"context"
	"strings"
	"testing"
)

func TestSevdeskArticlesSync(t *testing.T) {
	e := setupSync(t)
	const base = "/v1/articles"
	const manual = `{"number":"MAN-1","name":"Manduo-Artikel","priceCents":1990,"taxRate":1900}`
	status, local := e.do("POST", base, userA, tenantA, manual)
	e.expect(201, status, local)
	status, other := e.do("POST", base, userB, tenantB, manual)
	e.expect(201, status, other)

	product := map[string]any{
		"id": 1, "partNumber": "S-001", "name": "Beratung", "text": "Erstgespräch<br>Planung &amp; Budget",
		"sevClient": map[string]any{"id": 77}, "priceNet": "89.995", "price": 80, "taxRate": 19,
		"status": 100, "unity": map[string]any{"id": "9", "name": "Std."},
	}
	inactive := map[string]any{"id": "2", "partNumber": "ALT-1", "name": "Altbestand", "price": 0, "taxRate": "7", "status": "50"}
	collision := map[string]any{"id": "3", "partNumber": "man-1", "name": "Kollision", "priceNet": 30, "taxRate": 19}
	invalid := map[string]any{"id": "4", "partNumber": "UNGUELTIG", "name": "Ohne Nettopreis", "priceGross": 300, "taxRate": 19}
	e.fake.data["Part"] = []map[string]any{product, inactive, collision, invalid}

	article := func(number string) map[string]any {
		t.Helper()
		status, page := e.do("GET", base+"?archived=all&search="+number, userA, tenantA, "")
		e.expect(200, status, page)
		items := page["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("search %s: %v", number, page)
		}
		return items[0].(map[string]any)
	}
	run := func(changed, skipped float64) {
		t.Helper()
		state := e.run()
		if state["error"] != nil || state["wipePending"] != false {
			t.Fatalf("sync state: %v", state)
		}
		stats := lastStats(state)
		if stats["articles"] != changed || stats["articlesSkipped"] != skipped {
			t.Fatalf("article stats %v, want changed=%v skipped=%v", stats, changed, skipped)
		}
	}

	e.connect(token)
	e.fake.partPageFails = true
	if state := e.run(); state["wipePending"] != true || !strings.Contains(state["error"].(string), "Artikelstamm") {
		t.Fatalf("failed Part page should stop setup: %v", state)
	}
	if n := e.count("SELECT count(*) FROM articles WHERE sevdesk_id IS NOT NULL"); n != 0 {
		t.Fatalf("partial catalog was saved: %d", n)
	}

	e.fake.partPageFails = false
	run(2, 2)
	first := article("S-001")
	if first["description"] != "Erstgespräch\nPlanung & Budget" || first["unit"] != "Std." ||
		first["priceCents"] != float64(9000) || first["taxRate"] != float64(1900) || first["archivedAt"] != nil {
		t.Fatalf("mapped article: %v", first)
	}
	if old := article("ALT-1"); old["archivedAt"] == nil || old["priceCents"] != float64(0) || old["taxRate"] != float64(700) {
		t.Fatalf("inactive article: %v", old)
	}
	if got := article("MAN-1"); got["id"] != local["id"] || got["priceCents"] != float64(1990) {
		t.Fatalf("native article was overwritten: %v", got)
	}

	run(0, 2)
	if same := article("S-001"); same["version"] != first["version"] {
		t.Fatalf("unchanged article got a new version: %v", same)
	}
	product["priceNet"] = "109.00"
	product["partNumber"] = "S-002"
	inactive["status"] = 100
	run(2, 2)
	updated := article("S-002")
	if updated["id"] != first["id"] || updated["priceCents"] != float64(10900) || updated["version"] != float64(2) {
		t.Fatalf("updated article: %v", updated)
	}
	if active := article("ALT-1"); active["archivedAt"] != nil {
		t.Fatalf("reactivated article: %v", active)
	}

	delete(product, "price")
	product["priceNet"] = nil
	e.fake.data["Part"] = []map[string]any{product, collision}
	run(1, 2)
	if preserved := article("S-002"); preserved["version"] != updated["version"] || preserved["archivedAt"] != nil {
		t.Fatalf("invalid input affected existing article: %v", preserved)
	}
	if removed := article("ALT-1"); removed["archivedAt"] == nil {
		t.Fatalf("missing article was not archived: %v", removed)
	}

	// Nach dem Trennen verbleiben die Artikel, beim bestätigten Kontowechsel werden
	// nur die alten sevDesk-Artikel durch den neuen Bestand ersetzt.
	status, disconnected := e.do("DELETE", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(200, status, disconnected)
	if copy := article("S-002"); copy["id"] != first["id"] {
		t.Fatalf("disconnect removed article: %v", copy)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE integrations SET account_id = '88'`); err != nil {
		t.Fatal(err)
	}
	product["priceNet"] = "100.00"
	e.connect(token)
	run(1, 1)
	if replaced := article("S-002"); replaced["id"] == first["id"] || replaced["priceCents"] != float64(10000) {
		t.Fatalf("old account article was reused: %v", replaced)
	}
	status, foreign := e.do("GET", base+"?archived=all", userB, tenantB, "")
	e.expect(200, status, foreign)
	if items := foreign["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != other["id"] {
		t.Fatalf("other tenant changed: %v", foreign)
	}
}
