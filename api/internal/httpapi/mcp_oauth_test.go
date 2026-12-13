package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/mcpoauth"
)

func TestMCPOAuthConnectors(t *testing.T) {
	e := setup(t)
	const issuer = "https://api.manduo.example"
	const resource = issuer + "/mcp"
	config := mcpoauth.Config{Origin: issuer, ConsentOrigin: "https://manduo.example"}
	e.h, _ = newHandlerWithServer(e.app, testAuthenticator{}, testBox(t), slog.New(slog.DiscardHandler), nil, nil, config)
	public := func(method, path, body, kind, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if kind != "" {
			r.Header.Set("Content-Type", kind)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, strings.Split(path, "?")[0], w.Code, want, w.Body.String())
		}
		return w
	}
	body := func(w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	discovery := body(public("GET", mcpoauth.MetadataPath, "", "", "", 200))
	if discovery["issuer"] != issuer || discovery["registration_endpoint"] != issuer+"/oauth/mcp/register" {
		t.Fatal(discovery)
	}
	prm := body(public("GET", mcpoauth.ProtectedPath+"/mcp", "", "", "", 200))
	if prm["resource"] != resource {
		t.Fatal(prm)
	}
	if challenge := public("GET", "/mcp", "", "", "", 401).Header().Get("WWW-Authenticate"); !strings.Contains(challenge, "resource_metadata") {
		t.Fatal(challenge)
	}

	rpc := func(method, params, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		return public("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`, "application/json", token, want)
	}
	if w := rpc("tools/list", "{}", "", 200); !bytes.Contains(w.Body.Bytes(), []byte("securitySchemes")) {
		t.Fatal(w.Body.String())
	}
	listParams := `{"name":"list_customers","arguments":{}}`
	if w := rpc("tools/call", listParams, "", 200); !bytes.Contains(w.Body.Bytes(), []byte("mcp/www_authenticate")) ||
		!bytes.Contains(w.Body.Bytes(), []byte("invalid_token")) {
		t.Fatal(w.Body.String())
	}

	register := func(redirect, auth string, want int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"redirect_uris": []string{redirect}, "token_endpoint_auth_method": auth})
		return body(public("POST", "/oauth/mcp/register", string(data), "application/json", "", want))
	}
	register("https://chatgpt.com.evil.example/connector_platform_oauth_redirect", "none", 400)
	register("https://claude.ai/api/mcp/auth_callback?next=https://example.com", "none", 400)
	chatRedirect := "https://chatgpt.com/connector_platform_oauth_redirect"
	chat := register(chatRedirect, "none", 201)
	claudeRedirect := "https://claude.ai/api/mcp/auth_callback"
	claude := register(claudeRedirect, "client_secret_post", 201)
	verifier := strings.Repeat("a", 43)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	authorization := func(client map[string]any, redirect, scope string) (string, url.Values) {
		t.Helper()
		q := url.Values{"client_id": {client["client_id"].(string)}, "redirect_uri": {redirect}, "resource": {resource},
			"response_type": {"code"}, "scope": {scope}, "state": {"state123"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
		w := public("GET", "/oauth/mcp/authorize?"+q.Encode(), "", "", "", 303)
		location, err := url.Parse(w.Header().Get("Location"))
		if err != nil || location.Host != "manduo.example" || location.Path != "/mcp-consent" {
			t.Fatalf("authorization: %v %v", location, err)
		}
		return location.Query().Get("request"), q
	}
	approve := func(request string, approved bool, want int) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"request": request, "approve": approved})
		status, result := e.do("POST", "/v1/mcp/oauth/consent", userA, tenantA, string(payload))
		e.expect(want, status, result)
		location, _ := result["redirect"].(string)
		return location
	}
	pending, q := authorization(chat, chatRedirect, mcpoauth.Read)
	q.Set("resource", issuer+"/other")
	if w := public("GET", "/oauth/mcp/authorize?"+q.Encode(), "", "", "", 303); !strings.Contains(w.Header().Get("Location"), "error=invalid_target") {
		t.Fatal(w.Header())
	}
	link, _ := url.Parse(approve(pending, true, 200))
	if link.Query().Get("state") != "state123" || link.Query().Get("iss") != issuer {
		t.Fatal("missing state or issuer on response")
	}
	approve(pending, true, 409)
	code := link.Query().Get("code")

	form := url.Values{"client_id": {chat["client_id"].(string)}, "grant_type": {"authorization_code"}, "code": {code},
		"resource": {resource}, "redirect_uri": {chatRedirect}, "code_verifier": {strings.Repeat("b", 43)}}
	token := func(fields url.Values, want int) map[string]any {
		return body(public("POST", "/oauth/mcp/token", fields.Encode(), "application/x-www-form-urlencoded", "", want))
	}
	token(form, 400)
	form.Set("code_verifier", verifier)
	tokens := token(form, 200)
	token(form, 400)
	access := tokens["access_token"].(string)
	if w := rpc("tools/call", listParams, access, 200); bytes.Contains(w.Body.Bytes(), []byte("isError")) ||
		!bytes.Contains(w.Body.Bytes(), []byte("structuredContent")) {
		t.Fatal(w.Body.String())
	}
	billingParams := `{"name":"list_invoices","arguments":{}}`
	if w := rpc("tools/call", billingParams, access, 200); !bytes.Contains(w.Body.Bytes(), []byte("insufficient_scope")) {
		t.Fatal(w.Body.String())
	}
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+access)
	r.Header.Set("X-Manduo-Tenant", tenantB)
	response := httptest.NewRecorder()
	e.h.ServeHTTP(response, r)
	if response.Code != 403 {
		t.Fatal(response.Code)
	}

	refresh := url.Values{"client_id": {chat["client_id"].(string)}, "grant_type": {"refresh_token"},
		"resource": {resource}, "refresh_token": {tokens["refresh_token"].(string)}}
	rotated := token(refresh, 200)
	token(refresh, 400)
	rpc("tools/call", listParams, rotated["access_token"].(string), 401)

	rejected, _ := authorization(claude, claudeRedirect, mcpoauth.Read)
	if target := approve(rejected, false, 200); !strings.Contains(target, "error=access_denied") {
		t.Fatal("missing denial callback")
	}
	pending, _ = authorization(claude, claudeRedirect, mcpoauth.Billing+" "+mcpoauth.Write)
	link, _ = url.Parse(approve(pending, true, 200))
	form.Set("client_id", claude["client_id"].(string))
	form.Set("client_secret", claude["client_secret"].(string))
	form.Set("redirect_uri", claudeRedirect)
	form.Set("code", link.Query().Get("code"))
	tokens = token(form, 200)
	access = tokens["access_token"].(string)
	if w := rpc("tools/call", billingParams, access, 200); bytes.Contains(w.Body.Bytes(), []byte("isError")) {
		t.Fatal(w.Body.String())
	}
	status, connections := e.do("GET", "/v1/mcp/oauth/connections", userA, tenantA, "")
	e.expect(200, status, connections)
	rows := connections["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["provider"] != "Claude" {
		t.Fatal(connections)
	}
	id := rows[0].(map[string]any)["id"].(string)
	status, outcome := e.do("POST", "/v1/mcp/oauth/connections/"+id+"/revoke", userA, tenantA, "")
	e.expect(204, status, outcome)
	rpc("tools/call", listParams, access, 401)
}
