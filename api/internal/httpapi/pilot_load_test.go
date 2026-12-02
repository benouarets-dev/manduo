package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// TestPilotConcurrentLoad uses a fresh PostgreSQL database and a loopback HTTP server.
func TestPilotConcurrentLoad(t *testing.T) {
	if os.Getenv("MANDUO_PILOT_LOAD") != "1" {
		t.Skip("set MANDUO_PILOT_LOAD=1 to run the local load probe")
	}
	dsn := os.Getenv("MANDUO_TEST_OWNER_URL")
	if dsn == "" {
		t.Fatal("MANDUO_TEST_OWNER_URL must identify the local test PostgreSQL server")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid MANDUO_TEST_OWNER_URL")
	}
	local := func(host string) bool {
		return host == "localhost" || net.ParseIP(host).IsLoopback()
	}
	if !local(config.Host) {
		t.Fatal("the load probe requires a loopback PostgreSQL server")
	}
	for _, fallback := range config.Fallbacks {
		if !local(fallback.Host) {
			t.Fatal("the load probe requires loopback PostgreSQL fallbacks")
		}
	}

	p, _ := setupPortal(t)
	created := func(user, tenant, path, body string) string {
		t.Helper()
		status, out := p.do("POST", path, user, tenant, body)
		p.expect(http.StatusCreated, status, out)
		return out["id"].(string)
	}
	customerB := created(userB, tenantB, "/v1/customers", `{"kind":"organization","name":"Pilot B"}`)
	otherCustomerA := created(userA, tenantA, "/v1/customers", `{"kind":"organization","name":"Pilot A, zweiter Kunde"}`)
	for n := range 30 {
		for _, tenant := range []struct{ user, id string }{{userA, tenantA}, {userB, tenantB}} {
			created(tenant.user, tenant.id, "/v1/customers",
				fmt.Sprintf(`{"kind":"organization","name":"Pilot %02d"}`, n))
		}
	}
	projectInput := func(customer string) string {
		return fmt.Sprintf(`{"customerId":%q,"title":"Pilot-Projekt","billing":"fixed"}`, customer)
	}
	projectA := created(userA, tenantA, "/v1/projects", projectInput(p.customer))
	projectB := created(userB, tenantB, "/v1/projects", projectInput(customerB))
	otherProjectA := created(userA, tenantA, "/v1/projects", projectInput(otherCustomerA))
	ticketA := created(userA, tenantA, "/v1/tickets", fmt.Sprintf(
		`{"customerId":%q,"projectId":%q,"type":"support","subject":"Pilot-Ticket","body":"Anfrage"}`, p.customer, projectA))
	for _, tenant := range []struct{ user, id, project string }{{userA, tenantA, projectA}, {userB, tenantB, projectB}} {
		for n := range 24 {
			created(tenant.user, tenant.id, "/v1/projects/"+tenant.project+"/messages",
				fmt.Sprintf(`{"body":"Pilot-Nachricht %02d"}`, n))
		}
	}
	content := strings.Repeat("Pilotdokument\n", 1200)
	docA := p.put(http.StatusCreated, userA, "/documents",
		fmt.Sprintf(`{"customerId":%q,"projectId":%q,"visibility":"customer"}`, p.customer, projectA),
		"pilot.txt", content)["id"].(string)
	internalContent := "Interner Pilotinhalt"
	internalDoc := p.put(http.StatusCreated, userA, "/documents",
		fmt.Sprintf(`{"customerId":%q,"projectId":%q,"visibility":"internal"}`, p.customer, projectA),
		"intern.txt", internalContent)["id"].(string)

	type sample struct {
		label, method, path, user, tenant, customer string
		status                                      int
		required, forbidden                         string
	}
	const get, post = http.MethodGet, http.MethodPost
	scenarios := []sample{
		{"customers-a", get, "/v1/customers?limit=50", userA, tenantA, "", 200, p.customer, customerB},
		{"customers-b", get, "/v1/customers?limit=50", userB, tenantB, "", 200, customerB, p.customer},
		{"projects-a", get, "/v1/projects?limit=25", userA, tenantA, "", 200, projectA, projectB},
		{"projects-b", get, "/v1/projects?limit=25", userB, tenantB, "", 200, projectB, projectA},
		{"portal-documents", get, "/v1/portal/documents?project=" + projectA, "muster", tenantA, p.customer, 200, docA, internalDoc},
		{"portal-download", get, "/v1/portal/documents/" + docA + "/file", "muster", tenantA, p.customer, 200, content, ""},
		{"staff-internal-download", get, "/v1/documents/" + internalDoc + "/file", userA, tenantA, "", 200, internalContent, ""},
		{"portal-internal-document", get, "/v1/portal/documents/" + internalDoc + "/file", "muster", tenantA, p.customer, 404, "", internalContent},
		{"portal-messages", get, "/v1/portal/projects/" + projectA + "/messages?limit=25", "muster", tenantA, p.customer, 200, `"items"`, customerB},
		{"portal-tickets", get, "/v1/portal/tickets?limit=25", "muster", tenantA, p.customer, 200, ticketA, customerB},
		{"portal-foreign-project", get, "/v1/portal/projects/" + otherProjectA, "muster", tenantA, p.customer, 404, "", otherProjectA},
		{"foreign-document", get, "/v1/documents/" + docA + "/file", userB, tenantB, "", 404, "", docA},
		{"foreign-tenant", get, "/v1/projects", userB, tenantA, "", 403, "", projectA},
		{"foreign-write", post, "/v1/projects/" + projectA + "/messages", userB, tenantB, "", 404, "", projectA},
		{"message-a", post, "/v1/projects/" + projectA + "/messages", userA, tenantA, "", 201, `"id"`, projectB},
		{"message-b", post, "/v1/projects/" + projectB + "/messages", userB, tenantB, "", 201, `"id"`, projectA},
	}

	server := httptest.NewServer(p.h)
	defer server.Close()
	transport := &http.Transport{MaxIdleConns: 48, MaxIdleConnsPerHost: 48, MaxConnsPerHost: 48}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(s sample) error {
		var body io.Reader
		if s.method == post {
			body = strings.NewReader(fmt.Sprintf(`{"body":"Pilot %s"}`, s.label))
		}
		req, err := http.NewRequest(s.method, server.URL+s.path, body)
		if err != nil {
			return err
		}
		req.Header.Set("X-Dev-Subject", s.user)
		req.Header.Set("X-Manduo-Tenant", s.tenant)
		if s.customer != "" {
			req.Header.Set("X-Manduo-Customer", s.customer)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if resp.StatusCode != s.status {
			return fmt.Errorf("HTTP %d, expected %d", resp.StatusCode, s.status)
		}
		if s.required != "" && !bytes.Contains(data, []byte(s.required)) {
			return fmt.Errorf("expected response data missing")
		}
		if s.forbidden != "" && bytes.Contains(data, []byte(s.forbidden)) {
			return fmt.Errorf("foreign fixture data present in response")
		}
		return nil
	}

	for _, s := range scenarios {
		if err := request(s); err != nil {
			t.Fatalf("warm-up %s: %v", s.label, err)
		}
	}
	expected := p.count("SELECT count(*) FROM project_messages")
	expectedReplies := 1
	for _, phase := range []struct{ concurrent, requests int }{{8, 480}, {24, 960}, {48, 1920}} {
		t.Run(fmt.Sprintf("clients_%d", phase.concurrent), func(t *testing.T) {
			type result struct {
				label   string
				elapsed time.Duration
				err     error
			}
			start := make(chan struct{})
			results := make(chan result, phase.requests)
			var workers sync.WaitGroup
			for offset := range phase.concurrent {
				workers.Go(func() {
					<-start
					for i := offset; i < phase.requests; i += phase.concurrent {
						s := scenarios[(i+i/len(scenarios))%len(scenarios)]
						begin := time.Now()
						err := request(s)
						results <- result{s.label, time.Since(begin), err}
					}
				})
			}
			begin := time.Now()
			close(start)
			workers.Wait()
			elapsed := time.Since(begin)
			close(results)
			latencies := make([]time.Duration, 0, phase.requests)
			failures := 0
			for r := range results {
				latencies = append(latencies, r.elapsed)
				if r.err != nil {
					failures++
					if failures <= 10 {
						t.Errorf("%s: %v", r.label, r.err)
					}
				}
			}
			slices.Sort(latencies)
			percentile := func(p int) time.Duration {
				return latencies[(p*len(latencies)+99)/100-1].Round(100 * time.Microsecond)
			}
			t.Logf("requests=%d failures=%d requests/s=%.0f p50=%s p95=%s p99=%s", phase.requests, failures,
				float64(phase.requests)/elapsed.Seconds(), percentile(50), percentile(95), percentile(99))
		})
		expected += 2 * phase.requests / len(scenarios)
		expectedReplies += phase.requests / len(scenarios)
	}
	if actual := p.count("SELECT count(*) FROM project_messages"); actual != expected {
		t.Fatalf("stored project messages = %d, expected %d", actual, expected)
	}
	for _, expected := range []struct{ tenant, project, message string }{
		{tenantA, projectA, "Pilot message-a"}, {tenantB, projectB, "Pilot message-b"},
	} {
		var count int
		err := p.owner.QueryRow(context.Background(), `
SELECT count(*) FROM project_messages WHERE tenant_id = $1 AND project_id = $2 AND body = $3`,
			expected.tenant, expected.project, expected.message).Scan(&count)
		if err != nil || count != expectedReplies {
			t.Fatalf("stored replies for %s = %d, expected %d: %v", expected.message, count, expectedReplies, err)
		}
	}
}
