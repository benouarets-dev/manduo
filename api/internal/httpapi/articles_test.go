package httpapi

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func TestArticleCatalog(t *testing.T) {
	e, _ := setupPortal(t)
	const base = "/v1/articles"
	input := func(number string, price int) string {
		return fmt.Sprintf(`{"number":%q,"name":"Material","description":"Platte Eiche","unit":"Stk.","priceCents":%d,"taxRate":1900}`, number, price)
	}
	as := func(want int, method, path, body string, headers ...string) map[string]any {
		t.Helper()
		status, out := e.do(method, path, userA, tenantA, body, headers...)
		e.expect(want, status, out)
		return out
	}
	article := as(201, "POST", base, input(" M-001 ", 4290), "Idempotency-Key", "article-1")
	id := article["id"].(string)
	path := base + "/" + id
	retry := as(201, "POST", base, input(" M-001 ", 4290), "Idempotency-Key", "article-1")
	if retry["id"] != id {
		t.Fatalf("retry created a different article: %v", retry)
	}
	duplicate := as(422, "POST", base, input("m-001", 890))
	if duplicate["errors"].(map[string]any)["number"] == nil {
		t.Fatalf("missing article number error: %v", duplicate)
	}
	results := as(200, "GET", base+"?search=eiche", "")
	if results["total"] != float64(1) {
		t.Fatalf("description search: %v", results)
	}
	match := results["items"].([]any)[0].(map[string]any)
	if match["number"] != "M-001" || match["priceCents"] != float64(4290) {
		t.Fatalf("article search: %v", match)
	}

	status, out := e.do("GET", base, userB, tenantB, "")
	e.expect(200, status, out)
	if out["total"] != float64(0) {
		t.Fatalf("foreign tenant saw articles: %v", out)
	}
	status, out = e.do("PUT", path, userB, tenantB, input("M-001", 10), "If-Match", etag(1))
	e.expect(404, status, out)
	status, out = e.do("GET", base, "muster", tenantA, "")
	e.expect(403, status, out)
	ctx := context.Background()
	err := database.WithPortal(ctx, e.app, identity.Principal{Issuer: "dev", Subject: "muster"},
		uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, _ database.Actor) error {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM articles").Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("portal transaction saw %d articles", n)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}

	quote := as(201, "POST", "/v1/quotes", fmt.Sprintf(
		`{"customerId":%q,"title":"Materialangebot","validUntil":"2100-01-01","items":[{"description":%q,"unit":%q,"quantityMilli":1000,"priceCents":%.0f,"taxRate":%.0f}]}`,
		e.customer, match["description"], match["unit"], match["priceCents"], match["taxRate"]))
	as(428, "PUT", path, input("M-001", 4590))
	as(200, "PUT", path, input("M-001", 4590), "If-Match", etag(1))
	as(412, "PUT", path, input("M-001", 4590), "If-Match", etag(1))
	as(200, "POST", path+"/archive", "", "If-Match", etag(2))
	as(409, "PUT", path, input("M-001", 4590), "If-Match", etag(3))
	if active := as(200, "GET", base, ""); active["total"] != float64(0) {
		t.Fatalf("archived article returned by default: %v", active)
	}
	if archived := as(200, "GET", base+"?archived=true", ""); archived["total"] != float64(1) {
		t.Fatalf("archive filter: %v", archived)
	}
	as(422, "POST", base, input("M-001", 890))
	saved := as(200, "GET", "/v1/quotes/"+quote["id"].(string), "")
	if item := saved["items"].([]any)[0].(map[string]any); item["priceCents"] != float64(4290) || item["description"] != "Platte Eiche" {
		t.Fatalf("saved item changed: %v", item)
	}
	as(200, "POST", path+"/restore", "", "If-Match", etag(3))
	if active := as(200, "GET", base, ""); active["total"] != float64(1) {
		t.Fatalf("restored article missing: %v", active)
	}

	e.exec(`UPDATE memberships SET role = 'readonly' WHERE tenant_id = '` + tenantA + `'`)
	as(200, "GET", base, "")
	as(403, "POST", base, input("M-002", 100))
	as(403, "POST", path+"/archive", "", "If-Match", etag(4))
	e.exec(`UPDATE memberships SET role = 'sales' WHERE tenant_id = '` + tenantA + `'`)
	e.exec(`UPDATE tenants SET master = 'sevdesk' WHERE id = '` + tenantA + `'`)
	as(200, "GET", base, "")
	as(409, "POST", base, input("M-002", 100))
	as(409, "PUT", path, input("M-001", 120), "If-Match", etag(4))
	as(409, "POST", path+"/archive", "", "If-Match", etag(4))
}
