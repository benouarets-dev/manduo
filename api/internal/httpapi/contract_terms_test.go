package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
	"github.com/benouarets-dev/manduo/api/internal/collab"
)

func TestContractTermsRemindRenewAndEnd(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	st, doc := e.do("POST", "/v1/documents/compose", userA, tenantA, `{"folder":"Verträge","title":"Wartungsvertrag","body":"<p>Wartung.</p>"}`)
	e.expect(http.StatusCreated, st, doc)
	id := doc["id"].(string)
	path := "/v1/documents/" + id + "/terms"

	st, none := e.do("GET", path, userA, tenantA, "")
	if st != http.StatusOK || none != nil {
		t.Fatalf("no terms yet: %d %v", st, none)
	}
	if st, _ := e.do("PUT", path, userA, tenantA, `{"startDate":"2026-01-01","renewalMonths":12,"noticePeriod":3,"noticeUnit":"months"}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("renewal without end: %d", st)
	}
	// Läuft bis 31.12.2026, drei Monate Kündigungsfrist, Verlängerung um zwölf Monate.
	st, terms := e.do("PUT", path, userA, tenantA, `{"startDate":"2026-01-01","endDate":"2026-12-31","renewalMonths":12,"noticePeriod":3,"noticeUnit":"months","reminderDays":30}`)
	e.expect(http.StatusOK, st, terms)
	if terms["noticeDeadline"] != "2026-09-30" || terms["status"] != "active" {
		t.Fatalf("terms: %v", terms)
	}

	run := func(day string) {
		now, _ := time.Parse(time.DateOnly, day)
		w := alerts.Worker{Pool: e.app, Checks: []alerts.Check{collab.ContractDeadlines}}
		if err := w.RunChecks(ctx, now.Add(12*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	count := func(kind string) int {
		var n int
		if err := e.owner.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE kind = $1`, kind).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	addStaff(t, e, "vertrieb", "sales")

	run("2026-08-01") // vor dem Erinnerungszeitraum
	if count("contract.notice") != 0 {
		t.Fatal("reminded too early")
	}
	run("2026-09-10")
	run("2026-09-11")
	if n := count("contract.notice"); n != 2 { // je einmal für Owner und Vertrieb
		t.Fatalf("notice reminders: %d", n)
	}
	// Nicht gekündigt: nach dem Laufzeitende verlängert sich der Vertrag.
	run("2027-01-02")
	st, terms = e.do("GET", path, userA, tenantA, "")
	e.expect(http.StatusOK, st, terms)
	if terms["endDate"] != "2027-12-31" || count("contract.renewed") != 2 {
		t.Fatalf("renewed: %v, %d", terms, count("contract.renewed"))
	}
	// Gekündigt: endet mit der Periode.
	st, terms = e.do("POST", path+"/cancel", userA, tenantA, "")
	e.expect(http.StatusOK, st, terms)
	if terms["status"] != "cancelled" {
		t.Fatalf("cancel: %v", terms)
	}
	run("2028-01-02")
	st, terms = e.do("GET", path, userA, tenantA, "")
	e.expect(http.StatusOK, st, terms)
	if terms["status"] != "ended" || count("contract.ended") != 2 {
		t.Fatalf("ended: %v", terms)
	}
	st, list := e.do("GET", "/v1/contract-terms", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	if len(list["items"].([]any)) != 0 {
		t.Fatalf("ended contract still listed: %v", list)
	}
}
