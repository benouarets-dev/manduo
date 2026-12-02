package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

func TestM8SignedWebhooksAndDeliveries(t *testing.T) {
	e := setup(t)

	var (
		mu       sync.Mutex
		gotSig   string
		gotEvent string
		gotBody  []byte
		failNext bool
	)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		gotSig = r.Header.Get("X-Manduo-Signature")
		gotEvent = r.Header.Get("X-Manduo-Event")
		gotBody, _ = io.ReadAll(r.Body)
		if failNext {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	// Webhook anlegen -> Signing-Secret wird einmalig geliefert.
	st, created := e.do("POST", "/v1/webhooks", userA, tenantA, `{"name":"n8n Receiver","url":"`+receiver.URL+`","events":["ticket.created","invoice.paid"]}`)
	if st != http.StatusCreated {
		t.Fatalf("create webhook: %d %v", st, created)
	}
	secret, _ := created["secret"].(string)
	hook, _ := created["webhook"].(map[string]any)
	hookID, _ := hook["id"].(string)
	if !strings.HasPrefix(secret, "whsec_") || hookID == "" {
		t.Fatalf("unexpected webhook create payload: %+v", created)
	}

	// Test-Webhook senden -> Signatur mit whsec_ verifizieren.
	st, delivery := e.do("POST", "/v1/webhooks/"+hookID+"/test", userA, tenantA, "")
	if st != http.StatusOK || delivery["status"] != "delivered" || delivery["responseStatus"].(float64) != 200 {
		t.Fatalf("send test webhook: %d %v", st, delivery)
	}
	mu.Lock()
	sig, ev, body := gotSig, gotEvent, gotBody
	mu.Unlock()
	if ev != "test.ping" {
		t.Fatalf("expected X-Manduo-Event test.ping, got %q", ev)
	}
	if !webhooks.Verify(secret, sig, body, time.Now(), 5*time.Minute) {
		t.Fatalf("webhook signature verification failed: sig=%q body=%s", sig, body)
	}
	if webhooks.Verify("whsec_wrong", sig, body, time.Now(), 5*time.Minute) {
		t.Fatal("wrong secret should not verify")
	}

	// Fehlgeschlagene Zustellung wird als failed protokolliert.
	mu.Lock()
	failNext = true
	mu.Unlock()
	st, failed := e.do("POST", "/v1/webhooks/"+hookID+"/test", userA, tenantA, "")
	if st != http.StatusOK || failed["status"] != "failed" || failed["responseStatus"].(float64) != 500 {
		t.Fatalf("expected failed delivery on 500, got %d %v", st, failed)
	}

	// Zustellungsprotokoll enthält beide Versuche.
	st, log := e.do("GET", "/v1/webhooks/"+hookID+"/deliveries", userA, tenantA, "")
	if st != http.StatusOK || len(log["items"].([]any)) != 2 {
		t.Fatalf("expected 2 deliveries, got %d %v", st, log)
	}

	// Pausieren und löschen.
	st, toggled := e.do("POST", "/v1/webhooks/"+hookID+"/toggle", userA, tenantA, "")
	if st != http.StatusOK || toggled["active"].(bool) {
		t.Fatalf("expected active=false after toggle, got %d %v", st, toggled)
	}
	st, _ = e.do("DELETE", "/v1/webhooks/"+hookID, userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("delete webhook: %d", st)
	}
}
