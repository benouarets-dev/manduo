package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// haEnv: Mandant mit Druckeinstellungen (s/w und Farbe), Guthaben und WebSocket-Server.
type haEnv struct {
	portalEnv
	t   *testing.T
	ctx context.Context
	url string
}

func setupPrintHA(t *testing.T) haEnv {
	t.Helper()
	p, _ := setupPortal(t)
	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "inkColorArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("FA", "Tinte Farbe", 10), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", "/customers/"+p.customer+"/print-credit/adjustments", `{"amountCents":10000,"note":"Start"}`)
	srv := httptest.NewServer(p.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return haEnv{portalEnv: p, t: t, ctx: ctx, url: "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/print-gateway/ws"}
}

func (e haEnv) job(options string) string {
	e.t.Helper()
	body := `{"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"` + options + `}`
	return e.put(201, "muster", "/print/jobs", body, "brief.pdf", testPDF(e.t, 2, "A4"))["id"].(string)
}

// pair legt ein Gateway an und liefert Kennung und Token.
func (e haEnv) pair(name string) (string, string) {
	e.t.Helper()
	pairing := e.as(201, "POST", "/print/gateways", fmt.Sprintf(`{"name":%q}`, name))
	_, paired := e.do("POST", "/v1/print-gateway/pair", "", "", fmt.Sprintf(`{"code":%q}`, pairing["code"]))
	return paired["gatewayId"].(string), paired["token"].(string)
}

type testGateway struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
}

func (e haEnv) connect(token string) *testGateway {
	e.t.Helper()
	conn, _, err := websocket.Dial(e.ctx, e.url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { conn.CloseNow() })
	return &testGateway{t: e.t, ctx: e.ctx, conn: conn}
}

func (g *testGateway) send(m map[string]any) {
	g.t.Helper()
	if err := wsjson.Write(g.ctx, g.conn, m); err != nil {
		g.t.Fatal(err)
	}
}

func (g *testGateway) read() map[string]any {
	g.t.Helper()
	var m map[string]any
	if err := wsjson.Read(g.ctx, g.conn, &m); err != nil {
		g.t.Fatal(err)
	}
	return m
}

// hello meldet sich an und liest das Welcome.
func (g *testGateway) hello(hello map[string]any) {
	g.t.Helper()
	g.send(map[string]any{"hello": hello})
	if m := g.read(); m["welcome"] == nil {
		g.t.Fatalf("expected welcome: %v", m)
	}
}

// assigned liest die nächste Zuweisung (jobId → printerId).
func (g *testGateway) assigned() (string, string) {
	g.t.Helper()
	m := g.read()
	a, ok := m["assignJob"].(map[string]any)
	if !ok {
		g.t.Fatalf("expected assignment: %v", m)
	}
	return a["jobId"].(string), a["printerId"].(string)
}

func testPrinter(id string, color, duplex bool) map[string]any {
	return map[string]any{"id": id, "name": "Drucker " + id, "color": color, "duplex": duplex, "state": "PRINTER_STATE_IDLE"}
}

func (e haEnv) jobStatus(id string) map[string]any {
	e.t.Helper()
	return e.as(200, "GET", "/print/jobs/"+id, "")
}

func (e haEnv) countPrinting() int {
	e.t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), `SELECT count(*) FROM print_jobs WHERE status = 'printing'`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestPrintGatewayParallelJobs(t *testing.T) {
	e := setupPrintHA(t)
	jobs := []string{e.job(""), e.job(""), e.job("")}
	_, token := e.pair("Büro")
	gw := e.connect(token)
	gw.hello(map[string]any{"maxParallelJobs": 2, "printers": []any{testPrinter("a", false, true), testPrinter("b", false, true)}})

	first, printerA := gw.assigned()
	second, printerB := gw.assigned()
	if printerA == printerB || first == second {
		t.Fatalf("parallel jobs must use different printers: %s/%s %s/%s", first, printerA, second, printerB)
	}
	if n := e.countPrinting(); n != 2 {
		t.Fatalf("two jobs printing in parallel, got %d", n)
	}
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": first, "state": "JOB_STATE_PRINTED"}})
	third, printer := gw.assigned()
	if third != jobs[2] || printer != printerA {
		t.Fatalf("third job goes to the freed printer: %s on %s", third, printer)
	}
	gw2 := e.as(200, "GET", "/print/gateways", "")["items"].([]any)[0].(map[string]any)
	if gw2["maxParallelJobs"] != float64(2) || gw2["activeJobs"] != float64(2) {
		t.Fatalf("gateway list: %v", gw2)
	}
}

func TestPrintGatewayLegacySingleJob(t *testing.T) {
	e := setupPrintHA(t)
	first := e.job("")
	e.job("")
	_, token := e.pair("Alt")
	gw := e.connect(token)
	gw.hello(map[string]any{"printers": []any{testPrinter("a", false, true), testPrinter("b", false, true)}})
	if job, _ := gw.assigned(); job != first {
		t.Fatalf("oldest job first: %s", job)
	}
	// Ein Heartbeat bringt keine zweite Zuweisung: ohne maxParallelJobs höchstens ein Auftrag.
	gw.send(map[string]any{"heartbeat": map[string]any{"printers": []any{testPrinter("a", false, true), testPrinter("b", false, true)}}})
	time.Sleep(300 * time.Millisecond)
	if n := e.countPrinting(); n != 1 {
		t.Fatalf("legacy gateway must print one job at a time, got %d", n)
	}
}

func TestPrintGatewayPrinterMatching(t *testing.T) {
	e := setupPrintHA(t)
	_, token := e.pair("Büro")
	// s/w-Standarddrucker ohne Duplex und ein Farbdrucker mit Duplex.
	gw := e.connect(token)
	gw.hello(map[string]any{"maxParallelJobs": 4, "printers": []any{testPrinter("sw", false, false), testPrinter("farbe", true, true)}})
	gwID := e.as(200, "GET", "/print/gateways", "")["items"].([]any)[0].(map[string]any)["id"].(string)
	e.as(204, "PUT", "/print/printers/default", fmt.Sprintf(`{"gatewayId":%q,"printerId":"sw"}`, gwID))

	color := e.job(`,"color":true`)
	gw.send(map[string]any{"heartbeat": map[string]any{"printers": []any{testPrinter("sw", false, false), testPrinter("farbe", true, true)}}})
	if job, printer := gw.assigned(); job != color || printer != "farbe" {
		t.Fatalf("color job must go to the free color printer at once: %s on %s", job, printer)
	}
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": color, "state": "JOB_STATE_PRINTED"}})

	duplex := e.job(`,"duplex":true`)
	gw.send(map[string]any{"heartbeat": map[string]any{"printers": []any{testPrinter("sw", false, false), testPrinter("farbe", true, true)}}})
	if job, printer := gw.assigned(); job != duplex || printer != "farbe" {
		t.Fatalf("duplex job must never go to a simplex printer: %s on %s", job, printer)
	}
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": duplex, "state": "JOB_STATE_PRINTED"}})

	// Nur noch der Einseitig-Drucker: Duplexauftrag wartet.
	gw.send(map[string]any{"heartbeat": map[string]any{"printers": []any{testPrinter("sw", false, false)}}})
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		if err := e.owner.QueryRow(context.Background(), `SELECT count(*) FROM print_printers`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("heartbeat not processed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	waiting := e.job(`,"duplex":true`)
	time.Sleep(300 * time.Millisecond)
	if j := e.jobStatus(waiting); j["status"] != "queued" {
		t.Fatalf("duplex job without duplex printer must wait: %v", j["status"])
	}
}

func TestPrintGatewayFailoverToOtherPrinter(t *testing.T) {
	e := setupPrintHA(t)
	job := e.job("")
	_, token := e.pair("Büro")
	gw := e.connect(token)
	printers := []any{testPrinter("a", false, true), testPrinter("b", false, true)}
	gw.hello(map[string]any{"maxParallelJobs": 1, "printers": printers})
	_, first := gw.assigned()
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": job, "state": "JOB_STATE_FAILED", "message": "Papierstau"}})
	again, second := gw.assigned()
	if again != job || second == first {
		t.Fatalf("retry must use the other printer: %s then %s", first, second)
	}
	// Auch dort gescheitert: kein unversuchter Drucker mehr, also wieder einer der beiden.
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": job, "state": "JOB_STATE_FAILED", "message": "Klappe offen"}})
	if again, _ := gw.assigned(); again != job {
		t.Fatalf("job must be retried when every printer failed once: %s", again)
	}
	attempts := e.jobStatus(job)["attempts"].([]any)
	if len(attempts) != 2 || attempts[0].(map[string]any)["result"] != "failed" || attempts[0].(map[string]any)["gateway"] != "Büro" {
		t.Fatalf("attempt history: %v", attempts)
	}
}

func TestPrintGatewayTwoGatewaysAndRebook(t *testing.T) {
	e := setupPrintHA(t)
	jobs := []string{e.job(""), e.job("")}
	id1, token1 := e.pair("Büro 1")
	_, token2 := e.pair("Büro 2")
	gw1, gw2 := e.connect(token1), e.connect(token2)
	gw1.hello(map[string]any{"maxParallelJobs": 2, "printers": []any{testPrinter("p", false, true)}})
	job1, _ := gw1.assigned()
	gw2.hello(map[string]any{"maxParallelJobs": 2, "printers": []any{testPrinter("p", false, true)}})
	job2, _ := gw2.assigned()
	if job1 == job2 || job1 != jobs[0] || job2 != jobs[1] {
		t.Fatalf("two gateways must get different jobs: %s %s", job1, job2)
	}
	gw2.send(map[string]any{"jobUpdate": map[string]any{"jobId": job2, "state": "JOB_STATE_PRINTED"}})

	// Gateway 1 ist seit 5 Minuten stumm: Auftrag geht zurück, Fehlversuche bleiben.
	if _, err := e.owner.Exec(context.Background(), `UPDATE print_gateways SET last_seen_at = now() - interval '6 minutes' WHERE id = $1`, id1); err != nil {
		t.Fatal(err)
	}
	worker := printing.Worker{Pool: e.app, Log: slog.New(slog.DiscardHandler)}
	if n, err := worker.RebookLostJobs(context.Background()); err != nil || n != 1 {
		t.Fatalf("rebook: %d %v", n, err)
	}
	if n, err := worker.RebookLostJobs(context.Background()); err != nil || n != 0 {
		t.Fatalf("rebook twice: %d %v", n, err)
	}
	var attempts int
	if err := e.owner.QueryRow(context.Background(), `SELECT attempts FROM print_jobs WHERE id = $1`, job1).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("rebook must not count as attempt: %d %v", attempts, err)
	}
	gw2.send(map[string]any{"heartbeat": map[string]any{"printers": []any{testPrinter("p", false, true)}}})
	if job, _ := gw2.assigned(); job != job1 {
		t.Fatalf("second gateway takes over: %s", job)
	}
	if history := e.jobStatus(job1)["attempts"].([]any); len(history) != 1 || history[0].(map[string]any)["result"] != "rebooked" {
		t.Fatalf("rebook history: %v", history)
	}

	// Das alte Gateway kommt zurück und nennt den Auftrag: CancelJob.
	gw1.conn.CloseNow()
	back := e.connect(token1)
	back.hello(map[string]any{"maxParallelJobs": 2, "activeJobIds": []any{job1}, "printers": []any{testPrinter("p", false, true)}})
	m := back.read()
	if c, ok := m["cancelJob"].(map[string]any); !ok || c["jobId"] != job1 {
		t.Fatalf("returning gateway must cancel the rebooked job: %v", m)
	}
	if j := e.jobStatus(job1); j["status"] != "printing" {
		t.Fatalf("job stays with the second gateway: %v", j["status"])
	}
}

func TestPrintGatewayReleaseHeldJob(t *testing.T) {
	e := setupPrintHA(t)
	job := e.job("")
	_, token := e.pair("Büro")
	gw := e.connect(token)
	gw.hello(map[string]any{"maxParallelJobs": 1, "printers": []any{testPrinter("a", false, true)}})
	gw.assigned()
	for i := range 3 {
		gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": job, "state": "JOB_STATE_FAILED", "message": "Papierstau"}})
		if i < 2 {
			gw.assigned()
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for e.jobStatus(job)["held"] != true {
		if time.Now().After(deadline) {
			t.Fatalf("job must be held: %v", e.jobStatus(job))
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.as(200, "POST", "/print/jobs/"+job+"/status", `{"status":"queued"}`)
	if again, _ := gw.assigned(); again != job {
		t.Fatalf("released job must be assigned again: %s", again)
	}
	var attempts int
	if err := e.owner.QueryRow(context.Background(), `SELECT attempts FROM print_jobs WHERE id = $1`, job).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("release resets attempts: %d %v", attempts, err)
	}
}

func TestPrintGatewayDashboardAccess(t *testing.T) {
	e := setupPrintHA(t)
	id, token := e.pair("Büro")
	gw := e.connect(token)
	gw.hello(map[string]any{"maxParallelJobs": 2, "capabilities": []any{"parallel_jobs", "dashboard_totp"}, "printers": []any{testPrinter("a", false, true)}})
	keys := func() []any {
		t.Helper()
		m := gw.read()
		access, ok := m["dashboardAccess"].(map[string]any)
		if !ok {
			t.Fatalf("expected dashboardAccess: %v", m)
		}
		list, _ := access["keys"].([]any)
		return list
	}
	if list := keys(); len(list) != 0 {
		t.Fatalf("no keys yet: %v", list)
	}

	created := e.as(201, "POST", "/print/gateways/"+id+"/dashboard-keys", `{"label":"Björn"}`)
	secret := created["secret"].(string)
	if len(secret) != 32 || !strings.HasPrefix(created["otpauthUrl"].(string), "otpauth://totp/Manduo:B%C3%BCro%20%28Bj%C3%B6rn%29?") &&
		!strings.HasPrefix(created["otpauthUrl"].(string), "otpauth://totp/Manduo:B%C3%BCro%20(Bj%C3%B6rn)?") {
		t.Fatalf("created key: %v", created)
	}
	list := keys()
	if len(list) != 1 || list[0].(map[string]any)["secret"] != secret || list[0].(map[string]any)["digits"] != float64(6) {
		t.Fatalf("gateway must receive the key: %v", list)
	}
	listed := e.as(200, "GET", "/print/gateways/"+id+"/dashboard-keys", "")["items"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["secret"] != nil || listed[0].(map[string]any)["createdBy"] == "" {
		t.Fatalf("list must not contain the secret: %v", listed)
	}
	var sealed []byte
	if err := e.owner.QueryRow(context.Background(), `SELECT secret_sealed FROM print_gateway_dashboard_keys`).Scan(&sealed); err != nil || strings.Contains(string(sealed), secret) {
		t.Fatalf("secret must be sealed: %v", err)
	}

	// Andere Mandanten und Rollen ohne Verwaltungsrecht sehen nichts.
	if st, _ := e.do("GET", "/v1/print/gateways/"+id+"/dashboard-keys", userB, tenantB, ""); st != http.StatusNotFound && st != http.StatusForbidden {
		t.Fatalf("foreign tenant: %d", st)
	}

	e.as(204, "DELETE", "/print/gateways/"+id+"/dashboard-keys/"+created["id"].(string), "")
	if list := keys(); len(list) != 0 {
		t.Fatalf("revoking must send an empty list: %v", list)
	}

	e.exec(`UPDATE memberships SET role = 'sales'`)
	if st, _ := e.do("POST", "/v1/print/gateways/"+id+"/dashboard-keys", userA, tenantA, `{}`); st != http.StatusForbidden {
		t.Fatalf("sales must not create keys: %d", st)
	}
}

func TestPrintGatewayDashboardAccessNeedsCapability(t *testing.T) {
	e := setupPrintHA(t)
	id, token := e.pair("Alt")
	gw := e.connect(token)
	gw.hello(map[string]any{"printers": []any{testPrinter("a", false, true)}})
	e.as(201, "POST", "/print/gateways/"+id+"/dashboard-keys", `{}`)
	job := e.job("")
	// Die nächste Nachricht ist die Zuweisung, nie dashboardAccess.
	if got, _ := gw.assigned(); got != job {
		t.Fatalf("unexpected assignment: %s", got)
	}
	if gws := e.as(200, "GET", "/print/gateways", "")["items"].([]any); gws[0].(map[string]any)["dashboardTotp"] != false {
		t.Fatalf("old gateway must report no TOTP support: %v", gws[0])
	}
}
