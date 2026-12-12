package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func TestProjectBillingLinksAndExtraWork(t *testing.T) {
	e := setupSales(t)
	project := e.project("fixed")
	path := "/v1/projects/" + project
	call := func(want int, method, tail, data string, headers ...string) map[string]any {
		t.Helper()
		status, body := e.do(method, path+tail, userA, tenantA, data, headers...)
		e.expect(want, status, body)
		return body
	}
	makeInvoice := func(customer string) map[string]any {
		t.Helper()
		status, body := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(
			`{"customerId":%q,"title":"Projektpauschale","taxRegime":"small_business","items":[{"name":"Leistung","unit":"Psch","quantityMilli":1000,"priceCents":25000}]}`, customer))
		e.expect(http.StatusCreated, status, body)
		return body
	}
	invoice := makeInvoice(e.customer)
	status, other := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Anderer Kunde"}`)
	e.expect(201, status, other)
	foreign := makeInvoice(other["id"].(string))

	status, body := e.do("GET", path+"/billing", userB, tenantB, "")
	e.expect(404, status, body)
	call(422, "POST", "/invoice-links", fmt.Sprintf(`{"number":%q}`, foreign["number"]))
	link := fmt.Sprintf(`{"number":%q,"issuer":"manduo"}`, invoice["number"])
	for range 2 {
		got := call(200, "POST", "/invoice-links", link)["invoices"].([]any)
		if len(got) != 1 {
			t.Fatalf("want one linked invoice, got %v", got)
		}
		actual := got[0].(map[string]any)
		if actual["id"] != invoice["id"] || actual["status"] != "open" || actual["manual"] != true || actual["hasDocument"] != invoice["hasDocument"] {
			t.Fatalf("unexpected linked invoice: %v", actual)
		}
	}
	call(200, "DELETE", "/invoice-links/"+invoice["id"].(string), "")
	if got := call(200, "GET", "/billing", "")["invoices"].([]any); len(got) != 0 {
		t.Fatalf("unexpected invoices after unlinking: %v", got)
	}
	if n := e.count("SELECT count(*) FROM invoices"); n != 2 {
		t.Fatalf("linking or unlinking changed the invoice count: %d", n)
	}

	call(200, "POST", "/complete", "")
	work := `{"title":"Zusätzliche Prüfung","description":"Arbeit außerhalb des Auftrags"}`
	first := call(201, "POST", "/extra-work", work, "Idempotency-Key", "project-extra-1")
	repeated := call(201, "POST", "/extra-work", work, "Idempotency-Key", "project-extra-1")
	if first["id"] != repeated["id"] || first["draftedAt"] != nil || first["netCents"] != nil {
		t.Fatalf("unexpected recorded work: %v / %v", first, repeated)
	}
	draftPath := "/extra-work/" + first["id"].(string) + "/draft"
	call(422, "POST", draftPath, `{"netCents":0}`)
	draft := call(200, "POST", draftPath, `{"netCents":12345}`)
	again := call(200, "POST", draftPath, `{"netCents":12345}`)
	if draft["draftedAt"] == nil || draft["draftedAt"] != again["draftedAt"] || draft["netCents"] != float64(12345) {
		t.Fatalf("unexpected draft: %v / %v", draft, again)
	}
	call(409, "POST", draftPath, `{"netCents":5555}`)
	list := call(200, "GET", "/billing", "")["extraWork"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["description"] != "Arbeit außerhalb des Auftrags" {
		t.Fatalf("unexpected extra work in project billing: %v", list)
	}
	if n := e.count("SELECT count(*) FROM invoices"); n != 2 {
		t.Fatalf("additional work draft created an invoice: %d", n)
	}
	ctx := context.Background()
	err := database.WithPortal(ctx, e.app,
		identity.Principal{Issuer: "dev", Subject: "otto"},
		uuid.MustParse(tenantA), uuid.MustParse(e.customer),
		func(tx pgx.Tx, _ database.Actor) error {
			var count int
			err := tx.QueryRow(ctx, `SELECT count(*) FROM project_extra_work WHERE project_id = $1`, project).Scan(&count)
			if count != 0 {
				t.Errorf("portal can see %d extra work entries", count)
			}
			return err
		})
	if err != nil {
		t.Fatal(err)
	}

	call(200, "POST", "/archive", "")
	call(409, "POST", "/extra-work", work)
	call(409, "POST", "/invoice-links", link)
}

func TestProjectInstallmentDrafts(t *testing.T) {
	e := setupSales(t)
	project, other := e.project("fixed"), e.project("fixed")
	path := "/projects/" + project + "/installment-drafts"
	advance := `{"kind":"advance","title":"Abschlag","description":"Projektstart","netCents":80000}`
	partial := `{"kind":"partial","title":"Meilenstein","description":"Abnahme","netCents":50000,"serviceDate":"2026-11-25"}`
	e.portalEnv.as(200, "POST", "/projects/"+project+"/complete", "")
	e.portalEnv.as(422, "POST", path, `{"kind":"partial","title":"Fehlt","description":"Teilleistung","netCents":50000}`)
	first := e.portalEnv.as(201, "POST", path, advance, "Idempotency-Key", "installment-advance")
	replayed := e.portalEnv.as(201, "POST", path, advance, "Idempotency-Key", "installment-advance")
	second := e.portalEnv.as(201, "POST", path, partial)
	if first["id"] != replayed["id"] || first["serviceDate"] != nil || second["serviceDate"] != "2026-11-25" {
		t.Fatalf("unexpected drafts: %v / %v / %v", first, replayed, second)
	}
	get := func() []any {
		return e.portalEnv.as(200, "GET", "/projects/"+project+"/billing", "")["installmentDrafts"].([]any)
	}
	if drafts := get(); len(drafts) != 2 || drafts[0].(map[string]any)["kind"] != "partial" {
		t.Fatalf("unexpected list: %v", drafts)
	}
	if n := e.count("SELECT count(*) FROM invoices"); n != 0 {
		t.Fatalf("saving project drafts created %d invoices", n)
	}
	status, body := e.do("GET", "/v1/projects/"+project+"/billing", userB, tenantB, "")
	e.expect(404, status, body)
	ctx := context.Background()
	err := database.WithPortal(ctx, e.app, identity.Principal{Issuer: "dev", Subject: "otto"},
		uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, _ database.Actor) error {
			var count int
			err := tx.QueryRow(ctx, "SELECT count(*) FROM project_installment_drafts").Scan(&count)
			if count != 0 {
				t.Errorf("portal could read %d drafts", count)
			}
			return err
		})
	if err != nil {
		t.Fatal(err)
	}
	id := second["id"].(string)
	e.portalEnv.as(404, "DELETE", "/projects/"+other+"/installment-drafts/"+id, "")
	e.portalEnv.as(200, "DELETE", path+"/"+id, "")
	if drafts := get(); len(drafts) != 1 || drafts[0].(map[string]any)["id"] != first["id"] {
		t.Fatalf("unexpected remaining drafts: %v", drafts)
	}
	e.portalEnv.as(200, "POST", "/projects/"+project+"/archive", "")
	e.portalEnv.as(409, "POST", path, advance)
}

func TestExtraWorkTimeTrackingAndCompletionDraft(t *testing.T) {
	e := setupSales(t)
	project := e.project("fixed")
	path := "/v1/projects/" + project

	// Stundensatz für Festpreis-Zusatzleistungen setzen (100,00 €/Std.).
	st, rateBody := e.do("PUT", path+"/rate", userA, tenantA, `{"cents":10000}`)
	e.expect(200, st, rateBody)
	if rateBody["effective"] != float64(10000) || rateBody["source"] != "project" {
		t.Fatalf("unexpected fixed project rate: %v", rateBody)
	}

	// Ungültige Kombination (nicht abrechenbar + Zusatzleistung) wird abgelehnt.
	st, bad := e.do("POST", path+"/times", userA, tenantA, `{"startedAt":"2026-11-02T10:00:00+01:00","endedAt":"2026-11-02T10:30:00+01:00","description":"Ungültig","billable":false,"extraWork":true}`)
	e.expect(422, st, bad)

	// 1) Normale Zeit im Festpreis enthalten.
	st, regular := e.do("POST", path+"/times", userA, tenantA, `{"startedAt":"2026-11-02T09:00:00+01:00","endedAt":"2026-11-02T10:00:00+01:00","description":"Festpreis-Anteil","billable":true,"extraWork":false}`)
	e.expect(201, st, regular)
	if regular["extraWork"] != false || regular["billable"] != true {
		t.Fatalf("unexpected regular entry: %v", regular)
	}

	// 2) Nicht abrechenbare interne Zeit.
	st, nonBill := e.do("POST", path+"/times", userA, tenantA, `{"startedAt":"2026-11-02T10:00:00+01:00","endedAt":"2026-11-02T10:30:00+01:00","description":"Internes Setup","billable":false}`)
	e.expect(201, st, nonBill)
	if nonBill["billable"] != false || nonBill["extraWork"] != false {
		t.Fatalf("unexpected non-billable entry: %v", nonBill)
	}

	// 3) Manuelle Zusatzleistungs-Zeit (1:30 Std. = 90 Min. -> 150,00 € netto).
	st, manualExtra := e.do("POST", path+"/times", userA, tenantA, `{"startedAt":"2026-11-02T11:00:00+01:00","endedAt":"2026-11-02T12:30:00+01:00","description":"Zusätzliche Schnittstelle","extraWork":true}`)
	e.expect(201, st, manualExtra)
	if manualExtra["extraWork"] != true || manualExtra["billable"] != true || manualExtra["billableMinutes"] != float64(90) {
		t.Fatalf("unexpected manual extra entry: %v", manualExtra)
	}

	// 4) Live-Timer als Zusatzleistung starten und stoppen (mind. 1 Sekunde -> aufgerundet auf 15 Min. -> 25,00 € netto).
	st, timerStarted := e.do("POST", path+"/timer", userA, tenantA, `{"description":"Live-Zusatzarbeit","extraWork":true}`)
	e.expect(201, st, timerStarted)
	timerEntry := timerStarted["entry"].(map[string]any)
	if timerEntry["extraWork"] != true || timerEntry["billable"] != true {
		t.Fatalf("unexpected started timer entry: %v", timerEntry)
	}
	// Solange ein Timer läuft, schlägt Projektabschluss mit Entwurf fehl (409 timer_running).
	st, runningErr := e.do("POST", path+"/extra-work-invoice-draft", userA, tenantA, `{"completeProject":true}`)
	e.expect(409, st, runningErr)

	st, stopped := e.do("POST", "/v1/timer/stop", userA, tenantA, `{"entryId":"`+timerEntry["id"].(string)+`","description":"Live-Zusatzarbeit fertig","extraWork":true}`)
	e.expect(200, st, stopped)
	if stopped["extraWork"] != true || stopped["billableMinutes"] != float64(15) {
		t.Fatalf("unexpected stopped extra timer: %v", stopped)
	}

	// 5) Zusätzlich eine manuelle Zusatzleistung mit Betrag erfassen (50,00 € netto).
	st, extraItem := e.do("POST", path+"/extra-work", userA, tenantA, `{"title":"Express-Lieferung","description":"Wochenend-Deployment"}`)
	e.expect(201, st, extraItem)
	st, _ = e.do("POST", path+"/extra-work/"+extraItem["id"].(string)+"/draft", userA, tenantA, `{"netCents":5000}`)
	e.expect(200, st, nil)

	// Billing-Übersicht prüfen: 90 + 15 = 105 Min. (= 175,00 €) + 50,00 € = 225,00 € netto, 3 offene Posten.
	st, billing := e.do("GET", path+"/billing", userA, tenantA, "")
	e.expect(200, st, billing)
	if billing["openExtraMinutes"] != float64(105) || billing["openExtraNetCents"] != float64(22500) || billing["openExtraCount"] != float64(3) {
		t.Fatalf("unexpected open extra summary: %v", billing)
	}
	st, work := e.do("GET", "/v1/billing/work-projects", userA, tenantA, "")
	e.expect(200, st, work)
	if work["total"] != float64(1) {
		t.Fatalf("unexpected billing work: %v", work)
	}
	row := work["items"].([]any)[0].(map[string]any)
	if row["id"] != project || row["unbilledMinutes"] != float64(105) {
		t.Fatalf("unexpected billing work row: %v", row)
	}

	// Projekt abschließen & Rechnungsentwurf aus allen offenen Zusatzleistungen anlegen.
	st, inv := e.do("POST", path+"/extra-work-invoice-draft", userA, tenantA, `{"completeProject":true}`, "Idempotency-Key", "complete-extra-1")
	e.expect(201, st, inv)
	if inv["status"] != "draft" || inv["netCents"] != float64(22500) {
		t.Fatalf("unexpected extra work invoice draft: %v", inv)
	}
	items := inv["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("want 3 invoice items, got %d: %v", len(items), items)
	}
	invID := inv["id"].(string)

	// Einzelabruf der neuen Entwurfs-Rechnung funktioniert.
	st, fetched := e.do("GET", "/v1/invoices/"+invID, userA, tenantA, "")
	e.expect(200, st, fetched)
	if fetched["id"] != invID || fetched["status"] != "draft" {
		t.Fatalf("unexpected fetched invoice: %v", fetched)
	}
	st, openDrafts := e.do("GET", "/v1/invoices?status=draft", userA, tenantA, "")
	e.expect(200, st, openDrafts)
	if openDrafts["total"] != float64(1) || openDrafts["items"].([]any)[0].(map[string]any)["id"] != invID {
		t.Fatalf("unexpected open drafts: %v", openDrafts)
	}

	// Projekt ist abgeschlossen und die Rechnung verknüpft; keine offenen Zusatzleistungen mehr.
	st, proj := e.do("GET", path, userA, tenantA, "")
	e.expect(200, st, proj)
	if proj["status"] != "completed" {
		t.Fatalf("expected completed project, got %v", proj["status"])
	}
	st, billingAfter := e.do("GET", path+"/billing", userA, tenantA, "")
	e.expect(200, st, billingAfter)
	if billingAfter["openExtraCount"] != float64(0) || billingAfter["openExtraMinutes"] != float64(0) {
		t.Fatalf("expected zero open extras after draft creation, got %v", billingAfter)
	}
	linked := billingAfter["invoices"].([]any)
	if len(linked) != 1 || linked[0].(map[string]any)["id"] != invID {
		t.Fatalf("expected created draft to be linked to project, got %v", linked)
	}

	// Erneuter Aufruf ohne offene Zusatzleistungen liefert 409 no_open_extra_work.
	st, emptyErr := e.do("POST", path+"/extra-work-invoice-draft", userA, tenantA, `{}`)
	e.expect(409, st, emptyErr)
}
