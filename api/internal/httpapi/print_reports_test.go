package httpapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
)

func TestPrintReportPrinterStatsAndLowCredit(t *testing.T) {
	e := setupPrintHA(t)
	job := e.job("")
	_, token := e.pair("Büro")
	gw := e.connect(token)
	gw.hello(map[string]any{"maxParallelJobs": 1, "printers": []any{testPrinter("a", false, true), testPrinter("b", false, true)}})
	_, first := gw.assigned()
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": job, "state": "JOB_STATE_FAILED", "message": "Papierstau"}})
	_, second := gw.assigned()
	gw.send(map[string]any{"jobUpdate": map[string]any{"jobId": job, "state": "JOB_STATE_PRINTED"}})
	deadline := time.Now().Add(5 * time.Second)
	for e.jobStatus(job)["status"] != "printed" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}

	// Fehler- und Druckstatistik je Drucker.
	printers := e.as(200, "GET", "/print/gateways", "")["items"].([]any)[0].(map[string]any)["printers"].([]any)
	stats := map[string][2]float64{}
	for _, p := range printers {
		p := p.(map[string]any)
		stats[p["printerId"].(string)] = [2]float64{p["printed30d"].(float64), p["failed30d"].(float64)}
	}
	if stats[first] != [2]float64{0, 1} || stats[second] != [2]float64{1, 0} {
		t.Fatalf("printer stats: %v (first %s, second %s)", stats, first, second)
	}

	// Monatsauswertung: ein gedruckter Auftrag beim Kunden, CSV mit Summenzeile.
	month := time.Now().In(time.FixedZone("CET", 3600)).Format("2006-01")
	report := e.as(200, "GET", "/print/reports?month="+month, "")
	items := report["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["jobs"] != float64(1) || items[0].(map[string]any)["pages"] != float64(2) {
		t.Fatalf("report: %v", report)
	}
	if report["totals"].(map[string]any)["chargedCents"].(float64) <= 0 {
		t.Fatalf("charged credit missing: %v", report["totals"])
	}
	w := e.raw("GET", "/v1/print/reports?format=csv&month="+month, userA, tenantA, "", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Summe") || !strings.Contains(w.Header().Get("Content-Disposition"), "briefversand-"+month) {
		t.Fatalf("csv: %d %s", w.Code, w.Body.String())
	}
	e.as(422, "GET", "/print/reports?month=2026-13", "")

	// Guthaben unter der Schwelle: Kunde (Portal) und Verwaltung werden genau einmal gewarnt.
	settings := e.as(200, "GET", "/print/settings", "")
	settings["lowCreditCents"] = 1000000
	body := fmt.Sprintf(`{"paperGsm":%v,"sheetThicknessUm":%v,"inkBwArticleId":%q,"inkColorArticleId":%q,"paperArticleId":%q,"envelopes":[{"name":"DIN lang mit Fenster","lengthMm":220,"widthMm":110,"weightMg":5000,"foldLayers":3,"maxSheets":10}],"lowCreditCents":1000000}`,
		settings["paperGsm"], settings["sheetThicknessUm"], settings["inkBwArticleId"], settings["inkColorArticleId"], settings["paperArticleId"])
	if got := e.as(200, "PUT", "/print/settings", body); got["lowCreditCents"] != float64(1000000) {
		t.Fatalf("low credit setting: %v", got["lowCreditCents"])
	}
	worker := alerts.Worker{Pool: e.app, Checks: []alerts.Check{}}
	for range 2 {
		if err := worker.RunChecks(context.Background(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	var portal, staff int
	if err := e.owner.QueryRow(context.Background(), `
SELECT count(*) FILTER (WHERE title = 'Druckguthaben fast aufgebraucht'), count(*) FILTER (WHERE title LIKE 'Druckguthaben niedrig:%')
FROM notifications WHERE kind = 'print.credit_low'`).Scan(&portal, &staff); err != nil {
		t.Fatal(err)
	}
	if portal == 0 || staff == 0 {
		t.Fatalf("low credit notifications: portal=%d staff=%d", portal, staff)
	}
	if err := worker.RunChecks(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	var again int
	_ = e.owner.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE kind = 'print.credit_low'`).Scan(&again)
	if again != portal+staff {
		t.Fatalf("warned twice: %d vs %d", again, portal+staff)
	}
}
