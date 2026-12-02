package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestReportingDashboardsCreateListUpdateDelete(t *testing.T) {
	e := setupSales(t)

	st, list := e.do("GET", "/v1/reporting/dashboards", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	if items := list["items"].([]any); len(items) != 0 {
		t.Fatalf("expected no dashboards, got %v", items)
	}

	st, dash := e.do("POST", "/v1/reporting/dashboards", userA, tenantA, `{
		"title":"Vertrieb",
		"timeRange":"12m",
		"panels":[
			{"id":"0193a6c0-0000-7000-8000-000000000001","title":"","metric":"revenue_by_period","visualization":"line","range":"","width":8,"height":2},
			{"id":"0193a6c0-0000-7000-8000-000000000002","title":"Offen","metric":"open_receivables","visualization":"stat","range":"","width":20,"height":0}
		]
	}`)
	e.expect(http.StatusCreated, st, dash)
	id := dash["id"].(string)
	panels := dash["panels"].([]any)
	first := panels[0].(map[string]any)
	second := panels[1].(map[string]any)
	if first["title"] != "Umsatz (netto)" || second["width"] != float64(12) || second["height"] != float64(1) {
		t.Fatalf("panels not normalized: %v", panels)
	}
	if dash["version"] != float64(1) || dash["timeRange"] != "12m" {
		t.Fatalf("unexpected dashboard: %v", dash)
	}

	// Darstellung passt nicht zur Kennzahl.
	st, bad := e.do("POST", "/v1/reporting/dashboards", userA, tenantA, `{
		"title":"Falsch",
		"panels":[{"id":"0193a6c0-0000-7000-8000-000000000003","title":"","metric":"open_receivables","visualization":"line","range":"","width":6,"height":2}]
	}`)
	e.expect(http.StatusBadRequest, st, bad)
	st, bad = e.do("POST", "/v1/reporting/dashboards", userA, tenantA, `{
		"title":"Unbekannt",
		"panels":[{"id":"0193a6c0-0000-7000-8000-000000000004","title":"","metric":"drop_table","visualization":"stat","range":"","width":6,"height":2}]
	}`)
	e.expect(http.StatusBadRequest, st, bad)

	st, upd := e.do("PUT", "/v1/reporting/dashboards/"+id, userA, tenantA, `{
		"title":"Vertrieb 2026",
		"description":"Monatsblick",
		"timeRange":"ytd",
		"version":1,
		"panels":[{"id":"0193a6c0-0000-7000-8000-000000000002","title":"Offen","metric":"open_receivables","visualization":"stat","range":"","width":4,"height":1}]
	}`)
	e.expect(http.StatusOK, st, upd)
	if upd["version"] != float64(2) || len(upd["panels"].([]any)) != 1 || upd["title"] != "Vertrieb 2026" {
		t.Fatalf("unexpected update: %v", upd)
	}

	// Veraltete Version wird abgelehnt.
	st, stale := e.do("PUT", "/v1/reporting/dashboards/"+id, userA, tenantA, `{"title":"Alt","timeRange":"ytd","version":1,"panels":[]}`)
	e.expect(http.StatusConflict, st, stale)

	// Andere Mandanten sehen das Dashboard nicht.
	st, other := e.do("GET", "/v1/reporting/dashboards/"+id, userB, tenantB, "")
	e.expect(http.StatusNotFound, st, other)

	st, list = e.do("GET", "/v1/reporting/dashboards", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	if items := list["items"].([]any); len(items) != 1 {
		t.Fatalf("expected one dashboard, got %v", items)
	}

	st, del := e.do("DELETE", "/v1/reporting/dashboards/"+id, userA, tenantA, "")
	e.expect(http.StatusNoContent, st, del)
	st, gone := e.do("GET", "/v1/reporting/dashboards/"+id, userA, tenantA, "")
	e.expect(http.StatusNotFound, st, gone)
}

func TestReportingQueryRevenueAndExpenses(t *testing.T) {
	e := setupSales(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{
		"kind":"organization","name":"Report Kunde GmbH","email":"report@test.de",
		"street":"Hauptstraße 10","postalCode":"80331","city":"München","country":"DE"
	}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)

	today := time.Now().In(berlinForTest()).Format(time.DateOnly)
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId":"`+custID+`","type":"invoice","title":"Beratung",
		"date":"`+today+`","dueDate":"`+today+`",
		"items":[{"name":"Beratung","unit":"Std","quantityMilli":2000,"priceCents":10000,"taxRate":1900}]
	}`)
	e.expect(http.StatusCreated, st, inv)
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{
		"title":"Hosting","vendor":"Hetzner","category":"Hosting & Cloud",
		"expenseDate":"`+today+`","netCents":5000,"taxRate":1900,"status":"paid","reference":"R-1"
	}`)
	e.expect(http.StatusCreated, st, exp)

	st, metrics := e.do("GET", "/v1/reporting/metrics", userA, tenantA, "")
	e.expect(http.StatusOK, st, metrics)
	if len(metrics["items"].([]any)) < 10 {
		t.Fatalf("expected metric catalogue, got %v", metrics)
	}

	// Ob die Rechnung im Entwurf startet, hängt vom Ablauf ab; Ausgaben zählen sofort.
	st, res := e.do("GET", "/v1/reporting/query?metric=expenses_by_category&range=30d", userA, tenantA, "")
	e.expect(http.StatusOK, st, res)
	points := res["points"].([]any)
	if len(points) != 1 || points[0].(map[string]any)["label"] != "Hosting & Cloud" || res["total"] != float64(5000) {
		t.Fatalf("unexpected expenses by category: %v", res)
	}

	st, res = e.do("GET", "/v1/reporting/query?metric=expenses_by_period&range=30d", userA, tenantA, "")
	e.expect(http.StatusOK, st, res)
	if res["granularity"] != "day" || len(res["points"].([]any)) != 30 || res["total"] != float64(5000) {
		t.Fatalf("unexpected expense series: %v", res)
	}

	st, res = e.do("GET", "/v1/reporting/query?metric=revenue_by_period&range=12m", userA, tenantA, "")
	e.expect(http.StatusOK, st, res)
	if res["granularity"] != "month" || len(res["points"].([]any)) != 12 {
		t.Fatalf("unexpected revenue series: %v", res)
	}

	for _, metric := range []string{"revenue_total", "profit_by_period", "open_receivables", "overdue_receivables",
		"receivables_by_age", "invoices_by_status", "top_customers", "quotes_by_status", "new_customers_by_period",
		"bookings_by_period", "time_by_period", "time_by_project", "tickets_by_status", "expenses_total"} {
		for _, r := range []string{"7d", "90d", "last_year"} {
			st, res = e.do("GET", "/v1/reporting/query?metric="+metric+"&range="+r, userA, tenantA, "")
			e.expect(http.StatusOK, st, res)
		}
	}

	st, res = e.do("GET", "/v1/reporting/query?metric=unknown&range=30d", userA, tenantA, "")
	e.expect(http.StatusBadRequest, st, res)
	st, res = e.do("GET", "/v1/reporting/query?metric=revenue_total&range=5y", userA, tenantA, "")
	e.expect(http.StatusBadRequest, st, res)
}

func berlinForTest() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}
