package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/printing"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"codeberg.org/go-pdf/fpdf"
)

// testPDF erzeugt ein PDF mit n Seiten im angegebenen Format (A4 oder A5).
func testPDF(t *testing.T, pages int, size string) string {
	t.Helper()
	p := fpdf.New("P", "mm", size, "")
	p.SetFont("Helvetica", "", 12)
	for i := range pages {
		p.AddPage()
		p.Cell(40, 10, fmt.Sprintf("Seite %d", i+1))
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestPrintJobsChargeCancelAndQueue(t *testing.T) {
	p, _ := setupPortal(t)
	customerPath := "/customers/" + p.customer
	p.addOtto()

	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "inkColorArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("FA", "Tinte Farbe", 10), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", customerPath+"/print-credit/adjustments", `{"amountCents":500,"note":"Startguthaben"}`)

	recipient := `"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"`
	a4 := testPDF(t, 3, "A4")

	// Ungültige Aufträge: falsches Format, kein PDF, Anschrift fehlt, Preis geändert.
	p.put(422, "muster", "/print/jobs", `{`+recipient+`}`, "a5.pdf", testPDF(t, 1, "A5"))
	p.put(422, "muster", "/print/jobs", `{`+recipient+`}`, "brief.txt", "kein pdf")
	p.put(422, "muster", "/print/jobs", `{"recipient":""}`, "brief.pdf", a4)
	p.put(409, "muster", "/print/jobs", `{`+recipient+`,"expectedTotalCents":1}`, "brief.pdf", a4)

	// 3 Seiten s/w = 1,80 €; Mitarbeiter ohne Admin-Rolle dürfen aufgeben.
	job := p.put(201, "otto", "/print/jobs", `{`+recipient+`,"title":"Kündigung","expectedTotalCents":180}`, "kuendigung.pdf", a4)
	if job["status"] != "queued" || job["pages"] != float64(3) || job["totalCents"] != float64(180) || job["size"] != "S" || job["canCancel"] != true {
		t.Fatalf("job: %v", job)
	}
	_, account := p.portal("GET", "/print/credit", "muster", "")
	if account["balanceCents"] != float64(320) {
		t.Fatalf("credit must be charged: %v", account)
	}

	// Zu wenig Guthaben: abgelehnt, nichts gespeichert.
	p.put(409, "muster", "/print/jobs", `{`+recipient+`,"color":true}`, "gross.pdf", testPDF(t, 10, "A4"))
	if list := p.as(200, "GET", "/print/jobs", ""); len(list["items"].([]any)) != 1 {
		t.Fatalf("rejected job must not persist: %v", list)
	}

	// Storno vor dem Druck erstattet.
	jobID := job["id"].(string)
	_, cancelled := p.portal("POST", "/print/jobs/"+jobID+"/cancel", "muster", "")
	if cancelled["status"] != "cancelled" {
		t.Fatalf("cancel: %v", cancelled)
	}
	_, account = p.portal("GET", "/print/credit", "muster", "")
	if account["balanceCents"] != float64(500) {
		t.Fatalf("cancel must refund: %v", account)
	}
	if st, _ := p.portal("POST", "/print/jobs/"+jobID+"/cancel", "muster", ""); st != 409 {
		t.Fatalf("second cancel must fail, got %d", st)
	}

	// Nach Druckbeginn kein Storno mehr; Ablauf bis „aufgegeben“.
	second := p.put(201, "muster", "/print/jobs", `{`+recipient+`}`, "zweiter.pdf", a4)
	id := second["id"].(string)
	p.as(200, "POST", "/print/jobs/"+id+"/status", `{"status":"printing"}`)
	if st, out := p.portal("POST", "/print/jobs/"+id+"/cancel", "muster", ""); st != 409 || out["code"] != "print_job_locked" {
		t.Fatalf("cancel while printing must be locked: %d %v", st, out)
	}
	p.as(409, "POST", "/print/jobs/"+id+"/cancel", "")
	p.as(409, "POST", "/print/jobs/"+id+"/status", `{"status":"posted"}`)
	p.as(200, "POST", "/print/jobs/"+id+"/status", `{"status":"printed"}`)
	posted := p.as(200, "POST", "/print/jobs/"+id+"/status", `{"status":"posted"}`)
	if posted["status"] != "posted" || len(posted["events"].([]any)) != 4 {
		t.Fatalf("posted: %v", posted)
	}
	p.as(409, "POST", "/print/jobs/"+id+"/status", `{"status":"failed","note":"zu spät"}`)

	// Fehldruck vor dem Versand: mit Grund, Guthaben zurück.
	third := p.put(201, "muster", "/print/jobs", `{`+recipient+`}`, "dritter.pdf", a4)
	p.as(422, "POST", "/print/jobs/"+third["id"].(string)+"/status", `{"status":"failed"}`)
	failed := p.as(200, "POST", "/print/jobs/"+third["id"].(string)+"/status", `{"status":"failed","note":"Papierstau"}`)
	if failed["status"] != "failed" || failed["statusNote"] != "Papierstau" {
		t.Fatalf("failed: %v", failed)
	}
	_, account = p.portal("GET", "/print/credit", "muster", "")
	if account["balanceCents"] != float64(320) {
		t.Fatalf("only the posted job may stay charged: %v", account)
	}

	// Datei: Verwaltung und eigener Kunde; andere Mandanten sehen nichts.
	if w := p.raw("GET", "/v1/print/jobs/"+id+"/file", userA, tenantA, "", "", nil); w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("staff file: %d", w.Code)
	}
	if w := p.raw("GET", "/v1/portal/print/jobs/"+id+"/file", "muster", tenantA, p.customer, "", nil); w.Code != 200 {
		t.Fatalf("portal file: %d", w.Code)
	}
	// Über die Download-Domain: Link aus dem Portal einlösen (ohne Sitzung).
	_, link := p.portal("GET", "/print/jobs/"+id+"/file-link", "muster", "")
	body, _ := json.Marshal(map[string]any{"token": link["token"]})
	r := httptest.NewRequest("POST", "/v1/downloads/redeem", bytes.NewReader(body))
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, r)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("redeem print file: %d %v", w.Code, w.Header())
	}
	// Druckdatei: Trennseite (plus leere Rückseite bei Duplex) vor dem Brief.
	w = p.raw("GET", "/v1/print/jobs/"+id+"/print-file", userA, tenantA, "", "", nil)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("print file: %d", w.Code)
	}
	if pages := pdfPages(t, w.Body.Bytes()); pages != 4 {
		t.Fatalf("print file must have separator + 3 pages, got %d", pages)
	}
	if os.Getenv("PRINT_SAMPLE") != "" {
		_ = os.WriteFile(os.Getenv("PRINT_SAMPLE"), w.Body.Bytes(), 0o644)
	}
	if w := p.raw("GET", "/v1/portal/print/jobs/"+id+"/print-file-link", "muster", tenantA, p.customer, "", nil); w.Code != 404 && w.Code != 405 {
		t.Fatalf("portal must not get the print file, got %d", w.Code)
	}
	if st, _ := p.do("GET", "/v1/print/jobs/"+id+"/file-link", userB, tenantB, ""); st != 404 {
		t.Fatalf("foreign tenant must not get a link, got %d", st)
	}
	if st, _ := p.do("GET", "/v1/print/jobs/"+id, userB, tenantB, ""); st != 404 {
		t.Fatalf("foreign tenant must not see job, got %d", st)
	}
	if _, list := p.portal("GET", "/print/jobs", "otto", ""); len(list["items"].([]any)) != 3 {
		t.Fatalf("portal list: %v", list)
	}
}

func pdfPages(t *testing.T, content []byte) int {
	t.Helper()
	n, err := api.PageCount(context.Background(), bytes.NewReader(content), model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPrintJobsBatchAndRetention(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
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
	a := p.put(201, "muster", "/print/jobs", recipient, "a.pdf", testPDF(t, 3, "A4"))["id"].(string)
	b := p.put(201, "muster", "/print/jobs", recipient, "b.pdf", testPDF(t, 2, "A4"))["id"].(string)

	// Sammeldruck: je Auftrag Trennseite + Brief, alles in einer Datei.
	w := p.raw("GET", "/v1/print/batch-file?id="+a+"&id="+b, userA, tenantA, "", "", nil)
	if w.Code != 200 || pdfPages(t, w.Body.Bytes()) != 1+3+1+2 {
		t.Fatalf("batch file: %d", w.Code)
	}
	link := p.as(200, "GET", "/print/batch-file-link?id="+a+"&id="+b, "")["token"].(string)
	body, _ := json.Marshal(map[string]any{"token": link})
	r := httptest.NewRequest("POST", "/v1/downloads/redeem", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, r)
	if rec.Code != 200 || pdfPages(t, rec.Body.Bytes()) != 7 {
		t.Fatalf("redeem batch: %d", rec.Code)
	}

	// Sammelaktion: alles oder nichts.
	batch := func(status string) (int, map[string]any) {
		return p.do("POST", "/v1/print/jobs/batch-status", userA, tenantA, fmt.Sprintf(`{"ids":[%q,%q],"status":%q}`, a, b, status))
	}
	if st, out := batch("printing"); st != 200 || len(out["items"].([]any)) != 2 {
		t.Fatalf("batch printing: %d %v", st, out)
	}
	p.as(200, "POST", "/print/jobs/"+a+"/status", `{"status":"printed"}`)
	if st, _ := batch("printed"); st != 409 {
		t.Fatalf("mixed batch must fail completely, got %d", st)
	}
	if job := p.as(200, "GET", "/print/jobs/"+b, ""); job["status"] != "printing" {
		t.Fatalf("failed batch must not change anything: %v", job)
	}
	p.as(200, "POST", "/print/jobs/"+b+"/status", `{"status":"printed"}`)
	if st, _ := batch("posted"); st != 200 {
		t.Fatalf("batch posted: %d", st)
	}
	if st, _ := batch("failed"); st != 422 {
		t.Fatalf("batch failed must be rejected, got %d", st)
	}

	// Löschfrist: Nach 30 Tagen verschwindet die Datei, der Auftrag bleibt.
	if _, err := p.owner.Exec(ctx, `UPDATE print_jobs SET finished_at = now() - interval '31 days' WHERE id = $1`, a); err != nil {
		t.Fatal(err)
	}
	removed, err := printing.Worker{Pool: p.app, Log: slog.New(slog.DiscardHandler)}.Purge(ctx)
	if err != nil || removed != 1 {
		t.Fatalf("purge: %d %v", removed, err)
	}
	if job := p.as(200, "GET", "/print/jobs/"+a, ""); job["hasFile"] != false || job["status"] != "posted" {
		t.Fatalf("job must stay without file: %v", job)
	}
	p.as(404, "GET", "/print/jobs/"+a+"/file-link", "")
	if job := p.as(200, "GET", "/print/jobs/"+b, ""); job["hasFile"] != true {
		t.Fatalf("recent job must keep its file: %v", job)
	}
}

func TestPrintJobsApproval(t *testing.T) {
	p, _ := setupPortal(t)
	p.addOtto() // Mitarbeiter ohne Freigaberecht
	article := func(number, name string, cents int) string {
		return p.as(201, "POST", "/articles", fmt.Sprintf(`{"number":%q,"name":%q,"unit":"Stk","priceCents":%d,"taxRate":1900}`, number, name, cents))["id"].(string)
	}
	p.as(200, "PUT", "/print/settings", fmt.Sprintf(`{
		"paperGsm": 80, "sheetThicknessUm": 100,
		"inkBwArticleId": %q, "paperArticleId": %q,
		"envelopes": [{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10,"articleId":%q}]
	}`, article("SW", "Tinte s/w", 5), article("PA", "Papier", 15), article("DL", "Umschlag", 25)))
	p.as(201, "POST", "/customers/"+p.customer+"/print-credit/adjustments", `{"amountCents":2000,"note":"Start"}`)
	// Freigabe ab 2,00 €, Selbstfreigabe aus.
	st, rule := p.portal("PUT", "/approval-rule", "muster", `{"enabled":true,"thresholdCents":200,"basis":"net","windowDays":0,"allowSelf":false}`, "If-Match", `"0"`)
	p.expect(200, st, rule)
	recipient := `{"recipient":"Erika Muster\nWeg 2\n57610 Altenkirchen"}`

	// Unter der Grenze: direkt in die Warteschlange (1 Seite = 1,40 €).
	small := p.put(201, "otto", "/print/jobs", recipient, "klein.pdf", testPDF(t, 1, "A4"))
	if small["status"] != "queued" {
		t.Fatalf("below threshold: %v", small)
	}
	// Über der Grenze: wartet auf Freigabe, Preis ist reserviert (4 Seiten als Kompaktbrief = 2,15 €).
	big := p.put(201, "otto", "/print/jobs", recipient, "gross.pdf", testPDF(t, 4, "A4"))
	if big["status"] != "approval" || big["canCancel"] != true {
		t.Fatalf("above threshold: %v", big)
	}
	_, account := p.portal("GET", "/print/credit", "muster", "")
	if account["balanceCents"] != float64(2000-140-215) {
		t.Fatalf("price must be reserved: %v", account)
	}
	id := big["id"].(string)
	// Das Gateway/die Warteschlange sieht ihn nicht; Mitarbeiter ohne Recht dürfen nicht entscheiden.
	if st, _ := p.portal("POST", "/print/jobs/"+id+"/decision", "otto", `{"approve":true}`); st != 403 {
		t.Fatalf("employee must not decide, got %d", st)
	}
	_, view := p.portal("GET", "/print/jobs/"+id, "muster", "")
	if view["canDecide"] != true {
		t.Fatalf("admin must be able to decide: %v", view)
	}
	if st, _ := p.portal("POST", "/print/jobs/"+id+"/decision", "muster", `{"approve":false}`); st != 422 {
		t.Fatalf("rejection needs a reason, got %d", st)
	}
	approved := p.as(200, "GET", "/print/jobs/"+id, "")
	if approved["status"] != "approval" {
		t.Fatalf("still pending: %v", approved)
	}
	_, decided := p.portal("POST", "/print/jobs/"+id+"/decision", "muster", `{"approve":true,"comment":"ok"}`)
	if decided["status"] != "queued" {
		t.Fatalf("approved job must be queued: %v", decided)
	}

	// Ablehnung erstattet; eigene Aufträge ohne Selbstfreigabe nicht freigebbar.
	own := p.put(201, "muster", "/print/jobs", recipient, "eigen.pdf", testPDF(t, 4, "A4"))
	if own["status"] != "approval" || own["canDecide"] != false {
		t.Fatalf("own job: %v", own)
	}
	if st, out := p.portal("POST", "/print/jobs/"+own["id"].(string)+"/decision", "muster", `{"approve":true}`); st != 403 || out["code"] != "self_approval" {
		t.Fatalf("self approval must fail: %d %v", st, out)
	}
	other := p.put(201, "otto", "/print/jobs", recipient, "nochmal.pdf", testPDF(t, 4, "A4"))
	_, rejected := p.portal("POST", "/print/jobs/"+other["id"].(string)+"/decision", "muster", `{"approve":false,"comment":"Nicht nötig"}`)
	if rejected["status"] != "cancelled" {
		t.Fatalf("rejected: %v", rejected)
	}
	// Storno des eigenen wartenden Auftrags erstattet ebenfalls.
	if _, out := p.portal("POST", "/print/jobs/"+own["id"].(string)+"/cancel", "muster", ""); out["status"] != "cancelled" {
		t.Fatalf("cancel pending approval: %v", out)
	}
	_, account = p.portal("GET", "/print/credit", "muster", "")
	if account["balanceCents"] != float64(2000-140-215) {
		t.Fatalf("only queued jobs stay charged: %v", account)
	}
	// Staff kann nicht anstelle des Kunden freigeben.
	p.as(409, "POST", "/print/jobs/"+other["id"].(string)+"/status", `{"status":"queued"}`)
}
