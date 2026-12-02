package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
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

func TestPrintGatewayPairAssignAndReport(t *testing.T) {
	p, _ := setupPortal(t)
	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", "/customers/"+p.customer+"/print-credit/adjustments", `{"amountCents":1000,"note":"Start"}`)
	job := p.put(201, "muster", "/print/jobs", `{"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"}`, "brief.pdf", testPDF(t, 3, "A4"))
	jobID := job["id"].(string)

	// Kopplung: Code nur einmal und nur gültig.
	pairing := p.as(201, "POST", "/print/gateways", `{"name":"Büro Gunzenhausen"}`)
	code := pairing["code"].(string)
	if len(code) != 9 || code[4] != '-' {
		t.Fatalf("pairing code: %v", pairing)
	}
	st, _ := p.do("POST", "/v1/print-gateway/pair", "", "", `{"code":"AAAA-AAAA"}`)
	if st != http.StatusUnauthorized {
		t.Fatalf("wrong code must fail, got %d", st)
	}
	st, paired := p.do("POST", "/v1/print-gateway/pair", "", "", fmt.Sprintf(`{"code":%q,"hostname":"pi-buero","version":"0.1.0"}`, strings.ToLower(code)))
	if st != http.StatusOK || !strings.HasPrefix(paired["token"].(string), "mpg_") {
		t.Fatalf("pair: %d %v", st, paired)
	}
	token := paired["token"].(string)
	if st, _ := p.do("POST", "/v1/print-gateway/pair", "", "", fmt.Sprintf(`{"code":%q}`, code)); st != http.StatusUnauthorized {
		t.Fatalf("code must be single use, got %d", st)
	}

	srv := httptest.NewServer(p.h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/print-gateway/ws"
	if _, resp, err := websocket.Dial(ctx, url, nil); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("socket without token must be rejected: %v", err)
	}
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	sendMsg := func(m map[string]any) {
		t.Helper()
		if err := wsjson.Write(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		var m map[string]any
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	printer := map[string]any{"id": "brother-1", "name": "Brother HL", "uri": "ipp://192.168.1.20/ipp/print", "duplex": true, "state": "PRINTER_STATE_IDLE", "supplies": map[string]any{"black": 64}}
	sendMsg(map[string]any{"hello": map[string]any{"version": "0.1.0", "hostname": "pi-buero", "printers": []any{printer}}})
	if m := read(); m["welcome"] == nil {
		t.Fatalf("expected welcome: %v", m)
	}
	assign := func() map[string]any {
		t.Helper()
		m := read()
		a, ok := m["assignJob"].(map[string]any)
		if !ok || a["jobId"] != jobID || a["printerId"] != "brother-1" {
			t.Fatalf("expected assignment: %v", m)
		}
		return a
	}
	a := assign()

	// Druckdatei mit Prüfsumme; Trennseite + 3 Seiten.
	fetch := func(auth string) *http.Response {
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+a["fileUrl"].(string), nil)
		req.Header.Set("Authorization", "Bearer "+auth)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := fetch(token)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	sum := sha256.Sum256(body)
	if resp.StatusCode != 200 || hex.EncodeToString(sum[:]) != a["sha256"] || a["pages"] != float64(4) || pdfPages(t, body) != 4 {
		t.Fatalf("file: %d pages=%v", resp.StatusCode, a["pages"])
	}
	if r := fetch(token + "x"); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong secret must fail, got %d", r.StatusCode)
	}

	// Während des Drucks: kein Storno im Portal, Status sichtbar.
	if st, _ := p.portal("POST", "/print/jobs/"+jobID+"/cancel", "muster", ""); st != 409 {
		t.Fatalf("cancel while printing must fail, got %d", st)
	}
	// Druckerfehler: zurück in die Warteschlange und erneut zugewiesen.
	sendMsg(map[string]any{"jobUpdate": map[string]any{"jobId": jobID, "state": "JOB_STATE_FAILED", "message": "Papierstau"}})
	a = assign()
	if j := p.as(200, "GET", "/print/jobs/"+jobID, ""); j["status"] != "printing" {
		t.Fatalf("reassigned job: %v", j)
	}
	sendMsg(map[string]any{"jobUpdate": map[string]any{"jobId": jobID, "state": "JOB_STATE_PRINTED"}})
	sendMsg(map[string]any{"heartbeat": map[string]any{"printers": []any{printer}}})
	deadline := time.Now().Add(5 * time.Second)
	for {
		j := p.as(200, "GET", "/print/jobs/"+jobID, "")
		if j["status"] == "printed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job not printed: %v", j)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Verwaltung sieht Gateway und Drucker, andere Mandanten nicht.
	list := p.as(200, "GET", "/print/gateways", "")["items"].([]any)
	gw := list[0].(map[string]any)
	if gw["online"] != true || gw["hostname"] != "pi-buero" || len(gw["printers"].([]any)) != 1 {
		t.Fatalf("gateway list: %v", gw)
	}
	p.as(204, "PUT", "/print/printers/default", fmt.Sprintf(`{"gatewayId":%q,"printerId":"brother-1"}`, gw["id"]))
	if _, other := p.do("GET", "/v1/print/gateways", userB, tenantB, ""); len(other["items"].([]any)) != 0 {
		t.Fatalf("foreign tenant must not see gateways: %v", other)
	}

	// Sperren: Zugang sofort ungültig.
	p.as(204, "POST", "/print/gateways/"+gw["id"].(string)+"/revoke", "")
	if r := fetch(token); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked gateway must be rejected, got %d", r.StatusCode)
	}
	// Auch die schon offene Verbindung endet; ein nachgeschobener Heartbeat legt keine Drucker an.
	_ = wsjson.Write(ctx, conn, map[string]any{"heartbeat": map[string]any{"printers": []any{
		map[string]any{"id": "evil", "name": "Fremd", "state": "PRINTER_STATE_IDLE"},
	}}})
	for {
		var m map[string]any
		err := wsjson.Read(ctx, conn, &m)
		if err == nil {
			continue
		}
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("open session must be closed after revoke, got %v", err)
		}
		break
	}
	var printers int
	if err := p.owner.QueryRow(context.Background(), `SELECT count(*) FROM print_printers WHERE gateway_id = $1`, gw["id"]).Scan(&printers); err != nil || printers != 0 {
		t.Fatalf("revoked gateway must not report printers: %d %v", printers, err)
	}
}

func TestPrintNotifications(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	kinds := func() map[string]int {
		t.Helper()
		_, out := p.do("GET", "/v1/notifications", userA, tenantA, "")
		count := map[string]int{}
		for _, raw := range out["items"].([]any) {
			count[raw.(map[string]any)["kind"].(string)]++
		}
		return count
	}
	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", "/customers/"+p.customer+"/print-credit/adjustments", `{"amountCents":1000,"note":"Start"}`)
	recipient := `{"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"}`

	// Ohne Gateway: Hinweis auf neuen Auftrag.
	jobID := p.put(201, "muster", "/print/jobs", recipient, "a.pdf", testPDF(t, 1, "A4"))["id"].(string)
	if kinds()["print.job_new"] != 1 {
		t.Fatalf("new job without gateway must notify: %v", kinds())
	}

	code := p.as(201, "POST", "/print/gateways", `{"name":"Büro"}`)["code"].(string)
	_, paired := p.do("POST", "/v1/print-gateway/pair", "", "", fmt.Sprintf(`{"code":%q}`, code))
	srv := httptest.NewServer(p.h)
	defer srv.Close()
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(wctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/print-gateway/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + paired["token"].(string)}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	send := func(m map[string]any) {
		t.Helper()
		if err := wsjson.Write(wctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		var m map[string]any
		if err := wsjson.Read(wctx, conn, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	printer := func(level int) map[string]any {
		return map[string]any{"id": "p1", "name": "Brother HL", "state": "PRINTER_STATE_IDLE", "supplies": map[string]any{"black": level}}
	}

	// Fast leer: einmal melden, nach dem Nachfüllen erneut möglich.
	send(map[string]any{"hello": map[string]any{"printers": []any{printer(8)}}})
	read() // welcome
	if a := read(); a["assignJob"] == nil {
		t.Fatalf("expected assignment: %v", a)
	}
	send(map[string]any{"heartbeat": map[string]any{"printers": []any{printer(7)}}})

	// Drei Druckfehler: Auftrag angehalten und gemeldet.
	for i := range 3 {
		send(map[string]any{"jobUpdate": map[string]any{"jobId": jobID, "state": "JOB_STATE_FAILED", "message": "Papierstau"}})
		if i < 2 {
			if a := read(); a["assignJob"] == nil {
				t.Fatalf("expected reassignment %d: %v", i, a)
			}
		}
	}
	send(map[string]any{"heartbeat": map[string]any{"printers": []any{printer(7)}}})
	deadline := time.Now().Add(5 * time.Second)
	for kinds()["print.job_held"] == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("held job must notify: %v", kinds())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job := p.as(200, "GET", "/print/jobs/"+jobID, ""); job["status"] != "queued" || !strings.Contains(job["statusNote"].(string), "angehalten") {
		t.Fatalf("held job: %v", job)
	}
	if got := kinds(); got["print.supplies_low"] != 1 {
		t.Fatalf("low supplies must notify exactly once: %v", got)
	}

	// Gateway ohne Lebenszeichen: einmal je Ausfall.
	conn.Close(websocket.StatusNormalClosure, "")
	if _, err := p.owner.Exec(ctx, `UPDATE print_gateways SET last_seen_at = now() - interval '5 minutes'`); err != nil {
		t.Fatal(err)
	}
	worker := printing.Worker{Pool: p.app, Log: slog.New(slog.DiscardHandler)}
	for want, round := range []int{1, 0} {
		n, err := worker.NotifyOfflineGateways(ctx)
		if err != nil || n != round {
			t.Fatalf("offline round %d: %d %v", want, n, err)
		}
	}
	if kinds()["print.gateway_offline"] != 1 {
		t.Fatalf("offline gateway must notify once: %v", kinds())
	}
}
