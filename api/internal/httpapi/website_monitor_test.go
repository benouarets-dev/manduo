package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
	"github.com/benouarets-dev/manduo/api/internal/analytics"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

func TestWebsiteMonitorDownUpSSLAndWeeklyReport(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var failing atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if failing.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	restore := analytics.URLFor
	analytics.URLFor = func(string) string { return srv.URL + "/" }
	defer func() { analytics.URLFor = restore }()

	st, site := e.do("POST", "/v1/analytics/sites", userA, tenantA, `{"name":"Firmenwebsite","domain":"monitor.example.org"}`)
	e.expect(http.StatusCreated, st, site)
	id := site["id"].(string)
	cert := srv.Certificate().NotAfter

	w := alerts.Worker{Pool: e.app, Checks: []alerts.Check{analytics.CheckWebsites(srv.Client())}, MailChecks: []alerts.MailCheck{}}
	run := func(now time.Time) {
		if err := w.RunChecks(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	count := func(kind string) int {
		var n int
		_ = e.owner.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE kind = $1`, kind).Scan(&n)
		return n
	}
	monitor := func() map[string]any {
		st, m := e.do("GET", "/v1/analytics/sites/"+id+"/monitor", userA, tenantA, "")
		e.expect(http.StatusOK, st, m)
		return m
	}

	run(time.Now())
	if m := monitor(); m["status"] != "up" || m["httpStatus"] != float64(200) || m["sslExpiresAt"] == nil {
		t.Fatalf("first check: %v", m)
	}
	// Ein Aussetzer meldet nichts, der zweite in Folge gilt als Ausfall.
	failing.Store(true)
	run(time.Now())
	if m := monitor(); m["status"] != "up" || count("website.down") != 0 {
		t.Fatalf("single failure must not alert: %v", m)
	}
	run(time.Now())
	run(time.Now())
	if m := monitor(); m["status"] != "down" || count("website.down") != 1 {
		t.Fatalf("down: %v, %d", m, count("website.down"))
	}
	failing.Store(false)
	run(time.Now())
	if m := monitor(); m["status"] != "up" || count("website.up") != 1 {
		t.Fatalf("recovered: %v, %d", m, count("website.up"))
	}
	// Zertifikat läuft in fünf Tagen ab: einmal warnen.
	run(cert.Add(-5 * 24 * time.Hour))
	run(cert.Add(-4 * 24 * time.Hour))
	if n := count("website.ssl_expiring"); n != 1 {
		t.Fatalf("ssl warnings: %d", n)
	}

	// Wochenbericht: braucht Empfänger, kommt montags einmal.
	if st, _ := e.do("PUT", "/v1/analytics/sites/"+id+"/monitor", userA, tenantA, `{"enabled":true,"weeklyReport":true,"reportRecipients":[]}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("report without recipients: %d", st)
	}
	st, m := e.do("PUT", "/v1/analytics/sites/"+id+"/monitor", userA, tenantA, `{"enabled":true,"weeklyReport":true,"reportRecipients":["Kunde@Example.org"]}`)
	e.expect(http.StatusOK, st, m)
	monday := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	var reports []analytics.WeeklyReport
	for range 2 {
		if err := w.RunChecks(ctx, monday); err != nil {
			t.Fatal(err)
		}
	}
	collect := alerts.Worker{Pool: e.app, Checks: []alerts.Check{}, MailChecks: []alerts.MailCheck{func(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) ([]alerts.Mail, error) {
		r, err := analytics.WeeklyReports(ctx, tx, a, now)
		reports = append(reports, r...)
		return nil, err
	}}}
	_ = collect.RunChecks(ctx, monday)
	_ = collect.RunChecks(ctx, monday)
	if len(reports) != 1 || reports[0].Recipients[0] != "kunde@example.org" {
		t.Fatalf("weekly reports: %v", reports)
	}
	_ = collect.RunChecks(ctx, monday.Add(24*time.Hour))
	if len(reports) != 1 {
		t.Fatal("report outside monday")
	}
}
