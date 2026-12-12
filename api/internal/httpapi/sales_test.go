package httpapi

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

type salesEnv struct {
	portalEnv
	muster, otto string
}

// setupSales: HMA mit Admin "muster" und Mitarbeiter "otto", Freigabe ab 250 € netto.
func setupSales(t *testing.T) salesEnv {
	p, muster := setupPortal(t)
	e := salesEnv{p, muster, p.addOtto()}
	e.rule(`"windowDays":0,"allowSelf":false`)
	return e
}

func (e salesEnv) rule(rest string) {
	e.t.Helper()
	status, current := e.portal("GET", "/approval-rule", "muster", "")
	e.expect(200, status, current)
	body := `{"enabled":true,"thresholdCents":25000,"basis":"net",` + rest + `}`
	if strings.HasPrefix(rest, "{") {
		body = rest
	}
	status, out := e.portal("PUT", "/approval-rule", "muster", body, "If-Match", etag(int(current["version"].(float64))))
	e.expect(200, status, out)
}

func quoteBody(customer string, cents int, extra string) string {
	return fmt.Sprintf(`{"customerId":%q,"title":"Angebot","validUntil":"2100-01-01","items":[{"description":"Leistung","unit":"Std.","quantityMilli":1000,"priceCents":%d,"taxRate":1900}%s]}`, customer, cents, extra)
}

func (e salesEnv) quote(cents int, extra string) string {
	e.t.Helper()
	status, q := e.do("POST", "/v1/quotes", userA, tenantA, quoteBody(e.customer, cents, extra))
	e.expect(201, status, q)
	e.post(200, q["id"].(string), "send")
	return q["id"].(string)
}

func (e salesEnv) post(want int, id, action string) map[string]any {
	e.t.Helper()
	status, out := e.do("POST", "/v1/quotes/"+id+"/"+action, userA, tenantA, "")
	e.expect(want, status, out)
	return out
}

func (e salesEnv) as(want int, user, id, action, body string) map[string]any {
	e.t.Helper()
	status, out := e.portal("POST", "/quotes/"+id+"/"+action, user, body)
	e.expect(want, status, out)
	return out
}

const (
	choice  = `{"revision":1,"selection":[]}`
	approve = `{"revision":1,"selection":[],"approve":true}`
	reject  = `{"revision":1,"selection":[],"approve":false,"comment":"Zu teuer"}`
)

func TestApprovalThreshold(t *testing.T) {
	e := setupSales(t)
	e.as(200, "otto", e.quote(24999, ""), "accept", choice)

	id := e.quote(25000, "")
	if out := e.as(409, "otto", id, "accept", choice); out["code"] != "approval_required" {
		t.Fatalf("code: %v", out)
	}
	// Auch der Admin nimmt nicht ohne Freigabe an und gibt nichts Eigenes frei.
	e.as(409, "muster", id, "accept", choice)
	e.as(409, "muster", id, "decision", approve)
	e.as(200, "otto", id, "approval", choice)
	e.as(409, "otto", id, "approval", choice)
	e.as(403, "otto", id, "decision", approve)
	e.as(409, "otto", id, "accept", choice)
	e.as(200, "muster", id, "decision", approve)
	e.as(409, "muster", id, "decision", reject)
	out := e.as(200, "otto", id, "accept", choice)
	if out["status"] != "accepted" {
		t.Fatalf("status: %v", out["status"])
	}
	e.as(409, "otto", id, "accept", choice)

	status, orders := e.portal("GET", "/orders", "otto", "")
	e.expect(200, status, orders)
	items := orders["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["approvedBy"] != "Max Muster" || items[1].(map[string]any)["approvedBy"] != nil {
		t.Fatalf("orders: %v", items)
	}
	status, records := e.portal("GET", "/records", "otto", "")
	e.expect(200, status, records)
	kinds := map[string]int{}
	for _, item := range records["items"].([]any) {
		record := item.(map[string]any)
		kind := record["kind"].(string)
		kinds[kind]++
		if record[kind] == nil {
			t.Fatalf("missing %s data: %v", kind, record)
		}
	}
	if kinds["quote"] != 2 || kinds["order"] != 2 {
		t.Fatalf("expected quotes and orders in one list: %v", records)
	}
}

func TestGrossBasis(t *testing.T) {
	e := setupSales(t)
	e.rule(`{"enabled":true,"thresholdCents":25000,"basis":"gross","windowDays":0,"allowSelf":false}`)
	e.as(200, "otto", e.quote(21007, ""), "accept", choice)
	e.as(409, "otto", e.quote(21008, ""), "accept", choice)
}

func TestSelfApproval(t *testing.T) {
	e := setupSales(t)
	id := e.quote(30000, "")
	e.as(200, "muster", id, "approval", choice)
	if out := e.as(403, "muster", id, "decision", approve); out["code"] != "self_approval" {
		t.Fatalf("code: %v", out)
	}
	e.rule(`"windowDays":0,"allowSelf":true`)
	e.as(200, "muster", id, "accept", choice)
	if n := e.count(`SELECT count(*) FROM orders o JOIN approvals a ON a.id = o.approval_id WHERE a.decided_by = o.accepted_by`); n != 1 {
		t.Fatalf("self approval not recorded")
	}
	// Mitarbeiter profitieren davon nicht.
	e.as(409, "otto", e.quote(30000, ""), "accept", choice)
}

func TestRejectionAndRevision(t *testing.T) {
	e := setupSales(t)
	id := e.quote(30000, "")
	e.as(200, "otto", id, "approval", choice)
	e.as(200, "muster", id, "decision", reject)
	e.as(409, "otto", id, "accept", choice)
	e.as(200, "otto", id, "approval", choice)
	e.as(200, "muster", id, "decision", approve)

	// Eine Änderung macht die Freigabe ungültig.
	draft := e.post(200, id, "revise")
	status, body := e.portal("GET", "/quotes/"+id, "otto", "")
	e.expect(404, status, body)
	status, body = e.do("PUT", "/v1/quotes/"+id, userA, tenantA, quoteBody(e.customer, 90000, ""), "If-Match", etag(int(draft["version"].(float64))))
	e.expect(200, status, body)
	e.post(200, id, "send")
	if out := e.as(409, "otto", id, "accept", choice); out["code"] != "quote_changed" {
		t.Fatalf("code: %v", out)
	}
	if out := e.as(409, "otto", id, "accept", `{"revision":2,"selection":[]}`); out["code"] != "approval_required" {
		t.Fatalf("code: %v", out)
	}
	// Nach dem Versand gibt es keine Änderung mehr.
	status, body = e.do("PUT", "/v1/quotes/"+id, userA, tenantA, quoteBody(e.customer, 1, ""), "If-Match", `"99"`)
	e.expect(409, status, body)
}

func TestOptionalItemsNeedOwnApproval(t *testing.T) {
	e := setupSales(t)
	id := e.quote(20000, `,{"description":"Extra","unit":"","quantityMilli":1000,"priceCents":10000,"taxRate":1900,"optional":true}`)
	with := `{"revision":1,"selection":[1]}`
	if out := e.as(409, "otto", id, "accept", with); out["code"] != "approval_required" {
		t.Fatalf("code: %v", out)
	}
	e.as(422, "otto", id, "accept", `{"revision":1,"selection":[0]}`)
	e.as(200, "otto", id, "approval", with)
	for query, want := range map[string]string{"": "pending", "?selection=": "none"} {
		status, offer := e.portal("GET", "/quotes/"+id+query, "muster", "")
		e.expect(200, status, offer)
		if offer["state"] != want {
			t.Errorf("state%s = %v, want %s", query, offer["state"], want)
		}
	}
	e.as(200, "muster", id, "decision", `{"revision":1,"selection":[1],"approve":true}`)
	out := e.as(200, "otto", id, "accept", `{"revision":1,"selection":[1,1]}`)
	if out["totals"].(map[string]any)["netCents"] != float64(30000) {
		t.Fatalf("totals: %v", out["totals"])
	}
}

func TestSplittingIsDetected(t *testing.T) {
	e := setupSales(t)
	e.rule(`"windowDays":30,"allowSelf":false`)
	a, b := e.quote(15000, ""), e.quote(15000, "")
	// Gleichzeitige Annahmen: nur eine kommt ohne Freigabe durch.
	var wg sync.WaitGroup
	for _, id := range []string{a, b} {
		wg.Go(func() { e.portal("POST", "/quotes/"+id+"/accept", "otto", choice) })
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("%d orders", n)
	}
	// Freigegebene Aufträge zählen nicht mit.
	if _, err := e.owner.Exec(context.Background(), `UPDATE orders SET accepted_at = now() - interval '31 days'`); err != nil {
		t.Fatal(err)
	}
	e.as(200, "otto", e.quote(24999, ""), "accept", choice)
}

func TestRolesAndDrafts(t *testing.T) {
	e := setupSales(t)
	status, q := e.do("POST", "/v1/quotes", userA, tenantA, quoteBody(e.customer, 100, ""))
	e.expect(201, status, q)
	status, body := e.portal("GET", "/quotes/"+q["id"].(string), "muster", "")
	e.expect(404, status, body)
	id := e.quote(100, "")
	for _, role := range []string{"readonly", "accounting"} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET role = $1 WHERE id = $2`, role, e.otto); err != nil {
			t.Fatal(err)
		}
		status, body = e.portal("GET", "/quotes/"+id, "otto", "")
		e.expect(200, status, body)
		e.as(403, "otto", id, "accept", choice)
		e.as(403, "otto", id, "decline", choice)
		status, body = e.portal("POST", "/requests", "otto", `{"title":"x"}`)
		e.expect(403, status, body)
	}
	status, body = e.portal("PUT", "/approval-rule", "otto", `{}`, "If-Match", `"1"`)
	e.expect(403, status, body)
	for role, want := range map[string]int{"support": 403, "accounting": 403, "sales": 201} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = $1`, role); err != nil {
			t.Fatal(err)
		}
		status, body = e.do("POST", "/v1/quotes", userA, tenantA, quoteBody(e.customer, 100, ""))
		e.expect(want, status, body)
	}
}

func TestExpiredWithdrawnDeclined(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	draft := p.as(201, "POST", "/quotes", strings.Replace(quoteBody(p.customer, 100, ""), "2100-01-01", "2020-01-01", 1))
	expired := draft["id"].(string)
	sent := e.post(200, expired, "send")
	if sent["status"] != "sent" || sent["expired"] != true || sent["validUntil"] != "2020-01-01" {
		t.Fatalf("expired offer should be sent with its original validity: %v", sent)
	}
	status, offer := p.portal("GET", "/quotes/"+expired, "otto", "")
	e.expect(200, status, offer)
	if offer["expired"] != true || offer["canAccept"] != false {
		t.Fatalf("expired offer should be visible without being acceptable: %v", offer)
	}
	if out := e.as(409, "otto", expired, "accept", choice); out["code"] != "quote_expired" {
		t.Fatalf("code: %v", out)
	}
	withdrawn := e.quote(100, "")
	e.post(200, withdrawn, "withdraw")
	e.as(409, "otto", withdrawn, "accept", choice)
	declined := e.quote(100, "")
	e.as(200, "otto", declined, "decline", choice)
	e.as(409, "otto", declined, "accept", choice)
	e.post(200, declined, "revise")
}

func TestRequestToQuote(t *testing.T) {
	e := setupSales(t)
	status, r := e.portal("POST", "/requests", "otto", `{"title":"Neue Website","description":"Bitte anbieten"}`)
	e.expect(201, status, r)
	id := r["id"].(string)
	body := strings.Replace(quoteBody(e.customer, 100, ""), `{"customerId"`, `{"requestId":"`+id+`","customerId"`, 1)
	status, q := e.do("POST", "/v1/quotes", userA, tenantA, body)
	e.expect(201, status, q)
	quoteID := q["id"].(string)
	status, q = e.do("POST", "/v1/quotes", userA, tenantA, body)
	e.expect(422, status, q)
	// Wer angefragt hat, gibt nicht frei, auch wenn ein Kollege die Freigabe anstößt.
	status, r = e.portal("POST", "/requests", "muster", `{"title":"Eigene Anfrage"}`)
	e.expect(201, status, r)
	status, own := e.do("POST", "/v1/quotes", userA, tenantA, strings.Replace(quoteBody(e.customer, 30000, ""), `{"customerId"`, `{"requestId":"`+r["id"].(string)+`","customerId"`, 1))
	e.expect(201, status, own)
	e.post(200, own["id"].(string), "send")
	e.as(200, "otto", own["id"].(string), "approval", choice)
	e.as(403, "muster", own["id"].(string), "decision", approve)

	status, q = e.do("POST", "/v1/requests/"+id+"/close", userA, tenantA, "")
	e.expect(409, status, q)

	status, detail := e.portal("GET", "/requests/"+id, "otto", "")
	e.expect(200, status, detail)
	if detail["title"] != "Neue Website" {
		t.Fatalf("unexpected request: %v", detail)
	}
	e.post(200, quoteID, "send")
	e.as(200, "otto", quoteID, "accept", choice)
	var orderID string
	for _, path := range []string{"/quotes", "/orders"} {
		status, linked := e.portal("GET", path+"?request="+id, "otto", "")
		e.expect(200, status, linked)
		if linked["total"] != float64(1) {
			t.Fatalf("unexpected records linked to request at %s: %v", path, linked)
		}
		if path == "/orders" {
			orderID = linked["items"].([]any)[0].(map[string]any)["id"].(string)
		}
	}
	status, project := e.do("POST", "/v1/orders/"+orderID+"/project", userA, tenantA, "")
	e.expect(200, status, project)
	makeInvoice := func(title string) map[string]any {
		t.Helper()
		status, invoice := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
			`{"customerId":%q,"title":%q,"taxRegime":"small_business","items":[{"name":"Leistung","quantityMilli":1000,"priceCents":25000}]}`, e.customer, title))
		e.expect(201, status, invoice)
		return invoice
	}
	invoice := makeInvoice("Zum Projekt")
	makeInvoice("Ohne Bezug")
	status, linked := e.do("POST", "/v1/projects/"+project["id"].(string)+"/invoice-links", userA, tenantA,
		fmt.Sprintf(`{"number":%q,"issuer":"manduo"}`, invoice["number"]))
	e.expect(200, status, linked)
	invoicePath := "/invoices?request=" + id
	status, visible := e.portal("GET", invoicePath, "muster", "")
	e.expect(200, status, visible)
	if visible["total"] != float64(1) || visible["items"].([]any)[0].(map[string]any)["id"] != invoice["id"] {
		t.Fatalf("unexpected project invoices linked to request: %v", visible)
	}
	status, denied := e.portal("GET", invoicePath, "otto", "")
	e.expect(403, status, denied)
}

func TestSalesIsolationAndImmutability(t *testing.T) {
	e := setupSales(t)
	ctx := context.Background()
	id := e.quote(30000, "")
	e.as(200, "otto", id, "approval", choice)
	e.as(200, "muster", id, "decision", approve)
	for _, path := range []string{"/v1/quotes/" + id, "/v1/customers/" + e.customer + "/approval-rule"} {
		status, body := e.do("GET", path, userB, tenantB, "")
		e.expect(404, status, body)
	}
	status, body := e.do("POST", "/v1/quotes", userB, tenantB, quoteBody(e.customer, 100, ""))
	e.expect(422, status, body)
	status, body = e.do("POST", "/v1/quotes/"+id+"/withdraw", userB, tenantB, "")
	e.expect(404, status, body)

	other := portalEnv{env: e.env}
	_, c := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Andere AG"}`)
	other.customer = c["id"].(string)
	contact := other.staff(201, "POST", "/contacts", `{"firstName":"A","lastName":"B","email":"a@b.example","role":"admin"}`)["id"].(string)
	other.accept(200, "fremd", tenantA, other.staff(201, "POST", "/contacts/"+contact+"/invitation", "")["token"].(string))
	status, body = other.portal("GET", "/quotes/"+id, "fremd", "")
	e.expect(404, status, body)
	status, body = other.portal("POST", "/quotes/"+id+"/accept", "fremd", choice)
	e.expect(404, status, body)

	err := database.WithTenant(ctx, e.app, identity.Principal{Issuer: "dev", Subject: userA}, uuid.MustParse(tenantA), func(tx pgx.Tx, _ database.Actor) error {
		for _, q := range []string{`UPDATE quote_revisions SET title = 'x'`, `UPDATE approvals SET comment = 'x', decision = 'rejected'`} {
			tag, err := tx.Exec(ctx, q)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s: %d rows, %v", q, tag.RowsAffected(), err)
			}
		}
		_, err := tx.Exec(ctx, `UPDATE orders SET net_cents = 0`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("orders are mutable: %v", err)
	}
}

func TestQuoteNumbers(t *testing.T) {
	e := setupSales(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := map[string]bool{}
	for range 5 {
		status, q := e.do("POST", "/v1/quotes", userA, tenantA, quoteBody(e.customer, 100, ""))
		e.expect(201, status, q)
		wg.Go(func() {
			_, out := e.do("POST", "/v1/quotes/"+q["id"].(string)+"/send", userA, tenantA, "")
			mu.Lock()
			seen[fmt.Sprint(out["number"])] = true
			mu.Unlock()
		})
	}
	wg.Wait()
	if len(seen) != 5 || seen["<nil>"] {
		t.Fatalf("numbers: %v", seen)
	}
}

func TestCopyAndDeleteQuoteDraft(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	status, request := p.portal("POST", "/requests", "otto", `{"title":"Anfrage für Angebot"}`)
	p.expect(201, status, request)
	requestID := request["id"].(string)
	body := strings.Replace(quoteBody(p.customer, 100, ""), `{"customerId"`, `{"requestId":"`+requestID+`","customerId"`, 1)
	draft := p.as(201, "POST", "/quotes", body)
	draftPath := "/quotes/" + draft["id"].(string)

	copied := p.as(201, "POST", draftPath+"/copy", "", "Idempotency-Key", "test-copy-quote")
	retried := p.as(201, "POST", draftPath+"/copy", "", "Idempotency-Key", "test-copy-quote")
	if copied["id"] != retried["id"] || copied["id"] == draft["id"] ||
		copied["status"] != "draft" || copied["number"] != nil || copied["requestId"] != nil ||
		copied["customerId"] != draft["customerId"] || copied["title"] != draft["title"] ||
		copied["validUntil"] == draft["validUntil"] || len(copied["items"].([]any)) != 1 {
		t.Fatalf("unexpected copy: %v", copied)
	}
	p.as(412, "DELETE", draftPath, "", "If-Match", etag(999))
	req := httptest.NewRequest("DELETE", "/v1"+draftPath, nil)
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	req.Header.Set("If-Match", etag(int(draft["version"].(float64))))
	res := httptest.NewRecorder()
	e.h.ServeHTTP(res, req)
	if res.Code != 204 {
		t.Fatalf("delete draft: %d %s", res.Code, res.Body)
	}
	p.as(404, "GET", draftPath, "")
	p.as(200, "POST", "/requests/"+requestID+"/close", "")

	copyPath := "/quotes/" + copied["id"].(string)
	sent := p.as(200, "POST", copyPath+"/send", "")
	p.as(409, "DELETE", copyPath, "", "If-Match", etag(int(sent["version"].(float64))))
	revised := p.as(200, "POST", copyPath+"/revise", "")
	p.as(409, "DELETE", copyPath, "", "If-Match", etag(int(revised["version"].(float64))))
}

func TestQuoteDiscounts(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	body := fmt.Sprintf(`{"customerId":%q,"title":"Rabattangebot","validUntil":"2100-01-01","discountCents":500,"items":[
	  {"description":"Leistung","quantityMilli":2500,"priceCents":4000,"taxRate":1900,"discountPercent":1000},
	  {"description":"Buch","quantityMilli":1000,"priceCents":1000,"taxRate":700},
	  {"description":"Option","quantityMilli":1000,"priceCents":2000,"taxRate":700,"discountCents":500,"optional":true}
	]}`, p.customer)
	p.as(422, "POST", "/quotes", strings.Replace(body, "discountCents\":500", "discountCents\":10001", 1))
	p.as(422, "POST", "/quotes", strings.Replace(body, "discountPercent\":1000", "discountPercent\":10001", 1))
	draft := p.as(201, "POST", "/quotes", body)
	path := "/quotes/" + draft["id"].(string)
	updated := p.as(200, "PUT", path,
		strings.Replace(body, "discountCents\":500", "discountCents\":1000", 1),
		"If-Match", etag(int(draft["version"].(float64))))
	check := func(record map[string]any, net, tax float64) {
		t.Helper()
		totals := record["totals"].(map[string]any)
		if totals["netCents"] != net || totals["taxCents"] != tax || totals["grossCents"] != net+tax {
			t.Fatalf("discounted totals: %v", totals)
		}
	}
	check(updated, 9000, 1602)
	check(p.as(201, "POST", path+"/copy", ""), 9000, 1602)
	p.as(200, "POST", path+"/send", "")
	status, offer := p.portal("GET", path+"?selection=2", "muster", "")
	e.expect(200, status, offer)
	check(offer, 10500, 1721)
	accepted := e.as(200, "otto", draft["id"].(string), "accept", `{"revision":1,"selection":[2]}`)
	check(accepted, 10500, 1721)
	rendered := p.raw("GET", "/v1/portal"+path+"/pdf", "otto", tenantA, p.customer, "", nil)
	if rendered.Code != 200 || !strings.HasPrefix(rendered.Body.String(), "%PDF-") {
		t.Fatalf("discounted quote PDF: HTTP %d", rendered.Code)
	}
}

func TestQuoteDocumentDate(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	body := quoteBody(p.customer, 10000, "")
	dated := strings.Replace(body, `{"customerId"`, `{"date":"2025-05-01","customerId"`, 1)
	p.as(422, "POST", "/quotes", strings.Replace(dated, "2025-05-01", "2025-02-30", 1))
	draft := p.as(201, "POST", "/quotes", dated)
	id := draft["id"].(string)
	path := "/quotes/" + id
	if draft["date"] != "2025-05-01" {
		t.Fatalf("first document date: %v", draft["date"])
	}
	update := p.as(200, "PUT", path, strings.Replace(dated, "2025-05-01", "2025-05-02", 1),
		"If-Match", etag(int(draft["version"].(float64))))
	same := p.as(200, "PUT", path, body, "If-Match", etag(int(update["version"].(float64))))
	if same["date"] != "2025-05-02" || same["validUntil"] != "2100-01-01" {
		t.Fatalf("date not retained separately from expiry: %v", same)
	}
	e.post(200, id, "send")
	status, offer := p.portal("GET", path, "muster", "")
	e.expect(200, status, offer)
	if offer["date"] != "2025-05-02" {
		t.Fatalf("portal document date: %v", offer["date"])
	}
}

func TestDocumentNumberOverrides(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	preview := func(kind string) string {
		ranges := p.as(200, "GET", "/number-ranges", "")["items"].([]any)
		for _, row := range ranges {
			value := row.(map[string]any)
			if value["kind"] == kind {
				return value["preview"].(string)
			}
		}
		t.Fatalf("missing number range %q", kind)
		return ""
	}
	quoteBody := quoteBody(p.customer, 10000, "")
	customQuote := preview("quote")
	body := strings.Replace(quoteBody, `{"customerId"`, fmt.Sprintf(`{"numberOverride":%q,"customerId"`, customQuote), 1)
	first := p.as(201, "POST", "/quotes", body)
	second := p.as(201, "POST", "/quotes", body)
	path := "/quotes/" + first["id"].(string)
	if first["number"] != nil || first["numberOverride"] != customQuote {
		t.Fatalf("override should be pending: %v", first)
	}
	if sent := p.as(200, "POST", path+"/send", ""); sent["number"] != customQuote {
		t.Fatalf("custom quote number: %v", sent["number"])
	}
	p.as(422, "POST", "/quotes/"+second["id"].(string)+"/send", "")
	freshQuote := preview("quote")
	if freshQuote == customQuote {
		t.Fatal("quote preview still suggests an occupied number")
	}
	auto := p.as(201, "POST", "/quotes", quoteBody)
	if sent := e.post(200, auto["id"].(string), "send"); sent["number"] != freshQuote {
		t.Fatalf("automatic quote number: got %v, want %s", sent["number"], freshQuote)
	}

	inv := fmt.Sprintf(`{"customerId":%q,"draft":true,"items":[{"name":"Leistung","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]}`, p.customer)
	invoice := p.as(201, "POST", "/invoices", inv)
	invoicePath := "/invoices/" + invoice["id"].(string)
	const invoiceNumber = "RE-MANUELL-7"
	inv = strings.Replace(inv, `{"customerId"`, `{"numberOverride":"RE-MANUELL-7","customerId"`, 1)
	draft := p.as(200, "PUT", invoicePath, inv)
	if draft["numberOverride"] != invoiceNumber || draft["number"] != "" {
		t.Fatalf("invoice draft number: %v", draft)
	}
	issued := p.as(200, "POST", invoicePath+"/send", "")
	if issued["number"] != invoiceNumber {
		t.Fatalf("custom invoice number: %v", issued["number"])
	}
	p.as(409, "PUT", invoicePath, inv)
	duplicate := strings.Replace(strings.Replace(inv, invoiceNumber, "re-manuell-7", 1), `"draft":true`, `"draft":false`, 1)
	p.as(422, "POST", "/invoices", duplicate)
}

func TestRecordExpiredQuoteAcceptance(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	body := strings.Replace(quoteBody(p.customer, 10000,
		`,{"description":"Option","unit":"Stk","quantityMilli":1000,"priceCents":2000,"taxRate":1900,"optional":true}`),
		"2100-01-01", "2020-01-01", 1)
	draft := p.as(201, "POST", "/quotes", body)
	id := draft["id"].(string)
	path := "/quotes/" + id
	e.post(200, id, "send")
	p.as(422, "POST", path+"/record-acceptance", choice)
	p.as(422, "POST", path+"/record-acceptance", `{"revision":1,"selection":[],"acceptedOn":"2200-01-01"}`)
	actual := p.as(200, "POST", path+"/record-acceptance", `{"revision":1,"selection":[1],"acceptedOn":"2020-01-02"}`)
	if actual["status"] != "accepted" || actual["acceptedOn"] != "2020-01-02" {
		t.Fatalf("recorded acceptance: %v", actual)
	}
	p.as(409, "POST", path+"/record-acceptance", `{"revision":1,"selection":[1],"acceptedOn":"2020-01-02"}`)
	orders := p.as(200, "GET", "/orders", "")["items"].([]any)
	if len(orders) != 1 {
		t.Fatalf("expected one order, got %v", orders)
	}
	order := orders[0].(map[string]any)
	if order["recordedManually"] != true ||
		order["totals"].(map[string]any)["netCents"] != float64(12000) ||
		!strings.HasPrefix(order["acceptedBy"].(string), "Erfasst von ") {
		t.Fatalf("recorded order: %v", order)
	}
	status, portalOrders := p.portal("GET", "/orders", "muster", "")
	e.expect(200, status, portalOrders)
	if portalOrders["items"].([]any)[0].(map[string]any)["acceptedBy"] != "Außerhalb des Portals" {
		t.Fatalf("portal order source: %v", portalOrders)
	}
	if projects := p.as(200, "GET", "/projects", "")["items"].([]any); len(projects) != 0 {
		t.Fatalf("expected no automatic project, got %v", projects)
	}

	current := e.quote(10000, "")
	normal := p.as(200, "POST", "/quotes/"+current+"/record-acceptance", choice)
	if normal["status"] != "accepted" || normal["acceptedOn"] == nil {
		t.Fatalf("valid quote with default acceptance date: %v", normal)
	}
}
