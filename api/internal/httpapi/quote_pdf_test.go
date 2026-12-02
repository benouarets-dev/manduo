package httpapi

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeQuotePDF(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	option := `,{"description":"Option für Geräte","unit":"Stk.","quantityMilli":1000,"priceCents":50000,"taxRate":700,"optional":true}`
	draft := p.as(201, "POST", "/quotes", quoteBody(p.customer, 10000, option))["id"].(string)
	path := "/quotes/" + draft + "/pdf"
	check := func(base, query, user, customer string, want int) []byte {
		t.Helper()
		w := p.raw("GET", base+path+query, user, tenantA, customer, "", nil)
		if w.Code != want {
			t.Fatalf("%s%s: %d, want %d", base, query, w.Code, want)
		}
		if want == 200 && (w.Header().Get("Content-Type") != "application/pdf" ||
			!strings.Contains(w.Header().Get("Content-Disposition"), "Fassung-1.pdf") ||
			!bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-"))) {
			t.Fatalf("invalid PDF: %v", w.Header())
		}
		return w.Body.Bytes()
	}

	check("/v1", "?revision=1", userA, "", 200)
	check("/v1/portal", "", "otto", p.customer, 404)
	e.post(200, draft, "send")
	without := check("/v1/portal", "?revision=1&selection=", "otto", p.customer, 200)
	with := check("/v1/portal", "?revision=1&selection=1", "otto", p.customer, 200)
	if bytes.Equal(without, with) {
		t.Fatal("optional selection was ignored")
	}
	check("/v1/portal", "?selection=0", "otto", p.customer, 422)
	check("/v1/portal", "?revision=2", "otto", p.customer, 409)
	w := p.raw("GET", "/v1"+path, userB, tenantB, "", "", nil)
	if w.Code != 404 {
		t.Fatalf("foreign tenant PDF: %d", w.Code)
	}
}

func TestQuoteWithoutTitle(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	body := quoteBody(p.customer, 10000, "")
	draft := p.as(201, "POST", "/quotes", strings.Replace(body, `"title":"Angebot",`, "", 1))
	if draft["title"] != "" {
		t.Fatalf("expected empty quote title, got %v", draft["title"])
	}
	id := draft["id"].(string)
	quotePath := "/quotes/" + id
	titled := p.as(200, "PUT", quotePath, body, "If-Match", etag(int(draft["version"].(float64))))
	body = strings.Replace(body, `"title":"Angebot"`, `"title":"  "`, 1)
	cleared := p.as(200, "PUT", quotePath, body, "If-Match", etag(int(titled["version"].(float64))))
	if cleared["title"] != "" {
		t.Fatalf("expected trimmed title, got %v", cleared["title"])
	}

	e.post(200, id, "send")
	pdf := p.raw("GET", "/v1/portal"+quotePath+"/pdf", "otto", tenantA, p.customer, "", nil)
	if pdf.Code != 200 || !bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("quote PDF without a title: %d", pdf.Code)
	}
	e.as(200, "otto", id, "accept", choice)
	orders := p.as(200, "GET", "/orders", "")["items"].([]any)
	order := orders[0].(map[string]any)
	if order["projectId"] != nil {
		t.Fatalf("expected a new order to have no project: %v", order)
	}
	orderPath := "/orders/" + order["id"].(string)
	created := p.as(200, "POST", orderPath+"/project", "")
	if repeated := p.as(200, "POST", orderPath+"/project", ""); repeated["id"] != created["id"] {
		t.Fatalf("expected the same project on retry: %v", repeated)
	}
	status, page := p.portal("GET", "/projects", "otto", "")
	e.expect(200, status, page)
	if title := page["items"].([]any)[0].(map[string]any)["title"].(string); !strings.HasPrefix(title, "Auftrag ") {
		t.Fatalf("expected a project title from the order number, got %q", title)
	}
	projectPath := "/projects/" + created["id"].(string)
	p.as(201, "POST", projectPath+"/timer", `{}`)
	p.as(409, "POST", orderPath+"/complete", "")
	p.as(200, "POST", "/timer/stop", "")
	completed := p.as(200, "POST", orderPath+"/complete", "")
	if completed["status"] != "completed" || completed["projectId"] != created["id"] ||
		p.as(200, "GET", projectPath, "")["status"] != "completed" {
		t.Fatalf("expected order and linked project to be completed: %v", completed)
	}
	p.as(409, "POST", orderPath+"/cancel", "")

	other := e.quote(10000, "")
	e.as(200, "otto", other, "accept", choice)
	newOrder := p.as(200, "GET", "/orders?limit=1", "")["items"].([]any)[0].(map[string]any)
	cancelPath := "/orders/" + newOrder["id"].(string)
	if cancelled := p.as(200, "POST", cancelPath+"/cancel", ""); cancelled["status"] != "cancelled" {
		t.Fatalf("expected cancelled order: %v", cancelled)
	}
	p.as(409, "POST", cancelPath+"/project", "")
}
