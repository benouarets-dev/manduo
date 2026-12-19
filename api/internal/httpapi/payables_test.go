package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
	"github.com/benouarets-dev/manduo/api/internal/billing"
)

// TestPayablesDueDunningAndNotifications prüft offene Eingangsrechnungen: Skonto, Meldungen zu
// Fälligkeit und Skonto, das Zuordnen einer Mahnung mit Gebühr und das Zurücknehmen.
func TestPayablesDueDunningAndNotifications(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	berlin, _ := time.LoadLocation("Europe/Berlin")
	day := func(offset int) string { return time.Now().In(berlin).AddDate(0, 0, offset).Format(time.DateOnly) }

	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"voucherType":"expense","title":"Flyer","vendor":"Druckerei Weber GmbH","category":"Marketing & Werbung",
		"expenseDate":"`+day(-20)+`","dueDate":"`+day(-2)+`","netCents":10000,"taxRate":1900,"status":"open",
		"reference":"DW-2026-77","discountRate":200,"discountUntil":"`+day(1)+`"
	}`)
	e.expect(http.StatusCreated, st, exp)
	id := exp["id"].(string)
	if exp["discountRate"] != float64(200) || exp["discountUntil"] != day(1) || exp["dunningLevel"] != float64(0) {
		t.Fatalf("skonto: %v", exp)
	}
	if st, bad := e.do("POST", "/v1/expenses", userA, tenantA, `{"title":"X","netCents":100,"taxRate":1900,"status":"open","discountRate":3000}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("skonto über 20 %%: %d %v", st, bad)
	}

	// Offene Zahlungen stehen nach Fälligkeit sortiert in der Liste.
	st, open := e.do("GET", "/v1/expenses?status=open", userA, tenantA, "")
	e.expect(http.StatusOK, st, open)
	if items := open["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != id {
		t.Fatalf("open list: %v", open)
	}

	// Meldungen: überfällig und Skonto läuft ab, je Frist nur einmal.
	w := alerts.Worker{Pool: e.app, Checks: []alerts.Check{billing.DuePayables}}
	count := func(kind string) int {
		n := 0
		for _, k := range notificationKinds(t, e, userA) {
			if k == kind {
				n++
			}
		}
		return n
	}
	for range 2 {
		if err := w.RunChecks(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if count("expense.overdue") != 1 || count("expense.discount") != 1 || count("expense.due") != 0 {
		t.Fatalf("notifications: %v", notificationKinds(t, e, userA))
	}

	// Mahnung: passende Ausgabe über Nummer, Lieferant und Betrag (abzüglich Gebühr).
	q := url.Values{"reference": {"DW 2026 77"}, "vendor": {"Druckerei Weber"}, "amountCents": {"12400"}, "feeCents": {"500"}}
	st, cands := e.do("GET", "/v1/expenses/dunning-candidates?"+q.Encode(), userA, tenantA, "")
	e.expect(http.StatusOK, st, cands)
	items := cands["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["expense"].(map[string]any)["id"] != id ||
		len(items[0].(map[string]any)["reasons"].([]any)) != 3 {
		t.Fatalf("candidates: %v", cands)
	}
	// Nur der Lieferant passt, der Betrag nicht: kein Vorschlag.
	q = url.Values{"vendor": {"Druckerei Weber"}, "amountCents": {"999"}}
	st, cands = e.do("GET", "/v1/expenses/dunning-candidates?"+q.Encode(), userA, tenantA, "")
	e.expect(http.StatusOK, st, cands)
	if len(cands["items"].([]any)) != 0 {
		t.Fatalf("vendor only: %v", cands)
	}

	st, dun := e.do("POST", "/v1/expenses/"+id+"/dunnings", userA, tenantA, `{
		"level":2,"dunningDate":"`+day(0)+`","dueDate":"`+day(5)+`","feeCents":500,"reference":"DW-2026-77"}`)
	e.expect(http.StatusCreated, st, dun)
	if dun["previousDueDate"] != day(-2) || dun["dueDate"] != day(5) || dun["feeExpenseId"] == nil {
		t.Fatalf("dunning: %v", dun)
	}
	dunID, feeID := dun["id"].(string), dun["feeExpenseId"].(string)
	st, exp = e.do("GET", "/v1/expenses/"+id, userA, tenantA, "")
	e.expect(http.StatusOK, st, exp)
	if exp["dueDate"] != day(5) || exp["dunningLevel"] != float64(2) {
		t.Fatalf("expense after dunning: %v", exp)
	}
	st, fee := e.do("GET", "/v1/expenses/"+feeID, userA, tenantA, "")
	e.expect(http.StatusOK, st, fee)
	if fee["grossCents"] != float64(500) || fee["taxRate"] != float64(0) || fee["status"] != "open" || fee["dueDate"] != day(5) {
		t.Fatalf("fee expense: %v", fee)
	}

	// Eine weitere Mahnung schlägt nicht die Gebühren-Ausgabe vor, obwohl die Nummer gleich ist.
	q = url.Values{"reference": {"DW-2026-77"}}
	st, cands = e.do("GET", "/v1/expenses/dunning-candidates?"+q.Encode(), userA, tenantA, "")
	e.expect(http.StatusOK, st, cands)
	if items := cands["items"].([]any); len(items) != 1 || items[0].(map[string]any)["expense"].(map[string]any)["id"] != id {
		t.Fatalf("fee expense must not be a candidate: %v", cands)
	}

	// Datei der Mahnung speichern und abrufen.
	pdf := []byte("%PDF-1.4\n% Mahnung\n%%EOF")
	if st, res := uploadMultipartJSON(t, e.h, "PUT", "/v1/expenses/"+id+"/dunnings/"+dunID+"/file", userA, tenantA, "mahnung.pdf", "application/pdf", pdf); st != http.StatusOK || res["hasFile"] != true {
		t.Fatalf("upload: %d %v", st, res)
	}
	if rec := e.raw("GET", "/v1/expenses/"+id+"/dunnings/"+dunID+"/file", userA, tenantA, "", "", nil); rec.Code != http.StatusOK || rec.Body.String() != string(pdf) {
		t.Fatalf("download: %d", rec.Code)
	}

	// Die neue Frist wird drei Tage vorher gemeldet, mit Hinweis auf die Mahnung.
	if err := w.RunChecks(ctx, time.Now().Add(72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if count("expense.due") < 1 {
		t.Fatalf("due notification: %v", notificationKinds(t, e, userA))
	}

	// Zurücknehmen: frühere Frist zurück, offene Gebühr entfällt.
	if st, res := e.do("DELETE", "/v1/expenses/"+id+"/dunnings/"+dunID, userA, tenantA, ""); st != http.StatusNoContent {
		t.Fatalf("delete dunning: %d %v", st, res)
	}
	st, exp = e.do("GET", "/v1/expenses/"+id, userA, tenantA, "")
	e.expect(http.StatusOK, st, exp)
	if exp["dueDate"] != day(-2) || exp["dunningLevel"] != float64(0) {
		t.Fatalf("after delete: %v", exp)
	}
	if st, _ := e.do("GET", "/v1/expenses/"+feeID, userA, tenantA, ""); st != http.StatusNotFound {
		t.Fatalf("fee expense should be gone: %d", st)
	}
}
