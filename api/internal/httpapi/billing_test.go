package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
	"github.com/benouarets-dev/manduo/api/internal/syncer"
)

const token = "test-token-test-token"

// fake ist ein sevDesk mit veränderbaren Daten.
type fake struct {
	mu            sync.Mutex
	data          map[string][]map[string]any
	status        int
	pdfs          int
	methods       map[string]bool
	next          int
	ids           int
	reject        bool
	lost          bool
	puts          []string
	drafts        []map[string]any
	onPDF         func()
	partPageFails bool
}

func ref(id string) map[string]any { return map[string]any{"id": id, "objectName": "Contact"} }

func newFake() *fake {
	client := map[string]any{"id": "77", "objectName": "SevClient"}
	inv := func(id, contact, kind, status string, gross string) map[string]any {
		return map[string]any{"id": id, "sevClient": client, "invoiceNumber": "RE-" + id, "invoiceType": kind, "status": status, "contact": ref(contact),
			"invoiceDate": "2026-11-0" + id + "T00:00:00+01:00", "timeToPay": "14", "header": "Rechnung", "currency": "EUR", "sumNet": gross, "sumTax": "0", "sumGross": gross, "paidAmount": 0, "taxRule": map[string]any{"id": "11"}, "contactPerson": map[string]any{"id": "55"}}
	}
	cancel := inv("3", "10", "SR", "1000", "-100")
	cancel["origin"] = map[string]any{"id": "2", "objectName": "Invoice"}
	contact := func(id string, extra map[string]any) map[string]any {
		out := map[string]any{"id": id, "sevClient": client, "category": map[string]any{"id": "3"}, "name": nil}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	return &fake{methods: map[string]bool{}, next: 2000, ids: 900, data: map[string][]map[string]any{
		"Contact": {
			contact("10", map[string]any{"customerNumber": "1001", "name": "HMA  Bau GmbH", "vatNumber": "DE 1"}),
			contact("11", map[string]any{"customerNumber": "1001", "surename": "Max", "familyname": "Muster", "parent": ref("10")}),
			contact("12", map[string]any{"customerNumber": "1002", "surename": "Eva", "familyname": "Privat"}),
			contact("13", map[string]any{"name": "Lieferant AG", "category": map[string]any{"id": "2"}}),
			contact("14", map[string]any{"surename": "Nur", "familyname": ""}),
		},
		"ContactAddress":   {{"contact": ref("10"), "street": "Weg 1", "zip": "10115", "city": "Berlin", "country": map[string]any{"code": "de"}}},
		"CommunicationWay": {{"contact": ref("11"), "type": "EMAIL", "value": "muster@hma.example", "main": "0"}, {"contact": ref("12"), "type": "EMAIL", "value": "kaputt", "main": "1"}},
		// Gleiche ID wie eine Rechnung: die Nummernkreise in sevDesk sind getrennt.
		"Order": {
			{"id": "1", "sevClient": client, "orderNumber": "AN-1", "orderType": "AN", "status": "200", "contact": ref("11"), "orderDate": "2026-11-01T00:00:00+01:00", "header": "Angebot", "currency": "EUR", "sumNet": "475", "sumTax": "0", "sumGross": "475"},
			{"id": "2", "sevClient": client, "orderNumber": "AN-2", "orderType": "AN", "status": "100", "contact": ref("10"), "orderDate": "2026-11-02T00:00:00+01:00", "currency": "EUR", "sumNet": "1", "sumTax": "0", "sumGross": "1"},
			{"id": "3", "sevClient": client, "orderNumber": "AB-1", "orderType": "AB", "status": "500", "contact": ref("10"), "orderDate": "2026-11-02T00:00:00+01:00", "currency": "EUR", "sumNet": "1", "sumTax": "0", "sumGross": "1"},
		},
		"OrderPos": {{"id": "1", "order": ref("1"), "positionNumber": "0", "name": "Extra", "quantity": "1", "priceNet": "60", "taxRate": "0", "sumNet": "60", "optional": "1"}},
		"InvoicePos": {
			{"id": "1", "invoice": ref("1"), "positionNumber": "1", "name": "Zweite", "text": "A<br>B &amp; C", "quantity": "2.5", "priceNet": "40.005", "taxRate": "19", "sumNet": "100.01", "unity": map[string]any{"name": "Std"}},
			{"id": "2", "invoice": ref("1"), "positionNumber": "0", "name": "Erste", "quantity": "1", "priceNet": "199.99", "taxRate": 0, "sumNet": "199.99"},
		},
		"Invoice": {
			inv("1", "10", "RE", "200", "300"), inv("2", "11", "RE", "1000", "100"), cancel, inv("4", "12", "RE", "100", "50.5"),
			inv("5", "12", "RE", "1000", "10"), inv("6", "10", "MA", "200", "300"), inv("7", "14", "RE", "200", "1"), inv("8", "10", "RE", "999", "1"),
		},
	}}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.methods[r.Method] = true
	if r.Header.Get("Authorization") != token {
		w.WriteHeader(401)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[2] == "getPdf" {
		if r.URL.Query().Get("preventSendBy") != "true" {
			w.WriteHeader(500)
			return
		}
		f.pdfs++
		if f.onPDF != nil {
			f.onPDF()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{"content": base64.StdEncoding.EncodeToString([]byte("%PDF-1.5 " + parts[1]))}})
		return
	}
	if r.URL.Path == "/Contact/Factory/getNextCustomerNumber" {
		f.next++
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": strconv.Itoa(f.next)})
		return
	}
	if parts[0] == "StaticCountry" {
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": []map[string]any{{"id": "1", "code": r.URL.Query().Get("code")}}})
		return
	}
	if r.Method == http.MethodPut {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.puts = append(f.puts, r.URL.Path)
		if len(in) != 1 || f.reject {
			w.WriteHeader(400)
			return
		}
		for _, o := range f.data["Order"] {
			if o["id"] == parts[1] {
				o["status"] = fmt.Sprint(in["status"])
			}
		}
		if f.lost {
			f.lost = false
			w.WriteHeader(502)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{}})
		return
	}
	if parts[0] == "Unity" {
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": []map[string]any{{"id": "9", "name": "Std"}}})
		return
	}
	if r.Method == http.MethodPost && parts[0] == "Invoice" {
		if f.reject {
			w.WriteHeader(400)
			return
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.ids++
		f.drafts = append(f.drafts, in)
		created := map[string]any{"id": strconv.Itoa(f.ids), "sevClient": map[string]any{"id": "77"}, "invoiceNumber": "", "invoiceType": "RE", "status": "100", "contact": ref("10"),
			"invoiceDate": "2026-11-24T00:00:00+01:00", "currency": "EUR", "sumNet": "1", "sumTax": "0", "sumGross": "1", "paidAmount": 0}
		if parts[2] == "createInvoiceFromOrder" {
			created["origin"] = map[string]any{"id": in["order"].(map[string]any)["id"], "objectName": "Order"}
		} else {
			created["customerInternalNote"] = in["invoice"].(map[string]any)["customerInternalNote"]
		}
		f.data["Invoice"] = append(f.data["Invoice"], created)
		if f.lost {
			f.lost = false
			w.WriteHeader(502)
			return
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": map[string]any{}})
		return
	}
	if r.Method == http.MethodPost {
		if f.reject {
			w.WriteHeader(400)
			return
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.ids++
		in["id"], in["sevClient"] = strconv.Itoa(f.ids), map[string]any{"id": "77"}
		if parts[0] == "ContactAddress" {
			in["country"] = map[string]any{"code": "de"}
		}
		f.data[parts[0]] = append(f.data[parts[0]], in)
		if f.lost {
			// Geschrieben, aber die Antwort geht verloren.
			f.lost = false
			w.WriteHeader(502)
			return
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": in})
		return
	}
	list := f.data[parts[0]]
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if parts[0] == "Part" {
		limit = min(limit, 2)
		if f.partPageFails && offset > 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	end := min(offset+limit, len(list))
	_ = json.NewEncoder(w).Encode(map[string]any{"total": len(list), "objects": list[min(offset, end):end]})
}

type syncEnv struct {
	env
	fake *fake
	sync *syncer.Syncer
}

func setupSync(t *testing.T) syncEnv {
	e := syncEnv{env: setup(t), fake: newFake()}
	srv := httptest.NewServer(e.fake)
	t.Cleanup(srv.Close)
	e.sync = &syncer.Syncer{Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Client: func(token string) *sevdesk.Client { return sevdesk.New(srv.URL, token).WithRetry(time.Millisecond) }}
	return e
}

func (e syncEnv) connect(token string) {
	e.t.Helper()
	status, body := e.do("PUT", "/v1/integrations/sevdesk", userA, tenantA, `{"token":"`+token+`","confirm":"Benouarets DigITal"}`)
	e.expect(200, status, body)
}

// run macht die Verbindung fällig und führt genau einen Sync aus.
func (e syncEnv) run() map[string]any {
	e.t.Helper()
	status, body := e.do("POST", "/v1/integrations/sevdesk/sync", userA, tenantA, "")
	e.expect(200, status, body)
	worked, err := e.sync.Once(context.Background())
	if err != nil || !worked {
		e.t.Fatalf("worked = %v, err = %v", worked, err)
	}
	return e.state()
}

func (e syncEnv) state() map[string]any {
	e.t.Helper()
	status, body := e.do("GET", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(200, status, body)
	status, runs := e.do("GET", "/v1/integrations/sevdesk/runs", userA, tenantA, "")
	e.expect(200, status, runs)
	body["runs"] = runs["items"]
	return body
}

func lastStats(state map[string]any) map[string]any {
	return state["runs"].([]any)[0].(map[string]any)["stats"].(map[string]any)
}

func (e syncEnv) invoices() map[string]map[string]any {
	e.t.Helper()
	status, body := e.do("GET", "/v1/invoices", userA, tenantA, "")
	e.expect(200, status, body)
	out := map[string]map[string]any{}
	for _, i := range body["items"].([]any) {
		i := i.(map[string]any)
		out[i["number"].(string)] = i
	}
	return out
}

func TestSync(t *testing.T) {
	e := setupSync(t)
	status, hma := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"hma bau gmbh","street":"Eigene Straße 9"}`)
	e.expect(201, status, hma)
	e.connect(token)
	if n := e.count(`SELECT count(*) FROM integrations WHERE position('` + token + `'::bytea IN secret) > 0`); n != 0 {
		t.Fatal("token stored in plain text")
	}
	state := e.run()
	if state["error"] != nil || state["running"] != false {
		t.Fatalf("state: %v", state)
	}
	want := map[string]float64{"customers": 2, "contacts": 1, "numbers": 2, "quotes": 2, "new": 5, "documents": 5, "skipped": 3}
	for k, v := range want {
		if got := lastStats(state)[k]; got != v {
			t.Errorf("%s = %v, want %v", k, got, v)
		}
	}
	// Die vorherigen Daten sind gelöscht, nur sevDesk bleibt.
	status, body := e.do("GET", "/v1/customers/"+hma["id"].(string), userA, tenantA, "")
	e.expect(404, status, body)
	_, found := e.do("GET", "/v1/customers?search=HMA", userA, tenantA, "")
	hma = found["items"].([]any)[0].(map[string]any)
	if hma["street"] != "Weg 1" || hma["vatId"] != "DE1" || hma["managed"] != true {
		t.Fatalf("customer: %v", hma)
	}
	list := e.invoices()
	for number, wantStatus := range map[string]string{"RE-1": "open", "RE-2": "cancelled", "RE-3": "paid", "RE-4": "draft", "RE-5": "paid"} {
		if list[number]["status"] != wantStatus {
			t.Errorf("%s: %v, want %s", number, list[number]["status"], wantStatus)
		}
	}
	if len(list) != 5 || list["RE-2"]["customerId"] != hma["id"] || list["RE-3"]["grossCents"] != float64(-10000) || list["RE-4"]["hasDocument"] != false || list["RE-1"]["dueDate"] != "2026-11-15" {
		t.Fatalf("invoices: %v", list)
	}
	first, second := list["RE-1"]["items"].([]any)[0].(map[string]any), list["RE-1"]["items"].([]any)[1].(map[string]any)
	if first["name"] != "Erste" || second["text"] != "A\nB & C" || second["quantityMilli"] != float64(2500) || second["priceCents"] != float64(4001) || second["taxRate"] != float64(1900) || second["unit"] != "Std" {
		t.Fatalf("items: %v %v", first, second)
	}
	for m := range e.fake.methods {
		if m != "GET" {
			t.Fatalf("sevDesk was written to: %s", m)
		}
	}

	// Unveränderter zweiter Lauf.
	stats := lastStats(e.run())
	for _, k := range []string{"customers", "refreshed", "archived", "numbers", "contacts", "quotes", "new", "updated", "removed", "documents"} {
		if stats[k] != float64(0) {
			t.Errorf("second run %s = %v", k, stats[k])
		}
	}
	// Zahlung ohne neue Datei, Änderung am Beleg mit neuer Datei, gelöschter Entwurf.
	e.fake.data["Invoice"][0]["paidAmount"] = 100.5
	e.fake.data["Invoice"][4]["header"] = "Neu"
	e.fake.data["Invoice"] = append(e.fake.data["Invoice"][:3], e.fake.data["Invoice"][4:]...)
	stats = lastStats(e.run())
	if stats["updated"] != float64(2) || stats["removed"] != float64(1) || stats["documents"] != float64(1) {
		t.Fatalf("stats: %v", stats)
	}
	list = e.invoices()
	if list["RE-1"]["status"] != "partially_paid" || list["RE-1"]["paidCents"] != float64(10050) || list["RE-4"] != nil {
		t.Fatalf("invoices: %v", list)
	}
}

func TestSyncSchedule(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	if worked, _ := e.sync.Once(context.Background()); worked {
		t.Fatal("ran before it was due")
	}
	next, err := time.Parse(time.RFC3339, e.state()["nextRunAt"].(string))
	if d := time.Until(next); err != nil || d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("next run in %v, %v", d, err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE integrations SET next_run_at = now()`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	runs := 0
	for range 4 {
		wg.Go(func() {
			if worked, _ := e.sync.Once(context.Background()); worked {
				mu.Lock()
				runs++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if runs != 1 {
		t.Fatalf("%d workers ran", runs)
	}
}

func TestSyncFailures(t *testing.T) {
	e := setupSync(t)
	e.connect("wrong-token-wrong-token")
	state := e.run()
	if state["error"] == nil || state["nextRunAt"] != nil || strings.Contains(fmt.Sprint(state), "wrong-token") {
		t.Fatalf("state: %v", state)
	}
	e.connect(token)
	e.run()
	// Ausfall: Daten bleiben, nächster Versuch folgt.
	e.fake.status = 503
	if state = e.run(); state["error"] == nil || state["nextRunAt"] == nil || len(e.invoices()) != 5 {
		t.Fatalf("state: %v", state)
	}
	e.fake.status = 0
	// Unvollständige Liste darf nichts löschen.
	e.fake.data["Invoice"] = append(e.fake.data["Invoice"], e.fake.data["Invoice"][0])
	if state = e.run(); state["error"] == nil || len(e.invoices()) != 5 {
		t.Fatalf("state: %v", state)
	}
	e.fake.data["Invoice"] = e.fake.data["Invoice"][:8]
	// Ein anderes Konto wird nicht vermischt.
	for _, list := range e.fake.data {
		for _, o := range list {
			o["sevClient"] = map[string]any{"id": "88"}
		}
	}
	if state = e.run(); !strings.Contains(fmt.Sprint(state["error"]), "anderen sevDesk-Konto") {
		t.Fatalf("state: %v", state)
	}
}

func TestReconnectSupersedesRunningSync(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	once := sync.Once{}
	e.fake.onPDF = func() {
		once.Do(func() {
			status, body := e.do("DELETE", "/v1/integrations/sevdesk", userA, tenantA, "")
			e.expect(200, status, body)
		})
	}
	if _, err := e.sync.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	state := e.state()
	if state["connected"] != false || state["nextRunAt"] != nil || e.fake.pdfs != 1 {
		t.Fatalf("state: %v, pdfs = %d", state, e.fake.pdfs)
	}
}

func TestInvoiceAccess(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	list := e.invoices()
	p := portalEnv{e.env, list["RE-1"]["customerId"].(string)}
	contact := p.staff(200, "GET", "/contacts", "")["items"].([]any)[0].(map[string]any)
	p.accept(200, "muster", tenantA, p.staff(201, "POST", "/contacts/"+contact["id"].(string)+"/invitation", "")["token"].(string))

	// Angebote sieht jeder Ansprechpartner, ohne Entwürfe, Rechnungen einfache Mitarbeiter nicht.
	status, quotes := p.portal("GET", "/external-quotes", "muster", "")
	e.expect(200, status, quotes)
	items := quotes["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["number"] != "AN-1" || items[0].(map[string]any)["items"].([]any)[0].(map[string]any)["optional"] != true {
		t.Fatalf("quotes: %v", items)
	}
	// Über den Weg der Angebote ist keine Rechnung erreichbar.
	status, body := p.portal("GET", "/external-quotes/"+list["RE-1"]["id"].(string)+"/pdf", "muster", "")
	e.expect(404, status, body)
	status, body = e.do("GET", "/v1/external-quotes", userA, tenantA, "")
	e.expect(200, status, body)
	if body["total"] != float64(2) {
		t.Fatalf("staff quotes: %v", body)
	}
	status, body = p.portal("GET", "/invoices", "muster", "")
	e.expect(403, status, body)
	status, employeeRecords := p.portal("GET", "/records", "muster", "")
	e.expect(200, status, employeeRecords)
	employeeItems := employeeRecords["items"].([]any)
	if len(employeeItems) != 1 || employeeItems[0].(map[string]any)["kind"] != "quote" ||
		employeeItems[0].(map[string]any)["billing"].(map[string]any)["number"] != "AN-1" {
		t.Fatalf("unexpected records for employee: %v", employeeRecords)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET role = 'accounting' WHERE user_id IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	status, body = p.portal("GET", "/invoices", "muster", "")
	e.expect(200, status, body)
	status, financeRecords := p.portal("GET", "/records?kind=invoice", "muster", "")
	e.expect(200, status, financeRecords)
	if financeRecords["total"] != float64(3) {
		t.Fatalf("expected 3 invoices for accounting, got %v", financeRecords)
	}
	if n := len(body["items"].([]any)); n != 3 {
		t.Fatalf("%d invoices", n)
	}
	for number, want := range map[string]int{"RE-1": 200, "RE-4": 404, "RE-5": 404} {
		r := httptest.NewRequest("GET", "/v1/portal/invoices/"+list[number]["id"].(string)+"/pdf", nil)
		r.Header.Set("X-Dev-Subject", "muster")
		r.Header.Set("X-Manduo-Tenant", tenantA)
		r.Header.Set("X-Manduo-Customer", p.customer)
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if w.Code != want || (want == 200 && (w.Body.String() != "%PDF-1.5 1" || w.Header().Get("Content-Type") != "application/pdf")) {
			t.Errorf("%s: %d %s", number, w.Code, w.Body)
		}
	}
	status, body = e.do("GET", "/v1/invoices/"+list["RE-1"]["id"].(string)+"/pdf", userB, tenantB, "")
	e.expect(404, status, body)
	status, body = e.do("GET", "/v1/integrations/sevdesk", userB, tenantB, "")
	e.expect(200, status, body)
	if body["connected"] != false {
		t.Fatal("integration of another tenant is visible")
	}
	for role, want := range map[string]int{"support": 403, "accounting": 200} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = $1`, role); err != nil {
			t.Fatal(err)
		}
		status, body = e.do("GET", "/v1/invoices", userA, tenantA, "")
		e.expect(want, status, body)
		for _, m := range []string{"GET", "PUT", "DELETE"} {
			status, body = e.do(m, "/v1/integrations/sevdesk", userA, tenantA, `{"token":"`+token+`"}`)
			e.expect(403, status, body)
		}
	}
}

func (e syncEnv) customers() map[string]map[string]any {
	e.t.Helper()
	_, body := e.do("GET", "/v1/customers", userA, tenantA, "")
	out := map[string]map[string]any{}
	for _, c := range body["items"].([]any) {
		c := c.(map[string]any)
		out[c["displayName"].(string)] = c
	}
	return out
}

const hmaName = "HMA  Bau GmbH"

func TestCustomerNumbers(t *testing.T) {
	e := setupSync(t)
	status, body := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Eins","number":"5"}`)
	e.expect(201, status, body)
	status, body = e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Zwei","number":"5"}`)
	e.expect(422, status, body)
	e.connect(token)
	e.run()
	// Auch getauschte Nummern gelingen.
	e.fake.data["Contact"][0]["customerNumber"], e.fake.data["Contact"][2]["customerNumber"] = "1002", "1001"
	if s := lastStats(e.run()); s["numbers"] != float64(2) {
		t.Fatalf("stats: %v", s)
	}
	list := e.customers()
	if list[hmaName]["number"] != "1002" || list["Eva Privat"]["number"] != "1001" {
		t.Fatalf("customers: %v", list)
	}
	// Doppelte Nummern in sevDesk verhindern den Abgleich nicht.
	e.fake.data["Contact"][2]["customerNumber"] = "1002"
	if state := e.run(); state["error"] != nil || lastStats(state)["skipped"] == float64(0) {
		t.Fatalf("state: %v", state)
	}
}

func TestSetupRequiresConfirmation(t *testing.T) {
	e := setupSync(t)
	status, c := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, c)
	for _, confirm := range []string{"", "benouarets digital", "HMA Bau"} {
		status, body := e.do("PUT", "/v1/integrations/sevdesk", userA, tenantA, `{"token":"`+token+`","confirm":"`+confirm+`"}`)
		e.expect(422, status, body)
	}
	status, impact := e.do("GET", "/v1/integrations/sevdesk/impact", userA, tenantA, "")
	e.expect(200, status, impact)
	if impact["customers"] != float64(1) || impact["confirm"] != "Benouarets DigITal" {
		t.Fatalf("impact: %v", impact)
	}
	status, other := e.do("POST", "/v1/customers", userB, tenantB, org)
	e.expect(201, status, other)

	// Solange sevDesk nicht alles liefert, bleibt alles erhalten.
	e.connect("wrong-token-wrong-token")
	e.run()
	e.connect(token)
	e.fake.status = 503
	e.run()
	kept := func() {
		t.Helper()
		if n := e.count(`SELECT count(*) FROM customers WHERE id = '` + c["id"].(string) + `'`); n != 1 {
			t.Fatal("data was deleted")
		}
	}
	kept()
	// Scheitert der Import selbst, wird auch das Löschen zurückgerollt.
	e.fake.status = 0
	if _, err := e.owner.Exec(context.Background(), `ALTER TABLE invoices ADD CONSTRAINT broken CHECK (gross_cents = 1)`); err != nil {
		t.Fatal(err)
	}
	if state := e.run(); state["error"] == nil || state["wipePending"] != true {
		t.Fatalf("state: %v", state)
	}
	kept()
	if _, err := e.owner.Exec(context.Background(), `ALTER TABLE invoices DROP CONSTRAINT broken`); err != nil {
		t.Fatal(err)
	}
	if state := e.run(); state["error"] != nil || state["wipePending"] != false {
		t.Fatalf("state: %v", state)
	}
	status, body := e.do("GET", "/v1/customers/"+c["id"].(string), userA, tenantA, "")
	e.expect(404, status, body)
	// Andere Mandanten und das Protokoll bleiben.
	status, body = e.do("GET", "/v1/customers/"+other["id"].(string), userB, tenantB, "")
	e.expect(200, status, body)
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action IN ('customer.created', 'integration.data_wiped')`); n < 3 {
		t.Fatalf("audit events = %d", n)
	}
	// Ein Tokenwechsel löscht nichts und braucht keine Bestätigung.
	before := len(e.customers())
	status, body = e.do("PUT", "/v1/integrations/sevdesk", userA, tenantA, `{"token":"`+token+`"}`)
	e.expect(200, status, body)
	if body["wipePending"] != false {
		t.Fatal("token change would wipe")
	}
	e.run()
	if len(e.customers()) != before {
		t.Fatal("token change wiped data")
	}
	// Ohne Bestätigung verweigert auch die Datenbank das Löschen.
	if _, err := e.app.Exec(context.Background(), `SELECT wipe_tenant()`); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("wipe: %v", err)
	}
}

func TestWipeRemovesEverything(t *testing.T) {
	s := setupSales(t)
	id := s.quote(30000, "")
	s.as(200, "otto", id, "approval", choice)
	s.as(200, "muster", id, "decision", approve)
	s.as(200, "otto", id, "accept", choice)
	orders := s.portalEnv.as(200, "GET", "/orders", "")["items"].([]any)
	orderID := orders[0].(map[string]any)["id"].(string)
	project := s.portalEnv.as(200, "POST", "/orders/"+orderID+"/project", "")
	status, body := s.do("POST", "/v1/projects/"+project["id"].(string)+"/timer", userA, tenantA, `{}`)
	s.expect(201, status, body)
	e := syncEnv{env: s.env, fake: newFake()}
	srv := httptest.NewServer(e.fake)
	t.Cleanup(srv.Close)
	e.sync = &syncer.Syncer{Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Client: func(token string) *sevdesk.Client { return sevdesk.New(srv.URL, token) }}
	e.connect(token)
	if state := e.run(); state["error"] != nil {
		t.Fatalf("state: %v", state)
	}
	for _, table := range []string{"quotes", "quote_revisions", "approvals", "approval_rules", "orders", "projects", "time_entries", "invitations"} {
		if n := e.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s: %d left", table, n)
		}
	}
	status, body = s.portal("GET", "/me", "muster", "")
	e.expect(403, status, body)
}

func TestCreatePushesToSevDesk(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	status, c := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Neu GmbH","email":"info@neu.example","street":"Weg 2","city":"Köln","vatId":"DE2"}`)
	e.expect(201, status, c)
	if c["transfer"] != "pending" || c["managed"] != true {
		t.Fatalf("customer: %v", c)
	}
	path := "/v1/customers/" + c["id"].(string)
	status, k := e.do("POST", path+"/contacts", userA, tenantA, `{"firstName":"Ina","lastName":"Neu","email":"ina@neu.example"}`)
	e.expect(201, status, k)
	// Ohne weiteres Zutun fällig, obwohl der 15-Minuten-Takt noch nicht ansteht. Die erste Antwort geht verloren.
	e.fake.lost = true
	once := func() {
		t.Helper()
		if worked, err := e.sync.Once(context.Background()); err != nil || !worked {
			t.Fatalf("worked = %v, err = %v", worked, err)
		}
	}
	once()
	if s := e.state(); s["failed"] != float64(2) || s["error"] != nil {
		t.Fatalf("state: %v", s)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE outbox SET next_attempt_at = now()`); err != nil {
		t.Fatal(err)
	}
	once()
	if s := e.state(); s["failed"] != float64(0) || s["pending"] != float64(0) {
		t.Fatalf("state: %v", s)
	}
	var found []map[string]any
	for _, o := range e.fake.data["Contact"] {
		if o["name"] == "Neu GmbH" || o["surename"] == "Ina" {
			found = append(found, o)
		}
	}
	if len(found) != 2 || found[1]["parent"].(map[string]any)["id"] != found[0]["id"] || found[0]["customerNumber"] != "2001" || found[1]["customerNumber"] != "2001" {
		t.Fatalf("sevDesk: %v", found)
	}
	if n := len(e.fake.data["ContactAddress"]); n != 2 {
		t.Fatalf("%d addresses", n)
	}
	_, c = e.do("GET", path, userA, tenantA, "")
	if c["transfer"] != "none" || c["number"] != "2001" || c["street"] != "Weg 2" || c["email"] != "info@neu.example" {
		t.Fatalf("customer: %v", c)
	}
	before := len(e.customers())
	e.run()
	if len(e.customers()) != before || len(e.fake.data["Contact"]) != 7 {
		t.Fatal("duplicate after sync")
	}
	// Stammdaten sind gesperrt, die Portalrolle nicht.
	status, body := e.do("PUT", path, userA, tenantA, `{"kind":"organization","name":"Anders"}`, "If-Match", etag(int(c["version"].(float64))))
	e.expect(409, status, body)
	_, contacts := e.do("GET", path+"/contacts", userA, tenantA, "")
	k = contacts["items"].([]any)[0].(map[string]any)
	update := func(want int, last string) {
		status, body := e.do("PUT", path+"/contacts/"+k["id"].(string), userA, tenantA, `{"firstName":"Ina","lastName":"`+last+`","email":"ina@neu.example","role":"admin"}`, "If-Match", etag(int(k["version"].(float64))))
		e.expect(want, status, body)
	}
	update(409, "Anders")
	update(200, "Neu")

	// Auch Kunden-Admins legen Mitarbeiter an, die nach sevDesk gehen.
	p := portalEnv{e.env, c["id"].(string)}
	p.accept(200, "ina", tenantA, p.staff(201, "POST", "/contacts/"+k["id"].(string)+"/invitation", "")["token"].(string))
	status, body = p.portal("POST", "/contacts", "ina", `{"firstName":"Udo","lastName":"Neu"}`)
	e.expect(201, status, body)
	once()
	if n := len(e.fake.data["Contact"]); n != 8 {
		t.Fatalf("%d contacts", n)
	}
	// Änderungen und Löschungen in sevDesk kommen zurück; Rolle und Zugang bleiben.
	found[1]["familyname"] = "Geändert"
	e.run()
	_, contacts = e.do("GET", path+"/contacts?limit=1", userA, tenantA, "")
	if k = contacts["items"].([]any)[0].(map[string]any); k["lastName"] != "Geändert" || k["role"] != "admin" || k["status"] != "active" {
		t.Fatalf("contact: %v", k)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE external_contacts SET created_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	e.fake.data["Contact"] = e.fake.data["Contact"][:5]
	if s := lastStats(e.run()); s["archived"] != float64(1) {
		t.Fatalf("stats: %v", s)
	}
	status, body = p.portal("GET", "/me", "ina", "")
	e.expect(403, status, body)
	// Nach dem Trennen führt wieder Manduo.
	status, body = e.do("DELETE", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(200, status, body)
	hma := e.customers()[hmaName]
	status, body = e.do("PUT", "/v1/customers/"+hma["id"].(string), userA, tenantA, `{"kind":"organization","name":"HMA"}`, "If-Match", etag(int(hma["version"].(float64))))
	e.expect(200, status, body)
}

func TestRejectedPushDoesNotBlockSync(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	e.fake.reject = true
	status, c := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Ida","lastName":"Neu"}`)
	e.expect(201, status, c)
	e.fake.data["Invoice"][0]["paidAmount"] = 1
	state := e.run()
	if state["error"] != nil || state["failed"] != float64(1) || lastStats(state)["updated"] != float64(1) {
		t.Fatalf("state: %v", state)
	}
	if e.customers()["Ida Neu"]["transfer"] != "failed" {
		t.Fatal("failure is not shown")
	}
	// Kein Dauerlauf: der nächste Versuch wartet.
	if worked, _ := e.sync.Once(context.Background()); worked {
		t.Fatal("retried immediately")
	}
}

// Verbindung ohne Löschen, wie bei Daten aus der Zeit vor der Einrichtung.
func TestOnlyManagedContentIsVisible(t *testing.T) {
	s := setupSales(t)
	accepted := s.project("hourly")
	open := s.quote(100, "")
	status, r := s.portal("POST", "/requests", "otto", `{"title":"Alt"}`)
	s.expect(201, status, r)
	e := syncEnv{env: s.env, fake: newFake()}
	srv := httptest.NewServer(e.fake)
	t.Cleanup(srv.Close)
	e.sync = &syncer.Syncer{Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Client: func(token string) *sevdesk.Client { return sevdesk.New(srv.URL, token) }}
	e.connect(token)
	if _, err := e.owner.Exec(context.Background(), `UPDATE integrations SET wipe_pending = false`); err != nil {
		t.Fatal(err)
	}
	if state := e.run(); state["error"] != nil {
		t.Fatalf("state: %v", state)
	}
	if n := e.count(`SELECT count(*) FROM customers WHERE source = 'manduo'`); n != 1 {
		t.Fatalf("%d old customers", n)
	}
	for path, want := range map[string]float64{"customers": 2, "requests": 0, "quotes": 0, "orders": 0, "projects": 0, "external-quotes": 2} {
		status, body := e.do("GET", "/v1/"+path, userA, tenantA, "")
		e.expect(200, status, body)
		if body["total"] != want {
			t.Errorf("%s: %v, want %v", path, body["total"], want)
		}
	}
	for _, path := range []string{"customers/" + s.customer, "quotes/" + open, "projects/" + accepted} {
		status, body := e.do("GET", "/v1/"+path, userA, tenantA, "")
		e.expect(404, status, body)
	}
	s.post(404, open, "withdraw")
	status, body := s.portal("GET", "/me", "otto", "")
	e.expect(403, status, body)
	hma := e.customers()[hmaName]["id"].(string)
	status, body = e.do("POST", "/v1/quotes", userA, tenantA, quoteBody(hma, 100, ""))
	e.expect(409, status, body)
	status, body = e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+s.customer+`","title":"x","billing":"fixed"}`)
	e.expect(422, status, body)
	_, stats := e.do("GET", "/v1/stats", userA, tenantA, "")
	if stats["organizations"] != float64(1) || stats["contacts"] != float64(1) {
		t.Fatalf("stats: %v", stats)
	}

	// Projekt aus einem angenommenen Angebot, genau eines.
	_, quotes := e.do("GET", "/v1/external-quotes", userA, tenantA, "")
	var id string
	for _, q := range quotes["items"].([]any) {
		if q := q.(map[string]any); q["number"] == "AN-1" {
			id = q["id"].(string)
		}
	}
	create := func(want int) {
		t.Helper()
		status, body := e.do("POST", "/v1/external-quotes/"+id+"/project", userA, tenantA, `{"title":"Projekt","billing":"hourly"}`)
		e.expect(want, status, body)
	}
	create(409)
	e.fake.data["Order"][0]["status"] = "500"
	e.run()
	create(201)
	create(409)
	_, list := e.do("GET", "/v1/projects", userA, tenantA, "")
	if list["total"] != float64(1) {
		t.Fatalf("projects: %v", list)
	}

	// Nach dem Trennen ist alles wieder da.
	status, body = e.do("DELETE", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(200, status, body)
	status, body = s.portal("GET", "/me", "otto", "")
	e.expect(200, status, body)
	status, body = e.do("GET", "/v1/quotes/"+open, userA, tenantA, "")
	e.expect(200, status, body)
}

// setupExternal: HMA aus sevDesk mit Admin "muster", Mitarbeiter "otto" und Freigabe ab 250 € netto.
func setupExternal(t *testing.T) (syncEnv, portalEnv, string) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	p := portalEnv{e.env, e.customers()[hmaName]["id"].(string)}
	add := func(body, user string) {
		id := p.staff(201, "POST", "/contacts", body)["id"].(string)
		p.accept(200, user, tenantA, p.staff(201, "POST", "/contacts/"+id+"/invitation", "")["token"].(string))
	}
	add(`{"firstName":"Max","lastName":"Chef","email":"chef@hma.example","role":"admin"}`, "muster")
	add(`{"firstName":"Ole","lastName":"Otto","email":"otto@hma.example"}`, "otto")
	status, body := p.portal("PUT", "/approval-rule", "muster", `{"enabled":true,"thresholdCents":25000,"basis":"net","windowDays":0,"allowSelf":false}`, "If-Match", `"0"`)
	e.expect(200, status, body)
	// Überträgt die angelegten Kontakte, damit nur noch die Entscheidung aussteht.
	e.run()
	_, list := p.portal("GET", "/external-quotes", "otto", "")
	return e, p, "/external-quotes/" + list["items"].([]any)[0].(map[string]any)["id"].(string)
}

func (p portalEnv) revision(path string) string {
	p.t.Helper()
	status, o := p.portal("GET", path, "otto", "")
	p.expect(200, status, o)
	return o["revision"].(string)
}

func (p portalEnv) choose(want int, user, path, action, revision, extra string) map[string]any {
	p.t.Helper()
	status, out := p.portal("POST", path+"/"+action, user, `{"revision":"`+revision+`"`+extra+`}`)
	p.expect(want, status, out)
	return out
}

func (e syncEnv) once() {
	e.t.Helper()
	if worked, err := e.sync.Once(context.Background()); err != nil || !worked {
		e.t.Fatalf("worked = %v, err = %v", worked, err)
	}
}

func TestExternalApprovalAndAcceptance(t *testing.T) {
	e, p, path := setupExternal(t)
	rev := p.revision(path)
	if out := p.choose(409, "otto", path, "accept", rev, ""); out["code"] != "approval_required" {
		t.Fatalf("code: %v", out)
	}
	p.choose(409, "muster", path, "accept", rev, "")
	p.choose(200, "otto", path, "approval", rev, "")
	p.choose(403, "otto", path, "decision", rev, `,"approve":true`)
	p.choose(200, "muster", path, "decision", rev, `,"approve":true`)
	out := p.choose(200, "otto", path, "accept", rev, "")
	if out["status"] != "accepted" || out["transfer"] != "pending" {
		t.Fatalf("offer: %v", out)
	}
	p.choose(409, "otto", path, "accept", rev, "")
	p.choose(409, "otto", path, "decline", rev, "")
	if len(e.fake.puts) != 0 {
		t.Fatal("written before the worker ran")
	}
	// Antwort geht verloren: der nächste Versuch erkennt den gesetzten Status und schreibt nicht erneut.
	e.fake.lost = true
	e.once()
	if s := e.state(); s["failed"] != float64(1) {
		t.Fatalf("state: %v", s)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE external_decisions SET next_attempt_at = now()`); err != nil {
		t.Fatal(err)
	}
	e.once()
	status, offer := p.portal("GET", path, "otto", "")
	e.expect(200, status, offer)
	if offer["status"] != "accepted" || offer["transfer"] != "transferred" || offer["approvedBy"] != "Max Chef" || offer["decidedBy"] != "Ole Otto" || len(e.fake.puts) != 1 || e.fake.data["Order"][0]["status"] != "500" {
		t.Fatalf("offer: %v, puts: %v", offer, e.fake.puts)
	}
}

func TestExternalAcceptanceChecksContent(t *testing.T) {
	e, p, path := setupExternal(t)
	rev := p.revision(path)
	p.choose(200, "otto", path, "approval", rev, "")
	p.choose(200, "muster", path, "decision", rev, `,"approve":true`)
	p.choose(200, "otto", path, "accept", rev, "")
	// In sevDesk ändert sich eine Position, bevor die Annahme ankommt.
	e.fake.data["OrderPos"][0]["priceNet"] = "61"
	e.once()
	if len(e.fake.puts) != 0 {
		t.Fatal("changed quote was accepted in sevDesk")
	}
	status, offer := p.portal("GET", path, "otto", "")
	e.expect(200, status, offer)
	if offer["status"] != "open" || offer["state"] != "none" || offer["canAccept"] != false || offer["transferError"] != nil {
		t.Fatalf("offer: %v", offer)
	}
	// Alte Version und alte Freigabe zählen nicht mehr.
	if out := p.choose(409, "otto", path, "accept", rev, ""); out["code"] != "quote_changed" {
		t.Fatalf("code: %v", out)
	}
	if out := p.choose(409, "otto", path, "accept", p.revision(path), ""); out["code"] != "approval_required" {
		t.Fatalf("code: %v", out)
	}
}

func TestExternalDeclineAndConflict(t *testing.T) {
	e, p, path := setupExternal(t)
	rev := p.revision(path)
	p.choose(200, "otto", path, "decline", rev, "")
	// Gleichzeitig in sevDesk angenommen: dort bleibt es dabei.
	e.fake.data["Order"][0]["status"] = "500"
	e.once()
	if len(e.fake.puts) != 0 || e.fake.data["Order"][0]["status"] != "500" {
		t.Fatalf("puts: %v", e.fake.puts)
	}
	status, offer := e.do("GET", "/v1"+path, userA, tenantA, "")
	e.expect(200, status, offer)
	if offer["status"] != "accepted" || offer["transfer"] != "rejected" || offer["transferError"] == nil {
		t.Fatalf("offer: %v", offer)
	}
}

func TestExternalDecline(t *testing.T) {
	e, p, path := setupExternal(t)
	p.choose(200, "otto", path, "decline", p.revision(path), "")
	e.once()
	if e.fake.data["Order"][0]["status"] != "300" {
		t.Fatalf("status: %v", e.fake.data["Order"][0]["status"])
	}
}

func TestExternalAccess(t *testing.T) {
	e, p, path := setupExternal(t)
	rev := p.revision(path)
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET role = 'readonly' WHERE last_name = 'Otto'`); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"accept", "decline", "approval", "decision"} {
		p.choose(403, "otto", path, action, rev, "")
	}
	// Anderer Kunde und fremder Mandant.
	other := portalEnv{e.env, e.customers()["Eva Privat"]["id"].(string)}
	contact := other.staff(200, "GET", "/contacts", "")["items"].([]any)[0].(map[string]any)
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET email = 'eva@example.com' WHERE id = '`+contact["id"].(string)+`'`); err != nil {
		t.Fatal(err)
	}
	other.accept(200, "eva", tenantA, other.staff(201, "POST", "/contacts/"+contact["id"].(string)+"/invitation", "")["token"].(string))
	status, body := other.portal("GET", path, "eva", "")
	e.expect(404, status, body)
	other.choose(404, "eva", path, "accept", rev, "")
	status, body = e.do("GET", "/v1"+path, userB, tenantB, "")
	e.expect(404, status, body)
	// Gleichzeitige Annahmen bleiben eindeutig.
	if _, err := e.owner.Exec(context.Background(), `UPDATE approval_rules SET enabled = false`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { p.portal("POST", path+"/accept", "muster", `{"revision":"`+rev+`"}`) })
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM external_decisions`); n != 1 {
		t.Fatalf("%d decisions", n)
	}
	// Trennen vor der Übertragung: die Annahme verfällt sichtbar.
	status, body = e.do("DELETE", "/v1/integrations/sevdesk", userA, tenantA, "")
	e.expect(200, status, body)
	if n := e.count(`SELECT count(*) FROM external_decisions WHERE transfer = 'rejected'`); n != 1 {
		t.Fatal("decision is still pending")
	}
}

func TestExternalSplitting(t *testing.T) {
	e, p, _ := setupExternal(t)
	second := map[string]any{}
	for k, v := range e.fake.data["Order"][0] {
		second[k] = v
	}
	second["id"], second["orderNumber"] = "9", "AN-9"
	e.fake.data["Order"][0]["sumNet"], second["sumNet"] = "150", "150"
	e.fake.data["Order"] = append(e.fake.data["Order"], second)
	e.run()
	status, body := p.portal("PUT", "/approval-rule", "muster", `{"enabled":true,"thresholdCents":25000,"basis":"net","windowDays":30,"allowSelf":false}`, "If-Match", `"1"`)
	e.expect(200, status, body)
	_, list := p.portal("GET", "/external-quotes", "otto", "")
	var wg sync.WaitGroup
	for _, q := range list["items"].([]any) {
		path := "/external-quotes/" + q.(map[string]any)["id"].(string)
		rev := p.revision(path)
		wg.Go(func() { p.portal("POST", path+"/accept", "otto", `{"revision":"`+rev+`"}`) })
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM external_decisions`); n != 1 {
		t.Fatalf("%d decisions", n)
	}
}

func TestLinkProjectToQuote(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	hma, eva := e.customers()[hmaName]["id"].(string), e.customers()["Eva Privat"]["id"].(string)
	_, quotes := e.do("GET", "/v1/external-quotes", userA, tenantA, "")
	quote := quotes["items"].([]any)[1].(map[string]any)["id"].(string)
	create := func(want int, customer, link string) map[string]any {
		t.Helper()
		status, out := e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+customer+`","title":"P","billing":"fixed"`+link+`}`)
		e.expect(want, status, out)
		return out
	}
	create(422, eva, `,"externalQuoteId":"`+quote+`"`)
	first := create(201, hma, "")
	update := func(want int, id, link string) map[string]any {
		t.Helper()
		status, out := e.do("PUT", "/v1/projects/"+id, userA, tenantA, `{"title":"Neu","externalQuoteId":`+link+`}`)
		e.expect(want, status, out)
		return out
	}
	if out := update(200, first["id"].(string), `"`+quote+`"`); out["externalQuote"] == nil || out["title"] != "Neu" || out["billing"] != "fixed" {
		t.Fatalf("project: %v", out)
	}
	create(409, hma, `,"externalQuoteId":"`+quote+`"`)
	second := create(201, hma, "")
	update(409, second["id"].(string), `"`+quote+`"`)
	if out := update(200, first["id"].(string), "null"); out["externalQuote"] != nil {
		t.Fatalf("project: %v", out)
	}
	update(200, second["id"].(string), `"`+quote+`"`)
	// Rechnungen sind keine Angebote.
	update(422, first["id"].(string), `"`+e.invoices()["RE-1"]["id"].(string)+`"`)
	status, out := e.do("PUT", "/v1/projects/"+first["id"].(string), userB, tenantB, `{"title":"x"}`)
	e.expect(404, status, out)
}

func (e syncEnv) call(want int, method, path, body string) map[string]any {
	e.t.Helper()
	status, out := e.do(method, "/v1"+path, userA, tenantA, body)
	e.expect(want, status, out)
	return out
}

func (e syncEnv) managedProject(billing string) string {
	e.t.Helper()
	return e.call(201, "POST", "/projects", `{"customerId":"`+e.customers()[hmaName]["id"].(string)+`","title":"Projekt","billing":"`+billing+`"}`)["id"].(string)
}

func (e syncEnv) track(project, end string) {
	e.t.Helper()
	e.call(201, "POST", "/projects/"+project+"/times", `{"startedAt":"2026-11-02T10:00:00+01:00","endedAt":"2026-11-02T`+end+`+01:00","description":"Analyse"}`)
}

func TestRateHierarchy(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	p := e.managedProject("hourly")
	customer := "/customers/" + e.customers()[hmaName]["id"].(string)
	check := func(cents any, source string) {
		t.Helper()
		r := e.call(200, "GET", "/projects/"+p+"/billing", "")["rate"].(map[string]any)
		if r["effective"] != cents || r["source"] != source {
			t.Fatalf("rate: %v, want %v from %s", r, cents, source)
		}
	}
	check(nil, "none")
	e.call(200, "PUT", "/rate", `{"cents":8000}`)
	check(float64(8000), "tenant")
	e.call(200, "PUT", customer+"/rate", `{"cents":7000}`)
	check(float64(7000), "customer")
	e.call(200, "PUT", "/projects/"+p+"/rate", `{"cents":9000}`)
	check(float64(9000), "project")
	// Null Euro ist ein Satz, kein Satz erbt.
	e.call(200, "PUT", "/projects/"+p+"/rate", `{"cents":0}`)
	check(float64(0), "project")
	e.call(200, "PUT", "/projects/"+p+"/rate", `{"cents":null}`)
	check(float64(7000), "customer")
	e.call(200, "PUT", customer+"/rate", `{"cents":null}`)
	check(float64(8000), "tenant")
	e.call(422, "PUT", "/rate", `{"cents":-1}`)
	// Auch für Festpreisprojekte kann ein Stundensatz (für Zusatzleistungen) hinterlegt werden.
	e.call(200, "PUT", "/projects/"+e.managedProject("fixed")+"/rate", `{"cents":9500}`)
	// Andere Mandanten und Rollen.
	status, body := e.do("GET", "/v1/rate", userB, tenantB, "")
	e.expect(200, status, body)
	if body["effective"] != nil {
		t.Fatal("rate of another tenant")
	}
	status, body = e.do("PUT", "/v1"+customer+"/rate", userB, tenantB, `{"cents":1}`)
	e.expect(404, status, body)
	for role, want := range map[string][3]int{"support": {403, 403, 403}, "accounting": {200, 403, 403}, "sales": {200, 403, 200}} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = $1`, role); err != nil {
			t.Fatal(err)
		}
		e.call(want[0], "GET", "/rate", "")
		e.call(want[1], "PUT", "/rate", `{"cents":8000}`)
		e.call(want[2], "PUT", customer+"/rate", `{"cents":null}`)
	}
}

func TestHourlyDraft(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	p := e.managedProject("hourly")
	path := "/projects/" + p
	reason := func(want string) map[string]any {
		t.Helper()
		b := e.call(200, "GET", path+"/billing", "")
		if b["reason"] != want {
			t.Fatalf("reason = %v, want %s", b["reason"], want)
		}
		return b
	}
	reason("rate")
	e.call(200, "PUT", "/rate", `{"cents":8000}`)
	reason("times")
	e.track(p, "10:04:00")
	e.track(p, "10:20:30")
	if b := reason(""); b["minutes"] != float64(45) || b["netCents"] != float64(6000) {
		t.Fatalf("billing: %v", b)
	}
	// Angezeigter und aktueller Stand müssen übereinstimmen.
	e.call(409, "POST", path+"/invoice-draft", `{"minutes":30,"netCents":4000}`)
	e.call(201, "POST", path+"/invoice-draft", `{"minutes":45,"netCents":6000}`)
	e.call(409, "POST", path+"/invoice-draft", `{"minutes":0,"netCents":0}`)
	if len(e.fake.drafts) != 0 {
		t.Fatal("written before the worker ran")
	}
	// Abgerechnete Zeiten sind gesperrt.
	entry := e.call(200, "GET", path+"/times", "")["items"].([]any)[0].(map[string]any)
	e.call(409, "DELETE", path+"/times/"+entry["id"].(string), "")
	// Verlorene Antwort: kein zweiter Entwurf.
	e.fake.lost = true
	e.once()
	if _, err := e.owner.Exec(context.Background(), `UPDATE invoice_drafts SET next_attempt_at = now()`); err != nil {
		t.Fatal(err)
	}
	e.once()
	b := reason("times")
	if d := b["drafts"].([]any)[0].(map[string]any); d["status"] != "created" || len(e.fake.drafts) != 1 {
		t.Fatalf("draft: %v, written %d", d, len(e.fake.drafts))
	}
	in := e.fake.drafts[0]
	inv, pos := in["invoice"].(map[string]any), in["invoicePosSave"].([]any)[0].(map[string]any)
	if inv["status"] != "100" || inv["taxRule"].(map[string]any)["id"] != "11" || inv["taxRate"] != float64(0) || pos["quantity"] != 0.75 || pos["price"] != float64(80) || pos["taxRate"] != float64(0) ||
		pos["text"] != "02.11.2026 Analyse: 0:15 Std.\n02.11.2026 Analyse: 0:30 Std." || strings.Contains(fmt.Sprint(in), "10:20") {
		t.Fatalf("invoice: %v", in)
	}
	// Ein neuer Satz gilt nur für neue Zeiten.
	e.call(200, "PUT", path+"/rate", `{"cents":10000}`)
	e.track(p, "11:00:00")
	if b := reason(""); b["netCents"] != float64(10000) {
		t.Fatalf("billing: %v", b)
	}
	// In sevDesk gelöscht: die Zeiten werden wieder frei.
	if _, err := e.owner.Exec(context.Background(), `UPDATE invoice_drafts SET transferred_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	e.fake.data["Invoice"] = e.fake.data["Invoice"][:8]
	e.run()
	if b := reason(""); b["minutes"] != float64(105) || b["drafts"].([]any)[0].(map[string]any)["status"] != "deleted" {
		t.Fatalf("billing: %v", b)
	}
}

func TestRejectedDraftReleasesTimes(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	p := e.managedProject("hourly")
	path := "/projects/" + p
	e.call(200, "PUT", "/rate", `{"cents":8000}`)
	e.track(p, "11:00:00")
	e.fake.reject = true
	e.call(201, "POST", path+"/invoice-draft", `{"minutes":60,"netCents":8000}`)
	e.once()
	b := e.call(200, "GET", path+"/billing", "")
	if d := b["drafts"].([]any)[0].(map[string]any); d["status"] != "rejected" || d["error"] == nil || b["minutes"] != float64(60) {
		t.Fatalf("billing: %v", b)
	}
	// Unbekannte Steuerregel: lieber kein Entwurf als ein falscher.
	e.fake.reject = false
	for _, i := range e.fake.data["Invoice"] {
		i["taxRule"] = map[string]any{"id": "3"}
	}
	e.call(201, "POST", path+"/invoice-draft", `{"minutes":60,"netCents":8000}`)
	e.once()
	b = e.call(200, "GET", path+"/billing", "")
	if b["drafts"].([]any)[0].(map[string]any)["status"] != "rejected" || len(e.fake.drafts) != 0 {
		t.Fatalf("billing: %v", b)
	}
	// Gleichzeitige Klicks ergeben einen Entwurf.
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { e.do("POST", "/v1"+path+"/invoice-draft", userA, tenantA, `{"minutes":60,"netCents":8000}`) })
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM invoice_drafts WHERE status = 'pending'`); n != 1 {
		t.Fatalf("%d pending", n)
	}
	// Trennen gibt die Zeiten frei; Rollen ohne Abrechnung dürfen nichts anlegen.
	e.call(200, "DELETE", "/integrations/sevdesk", "")
	if n := e.count(`SELECT count(*) FROM time_entries WHERE draft_id IS NOT NULL`); n != 0 {
		t.Fatalf("%d locked", n)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE memberships SET role = 'sales'`); err != nil {
		t.Fatal(err)
	}
	e.call(403, "POST", path+"/invoice-draft", `{"minutes":60,"netCents":8000}`)
}

func TestFixedDraft(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	p := e.managedProject("fixed")
	path := "/projects/" + p
	reason := func(want string) map[string]any {
		t.Helper()
		b := e.call(200, "GET", path+"/billing", "")
		if b["reason"] != want {
			t.Fatalf("reason = %v, want %s", b["reason"], want)
		}
		return b
	}
	reason("quote")
	var quote string
	for _, q := range e.call(200, "GET", "/external-quotes", "")["items"].([]any) {
		if q := q.(map[string]any); q["number"] == "AN-1" {
			quote = q["id"].(string)
		}
	}
	e.call(200, "PUT", path, `{"title":"Projekt","externalQuoteId":"`+quote+`"}`)
	reason("quote_status")
	e.fake.data["Order"][0]["status"] = "500"
	e.run()
	if b := reason(""); b["netCents"] != float64(47500) {
		t.Fatalf("billing: %v", b)
	}
	e.call(201, "POST", path+"/invoice-draft", `{"minutes":0,"netCents":47500}`)
	e.call(422, "PUT", path, `{"title":"Projekt","externalQuoteId":null}`)
	e.fake.lost = true
	e.once()
	if _, err := e.owner.Exec(context.Background(), `UPDATE invoice_drafts SET next_attempt_at = now()`); err != nil {
		t.Fatal(err)
	}
	e.once()
	reason("done")
	if len(e.fake.drafts) != 1 || e.fake.drafts[0]["partialType"] != "RE" || e.fake.drafts[0]["amount"] != float64(100) {
		t.Fatalf("drafts: %v", e.fake.drafts)
	}
}
