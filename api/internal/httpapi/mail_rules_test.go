package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Stalwart-Fake mit JMAP for Sieve: ein Skript je Konto, Upload über die Session-Adresse.
func TestMailboxVacationAndForwardViaSieve(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	const email, accountID = "info@hma.example", "account-info"
	mailbox := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":%q,"customerId":%q,"quotaMb":1024}`, email, p.customer))["id"].(string)
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET principal_name=$2 WHERE id=$1`, mailbox, accountID); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	blobs := map[string]string{}
	var script struct {
		id, blob string
		active   bool
	}
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/jmap/session" {
			_ = json.NewEncoder(w).Encode(map[string]string{"uploadUrl": "http://" + r.Host + "/jmap/upload/{accountId}/"})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/jmap/upload/") {
			if r.URL.Path != "/jmap/upload/"+accountID+"/" || r.Header.Get("Content-Type") != "application/sieve" {
				t.Errorf("upload: %s %s", r.URL.Path, r.Header.Get("Content-Type"))
			}
			body, _ := io.ReadAll(r.Body)
			id := fmt.Sprintf("blob-%d", len(blobs)+1)
			blobs[id] = string(body)
			_ = json.NewEncoder(w).Encode(map[string]string{"blobId": id})
			return
		}
		var request struct {
			Using       []string
			MethodCalls [][]json.RawMessage
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		var response [][]any
		for _, call := range request.MethodCalls {
			var method, tag string
			_ = json.Unmarshal(call[0], &method)
			_ = json.Unmarshal(call[2], &tag)
			var args map[string]json.RawMessage
			_ = json.Unmarshal(call[1], &args)
			raw := `{}`
			switch method {
			case "x:Account/get":
				raw = fmt.Sprintf(`{"list":[{"id":%q,"@type":"User","emailAddress":%q}]}`, accountID, email)
			case "SieveScript/get":
				if !strings.Contains(strings.Join(request.Using, " "), "urn:ietf:params:jmap:sieve") {
					t.Error("sieve capability missing")
				}
				list := "[]"
				if script.id != "" {
					list = fmt.Sprintf(`[{"id":%q,"name":"manduo","isActive":%v}]`, script.id, script.active)
				}
				raw = `{"accountId":"` + accountID + `","list":` + list + `}`
			case "SieveScript/set":
				var create map[string]struct{ Name, BlobID string }
				var update map[string]struct{ BlobID string }
				var destroy []string
				_ = json.Unmarshal(args["create"], &create)
				_ = json.Unmarshal(args["update"], &update)
				_ = json.Unmarshal(args["destroy"], &destroy)
				for _, c := range create {
					script.id, script.blob = "s1", c.BlobID
				}
				for _, u := range update {
					script.blob = u.BlobID
				}
				if len(destroy) > 0 {
					if script.active {
						raw = `{"notDestroyed":{"s1":{"type":"scriptIsActive","description":"Skript ist aktiv"}}}`
						break
					}
					script.id, script.blob = "", ""
				}
				if _, ok := args["onSuccessActivateScript"]; ok {
					script.active = true
				}
				if _, ok := args["onSuccessDeactivateScript"]; ok {
					script.active = false
				}
			default:
				t.Errorf("unexpected method %s", method)
			}
			response = append(response, []any{method, json.RawMessage(raw), tag})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": response})
	}))
	defer mock.Close()
	p.as(200, "PUT", "/integrations/stalwart", fmt.Sprintf(`{"baseUrl":%q,"secret":"test-stalwart-token"}`, mock.URL))
	path := "/stalwart/mailboxes/" + mailbox + "/rules"

	p.as(422, "PUT", path, `{"vacation":{"enabled":true,"text":""},"forward":{"enabled":false}}`)
	p.as(422, "PUT", path, `{"vacation":{"enabled":false},"forward":{"enabled":true,"to":["kein-mail"]}}`)

	// Abwesenheit im Dezember und Weiterleitung mit Kopie: ein aktives Skript.
	p.as(200, "PUT", path, `{"vacation":{"enabled":true,"subject":"Urlaub","text":"Bin \"weg\" bis 31.12.","fromDate":"2026-12-20","toDate":"2026-12-31"},
		"forward":{"enabled":true,"to":["Chef@Example.org"],"keepCopy":true}}`)
	mu.Lock()
	got := blobs[script.blob]
	active := script.active
	mu.Unlock()
	for _, want := range []string{`require ["vacation", "date", "relational", "copy"];`, `currentdate :value "ge" "date" "2026-12-20"`,
		`:subject "Urlaub" :from "info@hma.example" "Bin \"weg\" bis 31.12."`, `redirect :copy "chef@example.org";`} {
		if !strings.Contains(got, want) {
			t.Fatalf("sieve script misses %q:\n%s", want, got)
		}
	}
	if !active {
		t.Fatal("script must be active")
	}
	rules := p.as(200, "GET", path, "")
	if rules["forward"].(map[string]any)["to"].([]any)[0] != "chef@example.org" {
		t.Fatalf("stored rules: %v", rules)
	}

	// Nur noch Weiterleitung ohne Kopie: dasselbe Skript wird ersetzt.
	p.as(200, "PUT", path, `{"vacation":{"enabled":false},"forward":{"enabled":true,"to":["chef@example.org"]}}`)
	mu.Lock()
	got = blobs[script.blob]
	mu.Unlock()
	if strings.Contains(got, "vacation") || !strings.Contains(got, `redirect "chef@example.org";`) || script.id != "s1" {
		t.Fatalf("updated script: %s", got)
	}

	// Alles aus: Skript wird deaktiviert und gelöscht.
	p.as(200, "PUT", path, `{"vacation":{"enabled":false},"forward":{"enabled":false}}`)
	if script.id != "" || script.active {
		t.Fatalf("script must be removed: %+v", script)
	}
}
