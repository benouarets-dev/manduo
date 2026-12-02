package httpapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestIssueProjectInstallment(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	project := e.project("fixed")
	projectPath := "/projects/" + project
	drafts := "/invoice-installment-drafts"
	partial := p.as(201, "POST", projectPath+"/installment-drafts",
		`{"kind":"partial","title":"Abgenommene Planung","description":"Freigegebene Ausführungsplanung","netCents":120000,"serviceDate":"2026-10-30"}`)
	advance := p.as(201, "POST", projectPath+"/installment-drafts",
		`{"kind":"advance","title":"Projektstart","description":"Vereinbarte Vorauszahlung","netCents":100000}`)
	id := partial["id"].(string)
	issue := drafts + "/" + id + "/issue"
	if list := p.as(200, "GET", drafts+"?limit=1&page=2", ""); list["total"] != float64(2) || len(list["items"].([]any)) != 1 {
		t.Fatalf("unexpected list: %v", list)
	}
	status, out := p.do("GET", "/v1"+drafts+"/"+id, userB, tenantB, "")
	p.expect(404, status, out)
	portal := e.raw("GET", "/v1/portal"+drafts+"/"+id, "muster", tenantA, p.customer, "", nil)
	if portal.Code != 404 {
		t.Fatalf("unexpected portal access: %d %s", portal.Code, portal.Body)
	}
	p.as(422, "POST", issue, `{"date":"2026-10-29","taxRate":1900}`)
	p.as(422, "POST", issue, `{"date":"2026-11-05"}`)
	p.as(200, "POST", projectPath+"/complete", "")

	body := `{"date":"2026-11-05","dueDate":"2026-11-30","taxRate":1900}`
	type attempt struct {
		status int
		out    map[string]any
	}
	results := make(chan attempt, 2)
	for range 2 {
		go func() {
			status, out := p.do("POST", "/v1"+issue, userA, tenantA, body)
			results <- attempt{status, out}
		}()
	}
	first, second := <-results, <-results
	if second.status == 201 {
		first, second = second, first
	}
	p.expect(201, first.status, first.out)
	p.expect(409, second.status, second.out)
	if second.out["code"] != "installment_already_processed" {
		t.Fatalf("unexpected conflict: %v", second.out)
	}
	invoice := first.out
	if invoice["type"] != "partial" || invoice["serviceDate"] != "2026-10-30" || invoice["grossCents"] != float64(142800) {
		t.Fatalf("unexpected partial invoice: %v", invoice)
	}
	advancePath := drafts + "/" + advance["id"].(string) + "/issue"
	p.as(422, "POST", advancePath, `{"date":"2026-11-02","advanceReceivedOn":"2026-11-03","taxRate":700}`)
	advanceBody := `{"date":"2026-11-05","advanceReceivedOn":"2026-11-02","taxRate":700}`
	issuedAdvance := p.as(201, "POST", advancePath, advanceBody, "Idempotency-Key", "issue-advance")
	again := p.as(201, "POST", advancePath, advanceBody, "Idempotency-Key", "issue-advance")
	if issuedAdvance["id"] != again["id"] || issuedAdvance["type"] != "advance" || issuedAdvance["advanceReceivedOn"] != "2026-11-02" {
		t.Fatalf("unexpected advance or retry: %v / %v", issuedAdvance, again)
	}
	if count := e.count("SELECT count(*) FROM invoices"); count != 2 {
		t.Fatalf("expected exactly two invoices, got %d", count)
	}
	if list := p.as(200, "GET", drafts, ""); list["total"] != float64(0) {
		t.Fatalf("processed drafts still appear in the queue: %v", list)
	}
	detail := p.as(200, "GET", drafts+"/"+id, "")
	if detail["invoiceId"] != invoice["id"] || detail["invoiceNumber"] != invoice["number"] {
		t.Fatalf("draft lost invoice association: %v", detail)
	}
	links := p.as(200, "GET", projectPath+"/billing", "")["invoices"].([]any)
	if len(links) != 2 || links[0].(map[string]any)["manual"] != false || links[1].(map[string]any)["manual"] != false {
		t.Fatalf("expected two automatically linked invoices: %v", links)
	}
	p.as(404, "DELETE", projectPath+"/installment-drafts/"+id, "")
	for _, target := range []struct {
		invoice            map[string]any
		code, element, day string
	}{
		{invoice, "326", "ActualDeliveryDate", "2026-10-30"},
		{issuedAdvance, "386", "TaxPointDate", "2026-11-02"},
	} {
		r := e.raw("GET", "/v1/invoices/"+target.invoice["id"].(string)+"/xrechnung", userA, tenantA, "", "", nil)
		xml := r.Body.String()
		if r.Code != 200 || !strings.Contains(xml, ">"+target.code+"</cbc:InvoiceTypeCode>") ||
			!strings.Contains(xml, fmt.Sprintf("<cbc:%s>%s</cbc:%s>", target.element, target.day, target.element)) {
			t.Fatalf("invalid installment export: %d %s", r.Code, xml)
		}
	}
}

func TestMatchProjectInstallmentToSevDesk(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	project := e.project("fixed")
	projectPath := "/projects/" + project
	drafts := "/invoice-installment-drafts"
	addDraft := func() string {
		return p.as(201, "POST", projectPath+"/installment-drafts",
			`{"kind":"advance","title":"Abschlag","description":"Projektstart","netCents":10000}`)["id"].(string)
	}
	id, other := addDraft(), addDraft()
	if _, err := e.owner.Exec(context.Background(), "UPDATE customers SET source = 'sevdesk' WHERE tenant_id = $1 AND id = $2", tenantA, p.customer); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), "UPDATE tenants SET master = 'sevdesk' WHERE id = $1", tenantA); err != nil {
		t.Fatal(err)
	}
	p.as(409, "POST", drafts+"/"+id+"/issue", `{"taxRate":1900}`)
	seed := func(customer, number, typ, status string, net int) {
		t.Helper()
		_, err := e.owner.Exec(context.Background(), `INSERT INTO invoices
(tenant_id, customer_id, issuer, external_id, number, type, status, title, invoice_date, currency, net_cents, tax_cents, gross_cents, paid_cents, content_hash)
VALUES ($1, $2, 'sevdesk', $3, $3, $4, $5, 'Abschlag', '2026-10-10', 'EUR', $6, 0, $6, 0, '\x00')`, tenantA, customer, number, typ, status, net)
		if err != nil {
			t.Fatal(err)
		}
	}
	seed(p.customer, "AR-100", "advance", "open", 10000)
	seed(p.customer, "AR-101", "advance", "draft", 10000)
	seed(p.customer, "AR-102", "advance", "open", 9999)
	seed(p.customer, "TR-100", "partial", "open", 10000)
	for _, number := range []string{"AR-101", "AR-102", "TR-100", "fremd"} {
		p.as(422, "POST", drafts+"/"+id+"/match", fmt.Sprintf(`{"number":%q}`, number))
	}
	detail := p.as(200, "POST", drafts+"/"+id+"/match", `{"number":" ar-100 "}`)
	if detail["invoiceNumber"] != "AR-100" {
		t.Fatalf("unexpected invoice assignment: %v", detail)
	}
	p.as(422, "POST", drafts+"/"+other+"/match", `{"number":"AR-100"}`)
	links := p.as(200, "GET", projectPath+"/billing", "")["invoices"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["type"] != "advance" {
		t.Fatalf("unexpected project invoice links: %v", links)
	}
	if count := e.count("SELECT count(*) FROM invoices"); count != 4 {
		t.Fatalf("matching changed invoice count: %d", count)
	}
}
