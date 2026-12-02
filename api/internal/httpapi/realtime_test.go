package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRealtimeEventsPresenceAndReadReceipts(t *testing.T) {
	e := setup(t)

	// Kunde + Ticket anlegen.
	st, customer := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Live GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, customer)
	}
	custID := customer["id"].(string)
	st, ticket := e.do("POST", "/v1/tickets", userA, tenantA, `{"customerId":"`+custID+`","type":"support","subject":"Echtzeit","priority":"medium","body":"Hallo"}`)
	if st != http.StatusCreated {
		t.Fatalf("create ticket: %d %v", st, ticket)
	}
	ticketID := ticket["id"].(string)

	// Echten HTTP-Server für SSE starten.
	ts := httptest.NewServer(e.h)
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", ts.URL+"/v1/conversations/ticket/"+ticketID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Dev-Subject", userA)
	req.Header.Set("X-Manduo-Tenant", tenantA)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sse status: %d", resp.StatusCode)
	}

	events := make(chan map[string]any, 10)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				var ev map[string]any
				if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev) == nil {
					events <- ev
				}
			}
		}
	}()

	// Initiale Präsenz empfangen.
	select {
	case ev := <-events:
		if ev["type"] != "presence" {
			t.Fatalf("expected initial presence, got %+v", ev)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for initial presence")
	}

	// Neue Nachricht veröffentlichen -> SSE-Event kommt sofort an.
	st, msg := e.do("POST", "/v1/tickets/"+ticketID+"/messages", userA, tenantA, `{"body":"Live Antwort","internal":false}`)
	if st != http.StatusCreated {
		t.Fatalf("reply ticket: %d %v", st, msg)
	}
	st, msgs := e.do("GET", "/v1/tickets/"+ticketID+"/messages", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list messages: %d %v", st, msgs)
	}
	msgID := msgs["items"].([]any)[0].(map[string]any)["id"].(string)

	gotMessage := false
	for !gotMessage {
		select {
		case ev := <-events:
			if ev["type"] == "message" {
				gotMessage = true
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for realtime message event")
		}
	}

	// Lesestatus setzen -> SSE-Read-Event + GET /reads.
	st, readBody := e.do("POST", "/v1/conversations/ticket/"+ticketID+"/read", userA, tenantA, `{"lastReadMessageId":"`+msgID+`"}`)
	if st != http.StatusOK {
		t.Fatalf("mark read: %d %v", st, readBody)
	}
	gotRead := false
	for !gotRead {
		select {
		case ev := <-events:
			if ev["type"] == "read" && ev["lastReadMessageId"] == msgID {
				gotRead = true
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for realtime read event")
		}
	}

	st, reads := e.do("GET", "/v1/conversations/ticket/"+ticketID+"/reads", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list reads: %d %v", st, reads)
	}
	items, _ := reads["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 read receipt, got %+v", reads)
	}
}
