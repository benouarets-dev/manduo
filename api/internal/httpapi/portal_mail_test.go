package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/stalwart"
)

func TestPortalMailboxSelfServiceAndStorageCheckout(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	var quota atomic.Int64
	quota.Store(1024)
	const account = "account-otto"
	const address = "otto@hma.example"
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ MethodCalls [][]json.RawMessage }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.MethodCalls) != 1 {
			http.Error(w, "invalid request", 400)
			return
		}
		call := in.MethodCalls[0]
		var method, id string
		_ = json.Unmarshal(call[0], &method)
		_ = json.Unmarshal(call[2], &id)
		var args struct {
			AccountID string
			IDs       []string
			Create    json.RawMessage
			Destroy   []string
			Update    map[string]map[string]json.RawMessage
		}
		_ = json.Unmarshal(call[1], &args)
		var response string
		switch method {
		case "x:Account/get":
			if len(args.IDs) != 1 || args.IDs[0] != account {
				t.Errorf("unexpected account: %v", args.IDs)
			}
			response = fmt.Sprintf(`{"list":[{"id":%q,"@type":"User","emailAddress":%q,"quotas":{"maxDiskQuota":%d}}]}`,
				account, address, quota.Load()*1024*1024)
		case "x:AppPassword/get":
			if args.AccountID != account {
				t.Errorf("password scope: %q", args.AccountID)
			}
			response = `{"list":[{"id":"existing","description":"Mail client","secret":"must-not-leak"}]}`
		case "x:AppPassword/set":
			if args.AccountID != account {
				t.Errorf("password scope: %q", args.AccountID)
			}
			if len(args.Destroy) > 0 {
				response = `{"destroyed":["new"]}`
			} else {
				response = `{"created":{"password":{"id":"new","secret":"app_secret"}}}`
			}
		case "x:Account/set":
			if raw := args.Update[account]["quotas/maxDiskQuota"]; raw != nil {
				var bytes int64
				if err := json.Unmarshal(raw, &bytes); err != nil {
					t.Error(err)
				}
				quota.Store(bytes / (1024 * 1024))
			}
			response = `{"updated":{"account-otto":null}}`
		default:
			t.Errorf("unexpected method: %s", method)
			response = `{}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": [][]any{{method, json.RawMessage(response), id}}})
	}))
	defer mock.Close()

	p.as(200, "PUT", "/billing-profile", `{"name":"Test GmbH","street":"Werkstraße 1","postalCode":"10115","city":"Berlin","vatId":"DE136695976","iban":"DE89370400440532013000","taxRegime":"standard"}`)
	customerPath := "/customers/" + p.customer
	customer := p.as(200, "GET", customerPath, "")
	p.as(200, "PUT", customerPath, `{"kind":"organization","name":"HMA","email":"re@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE"}`, "If-Match", etag(int(customer["version"].(float64))))
	create := func(mail string) string {
		return p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":%q,"customerId":%q,"quotaMb":1024}`, mail, p.customer))["id"].(string)
	}
	own := create(address)
	other := create("fremd@hma.example")
	foreignCustomer := p.as(201, "POST", "/customers", `{"kind":"organization","name":"Anderes Unternehmen"}`)["id"]
	foreignMailbox := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":"mail@other.example","customerId":%q}`, foreignCustomer))["id"].(string)
	p.as(200, "PUT", "/integrations/stalwart", fmt.Sprintf(`{"baseUrl":%q,"secret":"test-stalwart-token"}`, mock.URL))
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET principal_name=$1 WHERE id=$2`, account, own); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE stalwart_configs SET last_sync_attempt_at=now() WHERE tenant_id=$1`, tenantA); err != nil {
		t.Fatal(err)
	}

	portal := func(want int, method, path, user, body string, headers ...string) map[string]any {
		t.Helper()
		status, out := p.portal(method, path, user, body, headers...)
		p.expect(want, status, out)
		return out
	}
	visible := portal(200, "GET", "/stalwart", "otto", "")["mailboxes"].([]any)
	if len(visible) != 1 || visible[0].(map[string]any)["id"] != own || visible[0].(map[string]any)["selfService"] != true {
		t.Fatalf("employee visibility: %v", visible)
	}
	if all := portal(200, "GET", "/stalwart", "muster", "")["mailboxes"].([]any); len(all) != 2 {
		t.Fatalf("admin visibility: %v", all)
	}
	passwords := "/mailboxes/" + own + "/app-passwords"
	portal(404, "GET", "/mailboxes/"+other+"/app-passwords", "otto", "")
	portal(404, "POST", "/mailboxes/"+other+"/app-passwords", "otto", `{"description":"Laptop"}`)
	portal(404, "GET", "/mailboxes/"+foreignMailbox+"/app-passwords", "muster", "")
	for _, user := range []string{"otto", "muster"} {
		password := portal(200, "GET", passwords, user, "")["items"].([]any)[0].(map[string]any)
		if password["secret"] != nil {
			t.Fatal("secret exposed in password list")
		}
		created := portal(201, "POST", passwords, user, `{"description":"Laptop"}`, "Idempotency-Key", "password-key")
		if created["secret"] != "app_secret" {
			t.Fatalf("new password missing for %s", user)
		}
		if response := e.raw("DELETE", "/v1/portal"+passwords+"/new", user, tenantA, p.customer, "", nil); response.Code != http.StatusNoContent {
			t.Fatalf("revoke for %s: %d %s", user, response.Code, response.Body)
		}
	}

	p.as(204, "PUT", customerPath+"/subscription-payment", `{"allowSepa":true}`)
	article := p.as(201, "POST", "/articles", `{"name":"Speicher","number":"STORE","unit":"Paket","priceCents":3100,"taxRate":1900}`)
	pack := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Mehr Speicher","articleId":%q,"kind":"storage_addon","quotaMb":1024,"billingCycle":"monthly"}`, article["id"]))
	const storage = "/mail-storage"
	payload := func(id string) string { return fmt.Sprintf(`{"mailboxId":%q,"packageId":%q}`, id, pack["id"]) }
	portal(404, "POST", storage, "otto", payload(other))
	request := portal(201, "POST", storage, "otto", payload(own))
	portal(409, "POST", storage, "otto", payload(own))
	checkout := storage + "/" + request["id"].(string) + "/checkout"
	portal(403, "GET", checkout, "otto", "")
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET approver=true WHERE tenant_id=$1 AND email=$2`, tenantA, address); err != nil {
		t.Fatal(err)
	}
	q := portal(200, "GET", checkout, "otto", "")
	if q["payment"] != "sepa" || q["fullGrossCents"] != float64(3689) {
		t.Fatalf("checkout quote: %v", q)
	}
	raw, _ := json.Marshal(q)
	q["firstGrossCents"] = float64(0)
	stale, _ := json.Marshal(q)
	portal(409, "POST", checkout, "otto", string(stale))
	order := portal(200, "POST", checkout, "otto", string(raw))
	retry := portal(200, "POST", checkout, "muster", string(raw))
	if order["invoiceId"] != retry["invoiceId"] {
		t.Fatalf("duplicate confirmation: %v vs %v", order, retry)
	}
	worker := stalwart.SyncWorker{Pool: e.app, Box: testBox(t)}
	worker.Tick(context.Background())
	if quota.Load() != 1024 {
		t.Fatalf("quota grew before payment")
	}
	invoice := p.as(200, "GET", "/invoices/"+order["invoiceId"].(string), "")
	if invoice["grossCents"] != float64(0) {
		p.as(200, "POST", "/invoices/"+order["invoiceId"].(string)+"/payment", fmt.Sprintf(`{"amountCents":%v}`, invoice["grossCents"]))
	}
	worker.Tick(context.Background())
	worker.Tick(context.Background())
	if quota.Load() != 2048 {
		t.Fatalf("paid quota not applied once: %d", quota.Load())
	}

	var activeSub string
	if err := e.owner.QueryRow(context.Background(), `SELECT subscription_id FROM mail_storage_orders WHERE id=$1`, request["id"]).Scan(&activeSub); err != nil {
		t.Fatal(err)
	}
	if response := e.raw("POST", "/v1/portal/subscriptions/"+activeSub+"/cancel", "muster", tenantA, p.customer, "", nil); response.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d %s", response.Code, response.Body)
	}
	worker.Tick(context.Background())
	worker.Tick(context.Background())
	if quota.Load() != 1024 {
		t.Fatalf("cancelled storage not removed once: %d", quota.Load())
	}

	const market = "/mail-marketplace"
	portal(403, "GET", market, "otto", "")
	catalog := portal(200, "GET", market, "muster", "")
	if len(catalog["offers"].([]any)) != 1 {
		t.Fatalf("marketplace catalog: %v", catalog)
	}
	buy := func(id any, key string) map[string]any {
		q := portal(200, "GET", market+"/checkout?packageId="+id.(string), "muster", "")
		raw, _ := json.Marshal(q)
		first := portal(201, "POST", market+"/checkout", "muster", string(raw), "Idempotency-Key", key)
		repeat := portal(201, "POST", market+"/checkout", "muster", string(raw), "Idempotency-Key", key)
		if first["id"] != repeat["id"] || first["mailboxId"] != nil || first["status"] != "payment" {
			t.Fatalf("unexpected marketplace purchase: %v %v", first, repeat)
		}
		return first
	}
	pay := func(order map[string]any) {
		invoicePath := "/invoices/" + order["invoiceId"].(string)
		invoice := p.as(200, "GET", invoicePath, "")
		p.as(200, "POST", invoicePath+"/payment", fmt.Sprintf(`{"amountCents":%v}`, invoice["grossCents"]))
		worker.Tick(context.Background())
	}
	booked := buy(pack["id"], "marketplace-storage")
	assign := market + "/orders/" + booked["id"].(string) + "/assignment"
	myMailbox := fmt.Sprintf(`{"mailboxId":%q}`, own)
	portal(409, "PUT", assign, "muster", myMailbox)
	pay(booked)
	if quota.Load() != 1024 {
		t.Fatal("paid stock changed an unassigned mailbox")
	}
	marketSubscription := func(user string) map[string]any {
		t.Helper()
		overview := portal(200, "GET", "/stalwart", user, "")
		for _, entry := range overview["subscriptions"].([]any) {
			subscription := entry.(map[string]any)
			if subscription["id"] == booked["subscriptionId"] {
				return subscription
			}
		}
		t.Fatalf("subscription missing from portal overview: %v", overview)
		return nil
	}
	var nextPayment string
	if err := e.owner.QueryRow(context.Background(), `
SELECT to_char(next_run_date + due_days, 'YYYY-MM-DD')
FROM recurring_invoices WHERE subscription_id=$1`, booked["subscriptionId"]).Scan(&nextPayment); err != nil {
		t.Fatal(err)
	}
	if got := marketSubscription("muster")["nextPaymentOn"]; got != nextPayment {
		t.Fatalf("next payment of unassigned subscription = %v; want %q", got, nextPayment)
	}
	if got := marketSubscription("otto")["nextPaymentOn"]; got != nil {
		t.Fatalf("subscription payment date visible to employee: %v", got)
	}
	portal(403, "PUT", assign, "otto", myMailbox)
	portal(404, "PUT", assign, "muster", `{"mailboxId":"00000000-0000-7000-8000-000000000009"}`)
	if assigned := portal(200, "PUT", assign, "muster", myMailbox); assigned["status"] != "assigned" {
		t.Fatalf("storage assignment: %v", assigned)
	}
	worker.Tick(context.Background())
	if quota.Load() != 2048 {
		t.Fatal("paid and assigned stock was not provisioned")
	}
	sub := booked["subscriptionId"].(string)
	if response := e.raw("POST", "/v1/portal/subscriptions/"+sub+"/cancel", "muster", tenantA, p.customer, "", nil); response.Code != 204 {
		t.Fatalf("cancel marketplace storage: %d", response.Code)
	}
	worker.Tick(context.Background())
	if quota.Load() != 1024 {
		t.Fatal("cancelled marketplace storage was not removed")
	}

	base := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Postfach Lizenz","articleId":%q,"kind":"mailbox","mailboxCount":3,"quotaMb":6144,"billingCycle":"one_time"}`, article["id"]))
	booked = buy(base["id"], "marketplace-mailbox")
	available := func() any {
		return portal(200, "GET", "/stalwart", "muster", "")["mailboxLicenses"].(map[string]any)["available"]
	}
	if got := available(); got != float64(0) {
		t.Fatalf("an unpaid package exposes available licenses: %v", got)
	}
	assign = market + "/orders/" + booked["id"].(string) + "/assignment"
	portal(409, "PUT", assign, "muster", myMailbox)
	pay(booked)
	if got := available(); got != float64(1) {
		t.Fatalf("paid package should allow one more mailbox: %v", got)
	}
	portal(200, "PUT", assign, "muster", myMailbox)
	portal(422, "PUT", assign, "muster", myMailbox)
	mails := portal(200, "GET", "/stalwart", "muster", "")["mailboxes"].([]any)
	var linked bool
	for _, entry := range mails {
		if m := entry.(map[string]any); m["id"] == own {
			linked = m["package"].(map[string]any)["subscriptionId"] == booked["subscriptionId"]
		}
	}
	const licenseQuota = 2048
	if !linked || quota.Load() != licenseQuota {
		t.Fatalf("mailbox did not get the purchased seat and its quota: %v", mails)
	}

	// Imported postboxes may already have a paid license but no quota in the directory.
	addon := buy(pack["id"], "marketplace-storage-without-reported-quota")
	pay(addon)
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET quota_mb=0 WHERE id=$1`, own); err != nil {
		t.Fatal(err)
	}
	quota.Store(0)
	assertLicensedQuota := func(want int) {
		t.Helper()
		for _, raw := range portal(200, "GET", "/stalwart", "muster", "")["mailboxes"].([]any) {
			mailbox := raw.(map[string]any)
			if mailbox["id"] == own {
				if got := mailbox["package"].(map[string]any)["licensedQuotaMb"]; got != float64(want) {
					t.Fatalf("licensed mailbox quota = %v; want %d MB", got, want)
				}
				return
			}
		}
		t.Fatal("mailbox missing from portal overview")
	}
	assertLicensedQuota(licenseQuota)
	assign = market + "/orders/" + addon["id"].(string) + "/assignment"
	portal(200, "PUT", assign, "muster", myMailbox)
	worker.Tick(context.Background())
	if got := quota.Load(); got != licenseQuota+1024 {
		t.Fatalf("expected license quota plus add-on, got %d MB", got)
	}
	assertLicensedQuota(licenseQuota + 1024)
	portal(204, "POST", "/subscriptions/"+addon["subscriptionId"].(string)+"/cancel", "muster", "")
	worker.Tick(context.Background())
	if got := quota.Load(); got != licenseQuota {
		t.Fatalf("expected base license quota after cancellation, got %d MB", got)
	}

	p.as(200, "PUT", "/payment-providers", `{"provider":"stripe","accountId":"acct_123456","apiKey":"sk_test_manduo_demo","clearingAccount":"1360"}`)
	var card string
	if err := e.owner.QueryRow(context.Background(), `
INSERT INTO customer_payment_cards (tenant_id,customer_id,id,provider,provider_revision,provider_customer,provider_setup,provider_method,last_four,status)
SELECT tenant_id,$2,uuidv7(),provider,revision,'cus_test','seti_test','pm_test','1234','active'
FROM payment_providers WHERE tenant_id=$1 AND provider='stripe' RETURNING id`, tenantA, p.customer).Scan(&card); err != nil {
		t.Fatal(err)
	}
	oneTime := p.as(201, "POST", "/stalwart/packages", fmt.Sprintf(`{"name":"Speicher einmalig","articleId":%q,"kind":"storage_addon","quotaMb":1024,"billingCycle":"one_time"}`, article["id"]))
	basket := storage + "/checkout"
	basketQuery := basket + "?mailboxId=" + own + "&packageId=" + oneTime["id"].(string)
	portal(403, "GET", basketQuery, "otto", "")
	before := p.count("SELECT count(*) FROM mail_storage_orders")
	q = portal(200, "GET", basketQuery, "muster", "")
	if q["payment"] != "card" || q["cardId"] != card || q["mailboxId"] != own || q["firstGrossCents"] != float64(3689) || q["renewsOn"] != nil {
		t.Fatalf("one-time card quote: %v", q)
	}
	if p.count("SELECT count(*) FROM mail_storage_orders") != before {
		t.Fatal("opening the cart created an order")
	}
	purchase := map[string]any{"mailboxId": own, "packageId": oneTime["id"], "quote": q}
	q["firstGrossCents"] = float64(1)
	raw, _ = json.Marshal(purchase)
	portal(409, "POST", basket, "muster", string(raw))
	if p.count("SELECT count(*) FROM mail_storage_orders") != before {
		t.Fatal("failed confirmation did not roll back the order")
	}
	q["firstGrossCents"] = float64(3689)
	raw, _ = json.Marshal(purchase)
	order = portal(201, "POST", basket, "muster", string(raw), "Idempotency-Key", "direct-mail-cart")
	retry = portal(201, "POST", basket, "muster", string(raw), "Idempotency-Key", "direct-mail-cart")
	if order["invoiceId"] != retry["invoiceId"] || p.count("SELECT count(*) FROM mail_storage_orders") != before+1 {
		t.Fatal("the same cart created two orders")
	}
	var queued string
	var ready bool
	if err := e.owner.QueryRow(context.Background(), `SELECT card_id::text, next_check_at <= now() FROM subscription_card_charges WHERE tenant_id=$1 AND invoice_id=$2`,
		tenantA, order["invoiceId"]).Scan(&queued, &ready); err != nil || queued != card || !ready {
		t.Fatalf("expected the accepted card to be immediately due, got %v %v %v", queued, ready, err)
	}
	if quota.Load() != licenseQuota {
		t.Fatal("unpaid one-time order applied storage early")
	}
	invoiceID := order["invoiceId"].(string)
	charges := 0
	cards := billing.CardCollectionWorker{Pool: e.app, Box: testBox(t), Transport: cardTestTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/payment_intents" ||
			r.Form.Get("amount") != "3689" || r.Form.Get("payment_method") != "pm_test" ||
			r.Header.Get("Idempotency-Key") != "manduo-invoice-card-"+invoiceID {
			t.Fatal("unexpected checkout card payment request")
		}
		charges++
		body := fmt.Sprintf(`{"id":"pi_test_checkout","status":"succeeded","customer":"cus_test","amount":3689,"amount_received":3689,"currency":"eur","metadata":{"manduo_invoice":%q}}`, invoiceID)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for range 2 {
		if err := cards.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if invoice := p.as(200, "GET", "/invoices/"+invoiceID, ""); charges != 1 || invoice["status"] != "paid" {
		t.Fatalf("expected one paid card charge, got %d and %v", charges, invoice["status"])
	}
	worker.Tick(context.Background())
	if quota.Load() != licenseQuota+1024 {
		t.Fatal("paid checkout did not provision storage")
	}

	open := portal(201, "POST", storage, "otto", payload(own))
	portal(204, "DELETE", "/mailboxes/"+own+"/license", "muster", "")
	stock := portal(200, "GET", market, "muster", "")["orders"].([]any)
	released := false
	for _, entry := range stock {
		o := entry.(map[string]any)
		if o["id"] == order["id"] {
			released = o["status"] == "available" && o["mailboxId"] == nil && o["subscriptionId"] == order["subscriptionId"]
		}
	}
	if !released {
		t.Fatal("paid storage addon was not released to license stock")
	}
	if p.count(`SELECT count(*) FROM mail_storage_orders WHERE id='`+open["id"].(string)+`' AND status='rejected' AND mailbox_id IS NULL`) != 1 {
		t.Fatal("open storage request was not closed")
	}

}
