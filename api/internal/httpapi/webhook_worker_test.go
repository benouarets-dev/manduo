package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/sales"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

func TestM8DomainEventsAndRetry(t *testing.T) {
	e := setupSales(t)
	ctx := context.Background()
	type received struct {
		event, id, signature string
		body                 []byte
	}
	var mu sync.Mutex
	var calls []received
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls = append(calls, received{r.Header.Get("X-Manduo-Event"), r.Header.Get("X-Manduo-Delivery"), r.Header.Get("X-Manduo-Signature"), body})
		first := len(calls) == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()
	defer unblock()
	makeHook := func(user, tenant string) (id, secret string) {
		t.Helper()
		status, hook := e.do("POST", "/v1/webhooks", user, tenant, fmt.Sprintf(
			`{"name":"n8n","url":%q,"events":["request.created","invoice.created","invoice.paid"]}`, receiver.URL))
		e.expect(201, status, hook)
		return hook["webhook"].(map[string]any)["id"].(string), hook["secret"].(string)
	}
	hook, secret := makeHook(userA, tenantA)
	paused, _ := makeHook(userA, tenantA)
	other, _ := makeHook(userB, tenantB)
	status, out := e.do("POST", "/v1/webhooks/"+paused+"/toggle", userA, tenantA, "")
	e.expect(200, status, out)

	abort := errors.New("rollback")
	err := database.WithPortal(ctx, e.app, identity.Principal{Issuer: "dev", Subject: "otto"},
		uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, actor database.Actor) error {
			if _, err := sales.CreateRequest(ctx, tx, actor, sales.RequestInput{Title: "Rollback"}); err != nil {
				return err
			}
			return abort
		})
	if !errors.Is(err, abort) || e.count("SELECT count(*) FROM webhook_deliveries") != 0 {
		t.Fatalf("rolled back event was queued: %v", err)
	}

	status, request := e.portal("POST", "/requests", "otto", `{"title":"Webhooks testen"}`)
	e.expect(201, status, request)
	checkBacklog := func(want int64) {
		t.Helper()
		count, oldest, err := webhooks.Backlog(ctx, e.app)
		if err != nil || count != want || oldest < 0 || (count == 0 && oldest != 0) {
			t.Fatalf("backlog: %d rows, oldest %v seconds, err=%v, want %d", count, oldest, err, want)
		}
	}
	checkBacklog(1)
	worker := webhooks.Worker{Pool: e.app, Box: testBox(t), Sender: webhooks.NewSender(true)}
	finished := make(chan error, 1)
	go func() {
		worked, err := worker.Once(ctx)
		if err == nil && !worked {
			err = errors.New("expected a delivery")
		}
		finished <- err
	}()
	select {
	case <-started:
	case err := <-finished:
		t.Fatalf("worker completed before sending: %v", err)
	case <-time.After(6 * time.Second):
		t.Fatal("worker did not reach receiver")
	}
	checkBacklog(0)
	if worked, err := worker.Once(ctx); err != nil || worked {
		t.Fatalf("second worker claimed the same delivery: worked=%t err=%v", worked, err)
	}
	unblock()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	deliveries := func() []any {
		t.Helper()
		status, list := e.do("GET", "/v1/webhooks/"+hook+"/deliveries", userA, tenantA, "")
		e.expect(200, status, list)
		return list["items"].([]any)
	}
	attempt := deliveries()[0].(map[string]any)
	if attempt["status"] != "pending" || attempt["attempts"] != float64(1) || attempt["responseStatus"] != float64(503) {
		t.Fatalf("retry not scheduled: %v", attempt)
	}
	checkBacklog(0)
	if worked, err := worker.Once(ctx); err != nil || worked {
		t.Fatalf("delivery retried before it was due: worked=%t err=%v", worked, err)
	}
	run := func() {
		t.Helper()
		if worked, err := worker.Once(ctx); err != nil || !worked {
			t.Fatalf("expected a delivery: worked=%t err=%v", worked, err)
		}
	}
	if _, err := e.owner.Exec(ctx, "UPDATE webhook_deliveries SET next_attempt_at = now() WHERE webhook_id = $1", hook); err != nil {
		t.Fatal(err)
	}
	checkBacklog(1)
	run()
	if d := deliveries()[0].(map[string]any); d["status"] != "delivered" || d["attempts"] != float64(2) || d["error"] != nil {
		t.Fatalf("retry did not complete: %v", d)
	}

	status, invoice := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
		`{"customerId":%q,"title":"Projekt","taxRegime":"small_business","items":[{"name":"Leistung","quantityMilli":1000,"priceCents":10000}]}`, e.customer))
	e.expect(201, status, invoice)
	invoicePath := "/v1/invoices/" + invoice["id"].(string) + "/payment"
	status, part := e.do("POST", invoicePath, userA, tenantA, `{"amountCents":3000}`)
	e.expect(200, status, part)
	if n := e.count("SELECT count(*) FROM webhook_deliveries WHERE event = 'invoice.paid'"); n != 0 {
		t.Fatalf("partial payment queued %d paid events", n)
	}
	for range 2 {
		status, paid := e.do("POST", invoicePath, userA, tenantA, `{"amountCents":7000}`, "Idempotency-Key", "final-payment")
		e.expect(200, status, paid)
	}
	run()
	run()
	if worked, err := worker.Once(ctx); err != nil || worked {
		t.Fatalf("unexpected job: worked=%t err=%v", worked, err)
	}
	status, none := e.do("GET", "/v1/webhooks/"+other+"/deliveries", userB, tenantB, "")
	e.expect(200, status, none)
	if len(none["items"].([]any)) != 0 {
		t.Fatal("events escaped their tenant")
	}
	if n := e.count("SELECT count(*) FROM webhook_deliveries"); n != 3 {
		t.Fatalf("expected three deliveries, got %d", n)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 4 ||
		calls[0].id != calls[1].id ||
		string(calls[0].body) != string(calls[1].body) {
		t.Fatalf("unexpected delivery or retry: %v", calls)
	}
	check := func(got received, event string, objectID any) {
		t.Helper()
		var payload map[string]any
		if err := json.Unmarshal(got.body, &payload); err != nil {
			t.Fatal(err)
		}
		if got.event != event || payload["event"] != event || payload["tenantId"] != tenantA || payload["objectId"] != objectID || payload["deliveryId"] != got.id ||
			!webhooks.Verify(secret, got.signature, got.body, time.Now(), time.Minute) {
			t.Fatalf("unexpected signed payload: %v", payload)
		}
	}
	check(calls[0], "request.created", request["id"])
	check(calls[1], "request.created", request["id"])
	check(calls[2], "invoice.created", invoice["id"])
	check(calls[3], "invoice.paid", invoice["id"])
}
