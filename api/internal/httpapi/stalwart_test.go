package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/stalwart"
)

func TestStalwartJMAPConnectionAndDirectory(t *testing.T) {
	var omitQuota atomic.Bool
	var failSync atomic.Bool
	var tenantMethodUnavailable atomic.Bool
	var tenantCreationDenied atomic.Bool
	var directoryReads, tenantQuotaBytes atomic.Int64
	var memberTenantAssigned atomic.Bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/mail-api/jmap" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-stalwart-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in struct {
			MethodCalls [][]json.RawMessage `json:"methodCalls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		response := make([][]any, 0, len(in.MethodCalls))
		var tenantID string
		for _, call := range in.MethodCalls {
			var method, id string
			_ = json.Unmarshal(call[0], &method)
			_ = json.Unmarshal(call[2], &id)
			if method == "x:Tenant/set" && id == "update" {
				var args struct{ Update map[string]map[string]any }
				_ = json.Unmarshal(call[1], &args)
				switch {
				case args.Update["1"]["name"] == "Umbenannt":
					response = append(response, []any{method, json.RawMessage(`{"updated":{"1":null}}`), id})
				case len(args.Update["0"]) == 1 && args.Update["0"]["quotas/maxDiskQuota"] == float64(1<<30):
					tenantQuotaBytes.Store(1 << 30)
					response = append(response, []any{method, json.RawMessage(`{"updated":{"0":null}}`), id})
				default:
					t.Errorf("unexpected tenant update: %s", call[1])
				}
				continue
			}
			if method == "x:Domain/set" && id == "update" {
				var args struct{ Update map[string]map[string]any }
				_ = json.Unmarshal(call[1], &args)
				fields := args.Update["d"]
				if fields["description"] != "Vertrieb" || fields["memberTenantId"] != "0" || fields["enable"] != true {
					t.Errorf("unexpected domain update: %s", call[1])
				}
				memberTenantAssigned.Store(true)
				response = append(response, []any{method, json.RawMessage(`{"updated":{"d":null}}`), id})
				continue
			}
			if method == "x:Tenant/set" {
				raw := `{"created":{"new1":{"id":"new-tenant"}}}`
				switch {
				case tenantMethodUnavailable.Load():
					response = append(response, []any{"error", json.RawMessage(`{"type":"unknownMethod"}`), id})
					continue
				case tenantCreationDenied.Load():
					raw = `{"notCreated":{"new1":{"type":"forbidden"}}}`
				default:
					var args struct {
						Create map[string]struct {
							Name   string            `json:"name"`
							Quotas map[string]uint64 `json:"quotas"`
						} `json:"create"`
					}
					if err := json.Unmarshal(call[1], &args); err != nil ||
						args.Create["new1"].Name != "Neuer Tenant" ||
						len(args.Create["new1"].Quotas) != 0 {
						t.Errorf("invalid tenant creation payload: %s", call[1])
						http.Error(w, "invalid payload", http.StatusBadRequest)
						return
					}
				}
				response = append(response, []any{method, json.RawMessage(raw), id})
				continue
			}
			if method == "x:Tenant/query" || method == "x:Tenant/get" {
				if tenantMethodUnavailable.Load() {
					response = append(response, []any{"error", json.RawMessage(`{"type":"unknownMethod"}`), id})
					continue
				}
				if method == "x:Tenant/query" {
					var args struct {
						Position int `json:"position"`
					}
					_ = json.Unmarshal(call[1], &args)
					tenantID = fmt.Sprint(args.Position)
					response = append(response, []any{method, map[string]any{
						"ids": []string{tenantID}, "position": args.Position, "total": 2,
					}, id})
				} else {
					response = append(response, []any{method, map[string]any{
						"list": []map[string]any{{"id": tenantID, "name": "Tenant " + tenantID, "usedDiskQuota": 1024}},
					}, id})
				}
				continue
			}
			if method == "x:Account/get" {
				directoryReads.Add(1)
				if failSync.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
			results := map[string]string{
				"x:Domain/query":  `{"ids":["d"],"total":1}`,
				"x:Domain/get":    `{"list":[{"id":"d","name":"kunde.example","aliases":{},"description":"Test"}]}`,
				"x:Account/query": `{"ids":["a","g"],"total":2}`,
				"x:Account/get": `{"list":[
					{"id":"a","@type":"User","name":"info","domainId":"d","emails":[],"quotas":{"maxDiskQuota":1073741824},
					 "usedDiskQuota":10485760,"aliases":{"0":{"name":"kontakt","domainId":"d"},"1":{"name":"inaktiv","domainId":"d","enable":false}}},
					{"id":"g","@type":"Group","emailAddress":"team@kunde.example","aliases":{}}]}`,
			}
			raw, ok := results[method]
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if method == "x:Domain/get" && memberTenantAssigned.Load() {
				raw = strings.Replace(raw, `"description":"Test"`, `"description":"Vertrieb","memberTenantId":"0"`, 1)
			}
			if method == "x:Account/get" && omitQuota.Load() {
				raw = strings.Replace(raw, `"quotas":{"maxDiskQuota":1073741824}`, `"quotas":{}`, 1)
			}
			response = append(response, []any{method, json.RawMessage(raw), id})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": response})
	}))
	defer mock.Close()

	e := setupSales(t)
	p := e.portalEnv
	if directory := p.as(200, "GET", "/stalwart/tenants", ""); directory["status"] != "disconnected" {
		t.Fatalf("unexpected status without a connection: %v", directory)
	}
	const newTenant = `{"name":" Neuer Tenant "}`
	p.as(409, "POST", "/stalwart/tenants", newTenant)
	url := mock.URL + "/mail-api"
	config := p.as(200, "PUT", "/integrations/stalwart", fmt.Sprintf(`{"baseUrl":%q,"secret":"test-stalwart-token"}`, url+"/jmap/session"))
	if config["baseUrl"] != url {
		t.Fatalf("unexpected normalized URL: %v", config["baseUrl"])
	}
	if result := p.as(200, "POST", "/integrations/stalwart/test", ""); result["ok"] != true {
		t.Fatalf("connection test failed: %v", result)
	}
	tenants := p.as(200, "GET", "/stalwart/tenants", "")
	items := tenants["items"].([]any)
	if tenants["status"] != "ready" || len(items) != 2 || items[1].(map[string]any)["name"] != "Tenant 1" {
		t.Fatalf("unexpected tenant directory: %v", tenants)
	}
	p.as(422, "POST", "/stalwart/tenants", `{"name":" "}`)
	p.as(204, "PUT", "/stalwart/tenants/1", `{"name":"Umbenannt"}`)
	if created := p.as(201, "POST", "/stalwart/tenants", newTenant); created["id"] != "new-tenant" || created["name"] != "Neuer Tenant" || created["autoQuota"] != true {
		t.Fatalf("unexpected created tenant: %v", created)
	}
	tenantCreationDenied.Store(true)
	if denied := p.as(403, "POST", "/stalwart/tenants", newTenant); denied["code"] != "stalwart_tenant_create_forbidden" {
		t.Fatalf("unexpected tenant creation error: %v", denied)
	}
	tenantMethodUnavailable.Store(true)
	p.as(409, "POST", "/stalwart/tenants", newTenant)
	if directory := p.as(200, "GET", "/stalwart/tenants", ""); directory["status"] != "unsupported" {
		t.Fatalf("unsupported tenant method produced the wrong state: %v", directory)
	}
	// Ein Zugang, den der Serverschlüssel nicht mehr öffnet, ist ein Hinweis und kein 500er.
	var sealed []byte
	if err := e.owner.QueryRow(context.Background(), `SELECT secret_encrypted FROM stalwart_configs WHERE tenant_id = $1`, tenantA).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE stalwart_configs SET secret_encrypted = $2 WHERE tenant_id = $1`, tenantA, []byte("ein-anderer-schluessel-war-hier")); err != nil {
		t.Fatal(err)
	}
	if directory := p.as(200, "GET", "/stalwart/tenants", ""); directory["status"] != "credentials" {
		t.Fatalf("unreadable secret produced the wrong state: %v", directory)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE stalwart_configs SET secret_encrypted = $2 WHERE tenant_id = $1`, tenantA, sealed); err != nil {
		t.Fatal(err)
	}
	status, body := p.do("GET", "/v1/stalwart/tenants", "muster", tenantA, "")
	p.expect(403, status, body)
	status, body = p.do("POST", "/v1/stalwart/tenants", "muster", tenantA, newTenant)
	p.expect(403, status, body)
	if overview := p.as(200, "GET", "/stalwart/directory", ""); overview["lastSyncedAt"] != nil {
		t.Fatal("the connection test must not count as a directory sync")
	}
	directory := p.as(200, "POST", "/stalwart/sync", "")
	mailboxes, _ := directory["mailboxes"].([]any)
	domains, _ := directory["domains"].([]any)
	if len(domains) != 1 || len(mailboxes) != 1 || directory["lastError"] != "" {
		t.Fatalf("unexpected directory result: %v", directory)
	}
	domainID := domains[0].(map[string]any)["id"].(string)
	p.as(204, "PUT", "/stalwart/domains/"+domainID, `{"description":"Vertrieb","status":"active","memberTenantId":"0"}`)
	tenantMethodUnavailable.Store(false)
	derived := p.as(200, "GET", "/stalwart/tenants", "")["items"].([]any)[0].(map[string]any)
	if derived["domainCount"] != float64(1) || derived["mailboxQuotaMb"] != float64(1024) {
		t.Fatalf("tenant quota must follow assigned domains: %v", derived)
	}
	if derived["autoQuota"] != true {
		t.Fatal("tenant quotas must be automatic without configuration")
	}
	p.as(400, "PUT", "/stalwart/tenants/0", `{"name":"Tenant 0","autoQuota":false}`)
	p.as(200, "POST", "/stalwart/sync", "")
	if tenantQuotaBytes.Load() != 1<<30 {
		t.Fatal("automatic quota did not update Stalwart")
	}

	mb := mailboxes[0].(map[string]any)
	if mb["email"] != "info@kunde.example" || mb["principalName"] != "a" || mb["quotaMb"] != float64(1024) || mb["usedMb"] != float64(10) {
		t.Fatalf("unexpected mailbox: %v", mb)
	}
	if aliases, _ := mb["aliases"].([]any); len(aliases) != 1 || aliases[0] != "kontakt@kunde.example" {
		t.Fatalf("unexpected aliases: %v", mb["aliases"])
	}
	omitQuota.Store(true)
	directory = p.as(200, "POST", "/stalwart/sync", "")
	mailbox := directory["mailboxes"].([]any)[0].(map[string]any)
	if mailbox["quotaMb"] != float64(0) || mailbox["usedMb"] != float64(10) {
		t.Fatalf("missing server quota produced a misleading limit: %v", mailbox)
	}
	p.as(200, "PUT", "/stalwart/mailboxes/"+mailbox["id"].(string)+"/assign", fmt.Sprintf(`{"customerId":%q}`, p.customer))
	omitQuota.Store(false)
	customerSync := "/customers/" + p.customer + "/stalwart/sync"
	if synced := p.as(200, "POST", customerSync, ""); synced["allocatedStorageMb"] != float64(1024) {
		t.Fatalf("customer sync lost the reported quota: %v", synced)
	}
	omitQuota.Store(true)
	if synced := p.as(200, "POST", customerSync, ""); synced["allocatedStorageMb"] != float64(0) || synced["usedStorageMb"] != float64(10) {
		t.Fatalf("customer sync retained a quota the server no longer reports: %v", synced)
	}
	worker := stalwart.SyncWorker{Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := context.Background()
	due := func() {
		t.Helper()
		if _, err := e.owner.Exec(ctx, `UPDATE stalwart_configs SET last_sync_attempt_at = now() - interval '20 minutes' WHERE tenant_id = $1`, tenantA); err != nil {
			t.Fatal(err)
		}
	}
	due()
	before := directoryReads.Load()
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() { worker.Tick(ctx) })
	}
	workers.Wait()
	worker.Tick(ctx)
	if directoryReads.Load() != before+1 {
		t.Fatal("parallel or recent polls duplicated a directory sync")
	}
	success := p.as(200, "GET", "/stalwart/directory", "")
	if success["lastSyncedAt"] == nil || success["lastSyncedAt"] == directory["lastSyncedAt"] || success["lastError"] != "" {
		t.Fatalf("automatic sync did not record a new success: %v", success)
	}
	failSync.Store(true)
	due()
	worker.Tick(ctx)
	failed := p.as(200, "GET", "/stalwart/directory", "")
	if failed["lastSyncedAt"] != success["lastSyncedAt"] || !strings.Contains(failed["lastError"].(string), "503") {
		t.Fatalf("failed sync did not preserve the last successful timestamp: %v", failed)
	}
}

func TestStalwartPackagesQuotasMailboxesAndPortal(t *testing.T) {
	// Mock-Stalwart REST Management API für Live-Verbindungstest & Sync.
	mockStalwart := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/jmap" || r.URL.Path == "/jmap/":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodGet && r.URL.Path == "/api/principal" && r.URL.Query().Get("type") == "domain":
			_, _ = w.Write([]byte(`{"data":{"items":[{"name":"firma-demo.de","type":"domain","description":"Demo Firma"},{"name":"intern-frei.de","type":"domain","description":"Freie Domain"}],"total":2}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/principal" && r.URL.Query().Get("type") == "individual":
			_, _ = w.Write([]byte(`{"data":{"items":[{"name":"chef@firma-demo.de","type":"individual","description":"Geschäftsführung","emails":["chef@firma-demo.de","gf@firma-demo.de"],"quota":10737418240,"quotaUsed":536870912},{"name":"frei@intern-frei.de","type":"individual","description":"Unzugeordnetes Postfach","emails":["frei@intern-frei.de"],"quota":5368709120,"quotaUsed":104857600}],"total":2}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/principal":
			_, _ = w.Write([]byte(`{"data":{"items":[]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/principal":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"data":1}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/principal/info@hma-bau.de":
			_, _ = w.Write([]byte(`{"data":{"quota":16106127360,"quotaUsed":2147483648,"emails":["info@hma-bau.de"]}}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	defer mockStalwart.Close()

	e := setupSales(t)

	// 1) Stalwart verbinden & Verbindung testen.
	st, cfg := e.do("PUT", "/v1/integrations/stalwart", userA, tenantA, `{
		"baseUrl":"`+mockStalwart.URL+`",
		"authMode":"bearer",
		"secret":"stalwart-secret-token",
		"defaultDomain":"hma-bau.de",
		"webmailUrl":"https://webmail.manduo.de",
		"imapHost":"mail.manduo.de",
		"smtpHost":"mail.manduo.de"
	}`)
	e.expect(http.StatusOK, st, cfg)
	if cfg["connected"] != true || cfg["hasSecret"] != true {
		t.Fatalf("unexpected stalwart config: %v", cfg)
	}

	st, testRes := e.do("POST", "/v1/integrations/stalwart/test", userA, tenantA, "")
	e.expect(http.StatusOK, st, testRes)
	if testRes["ok"] != true {
		t.Fatalf("expected stalwart test ok=true, got %v", testRes)
	}

	// 2) Zwei Artikel anlegen (1001 Business-E-Mail 10 GB, 2001 Speichererweiterung +10 GB) & mit Stalwart-Paketen verknüpfen.
	st, art1 := e.do("POST", "/v1/articles", userA, tenantA, `{"number":"1001","name":"Business-E-Mail mit 10 GB Speicher - monatlich","unit":"Monat","priceCents":590,"taxRate":1900}`)
	e.expect(http.StatusCreated, st, art1)
	art1ID := art1["id"].(string)

	st, art2 := e.do("POST", "/v1/articles", userA, tenantA, `{"number":"2001","name":"Speichererweiterung (+10 GB) - monatlich","unit":"Monat","priceCents":390,"taxRate":1900}`)
	e.expect(http.StatusCreated, st, art2)
	art2ID := art2["id"].(string)

	st, pkg1 := e.do("POST", "/v1/stalwart/packages", userA, tenantA, `{
		"articleId":"`+art1ID+`",
		"name":"Business-E-Mail 10 GB",
		"kind":"mailbox",
		"mailboxCount":1,
		"quotaMb":10240,
		"billingCycle":"monthly"
	}`)
	e.expect(http.StatusCreated, st, pkg1)
	pkg1ID := pkg1["id"].(string)
	if pkg1["articleNumber"] != "1001" {
		t.Fatalf("expected linked article 1001, got %v", pkg1)
	}

	st, pkg2 := e.do("POST", "/v1/stalwart/packages", userA, tenantA, `{
		"articleId":"`+art2ID+`",
		"name":"Speichererweiterung +10 GB",
		"kind":"storage_addon",
		"mailboxCount":0,
		"quotaMb":10240,
		"billingCycle":"monthly"
	}`)
	e.expect(http.StatusCreated, st, pkg2)
	pkg2ID := pkg2["id"].(string)

	// 3) Dem Kunden 2x Postfach-Paket + 1x Speichererweiterung zuweisen (= 2 Postfächer, 30 GB gesamt).
	st, sub1 := e.do("POST", "/v1/customers/"+e.customer+"/stalwart/subscriptions", userA, tenantA, `{"packageId":"`+pkg1ID+`","quantity":2}`)
	e.expect(http.StatusCreated, st, sub1)
	st, sub2 := e.do("POST", "/v1/customers/"+e.customer+"/stalwart/subscriptions", userA, tenantA, `{"packageId":"`+pkg2ID+`","quantity":1}`)
	e.expect(http.StatusCreated, st, sub2)

	// 4) Ein Postfach anlegen & mit Stalwart synchronisieren (pullt 15 GB Quota / 2 GB genutzt).
	st, mb := e.do("POST", "/v1/customers/"+e.customer+"/stalwart/mailboxes", userA, tenantA, `{
		"email":"info@hma-bau.de",
		"displayName":"HMA Bau Info",
		"aliases":["kontakt@hma-bau.de"],
		"quotaMb":10240
	}`)
	e.expect(http.StatusCreated, st, mb)

	st, synced := e.do("POST", "/v1/customers/"+e.customer+"/stalwart/sync", userA, tenantA, "")
	e.expect(http.StatusOK, st, synced)
	if synced["totalMailboxQuota"] != float64(2) || synced["usedMailboxes"] != float64(1) || synced["remainingMailboxes"] != float64(1) {
		t.Fatalf("unexpected mailbox counts: %v", synced)
	}
	if synced["totalStorageMb"] != float64(30720) || synced["usedStorageMb"] != float64(2048) {
		t.Fatalf("unexpected storage metrics: total=%v used=%v", synced["totalStorageMb"], synced["usedStorageMb"])
	}

	// 5) Kundenportal Self-Service: Portal-Kunde ("muster") sieht seine eigenen Postfächer & Kontingente.
	st, portalOv := e.portal("GET", "/stalwart", "muster", "")
	e.expect(http.StatusOK, st, portalOv)
	if portalOv["totalMailboxQuota"] != float64(2) || len(portalOv["mailboxes"].([]any)) != 1 {
		t.Fatalf("unexpected portal stalwart overview: %v", portalOv)
	}

	// 6) Zentraler Server-Sync holt alle Domains & Postfächer (auch noch unzugeordnete).
	st, dirSync := e.do("POST", "/v1/stalwart/sync", userA, tenantA, "")
	e.expect(http.StatusOK, st, dirSync)
	domains := dirSync["domains"].([]any)
	mailboxes := dirSync["mailboxes"].([]any)
	if len(domains) < 3 || len(mailboxes) < 3 {
		t.Fatalf("expected synced domains & mailboxes, got domains=%d mailboxes=%d", len(domains), len(mailboxes))
	}

	// Portal darf unzugeordnete Domains/Postfächer NICHT sehen!
	st, portalBeforeAssign := e.portal("GET", "/stalwart", "muster", "")
	e.expect(http.StatusOK, st, portalBeforeAssign)
	if len(portalBeforeAssign["mailboxes"].([]any)) != 1 {
		t.Fatalf("portal leaked unassigned mailboxes: %v", portalBeforeAssign["mailboxes"])
	}

	// 7) Domain "firma-demo.de" nachträglich inkl. aller Postfächer dieser Domain dem Kunden zuordnen.
	var firmaDomainID string
	for _, raw := range domains {
		d := raw.(map[string]any)
		if d["name"] == "firma-demo.de" {
			firmaDomainID = d["id"].(string)
		}
	}
	if firmaDomainID == "" {
		t.Fatalf("firma-demo.de not synced: %v", domains)
	}
	st, assignedDom := e.do("PUT", "/v1/stalwart/domains/"+firmaDomainID+"/assign", userA, tenantA, `{"customerId":"`+e.customer+`","assignDomainMailboxes":true}`)
	e.expect(http.StatusOK, st, assignedDom)
	if assignedDom["customerId"] != e.customer {
		t.Fatalf("expected domain assigned to customer, got %v", assignedDom)
	}

	// Nach der Domain-Verknüpfung sieht der Kunde auch chef@firma-demo.de & die Domain firma-demo.de im Portal.
	st, portalAfterAssign := e.portal("GET", "/stalwart", "muster", "")
	e.expect(http.StatusOK, st, portalAfterAssign)
	if len(portalAfterAssign["mailboxes"].([]any)) != 2 {
		t.Fatalf("expected 2 customer mailboxes after domain assign, got %v", portalAfterAssign["mailboxes"])
	}
	if len(portalAfterAssign["domains"].([]any)) < 2 {
		t.Fatalf("expected customer domains in portal overview, got %v", portalAfterAssign["domains"])
	}

	// 8) Einzelnes unzugeordnetes Postfach "frei@intern-frei.de" nachträglich verknüpfen & wieder lösen.
	var freiMbID string
	for _, raw := range mailboxes {
		m := raw.(map[string]any)
		if m["email"] == "frei@intern-frei.de" {
			freiMbID = m["id"].(string)
		}
	}
	if freiMbID == "" {
		t.Fatalf("frei@intern-frei.de not synced: %v", mailboxes)
	}
	st, assignedMb := e.do("PUT", "/v1/stalwart/mailboxes/"+freiMbID+"/assign", userA, tenantA, `{"customerId":"`+e.customer+`"}`)
	e.expect(http.StatusOK, st, assignedMb)
	if assignedMb["customerId"] != e.customer {
		t.Fatalf("expected mailbox assigned to customer, got %v", assignedMb)
	}
	st, unlinkedMb := e.do("PUT", "/v1/stalwart/mailboxes/"+freiMbID+"/assign", userA, tenantA, `{"customerId":null}`)
	e.expect(http.StatusOK, st, unlinkedMb)
	if unlinkedMb["customerId"] != nil {
		t.Fatalf("expected mailbox unlinked, got %v", unlinkedMb)
	}
}

func TestStalwartMailboxPackageTermsAndCapacity(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	catalog := p.as(201, "POST", "/stalwart/packages",
		`{"name":"E-Mail Duo","kind":"mailbox","mailboxCount":2,"quotaMb":20480,"billingCycle":"yearly"}`)
	packageID := catalog["id"].(string)
	customerPath := "/customers/" + p.customer + "/stalwart"
	p.as(201, "POST", customerPath+"/subscriptions", fmt.Sprintf(`{"packageId":%q,"quantity":1}`, packageID))
	var ids []string
	for _, localPart := range []string{"one", "two", "three"} {
		mb := p.as(201, "POST", "/stalwart/mailboxes", fmt.Sprintf(`{"email":%q,"customerId":%q,"quotaMb":1024}`, localPart+"@example.org", p.customer))
		ids = append(ids, mb["id"].(string))
	}
	p.as(201, "POST", "/stalwart/mailboxes", `{"email":"unassigned@example.org","quotaMb":2048}`)
	for _, tc := range []struct {
		path             string
		mailboxes, quota float64
	}{
		{"/stalwart/directory", 4, 5120},
		{customerPath, 3, 3072},
	} {
		domains := p.as(200, "GET", tc.path, "")["domains"].([]any)
		if len(domains) != 1 {
			t.Fatalf("%s unexpected domains: %v", tc.path, domains)
		}
		domain := domains[0].(map[string]any)
		if domain["mailboxCount"] != tc.mailboxes || domain["quotaStorageMb"] != tc.quota {
			t.Fatalf("%s unexpected domain counts: %v", tc.path, domain)
		}
	}
	save := func(id string) string { return "/stalwart/mailboxes/" + id + "/package" }
	terms := fmt.Sprintf(`{"packageId":%q,"startsOn":"2026-12-01","endsOn":"2027-11-30","nextPaymentOn":"2026-12-15"}`, packageID)
	p.as(422, "PUT", save(ids[0]), strings.Replace(terms, "2026-12-15", "2026-11-30", 1))
	var workers sync.WaitGroup
	results := make(chan int, 2)
	for _, id := range ids[:2] {
		workers.Go(func() {
			status, _ := e.do("PUT", "/v1"+save(id), userA, tenantA, terms)
			results <- status
		})
	}
	workers.Wait()
	for range 2 {
		e.expect(200, <-results, nil)
	}
	if overview := p.as(200, "GET", customerPath, ""); overview["totalMailboxQuota"] != float64(2) {
		t.Fatalf("existing booking was charged twice: %v", overview["totalMailboxQuota"])
	}
	if linked := p.as(200, "PUT", save(ids[2]), terms); linked["nextPaymentOn"] != "2026-12-15" || linked["billingCycle"] != "yearly" {
		t.Fatalf("unexpected terms: %v", linked)
	}
	p.as(200, "PUT", save(ids[2]), strings.Replace(terms, "2026-12-15", "2026-12-22", 1))
	if overview := p.as(200, "GET", customerPath, ""); overview["totalMailboxQuota"] != float64(4) {
		t.Fatalf("missing or duplicated booking: %v", overview["totalMailboxQuota"])
	}
	status, portal := p.portal("GET", "/stalwart", "muster", "")
	e.expect(200, status, portal)
	mb := portal["mailboxes"].([]any)
	if plan := mb[0].(map[string]any)["package"].(map[string]any); plan["name"] != "E-Mail Duo" || plan["endsOn"] != "2027-11-30" {
		t.Fatalf("portal lost the package terms: %v", plan)
	}
	status, out := e.do("PUT", "/v1"+save(ids[2]), userB, tenantB, terms)
	e.expect(404, status, out)
	p.as(422, "PUT", "/stalwart/mailboxes/"+ids[2]+"/assign", `{"customerId":null}`)
	p.as(204, "DELETE", save(ids[2]), "")
	p.as(200, "PUT", "/stalwart/mailboxes/"+ids[2]+"/assign", `{"customerId":null}`)
}
