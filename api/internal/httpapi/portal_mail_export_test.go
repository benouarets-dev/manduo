package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPortalMailboxExportWindow(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	const email = "otto@hma.example"
	const accountID = "account-otto"
	const message = "Subject: Original\r\nContent-Type: text/plain\r\n\r\nBeispiel\r\n"
	mailbox := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":%q,"customerId":%q,"quotaMb":1024}`, email, p.customer))["id"].(string)
	plan := p.as(201, "POST", "/stalwart/packages", `{"name":"Export test","kind":"mailbox","mailboxCount":1,"quotaMb":1024}`)
	subscription := p.as(201, "POST", "/customers/"+p.customer+"/stalwart/subscriptions", fmt.Sprintf(`{"packageId":%q}`, plan["id"]))
	p.as(200, "PUT", "/stalwart/mailboxes/"+mailbox+"/package", fmt.Sprintf(`{"packageId":%q,"startsOn":"2026-11-01"}`, plan["id"]))
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET principal_name=$2 WHERE id=$1`, mailbox, accountID); err != nil {
		t.Fatal(err)
	}

	var suspended, invalidDownloadURL, denyMail atomic.Bool
	var blobCount atomic.Int64
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-stalwart-token" {
			t.Error("missing Stalwart authorization")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/jmap/session" && r.Method == "GET" {
			origin := "http://" + r.Host
			if invalidDownloadURL.Load() {
				origin = "https://different.example"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"downloadUrl": origin + "/jmap/download/{accountId}/{blobId}/{name}?type={type}"})
			return
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/jmap/download/") {
			if !suspended.Load() || !strings.HasPrefix(r.URL.Path, "/jmap/download/"+accountID+"/blob-") || r.URL.Query().Get("type") != "message/rfc822" {
				t.Error("invalid blob download")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			blobCount.Add(1)
			_, _ = io.WriteString(w, message)
			return
		}
		var request struct {
			Using       []string
			MethodCalls [][]json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		response := make([][]any, 0, len(request.MethodCalls))
		var position int
		for _, call := range request.MethodCalls {
			var method, tag string
			_ = json.Unmarshal(call[0], &method)
			_ = json.Unmarshal(call[2], &tag)
			var args struct {
				AccountID string
				Position  int
				Update    map[string]map[string]json.RawMessage
			}
			_ = json.Unmarshal(call[1], &args)
			var raw string
			switch method {
			case "x:Account/get":
				permissions := `{"@type":"Inherit"}`
				if suspended.Load() {
					permissions = `{"@type":"Merge","enabledPermissions":{},"disabledPermissions":{"authenticate":true,"emailReceive":true,"emailSend":true}}`
				}
				raw = fmt.Sprintf(`{"list":[{"id":%q,"@type":"User","emailAddress":%q,"permissions":%s}]}`, accountID, email, permissions)
			case "x:Account/set":
				var permissions struct {
					Type     string          `json:"@type"`
					Disabled map[string]bool `json:"disabledPermissions"`
				}
				if err := json.Unmarshal(args.Update[accountID]["permissions"], &permissions); err != nil {
					t.Error(err)
				}
				if permissions.Type == "Merge" && permissions.Disabled["authenticate"] && permissions.Disabled["emailReceive"] && permissions.Disabled["emailSend"] {
					suspended.Store(true)
				} else if permissions.Type == "Inherit" {
					suspended.Store(false)
				} else {
					t.Error("unexpected permission change")
				}
				raw = `{"updated":{"account-otto":null}}`
			default:
				if args.AccountID != accountID || !suspended.Load() || !strings.Contains(strings.Join(request.Using, " "), "urn:ietf:params:jmap:mail") {
					t.Error("mail export used the wrong scope")
				}
				if denyMail.Load() {
					response = append(response, []any{"error", json.RawMessage(`{"type":"forbidden"}`), tag})
					continue
				}
				switch method {
				case "Mailbox/get":
					raw = `{"accountId":"account-otto","list":[{"id":"inbox","name":"Posteingang","role":"inbox"}]}`
				case "Email/query":
					position = args.Position
					ids := fmt.Sprintf(`["m%d"]`, position)
					if position >= 2 {
						ids = "[]"
					}
					raw = fmt.Sprintf(`{"accountId":"account-otto","queryState":"snapshot","position":%d,"ids":%s}`, position, ids)
				case "Email/get":
					list := fmt.Sprintf(`[{"id":"m%d","blobId":"blob-%d","mailboxIds":{"inbox":true},"keywords":{"$seen":true},"receivedAt":"2026-11-29T12:00:00Z"}]`, position, position)
					if position >= 2 {
						list = "[]"
					}
					raw = fmt.Sprintf(`{"accountId":"account-otto","list":%s}`, list)
				default:
					t.Errorf("unexpected method: %s", method)
					raw = `{}`
				}
			}
			response = append(response, []any{method, json.RawMessage(raw), tag})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": response})
	}))
	defer mock.Close()
	p.as(200, "PUT", "/integrations/stalwart", fmt.Sprintf(`{"baseUrl":%q,"secret":"test-stalwart-token"}`, mock.URL))

	license := "/mailboxes/" + mailbox + "/license"
	exportPath := "/v1/portal/mailboxes/" + mailbox + "/export"
	status, problem := p.portal("DELETE", license, "muster", "")
	p.expect(204, status, problem)
	if !suspended.Load() {
		t.Fatal("mailbox must be suspended in Stalwart")
	}
	status, overview := p.portal("GET", "/stalwart", "muster", "")
	p.expect(200, status, overview)
	originalDeadline := overview["mailboxes"].([]any)[0].(map[string]any)["exportUntil"]
	parsed, err := time.Parse(time.RFC3339, originalDeadline.(string))
	if err != nil || time.Until(parsed) < 30*24*time.Hour-time.Minute || time.Until(parsed) > 30*24*time.Hour+time.Minute { // DB- und Testuhr können leicht abweichen
		t.Fatalf("unexpected export window: %v", originalDeadline)
	}
	status, problem = p.portal("DELETE", license, "muster", "")
	p.expect(204, status, problem)
	status, overview = p.portal("GET", "/stalwart", "muster", "")
	p.expect(200, status, overview)
	if overview["mailboxes"].([]any)[0].(map[string]any)["exportUntil"] != originalDeadline {
		t.Fatal("repeated revocation extended the export window")
	}

	download := func(want int, user string) *httptest.ResponseRecorder {
		t.Helper()
		resp := e.raw("GET", exportPath, user, tenantA, p.customer, "", nil)
		if resp.Code != want {
			t.Fatalf("export status %d instead of %d", resp.Code, want)
		}
		return resp
	}
	download(403, "otto")
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET license_export_customer_id=uuidv7() WHERE id=$1`, mailbox); err != nil {
		t.Fatal(err)
	}
	download(404, "muster")
	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET license_export_customer_id=customer_id WHERE id=$1`, mailbox); err != nil {
		t.Fatal(err)
	}
	invalidDownloadURL.Store(true)
	download(502, "muster")
	invalidDownloadURL.Store(false)
	denyMail.Store(true)
	download(502, "muster")
	denyMail.Store(false)
	resp := download(200, "muster")
	if resp.Header().Get("Content-Type") != "application/zip" || !strings.Contains(resp.Header().Get("Content-Disposition"), email+".zip") {
		t.Fatal("expected a named zip attachment")
	}
	z, err := zip.NewReader(bytes.NewReader(resp.Body.Bytes()), int64(resp.Body.Len()))
	if err != nil || len(z.File) != 5 || blobCount.Load() != 2 {
		t.Fatalf("incomplete export: %v", err)
	}
	for _, f := range z.File {
		file, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case strings.HasSuffix(f.Name, ".eml") && string(data) != message:
			t.Fatal("raw message was changed")
		case f.Name == "postfach.json" && !bytes.Contains(data, []byte("Posteingang")):
			t.Fatal("folder information is missing")
		}
	}

	if _, err := e.owner.Exec(context.Background(), `UPDATE customer_stalwart_mailboxes SET license_export_until=clock_timestamp()-interval '1 second' WHERE id=$1`, mailbox); err != nil {
		t.Fatal(err)
	}
	download(404, "muster")
	status, problem = p.portal("PUT", license, "muster", fmt.Sprintf(`{"subscriptionId":%q}`, subscription["id"]))
	p.expect(204, status, problem)
	if suspended.Load() {
		t.Fatal("previous Stalwart permissions were not restored")
	}
	download(404, "muster")
}
