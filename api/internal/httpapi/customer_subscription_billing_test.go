package httpapi

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func TestCustomerSubscriptionBillingAndCancellation(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","vatId":"DE136695976","iban":"DE89370400440532013000","taxRegime":"standard"}`)
	customer := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer, `{"kind":"organization","name":"HMA","email":"re@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))

	pkg := p.as(201, "POST", "/stalwart/packages", `{"name":"NetBird Büro","service":"NetBird","mailboxCount":1,"billingCycle":"monthly"}`)
	path := "/customers/" + p.customer
	booking := p.as(201, "POST", path+"/stalwart/subscriptions", fmt.Sprintf(`{"packageId":%q}`, pkg["id"]))
	if booking["service"] != "NetBird" {
		t.Fatalf("missing service: %v", booking)
	}
	if ov := p.as(200, "GET", path+"/stalwart", ""); ov["totalMailboxQuota"] != float64(0) {
		t.Fatal("a non-mail service must not increase the mail quota")
	}

	template := fmt.Sprintf(`{"customerId":%q,"subscriptionId":%q,"title":"NetBird monatlich","interval":"monthly","nextRunDate":"2026-01-15","items":[{"name":"NetBird","unit":"Monat","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, p.customer, booking["id"])
	series := p.as(201, "POST", "/recurring-invoices", template)
	p.as(422, "POST", "/recurring-invoices", template)
	run := "/recurring-invoices/" + series["id"].(string) + "/run"
	inv := p.as(201, "POST", run, "")
	invoicePath := "/invoices/" + inv["id"].(string)
	if inv["subscriptionInvoice"] != true || inv["sepaTransferAllowed"] != false {
		t.Fatalf("unexpected payment classification: %v", inv)
	}
	if denied := p.as(409, "POST", invoicePath+"/payment", `{"amountCents":100}`); denied["code"] != "subscription_online_only" {
		t.Fatalf("unexpected payment error: %v", denied)
	}
	bank := p.as(201, "POST", "/bank-transactions", `{"counterparty":"Testkunde","amountCents":100}`)
	match := "/bank-transactions/" + bank["id"].(string) + "/match"
	p.as(409, "POST", match, fmt.Sprintf(`{"invoiceId":%q}`, inv["id"]))
	xml := e.raw("GET", "/v1"+invoicePath+"/xrechnung", userA, tenantA, "", "", nil)
	if xml.Code != 200 || !strings.Contains(xml.Body.String(), "<cbc:PaymentMeansCode>68</cbc:PaymentMeansCode>") || strings.Contains(xml.Body.String(), "PayeeFinancialAccount") {
		t.Fatalf("expected online payment in XRechnung, status %d", xml.Code)
	}

	ordinary := p.as(201, "POST", "/invoices", fmt.Sprintf(`{"customerId":%q,"title":"Einzelauftrag","items":[{"name":"Arbeit","unit":"Stk","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]}`, p.customer))
	if ordinary["subscriptionInvoice"] != false || ordinary["sepaTransferAllowed"] != true {
		t.Fatalf("ordinary invoice should allow SEPA: %v", ordinary)
	}
	ordinaryPath := "/invoices/" + ordinary["id"].(string)
	p.as(200, "POST", ordinaryPath+"/payment", `{"amountCents":100}`)
	for _, tc := range []struct {
		origin string
		id     any
	}{{"subscription", inv["id"]}, {"single", ordinary["id"]}} {
		status, records := p.portal("GET", "/records?kind=invoice&origin="+tc.origin, "muster", "")
		e.expect(200, status, records)
		items := records["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != tc.id {
			t.Fatalf("unexpected invoices for %s: %v", tc.origin, items)
		}
	}
	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_123456","apiKey":"sk_test_manduo_demo","clearingAccount":"1360"}`)
	for _, target := range []string{invoicePath, ordinaryPath} {
		status, result := p.portal("POST", target+"/checkout", "muster", `{}`)
		e.expect(201, status, result)
	}

	p.as(204, "PUT", path+"/subscription-payment", `{"allowSepa":true}`)
	if current := p.as(200, "GET", path, ""); current["subscriptionSepaAllowed"] != true {
		t.Fatalf("customer exception not stored: %v", current["subscriptionSepaAllowed"])
	}
	p.as(200, "POST", invoicePath+"/payment", `{"amountCents":100}`)
	p.as(200, "POST", match, fmt.Sprintf(`{"invoiceId":%q}`, inv["id"]))

	cancel := "/subscriptions/" + booking["id"].(string) + "/cancel"
	status, result := p.portal("POST", cancel, "otto", "")
	e.expect(403, status, result)
	status, result = p.portal("POST", "/subscriptions/00000000-0000-7000-8000-000000000009/cancel", "muster", "")
	e.expect(404, status, result)
	for range 2 {
		status, result = p.portal("POST", cancel, "muster", "")
		e.expect(204, status, result)
	}
	status, overview := p.portal("GET", "/stalwart", "muster", "")
	e.expect(200, status, overview)
	cancelled := overview["subscriptions"].([]any)[0].(map[string]any)
	if cancelled["status"] != "cancelled" || cancelled["cancelledAt"] == nil {
		t.Fatalf("cancellation not persisted: %v", cancelled)
	}
	p.as(409, "POST", run, "")
	worker := billing.RecurringWorker{Pool: e.app}
	if count := worker.Tick(context.Background()); count != 0 {
		t.Fatalf("cancelled subscription generated %d new invoices", count)
	}
	if existing := p.as(200, "GET", invoicePath, ""); existing["id"] != inv["id"] {
		t.Fatal("cancellation changed an issued invoice")
	}
}

func TestPaidPackageStartsWithProratedInvoice(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","vatId":"DE136695976","iban":"DE89370400440532013000","taxRegime":"standard"}`)
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"Abokunde","email":"re@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	article := p.as(201, "POST", "/articles", `{"name":"E-Mail","number":"MAIL-100","unit":"Paket","priceCents":2800,"taxRate":1900}`)
	pkg := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"E-Mail Duo","articleId":%q,"mailboxCount":2,"billingCycle":"monthly"}`, article["id"]))

	mailbox := func(email string) string {
		out := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":%q,"customerId":%q,"quotaMb":1024}`, email, p.customer))
		return "/stalwart/mailboxes/" + out["id"].(string) + "/package"
	}
	terms := fmt.Sprintf(`{"packageId":%q,"startsOn":"2026-02-26","nextPaymentOn":"2026-03-25"}`, pkg["id"])
	first := p.as(200, "PUT", mailbox("mail@example.org"), terms)
	second := p.as(200, "PUT", mailbox("team@example.org"), terms)
	if first["subscriptionId"] != second["subscriptionId"] || first["nextPaymentOn"] != "2026-03-12" {
		t.Fatalf("incorrect contract or due date: %v, %v", first, second)
	}
	status, portal := p.portal("GET", "/stalwart", "muster", "")
	p.expect(200, status, portal)
	if payment := portal["mailboxes"].([]any)[0].(map[string]any)["package"].(map[string]any)["nextPaymentOn"]; payment != first["nextPaymentOn"] {
		t.Fatalf("portal next payment: %v", payment)
	}
	getSeries := func() []any {
		return p.as(200, "GET", "/recurring-invoices", "")["items"].([]any)
	}
	series := getSeries()
	if len(series) != 1 {
		t.Fatalf("expected a single schedule for two mailboxes: %v", series)
	}
	run := "/recurring-invoices/" + series[0].(map[string]any)["id"].(string) + "/run"
	partial := p.as(201, "POST", run, "")
	if partial["netCents"] != float64(300) || partial["grossCents"] != float64(357) || partial["subscriptionInvoice"] != true {
		t.Fatalf("wrong partial amount: %v", partial)
	}
	if got := getSeries()[0].(map[string]any)["nextRunDate"]; got != "2026-03-01" {
		t.Fatalf("after partial run: %v", got)
	}
	full := p.as(201, "POST", run, "")
	if full["netCents"] != float64(2800) || getSeries()[0].(map[string]any)["nextRunDate"] != "2026-04-01" {
		t.Fatalf("monthly renewal: %v", full)
	}

	path := customerPath + "/stalwart/subscriptions"
	booking := p.as(201, "POST", path, fmt.Sprintf(`{"packageId":%q,"quantity":3}`, pkg["id"]), "Idempotency-Key", "mail-package-test")
	retry := p.as(201, "POST", path, fmt.Sprintf(`{"packageId":%q,"quantity":3}`, pkg["id"]), "Idempotency-Key", "mail-package-test")
	if booking["id"] != retry["id"] || len(getSeries()) != 2 {
		t.Fatalf("booking retry created an extra series: %v", getSeries())
	}
}

func TestYearlyPackageRenewsAtStartOfCalendarYear(t *testing.T) {
	p, _ := setupPortal(t)
	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","vatId":"DE136695976","iban":"DE89370400440532013000","taxRegime":"standard"}`)
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"Abokunde","email":"re@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	article := p.as(201, "POST", "/articles", `{"name":"E-Mail","number":"MAIL-YEAR","unit":"Jahr","priceCents":36500,"taxRate":1900}`)
	pkg := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"E-Mail jährlich","articleId":%q,"mailboxCount":1,"billingCycle":"yearly"}`, article["id"]))
	mailbox := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":"mail@example.org","customerId":%q,"quotaMb":1024}`, p.customer))
	p.as(200, "PUT", "/stalwart/mailboxes/"+mailbox["id"].(string)+"/package", fmt.Sprintf(`{"packageId":%q,"startsOn":"2025-10-01"}`, pkg["id"]))
	series := func() map[string]any {
		return p.as(200, "GET", "/recurring-invoices", "")["items"].([]any)[0].(map[string]any)
	}
	path := "/recurring-invoices/" + series()["id"].(string)

	partial := p.as(201, "POST", path+"/run", "")
	if partial["netCents"] != float64(9200) || partial["grossCents"] != float64(10948) {
		t.Fatalf("expected 92 days of annual billing: %v", partial)
	}
	if next := series()["nextRunDate"]; next != "2026-01-01" {
		t.Fatalf("expected first calendar-year renewal, got %v", next)
	}

	full := p.as(201, "POST", path+"/run", "")
	if full["netCents"] != float64(36500) || full["grossCents"] != float64(43435) {
		t.Fatalf("expected a full annual invoice: %v", full)
	}
	if next := series()["nextRunDate"]; next != "2027-01-01" {
		t.Fatalf("expected next calendar-year renewal, got %v", next)
	}
}
