package httpapi

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPlatformAuditChainAndAPIKeys(t *testing.T) {
	e := setup(t)

	status, _ := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Audit GmbH"}`)
	if status != http.StatusCreated {
		t.Fatalf("create customer: %d", status)
	}
	status, body := e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if status != http.StatusOK {
		t.Fatalf("verify audit: %d %v", status, body)
	}
	valid, _ := body["valid"].(bool)
	count, _ := body["count"].(float64)
	headHash, _ := body["headHash"].(string)
	if !valid || count < 1 || len(headHash) != 64 {
		t.Fatalf("unexpected audit verification: %+v", body)
	}

	// Read-Only API-Key erstellen.
	status, body = e.do("POST", "/v1/api-keys", userA, tenantA, `{"name":"CI Read","scopes":["read"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create read api key: %d %v", status, body)
	}
	secret, _ := body["secret"].(string)
	keyObj, _ := body["key"].(map[string]any)
	keyID, _ := keyObj["id"].(string)
	if !strings.HasPrefix(secret, "mdu_") || len(secret) < 40 || keyID == "" {
		t.Fatalf("unexpected api key payload: %+v", body)
	}

	callWithKey := func(method, path, key, tenant, payload string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+key)
		if tenant != "" {
			req.Header.Set("X-Manduo-Tenant", tenant)
		}
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	if st, b := callWithKey("GET", "/v1/customers", secret, "", ""); st != http.StatusOK {
		t.Fatalf("read key GET customers: %d %s", st, b)
	}
	if st, b := callWithKey("POST", "/v1/customers", secret, "", `{"kind":"person","firstName":"Max","lastName":"Blocked"}`); st != http.StatusForbidden {
		t.Fatalf("read key POST should be 403, got %d %s", st, b)
	}
	if st, _ := callWithKey("GET", "/v1/customers", secret, tenantB, ""); st != http.StatusForbidden {
		t.Fatalf("cross-tenant api key should be 403, got %d", st)
	}
	if st, b := callWithKey("GET", "/v1/invoices", secret, "", ""); st != http.StatusForbidden {
		t.Fatalf("basic read key must not read invoices: %d %s", st, b)
	}
	status, body = e.do("POST", "/v1/api-keys", userA, tenantA, `{"name":"n8n Read","scopes":["read","billing:read"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create billing read key: %d %v", status, body)
	}
	billingSecret := body["secret"].(string)
	if st, b := callWithKey("GET", "/v1/invoices", billingSecret, "", ""); st != http.StatusOK {
		t.Fatalf("billing read key GET invoices: %d %s", st, b)
	}
	if st, b := callWithKey("POST", "/v1/invoices", billingSecret, "", `{}`); st != http.StatusForbidden {
		t.Fatalf("billing read key must not issue invoices: %d %s", st, b)
	}

	// Write-Key darf anlegen.
	status, body = e.do("POST", "/v1/api-keys", userA, tenantA, `{"name":"n8n Sync","scopes":["read","write"]}`)
	if status != http.StatusCreated {
		t.Fatalf("create write api key: %d %v", status, body)
	}
	writeSecret, _ := body["secret"].(string)
	if st, b := callWithKey("POST", "/v1/customers", writeSecret, "", `{"kind":"person","firstName":"Eva","lastName":"Key"}`); st != http.StatusCreated {
		t.Fatalf("write key POST customer: %d %s", st, b)
	}

	// Widerrufen sperrt den Key sofort.
	if st, b := e.do("POST", "/v1/api-keys/"+keyID+"/revoke", userA, tenantA, ""); st != http.StatusOK {
		t.Fatalf("revoke api key: %d %v", st, b)
	}
	if st, _ := callWithKey("GET", "/v1/customers", secret, "", ""); st != http.StatusUnauthorized {
		t.Fatalf("revoked api key should be 401, got %d", st)
	}

	// Audit-Kette bleibt nach API-Key-Events intakt.
	status, body = e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if status != http.StatusOK {
		t.Fatalf("re-verify audit: %d %v", status, body)
	}
	valid, _ = body["valid"].(bool)
	count, _ = body["count"].(float64)
	if !valid || count < 4 {
		t.Fatalf("audit chain broken after api key events: %+v", body)
	}
}

func TestPlatformOpenAPIContract(t *testing.T) {
	e := setup(t)

	specPath := filepath.Join("..", "..", "openapi.yaml")
	f, err := os.Open(specPath)
	if err != nil {
		t.Fatalf("open openapi.yaml: %v", err)
	}
	defer f.Close()

	inPaths := false
	currentPath := ""
	methodRe := regexp.MustCompile(`^    (get|post|put|delete|patch):`)
	paramRe := regexp.MustCompile(`\{[^}]+\}`)

	type op struct {
		method string
		path   string
	}
	var ops []op
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "paths:" {
			inPaths = true
			continue
		}
		if inPaths && len(line) > 0 && line[0] != ' ' && line[0] != '#' {
			break
		}
		if !inPaths {
			continue
		}
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(strings.TrimSpace(line), ":") {
			currentPath = strings.TrimSuffix(strings.TrimSpace(line), ":")
			continue
		}
		if m := methodRe.FindStringSubmatch(line); m != nil && currentPath != "" {
			ops = append(ops, op{method: strings.ToUpper(m[1]), path: currentPath})
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ops) < 20 {
		t.Fatalf("expected many OpenAPI operations, parsed %d", len(ops))
	}

	sampleUUID := "00000000-0000-0000-0000-000000000001"
	for _, o := range ops {
		concrete := paramRe.ReplaceAllStringFunc(o.path, func(param string) string {
			if param == "{slug}" {
				return "demo"
			}
			return sampleUUID
		})
		req := httptest.NewRequest(o.method, concrete, nil)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		ct := rec.Header().Get("Content-Type")
		if rec.Code == http.StatusMethodNotAllowed {
			t.Errorf("OpenAPI operation %s %s not registered (405)", o.method, o.path)
		}
		if rec.Code == http.StatusNotFound && !strings.Contains(ct, "application/problem+json") {
			t.Errorf("OpenAPI operation %s %s not registered on mux (plain 404)", o.method, o.path)
		}
	}
}
