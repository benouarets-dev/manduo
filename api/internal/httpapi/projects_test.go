package httpapi

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

// project nimmt ein Angebot an und legt anschließend das zugehörige Projekt an.
func (e salesEnv) project(billing string) string {
	e.t.Helper()
	body := strings.Replace(quoteBody(e.customer, 100, ""), `{"customerId"`, `{"billing":"`+billing+`","customerId"`, 1)
	status, q := e.do("POST", "/v1/quotes", userA, tenantA, body)
	e.expect(201, status, q)
	e.post(200, q["id"].(string), "send")
	e.as(200, "otto", q["id"].(string), "accept", choice)
	status, list := e.do("GET", "/v1/orders?limit=1", userA, tenantA, "")
	e.expect(200, status, list)
	order := list["items"].([]any)[0].(map[string]any)
	status, p := e.do("POST", "/v1/orders/"+order["id"].(string)+"/project", userA, tenantA, "")
	e.expect(200, status, p)
	if p["billing"] != billing || p["quoteId"] != q["id"] || p["customerId"] != e.customer || !strings.HasPrefix(p["number"].(string), "PR-") {
		e.t.Fatalf("project: %v", p)
	}
	return p["id"].(string)
}

func (e salesEnv) time(want int, project, start, end string) map[string]any {
	e.t.Helper()
	status, out := e.do("POST", "/v1/projects/"+project+"/times", userA, tenantA, fmt.Sprintf(`{"startedAt":%q,"endedAt":%q,"description":"Arbeit"}`, start, end))
	e.expect(want, status, out)
	return out
}

func TestCustomerSeesRoundedHourlyTimesOnly(t *testing.T) {
	e := setupSales(t)
	hourly, fixed := e.project("hourly"), e.project("fixed")
	for _, p := range []string{hourly, fixed} {
		for end, want := range map[string]float64{"10:00:01": 15, "10:04:00": 15, "10:15:00": 15, "10:15:01": 30, "10:52:30": 60} {
			if out := e.time(201, p, "2026-11-02T10:00:00+01:00", "2026-11-02T"+end+"+01:00"); out["billableMinutes"] != want {
				t.Errorf("%s: %v minutes, want %v", end, out["billableMinutes"], want)
			}
		}
	}
	status, p := e.do("GET", "/v1/projects/"+fixed, userA, tenantA, "")
	e.expect(200, status, p)
	if p["seconds"] != float64(1+240+900+901+3150) || p["billableMinutes"] != float64(135) {
		t.Fatalf("staff: %v", p)
	}
	status, p = e.portal("GET", "/projects/"+hourly, "otto", "")
	e.expect(200, status, p)
	if p["seconds"] != nil || p["billableMinutes"] != float64(135) {
		t.Fatalf("hourly: %v", p)
	}
	status, p = e.portal("GET", "/projects/"+fixed, "otto", "")
	e.expect(200, status, p)
	if p["seconds"] != nil || p["billableMinutes"] != nil {
		t.Fatalf("fixed: %v", p)
	}
	status, times := e.portal("GET", "/projects/"+fixed+"/times", "otto", "")
	e.expect(404, status, times)
	status, times = e.portal("GET", "/projects/"+hourly+"/times", "otto", "")
	e.expect(200, status, times)
	for _, i := range times["items"].([]any) {
		i := i.(map[string]any)
		if len(i) != 4 || int(i["billableMinutes"].(float64))%15 != 0 || i["date"] != "2026-11-02" {
			t.Fatalf("entry: %v", i)
		}
	}
	// Auch ohne die Bedingungen der Anwendung sieht das Portal keine Festpreiszeiten.
	err := database.WithPortal(context.Background(), e.app, identity.Principal{Issuer: "dev", Subject: "otto"}, uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, _ database.Actor) error {
		var n int
		err := tx.QueryRow(context.Background(), `SELECT count(*) FROM time_entries WHERE project_id = $1`, fixed).Scan(&n)
		if n != 0 {
			t.Errorf("%d fixed entries visible", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// Eine spätere Umstellung des Projekts ist nicht möglich.
	err = database.WithTenant(context.Background(), e.app, identity.Principal{Issuer: "dev", Subject: userA}, uuid.MustParse(tenantA), func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(context.Background(), `UPDATE projects SET billing = 'hourly'`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("billing is mutable: %v", err)
	}
}

func TestTimer(t *testing.T) {
	e := setupSales(t)
	a, b := e.project("hourly"), e.project("fixed")
	status, body := e.do("POST", "/v1/timer/stop", userA, tenantA, "")
	e.expect(409, status, body)
	status, body = e.do("POST", "/v1/projects/"+a+"/timer", userA, tenantA, `{"description":"Läuft"}`)
	e.expect(201, status, body)
	firstID := body["entry"].(map[string]any)["id"].(string)
	status, body = e.do("POST", "/v1/projects/"+b+"/timer", userA, tenantA, `{}`)
	e.expect(409, status, body)
	status, body = e.do("POST", "/v1/projects/"+a+"/complete", userA, tenantA, "")
	e.expect(409, status, body)
	// Laufende Zeiten sieht der Kunde nicht.
	status, body = e.portal("GET", "/projects/"+a+"/times", "otto", "")
	e.expect(200, status, body)
	if body["total"] != float64(0) {
		t.Fatalf("running entry visible: %v", body)
	}
	status, body = e.do("POST", "/v1/timer/stop", userA, tenantA, "")
	e.expect(200, status, body)
	if body["seconds"].(float64) < 1 || body["billableMinutes"] != float64(15) {
		t.Fatalf("entry: %v", body)
	}
	status, body = e.do("GET", "/v1/timer", userA, tenantA, "")
	e.expect(200, status, body)
	if body["entry"] != nil {
		t.Fatalf("timer: %v", body)
	}

	status, body = e.do("POST", "/v1/projects/"+b+"/timer", userA, tenantA, `{}`)
	e.expect(201, status, body)
	secondID := body["entry"].(map[string]any)["id"].(string)
	status, body = e.do("POST", "/v1/timer/stop", userA, tenantA, `{"entryId":"`+firstID+`"}`)
	e.expect(409, status, body)
	if body["code"] != "timer_changed" {
		t.Fatalf("stale timer: %v", body)
	}
	status, body = e.do("GET", "/v1/timer", userA, tenantA, "")
	e.expect(200, status, body)
	if entry := body["entry"].(map[string]any); entry["id"] != secondID {
		t.Fatalf("a stale stop changed the current timer: %v", body)
	}
	status, body = e.do("POST", "/v1/timer/stop", userA, tenantA, `{"entryId":"`+secondID+`","description":"Fertig","billable":false}`)
	e.expect(200, status, body)
	if body["id"] != secondID || body["description"] != "Fertig" || body["billable"] != false {
		t.Fatalf("stopped entry: %v", body)
	}
	status, body = e.do("POST", "/v1/projects/"+a+"/complete", userA, tenantA, "")
	e.expect(200, status, body)
	e.time(409, a, "2026-11-02T10:00:00+01:00", "2026-11-02T11:00:00+01:00")
	status, body = e.do("POST", "/v1/projects/"+a+"/reopen", userA, tenantA, "")
	e.expect(200, status, body)
}

func TestEntryRules(t *testing.T) {
	e := setupSales(t)
	p := e.project("hourly")
	e.time(422, p, "2026-11-02T10:00:00+01:00", "2026-11-02T10:00:00+01:00")
	e.time(422, p, "2026-11-02T10:00:00+01:00", "2026-11-03T10:00:01+01:00")
	e.time(422, p, "2026-11-02T10:00:00+01:00", time.Now().Add(time.Hour).Format(time.RFC3339))
	entry := e.time(201, p, "2026-11-02T10:00:00+01:00", "2026-11-02T11:00:00+01:00")
	path := "/v1/projects/" + p + "/times/" + entry["id"].(string)
	update := `{"startedAt":"2026-11-02T10:00:00+01:00","endedAt":"2026-11-02T12:00:00+01:00"}`
	status, body := e.do("PUT", path, userA, tenantA, update, "If-Match", `"1"`)
	e.expect(200, status, body)
	status, body = e.do("PUT", path, userA, tenantA, update, "If-Match", `"1"`)
	e.expect(412, status, body)
	// Fremder Mandant, fremdes Projekt, Kollege ohne Verwaltungsrecht.
	status, body = e.do("DELETE", path, userB, tenantB, "")
	e.expect(404, status, body)
	other := e.project("hourly")
	status, body = e.do("DELETE", "/v1/projects/"+other+"/times/"+entry["id"].(string), userA, tenantA, "")
	e.expect(404, status, body)
	ctx := context.Background()
	for _, q := range []string{`UPDATE time_entries SET user_id = (SELECT user_id FROM identities WHERE subject = 'hma-admin')`, `INSERT INTO memberships SELECT '` + tenantA + `', user_id, 'support' FROM identities WHERE subject = 'hma-admin'`, `UPDATE memberships SET role = 'support'`} {
		if _, err := e.owner.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	status, body = e.do("DELETE", path, userA, tenantA, "")
	e.expect(403, status, body)
	status, body = e.do("DELETE", path, userB, tenantA, "")
	e.expect(200, status, body)
	status, body = e.do("GET", "/v1/projects/"+p+"/times", userA, tenantA, "")
	e.expect(200, status, body)
	if body["total"] != float64(0) {
		t.Fatalf("times: %v", body)
	}
	if _, err := e.owner.Exec(ctx, `UPDATE memberships SET role = 'readonly'`); err != nil {
		t.Fatal(err)
	}
	e.time(403, p, "2026-11-02T10:00:00+01:00", "2026-11-02T11:00:00+01:00")
}

func TestTasks(t *testing.T) {
	e := setupSales(t)
	p := e.project("fixed")
	for _, body := range []string{`{"title":"Intern"}`, `{"title":"Sichtbar","public":true,"dueDate":"2026-12-01"}`} {
		status, out := e.do("POST", "/v1/projects/"+p+"/tasks", userA, tenantA, body)
		e.expect(201, status, out)
	}
	status, out := e.portal("GET", "/projects/"+p+"/tasks", "otto", "")
	e.expect(200, status, out)
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "Sichtbar" {
		t.Fatalf("tasks: %v", items)
	}
	id := items[0].(map[string]any)["id"].(string)
	status, out = e.do("PUT", "/v1/projects/"+p+"/tasks/"+id, userA, tenantA, `{"title":"Sichtbar","status":"done","public":false}`, "If-Match", `"1"`)
	e.expect(200, status, out)
	status, out = e.portal("GET", "/projects/"+p+"/tasks", "otto", "")
	e.expect(200, status, out)
	if out["total"] != float64(0) {
		t.Fatalf("tasks: %v", out)
	}
	status, out = e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+e.customer+`","title":"Ohne Angebot","billing":"hourly"}`)
	e.expect(201, status, out)
}

func (e salesEnv) board(project string) map[string][]string {
	e.t.Helper()
	status, out := e.do("GET", "/v1/projects/"+project+"/board", userA, tenantA, "")
	e.expect(200, status, out)
	columns := map[string][]string{}
	for _, i := range out["items"].([]any) {
		i := i.(map[string]any)
		columns[i["status"].(string)] = append(columns[i["status"].(string)], i["title"].(string))
	}
	return columns
}

func TestBoard(t *testing.T) {
	e := setupSales(t)
	p := e.project("fixed")
	path := "/v1/projects/" + p + "/tasks"
	ids := map[string]string{}
	for i, title := range []string{"A", "B", "C", "D"} {
		status, out := e.do("POST", path, userA, tenantA, `{"title":"`+title+`"}`)
		e.expect(201, status, out)
		ids[title] = out["id"].(string)
		if out["number"] != float64(i+1) || out["priority"] != "medium" {
			t.Fatalf("task: %v", out)
		}
	}
	move := func(want int, task, status, before string) {
		t.Helper()
		body := `{"status":"` + status + `"}`
		if before != "" {
			body = `{"status":"` + status + `","before":"` + ids[before] + `"}`
		}
		code, out := e.do("POST", path+"/"+ids[task]+"/move", userA, tenantA, body)
		e.expect(want, code, out)
	}
	check := func(want string) {
		t.Helper()
		if got := fmt.Sprint(e.board(p)); got != want {
			t.Fatalf("board = %s, want %s", got, want)
		}
	}
	move(200, "D", "todo", "B")
	check("map[todo:[A D B C]]")
	move(200, "A", "doing", "")
	move(200, "C", "doing", "A")
	check("map[doing:[C A] todo:[D B]]")
	move(200, "C", "doing", "")
	check("map[doing:[A C] todo:[D B]]")
	// Das Ziel wurde inzwischen verschoben: ans Ende statt Fehler.
	move(200, "B", "doing", "D")
	check("map[doing:[A C B] todo:[D]]")
	move(200, "B", "review", "")
	move(422, "B", "unbekannt", "")
	// Gleichzeitige Züge verlieren keine Aufgabe.
	var wg sync.WaitGroup
	for _, title := range []string{"A", "B", "C", "D"} {
		wg.Go(func() { e.do("POST", path+"/"+ids[title]+"/move", userA, tenantA, `{"status":"done"}`) })
	}
	wg.Wait()
	if got := e.board(p); len(got["done"]) != 4 {
		t.Fatalf("board: %v", got)
	}
	if n := e.count(`SELECT count(DISTINCT position) FROM project_tasks`); n != 4 {
		t.Fatalf("%d positions", n)
	}
	// Ein Verschieben macht ein offenes Formular ungültig.
	code, out := e.do("PUT", path+"/"+ids["A"], userA, tenantA, `{"title":"A"}`, "If-Match", `"1"`)
	e.expect(412, code, out)
	code, out = e.do("POST", path+"/"+ids["A"]+"/move", userB, tenantB, `{"status":"todo"}`)
	e.expect(404, code, out)
	other := e.project("fixed")
	code, out = e.do("POST", "/v1/projects/"+other+"/tasks/"+ids["A"]+"/move", userA, tenantA, `{"status":"todo"}`)
	e.expect(404, code, out)
	code, out = e.do("POST", "/v1/projects/"+p+"/complete", userA, tenantA, "")
	e.expect(200, code, out)
	move(409, "A", "todo", "")
}

func TestTaskDetails(t *testing.T) {
	e := setupSales(t)
	p := e.project("fixed")
	status, members := e.do("GET", "/v1/members", userA, tenantA, "")
	e.expect(200, status, members)
	list := members["items"].([]any)
	if len(list) != 1 {
		t.Fatalf("members: %v", list)
	}
	me := list[0].(map[string]any)["id"].(string)
	status, out := e.do("POST", "/v1/projects/"+p+"/tasks", userA, tenantA, `{"title":"T","description":"Intern","priority":"high","public":true,"assigneeId":"`+me+`"}`)
	e.expect(201, status, out)
	if out["assignee"] == nil || out["description"] != "Intern" {
		t.Fatalf("task: %v", out)
	}
	status, out = e.portal("GET", "/projects/"+p+"/tasks", "otto", "")
	e.expect(200, status, out)
	task := out["items"].([]any)[0].(map[string]any)
	if task["description"] != "" || task["assignee"] != nil || task["assigneeId"] != nil {
		t.Fatalf("portal: %v", task)
	}
	// Fremde Personen lassen sich nicht zuweisen.
	status, out = e.do("POST", "/v1/projects/"+p+"/tasks", userA, tenantA, `{"title":"T","assigneeId":"00000000-0000-7000-8000-000000000012"}`)
	e.expect(422, status, out)
}
