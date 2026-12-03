package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/netguard"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

const (
	tenantA = "00000000-0000-7000-8000-000000000001"
	tenantB = "00000000-0000-7000-8000-000000000002"
	userA   = "benouarets-admin"
	userB   = "hma-admin"
)

type env struct {
	t     *testing.T
	h     http.Handler
	app   *pgxpool.Pool
	owner *pgx.Conn
}

// testAuthenticator stellt kontrollierte Identitäten nur für die HTTP-Tests bereit.
type testAuthenticator struct{}

func (testAuthenticator) Authenticate(r *http.Request) (identity.Principal, error) {
	subject := r.Header.Get("X-Dev-Subject")
	if subject == "" {
		return identity.Principal{}, identity.ErrUnauthenticated
	}
	return identity.Principal{Issuer: "dev", Subject: subject}, nil
}

var (
	templateMu   sync.Mutex
	templateName string
)

// TestMain bereinigt verwaiste Test-Datenbanken, migriert genau eine Template-Datenbank
// für alle HTTP-Tests (spart >95 % WAL-/Festplattenschreibvorgänge) und löscht sie am Ende.
func TestMain(m *testing.M) {
	// Integrationen laufen in Tests gegen httptest-Server auf 127.0.0.1; die Sperre selbst prüft
	// TestIntegrationSSRFGuard.
	netguard.AllowPrivate()
	// Die sevDesk-Tests brauchen die Integration; TestSevdeskDisabled schaltet sie selbst ab.
	_ = os.Setenv("MANDUO_SEVDESK_ENABLED", "1")
	admin := os.Getenv("MANDUO_TEST_OWNER_URL")
	if admin == "" {
		os.Exit(m.Run())
	}
	ctx := context.Background()
	root, err := pgx.Connect(ctx, admin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect test database: %v\n", err)
		os.Exit(1)
	}
	dropStaleTestDatabases(ctx, root)

	tpl := "manduo_test_tpl_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	if _, err := root.Exec(ctx, "CREATE DATABASE "+tpl); err != nil {
		fmt.Fprintf(os.Stderr, "create template database: %v\n", err)
		_ = root.Close(ctx)
		os.Exit(1)
	}
	u, err := url.Parse(admin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse MANDUO_TEST_OWNER_URL: %v\n", err)
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+tpl+" WITH (FORCE)")
		_ = root.Close(ctx)
		os.Exit(1)
	}
	u.Path = "/" + tpl
	tplURL := u.String()
	if err := database.Migrate(ctx, tplURL); err != nil {
		fmt.Fprintf(os.Stderr, "migrate template database: %v\n", err)
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+tpl+" WITH (FORCE)")
		_ = root.Close(ctx)
		os.Exit(1)
	}
	tplConn, err := pgx.Connect(ctx, tplURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect template database: %v\n", err)
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+tpl+" WITH (FORCE)")
		_ = root.Close(ctx)
		os.Exit(1)
	}
	seed, err := os.ReadFile("../../dev/seed.sql")
	if err == nil {
		_, err = tplConn.Exec(ctx, string(seed))
	}
	_ = tplConn.Close(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed template database: %v\n", err)
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+tpl+" WITH (FORCE)")
		_ = root.Close(ctx)
		os.Exit(1)
	}
	// Sicherstellen, dass keine offene Verbindung das spätere Klonen blockiert.
	_, _ = root.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, tpl)
	templateName = tpl

	code := m.Run()
	_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+tpl+" WITH (FORCE)")
	_ = root.Close(ctx)
	os.Exit(code)
}

func dropStaleTestDatabases(ctx context.Context, root *pgx.Conn) {
	rows, err := root.Query(ctx, `SELECT datname FROM pg_database WHERE datname LIKE 'test_%' OR datname LIKE 'manduo_test_tpl_%'`)
	if err != nil {
		return
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return
	}
	for _, db := range names {
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{db}.Sanitize()+" WITH (FORCE)")
	}
}

// setup klont je Test eine isolierte Datenbank aus dem einmalig migrierten Template.
func setup(t *testing.T) env {
	t.Helper()
	admin := os.Getenv("MANDUO_TEST_OWNER_URL")
	if admin == "" {
		t.Skip("MANDUO_TEST_OWNER_URL is not set")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, err := pgx.Connect(ctx, admin)
	must(err)
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	templateMu.Lock()
	_, err = root.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateName)
	templateMu.Unlock()
	must(err)
	u, err := url.Parse(admin)
	must(err)
	u.Path = "/" + name
	ownerURL := u.String()
	u.User = url.UserPassword("manduo_app", "manduo_app")
	owner, err := pgx.Connect(ctx, ownerURL)
	must(err)
	app, err := database.Open(ctx, u.String())
	must(err)
	t.Cleanup(func() {
		app.Close()
		_ = owner.Close(ctx)
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = root.Close(ctx)
	})
	return env{t, newHandler(app, testAuthenticator{}, testBox(t), slog.New(slog.NewTextHandler(io.Discard, nil)), webhooks.NewSender(true), nil), app, owner}
}

func testBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func (e env) do(method, path, user, tenant, body string, headers ...string) (int, map[string]any) {
	e.t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	r.Header.Set("X-Dev-Subject", user)
	r.Header.Set("X-Manduo-Tenant", tenant)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
	}
	return w.Code, out
}

func (e env) expect(want, got int, body map[string]any) {
	e.t.Helper()
	if want != got {
		e.t.Fatalf("status = %d, want %d: %v", got, want, body)
	}
}

func (e env) count(query string) (n int) {
	e.t.Helper()
	if err := e.owner.QueryRow(context.Background(), query).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

const org = `{"kind":"organization","name":"HMA Bau GmbH"}`

func TestTenantIsolationOverHTTP(t *testing.T) {
	e := setup(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, body)
	path := "/v1/customers/" + body["id"].(string)
	contact := `{"firstName":"Max","lastName":"Otto"}`
	for _, tt := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", path, "", 404},
		{"PUT", path, org, 404},
		{"GET", path + "/contacts", "", 404},
		{"POST", path + "/contacts", contact, 404},
	} {
		status, body := e.do(tt.method, tt.path, userB, tenantB, tt.body, "If-Match", `"1"`)
		e.expect(tt.want, status, body)
		// Fremder Mandant im Header, ohne Mitgliedschaft.
		status, body = e.do(tt.method, tt.path, userB, tenantA, tt.body, "If-Match", `"1"`)
		e.expect(403, status, body)
	}
	status, body = e.do("GET", "/v1/customers", userB, tenantB, "")
	e.expect(200, status, body)
	if n := len(body["items"].([]any)); n != 0 {
		t.Fatalf("tenant B sees %d customers", n)
	}
	status, body = e.do("GET", "/v1/customers", "", tenantA, "")
	e.expect(401, status, body)
	status, body = e.do("GET", "/v1/customers", "unknown", tenantA, "")
	e.expect(401, status, body)
}

// Prüft RLS ohne die WHERE-Bedingungen der Anwendung.
func TestRowLevelSecurity(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Privat"}`, "Idempotency-Key", "k")
	e.expect(201, status, body)
	tables := []string{"tenants", "users", "identities", "memberships", "customers", "contacts", "audit_events", "idempotency_keys", "invitations", "projects", "time_entries", "invoices", "integrations", "outbox", "hourly_rates", "invoice_drafts", "external_decisions", "tickets", "ticket_messages", "documents", "document_versions", "brand_items"}
	for _, table := range tables {
		var n int
		if err := e.app.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s without context: n = %d, err = %v", table, n, err)
		}
	}
	err := database.WithTenant(ctx, e.app, identity.Principal{Issuer: "dev", Subject: userB}, uuid.MustParse(tenantB), func(tx pgx.Tx, _ database.Actor) error {
		for _, table := range []string{"customers", "contacts", "audit_events", "idempotency_keys"} {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
				t.Errorf("%s as tenant B: n = %d, err = %v", table, n, err)
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO customers (tenant_id, kind, display_name) VALUES ($1, 'organization', 'x')`, tenantA)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("insert into foreign tenant: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND relname <> 'goose_db_version' AND NOT (relrowsecurity AND relforcerowsecurity)`); n != 0 {
		t.Fatalf("%d tables without forced RLS", n)
	}
	for _, q := range []string{"UPDATE audit_events SET action = 'x'", "DELETE FROM audit_events"} {
		if _, err := e.app.Exec(ctx, q); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: %v", q, err)
		}
	}
}

func TestOpenRejectsPrivilegedRole(t *testing.T) {
	e := setup(t)
	if _, err := database.Open(context.Background(), e.owner.Config().ConnString()); err == nil {
		t.Fatal("superuser accepted")
	}
}

func TestCustomerKinds(t *testing.T) {
	e := setup(t)
	for _, in := range []string{
		`{"kind":"person","name":"Firma"}`,
		`{"kind":"person","firstName":"A","lastName":"B","vatId":"DE123456789"}`,
		`{"kind":"organization","firstName":"A","lastName":"B"}`,
		`{"kind":"organization","name":"   "}`,
		`{"kind":"organization","name":"X","email":"kaputt"}`,
		`{"kind":"other","name":"X"}`,
	} {
		status, body := e.do("POST", "/v1/customers", userA, tenantA, in)
		e.expect(422, status, body)
	}
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"X","tenantId":"y"}`)
	e.expect(400, status, body)

	status, person := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Privat"}`)
	e.expect(201, status, person)
	path := "/v1/customers/" + person["id"].(string)
	status, body = e.do("GET", path+"/contacts", userA, tenantA, "")
	e.expect(200, status, body)
	if len(body["items"].([]any)) != 1 {
		t.Fatalf("person contacts: %v", body)
	}
	status, body = e.do("POST", path+"/contacts", userA, tenantA, `{"firstName":"Max","lastName":"Otto"}`)
	e.expect(409, status, body)
	status, body = e.do("PUT", path, userA, tenantA, org, "If-Match", `"1"`)
	e.expect(409, status, body)

	status, company := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, company)
	for _, name := range []string{"Muster", "Otto"} {
		status, body = e.do("POST", "/v1/customers/"+company["id"].(string)+"/contacts", userA, tenantA, `{"firstName":"Max","lastName":"`+name+`"}`)
		e.expect(201, status, body)
	}
}

func TestUpdateVersion(t *testing.T) {
	e := setup(t)
	_, c := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Alt"}`)
	path := "/v1/customers/" + c["id"].(string)
	in := `{"kind":"person","firstName":"Eva","lastName":"Neu"}`
	status, body := e.do("PUT", path, userA, tenantA, in)
	e.expect(428, status, body)
	status, body = e.do("PUT", path, userA, tenantA, in, "If-Match", `"1"`)
	e.expect(200, status, body)
	if body["displayName"] != "Eva Neu" || body["lastName"] != "Neu" {
		t.Fatalf("not updated: %v", body)
	}
	status, body = e.do("PUT", path, userA, tenantA, in, "If-Match", `"1"`)
	e.expect(412, status, body)
	if n := e.count(`SELECT count(*) FROM audit_events`); n != 2 {
		t.Fatalf("audit events = %d, want 2", n)
	}
}

func TestIdempotency(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	ids := make([]any, 8)
	for i := range ids {
		wg.Go(func() {
			r := httptest.NewRequest("POST", "/v1/customers", strings.NewReader(org))
			r.Header.Set("X-Dev-Subject", userA)
			r.Header.Set("X-Manduo-Tenant", tenantA)
			r.Header.Set("Idempotency-Key", "same")
			w := httptest.NewRecorder()
			e.h.ServeHTTP(w, r)
			var out map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 201 {
				t.Errorf("status = %d: %s", w.Code, w.Body)
			}
			ids[i] = out["id"]
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id == nil || id != ids[0] {
			t.Fatalf("different results: %v", ids)
		}
	}
	if n := e.count(`SELECT count(*) FROM customers`); n != 1 {
		t.Fatalf("customers = %d", n)
	}
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Andere"}`, "Idempotency-Key", "same")
	e.expect(422, status, body)
}

func TestReadOnlyRole(t *testing.T) {
	e := setup(t)
	if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = 'readonly'`); err != nil {
		t.Fatal(err)
	}
	status, body := e.do("GET", "/v1/customers", userA, tenantA, "")
	e.expect(200, status, body)
	status, body = e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(403, status, body)
}

func TestPagination(t *testing.T) {
	e := setup(t)
	for range 3 {
		status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
		e.expect(201, status, body)
	}
	seen := map[any]bool{}
	path := "/v1/customers?limit=2"
	for _, want := range []int{2, 1} {
		status, body := e.do("GET", path, userA, tenantA, "")
		e.expect(200, status, body)
		items := body["items"].([]any)
		if len(items) != want {
			t.Fatalf("page size = %d, want %d", len(items), want)
		}
		for _, i := range items {
			seen[i.(map[string]any)["id"]] = true
		}
		if next, ok := body["nextCursor"].(string); ok {
			path = "/v1/customers?limit=2&cursor=" + next
		}
	}
	if len(seen) != 3 {
		t.Fatalf("seen %d customers", len(seen))
	}
}

func TestStats(t *testing.T) {
	e := setup(t)
	status, c := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, c)
	e.do("POST", "/v1/customers/"+c["id"].(string)+"/contacts", userA, tenantA, `{"firstName":"Max","lastName":"Otto"}`)
	e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Privat"}`)
	for _, tt := range []struct {
		user, tenant string
		want         float64
	}{{userA, tenantA, 1}, {userB, tenantB, 0}} {
		status, body := e.do("GET", "/v1/stats", tt.user, tt.tenant, "")
		e.expect(200, status, body)
		for _, key := range []string{"organizations", "persons", "contacts"} {
			if body[key] != tt.want {
				t.Errorf("%s for %s = %v, want %v", key, tt.user, body[key], tt.want)
			}
		}
	}
}

func TestPages(t *testing.T) {
	e := setup(t)
	for range 5 {
		status, body := e.do("POST", "/v1/customers", userA, tenantA, org)
		e.expect(201, status, body)
	}
	seen := map[any]bool{}
	for page, want := range map[string]int{"1": 2, "2": 2, "3": 1, "4": 0} {
		status, body := e.do("GET", "/v1/customers?limit=2&page="+page, userA, tenantA, "")
		e.expect(200, status, body)
		items := body["items"].([]any)
		if len(items) != want || body["total"] != float64(5) {
			t.Errorf("page %s: %d items, total %v", page, len(items), body["total"])
		}
		for _, i := range items {
			seen[i.(map[string]any)["id"]] = true
		}
	}
	if len(seen) != 5 {
		t.Fatalf("seen %d", len(seen))
	}
	for _, q := range []string{"page=0", "page=x", "page=1&cursor=" + uuid.NewString()} {
		status, body := e.do("GET", "/v1/customers?"+q, userA, tenantA, "")
		e.expect(400, status, body)
	}
}
