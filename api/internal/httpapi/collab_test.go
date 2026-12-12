package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (e env) raw(method, path, user, tenant, customer, filename string, content []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader(content))
	r.Header.Set("X-Dev-Subject", user)
	r.Header.Set("X-Manduo-Tenant", tenant)
	if customer != "" {
		r.Header.Set("X-Manduo-Customer", customer)
	}
	if filename != "" {
		r.Header.Set("X-Manduo-Filename", mime.QEncoding.Encode("utf-8", filename))
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

// put lädt eine Datei hoch, als Mitarbeiter oder im Portal.
func (p portalEnv) put(want int, user, path, data, filename, content string) map[string]any {
	p.t.Helper()
	customer, base := "", "/v1"
	if user != userA {
		customer, base = p.customer, "/v1/portal"
	}
	w := p.raw("POST", base+path+"?data="+url.QueryEscape(data), user, tenantA, customer, filename, []byte(content))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		p.t.Fatal(err, w.Body)
	}
	p.expect(want, w.Code, out)
	return out
}

func (p portalEnv) as(want int, method, path, body string, headers ...string) map[string]any {
	p.t.Helper()
	status, out := p.do(method, "/v1"+path, userA, tenantA, body, headers...)
	p.expect(want, status, out)
	return out
}

func (p portalEnv) exec(sql string) {
	p.t.Helper()
	if _, err := p.owner.Exec(context.Background(), sql); err != nil {
		p.t.Fatal(err)
	}
}

func TestDocuments(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	internal := p.put(201, userA, "/documents", `{"customerId":"`+p.customer+`","name":"Intern"}`, "intern.txt", "geheim")
	shared := p.put(201, userA, "/documents", `{"customerId":"`+p.customer+`","visibility":"customer","folder":"Verträge"}`, "../../Änderung Vertrag.pdf", "%PDF-1.5 x")
	if shared["filename"] != "Änderung Vertrag.pdf" || shared["mime"] != "application/pdf" || internal["visibility"] != "internal" {
		t.Fatalf("documents: %v %v", shared, internal)
	}
	own := p.put(201, "otto", "/documents", `{"visibility":"internal","retention":10,"customerId":"00000000-0000-7000-8000-000000000002"}`, "skizze.png", "\x89PNG\r\n\x1a\n")
	if own["visibility"] != "customer" || own["customerId"] != p.customer || own["side"] != "customer" || own["mime"] != "image/png" {
		t.Fatalf("portal: %v", own)
	}
	status, list := p.portal("GET", "/documents", "otto", "")
	e.expect(200, status, list)
	if list["total"] != float64(2) {
		t.Fatalf("portal list: %v", list)
	}
	if found := p.as(200, "GET", "/documents?search=intern.txt", ""); found["total"] != float64(1) {
		t.Fatalf("internal document search: %v", found)
	}
	for query, want := range map[string]float64{"intern.txt": 0, "vertrag.pdf": 1} {
		status, found := p.portal("GET", "/documents?search="+query, "otto", "")
		e.expect(200, status, found)
		if found["total"] != want {
			t.Errorf("portal document search %q: %v, want %v", query, found, want)
		}
	}
	status, body := p.portal("GET", "/documents/"+internal["id"].(string), "otto", "")
	e.expect(404, status, body)
	if w := p.raw("GET", "/v1/portal/documents/"+internal["id"].(string)+"/file", "otto", tenantA, p.customer, "", nil); w.Code != 404 {
		t.Fatalf("internal file: %d", w.Code)
	}
	// HTML wird nie als solches ausgeliefert, SVG nur ohne Skripte.
	html := p.put(201, "otto", "/documents", `{}`, "seite.html", "<html><script>alert(1)</script></html>")
	w := p.raw("GET", "/v1/documents/"+html["id"].(string)+"/file?inline", userA, tenantA, "", "", nil)
	if w.Header().Get("Content-Type") != "text/plain" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("headers: %v", w.Header())
	}
	// Versionen.
	id := shared["id"].(string)
	p.put(201, "otto", "/documents/"+id+"/versions", `{}`, "neu.pdf", "%PDF-1.5 y")
	if v := p.as(200, "GET", "/documents/"+id+"/versions", ""); v["total"] != float64(2) {
		t.Fatalf("versions: %v", v)
	}
	for query, want := range map[string]string{"": "%PDF-1.5 y", "?version=1": "%PDF-1.5 x"} {
		if w := p.raw("GET", "/v1/documents/"+id+"/file"+query, userA, tenantA, "", "", nil); w.Body.String() != want {
			t.Errorf("file%s: %q", query, w.Body)
		}
	}
	// Größen, fremde Kunden und Mandanten, Rollen.
	p.put(422, userA, "/documents", `{"customerId":"`+p.customer+`"}`, "leer.txt", "")
	p.put(413, userA, "/documents", `{"customerId":"`+p.customer+`"}`, "gross.bin", strings.Repeat("x", 25<<20+2))
	p.put(422, userA, "/documents", `{"customerId":"`+uuid.NewString()+`"}`, "x.txt", "x")
	status, body = e.do("GET", "/v1/documents/"+id, userB, tenantB, "")
	e.expect(404, status, body)
	p.exec(`UPDATE contacts SET role = 'readonly' WHERE last_name = 'Otto'`)
	p.put(403, "otto", "/documents", `{}`, "x.txt", "x")
}

func TestDocumentRetention(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	free := p.put(201, userA, "/documents", `{"customerId":"`+p.customer+`"}`, "frei.txt", "x")["id"].(string)
	kept := p.put(201, userA, "/documents", `{"customerId":"`+p.customer+`","retention":6}`, "brief.txt", "x")["id"].(string)
	p.as(409, "DELETE", "/documents/"+free, "")
	for _, id := range []string{free, kept} {
		p.as(200, "POST", "/documents/"+id+"/archive", "")
	}
	p.as(200, "DELETE", "/documents/"+free, "")
	if out := p.as(409, "DELETE", "/documents/"+kept, ""); out["code"] != "retained" {
		t.Fatalf("code: %v", out)
	}
	// Die Frist lässt sich nicht nachträglich verkürzen.
	p.as(422, "PUT", "/documents/"+kept, `{"name":"x","retention":0}`)
	// Auch ohne die Prüfung der Anwendung.
	err := database.WithTenant(context.Background(), e.app, identity.Principal{Issuer: "dev", Subject: userA}, uuid.MustParse(tenantA), func(tx pgx.Tx, _ database.Actor) error {
		tag, err := tx.Exec(context.Background(), `DELETE FROM documents`)
		if tag.RowsAffected() != 0 {
			t.Errorf("deleted %d", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	err = database.WithTenant(context.Background(), e.app, identity.Principal{Issuer: "dev", Subject: userA}, uuid.MustParse(tenantA), func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(context.Background(), `UPDATE documents SET retention = 0`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "retention cannot be shortened") {
		t.Fatalf("shorten: %v", err)
	}
	// Auch das Einrichten von sevDesk löscht sie nicht.
	if out := p.as(409, "PUT", "/integrations/sevdesk", `{"token":"0123456789abcdef0123456789abcdef","confirm":"x"}`); out["code"] != "retained" {
		t.Fatalf("connect: %v", out)
	}
	// Ab dem 1. Januar nach sechs vollen Jahren.
	p.exec(`UPDATE documents SET created_at = date_trunc('year', now()) - interval '6 years' + interval '10 days'`)
	p.as(409, "DELETE", "/documents/"+kept, "")
	p.exec(`UPDATE documents SET created_at = date_trunc('year', now()) - interval '7 years' + interval '10 days'`)
	p.as(200, "DELETE", "/documents/"+kept, "")
	if n := e.count(`SELECT count(*) FROM document_versions`); n != 0 {
		t.Fatalf("%d versions left", n)
	}
}

func TestProjectArchiveAndDelete(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	free := p.as(201, "POST", "/projects", `{"customerId":"`+p.customer+`","title":"Frei","billing":"hourly"}`)["id"].(string)
	p.as(201, "POST", "/projects/"+free+"/tasks", `{"title":"A"}`)
	p.as(201, "POST", "/projects/"+free+"/times", `{"startedAt":"2026-11-02T10:00:00+01:00","endedAt":"2026-11-02T11:00:00+01:00"}`)
	ticket := p.as(201, "POST", "/tickets", `{"customerId":"`+p.customer+`","projectId":"`+free+`","type":"support","subject":"S","body":"B"}`)["id"].(string)
	bound := e.project("fixed")
	p.as(409, "DELETE", "/projects/"+free, "")
	p.as(201, "POST", "/projects/"+free+"/timer", `{}`)
	p.as(409, "POST", "/projects/"+free+"/archive", "")
	p.as(200, "POST", "/timer/stop", "")
	for _, id := range []string{free, bound} {
		p.as(200, "POST", "/projects/"+id+"/archive", "")
	}
	// Archivierte sind ausgeblendet und gesperrt.
	for query, want := range map[string]float64{"": 0, "?archived=true": 2, "?archived=all": 2} {
		if l := p.as(200, "GET", "/projects"+query, ""); l["total"] != want {
			t.Errorf("list%s: %v", query, l["total"])
		}
	}
	p.as(409, "PUT", "/projects/"+free, `{"title":"x"}`)
	p.as(409, "POST", "/projects/"+free+"/tasks", `{"title":"x"}`)
	p.as(409, "PUT", "/projects/"+free+"/rate", `{"cents":1}`)
	p.as(409, "POST", "/projects/"+free+"/complete", "")
	// Mit Auftrag: sechs Jahre.
	if out := p.as(409, "DELETE", "/projects/"+bound, ""); out["code"] != "retained" {
		t.Fatalf("code: %v", out)
	}
	if r := p.as(200, "GET", "/projects/"+bound, "")["retainedUntil"]; r == nil || !strings.HasSuffix(r.(string), "-12-31") {
		t.Fatalf("retained until %v", r)
	}
	status, body := e.do("DELETE", "/v1/projects/"+free, userB, tenantB, "")
	e.expect(409, status, body)
	p.as(200, "DELETE", "/projects/"+free, "")
	if n := e.count(`SELECT count(*) FROM time_entries`) + e.count(`SELECT count(*) FROM project_tasks`); n != 0 {
		t.Fatalf("%d rows left", n)
	}
	if t2 := p.as(200, "GET", "/tickets/"+ticket, ""); t2["projectId"] != nil {
		t.Fatalf("ticket: %v", t2)
	}
	p.exec(`UPDATE memberships SET role = 'sales'`)
	p.as(403, "DELETE", "/projects/"+bound, "")
	// Die Anwendung selbst kann nicht an der Prüfung vorbei löschen.
	if _, err := e.app.Exec(context.Background(), `DELETE FROM projects`); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("delete: %v", err)
	}
}

func TestCustomerDelete(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	free := p.as(201, "POST", "/customers", org)["id"].(string)
	p.as(201, "POST", "/customers/"+free+"/contacts", `{"firstName":"A","lastName":"B"}`)
	p.as(409, "DELETE", "/customers/"+free, "")
	p.as(200, "POST", "/customers/"+free+"/archive", "")
	p.as(200, "DELETE", "/customers/"+free, "")
	p.as(404, "GET", "/customers/"+free, "")
	// Versendete Angebote bleiben.
	e.quote(100, "")
	p.as(200, "POST", "/customers/"+p.customer+"/archive", "")
	if out := p.as(409, "DELETE", "/customers/"+p.customer, ""); out["code"] != "retained" {
		t.Fatalf("code: %v", out)
	}
	// Ein noch benutzter Kunde nennt den Grund.
	used := p.as(201, "POST", "/customers", org)["id"].(string)
	p.as(201, "POST", "/projects", `{"customerId":"`+used+`","title":"P","billing":"fixed"}`)
	p.as(200, "POST", "/customers/"+used+"/archive", "")
	if out := p.as(409, "DELETE", "/customers/"+used, ""); out["code"] != "in_use" {
		t.Fatalf("code: %v", out)
	}
}

func TestManagedCustomerDelete(t *testing.T) {
	e := setupSync(t)
	e.connect(token)
	e.run()
	eva := e.customers()["Eva Privat"]["id"].(string)
	e.call(200, "POST", "/customers/"+eva+"/archive", "")
	if out := e.call(409, "DELETE", "/customers/"+eva, ""); out["code"] != "managed_by_sevdesk" {
		t.Fatalf("code: %v", out)
	}
}

func TestTickets(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	status, tk := p.portal("POST", "/tickets", "otto", `{"type":"bug","subject":"Fehler","body":"Geht nicht"}`)
	e.expect(201, status, tk)
	id := tk["id"].(string)
	if tk["status"] != "open" || tk["author"] != "Otto Otto" || !strings.HasPrefix(tk["number"].(string), "TK-") {
		t.Fatalf("ticket: %v", tk)
	}
	p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Nur intern","internal":true}`)
	if s := p.as(200, "GET", "/tickets/"+id, "")["status"]; s != "open" {
		t.Fatalf("internal note changed status to %v", s)
	}
	if s := p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Wir prüfen"}`)["status"]; s != "waiting" {
		t.Fatalf("status: %v", s)
	}
	status, list := p.portal("GET", "/tickets/"+id+"/messages", "otto", "")
	e.expect(200, status, list)
	if list["total"] != float64(2) || strings.Contains(fmt.Sprint(list), "Nur intern") {
		t.Fatalf("messages: %v", list)
	}
	status, body := p.portal("POST", "/tickets/"+id+"/messages", "otto", `{"body":"x","internal":true}`)
	e.expect(422, status, body)
	status, tk = p.portal("POST", "/tickets/"+id+"/messages", "muster", `{"body":"Danke"}`)
	e.expect(201, status, tk)
	if tk["status"] != "open" || tk["assigneeId"] != nil {
		t.Fatalf("ticket: %v", tk)
	}
	// Ohne WHERE der Anwendung.
	err := database.WithPortal(context.Background(), e.app, identity.Principal{Issuer: "dev", Subject: "otto"}, uuid.MustParse(tenantA), uuid.MustParse(p.customer), func(tx pgx.Tx, _ database.Actor) error {
		var n int
		err := tx.QueryRow(context.Background(), `SELECT count(*) FROM ticket_messages WHERE internal`).Scan(&n)
		if n != 0 {
			t.Errorf("%d internal notes visible", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	me := p.as(200, "GET", "/members", "")["items"].([]any)[0].(map[string]any)["id"].(string)
	version := func() string { return etag(int(p.as(200, "GET", "/tickets/"+id, "")["version"].(float64))) }
	p.as(200, "PUT", "/tickets/"+id, `{"status":"in_progress","priority":"high","assigneeId":"`+me+`"}`, "If-Match", version())
	p.as(412, "PUT", "/tickets/"+id, `{"status":"open","priority":"high"}`, "If-Match", `"1"`)
	p.as(422, "PUT", "/tickets/"+id, `{"status":"open","priority":"high","assigneeId":"00000000-0000-7000-8000-000000000012"}`, "If-Match", version())
	status, tk = p.portal("GET", "/tickets/"+id, "otto", "")
	e.expect(200, status, tk)
	if tk["assignee"] != nil || tk["assigneeId"] != nil {
		t.Fatalf("portal: %v", tk)
	}
	// Beide Seiten können einen Anhang am Ticket ablegen und gegenseitig abrufen.
	upload := p.put(201, "otto", "/documents", `{"ticketId":"`+id+`"}`, "log.txt", "log")
	reply := p.put(201, userA, "/documents", `{"customerId":"`+p.customer+`","ticketId":"`+id+`","visibility":"customer"}`, "hilfe.txt", "hilfe")
	status, body = p.portal("GET", "/documents?ticket="+id, "muster", "")
	e.expect(200, status, body)
	if body["total"] != float64(2) {
		t.Fatalf("attachments: %v", body)
	}
	if w := p.raw("GET", "/v1/documents/"+upload["id"].(string)+"/file", userA, tenantA, "", "", nil); w.Code != 200 || w.Body.String() != "log" {
		t.Fatalf("customer attachment: %d %q", w.Code, w.Body.String())
	}
	if w := p.raw("GET", "/v1/portal/documents/"+reply["id"].(string)+"/file", "otto", tenantA, p.customer, "", nil); w.Code != 200 || w.Body.String() != "hilfe" {
		t.Fatalf("staff attachment: %d %q", w.Code, w.Body.String())
	}
	status, tk = p.portal("POST", "/tickets/"+id+"/close", "otto", "")
	e.expect(200, status, tk)
	p.as(409, "DELETE", "/tickets/"+id, "")
	p.as(200, "POST", "/tickets/"+id+"/archive", "")
	p.as(409, "POST", "/tickets/"+id+"/messages", `{"body":"x"}`)
	p.as(200, "DELETE", "/tickets/"+id, "")
	if n := e.count(`SELECT count(*) FROM ticket_messages`); n != 0 {
		t.Fatalf("%d messages left", n)
	}
	if n := e.count(`SELECT count(*) FROM documents`); n != 2 {
		t.Fatal("attachment lost")
	}
	status, body = e.do("GET", "/v1/tickets", userB, tenantB, "")
	e.expect(200, status, body)
	if body["total"] != float64(0) {
		t.Fatal("ticket of another tenant")
	}
}

func TestTicketQueuesAndFirstResponse(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	status, ticket := p.portal("POST", "/tickets", "otto", `{"type":"billing","subject":"Rechnung","body":"Bitte prüfen"}`)
	e.expect(201, status, ticket)
	if ticket["type"] != "billing" || ticket["responseDueAt"] != nil {
		t.Fatalf("portal ticket: %v", ticket)
	}
	id := ticket["id"].(string)
	if _, err := e.owner.Exec(context.Background(), `UPDATE tickets SET created_at=now()-interval '25 hours' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	checkQueue := func(queue string, want float64) {
		t.Helper()
		if got := p.as(200, "GET", "/tickets?queue="+queue, "")["total"]; got != want {
			t.Fatalf("queue %s has %v tickets, want %v", queue, got, want)
		}
	}
	checkQueue("new", 1)
	p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Nur intern","internal":true}`)
	if got := p.as(200, "GET", "/tickets/"+id, "")["responseDueAt"]; got == nil {
		t.Fatal("internal note cleared first response deadline")
	}
	checkQueue("due", 1)
	p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Wir prüfen"}`)
	if got := p.as(200, "GET", "/tickets/"+id, "")["responseDueAt"]; got != nil {
		t.Fatalf("public reply retained first response deadline: %v", got)
	}
	checkQueue("due", 0)
	checkQueue("waiting", 1)
}

func TestTicketSearchVisibility(t *testing.T) {
	p, _ := setupPortal(t)
	status, ticket := p.portal("POST", "/tickets", "muster", `{"type":"message","subject":"Rückfrage","body":"Öffentliche Kennung"}`)
	p.expect(201, status, ticket)
	id := ticket["id"].(string)
	p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Interne Kennung","internal":true}`)
	p.as(201, "POST", "/tickets/"+id+"/messages", `{"body":"Öffentliche Kennung bestätigt"}`)

	other := p.as(201, "POST", "/customers", `{"kind":"organization","name":"Andere AG"}`)
	p.as(201, "POST", "/tickets", fmt.Sprintf(`{"customerId":%q,"type":"support","subject":"Rückfrage","body":"Andere Kennung"}`, other["id"]))

	for _, tc := range []struct {
		query  string
		staff  float64
		portal float64
	}{
		{"ÖFFENTLICHE KENNUNG", 1, 1}, // Zwei Nachrichten, ein Ticket.
		{"interne kennung", 1, 0},
		{"andere kennung", 1, 0},
		{"nicht vorhanden", 0, 0},
	} {
		path := "/tickets?type=message,support&search=" + url.QueryEscape(tc.query)
		if got := p.as(200, "GET", path, "")["total"]; got != tc.staff {
			t.Errorf("staff search %q: got %v, want %v", tc.query, got, tc.staff)
		}
		status, result := p.portal("GET", path, "muster", "")
		p.expect(200, status, result)
		if got := result["total"]; got != tc.portal {
			t.Errorf("portal search %q: got %v, want %v", tc.query, got, tc.portal)
		}
	}
	status, result := p.do("GET", "/v1/tickets?search="+url.QueryEscape("öffentliche kennung"), userB, tenantB, "")
	p.expect(200, status, result)
	if result["total"] != float64(0) {
		t.Fatalf("tenant B search: %v", result)
	}
}

func TestBrandKit(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	kit := "/customers/" + p.customer + "/brand-kit"
	p.as(404, "GET", kit, "")
	status, missing := p.portal("GET", "/brand-kit", "otto", "")
	e.expect(404, status, missing)
	p.put(404, "otto", "/brand-kit", `{"kind":"color","variant":"primary","name":"Blau","data":{"hex":"#0000FF"}}`, "", "")
	if page := p.as(200, "GET", "/customers?brandKit=true", ""); page["total"] != float64(0) {
		t.Fatalf("unexpected automatically enabled kit: %v", page)
	}
	for range 2 {
		if created := p.as(200, "PUT", kit, ""); len(created["items"].([]any)) != 0 {
			t.Fatalf("expected an empty kit: %v", created)
		}
	}
	if page := p.as(200, "GET", "/customers?brandKit=true", ""); page["total"] != float64(1) {
		t.Fatalf("expected one enabled kit: %v", page)
	}
	status, me := p.portal("GET", "/me", "otto", "")
	e.expect(200, status, me)
	if customer := me["customer"].(map[string]any); customer["brandKitEnabled"] != true {
		t.Fatalf("expected an enabled kit in the portal: %v", customer)
	}
	oneItem := p.put(201, userA, kit, `{"kind":"color","variant":"primary","name":"Testfarbe","data":{"hex":"#112233"}}`, "", "")
	itemID := oneItem["items"].([]any)[0].(map[string]any)["id"].(string)
	if emptied := p.as(200, "DELETE", "/brand-items/"+itemID, ""); len(emptied["items"].([]any)) != 0 {
		t.Fatalf("expected the enabled kit to remain after removing its last item: %v", emptied)
	}

	p.put(201, userA, kit, `{"kind":"logo","variant":"primary","name":"Hauptlogo","data":{"background":"light"}}`, "logo.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	p.put(201, userA, kit, `{"kind":"logo","variant":"primary","name":"Hauptlogo"}`, "logo.png", "\x89PNG\r\n\x1a\n")
	p.put(201, userA, kit, `{"kind":"color","variant":"primary","name":"Blau","data":{"hex":"0a3d62","cmyk":"90/60/30/20","pantone":"302 C"}}`, "", "")
	p.put(201, "otto", "/brand-kit", `{"kind":"font","variant":"heading","name":"Inter","data":{"source":"https://rsms.me/inter","weights":"400, 700"}}`, "", "")
	for _, bad := range []struct{ data, file, content string }{
		{`{"kind":"color","variant":"primary","name":"x","data":{"hex":"rot"}}`, "", ""},
		{`{"kind":"logo","variant":"primary","name":"x"}`, "", ""},
		{`{"kind":"logo","variant":"gibtsnicht","name":"x"}`, "a.svg", "<svg/>"},
		{`{"kind":"logo","variant":"primary","name":"x"}`, "a.exe", "MZ"},
		{`{"kind":"font","variant":"body","name":"x","data":{"source":"javascript:alert(1)"}}`, "", ""},
		{`{"kind":"unbekannt","name":"x"}`, "", ""},
	} {
		p.put(422, userA, kit, bad.data, bad.file, bad.content)
	}
	status, got := p.portal("GET", "/brand-kit", "otto", "")
	e.expect(200, status, got)
	items := got["items"].([]any)
	if len(items) != 4 {
		t.Fatalf("items: %v", items)
	}
	var staffItem, own, svg string
	for _, i := range items {
		i := i.(map[string]any)
		switch {
		case i["side"] == "customer":
			own = i["id"].(string)
		case i["mime"] == "image/svg+xml":
			staffItem, svg = i["id"].(string), i["documentId"].(string)
		case i["kind"] == "color" && i["data"].(map[string]any)["hex"] != "#0A3D62":
			t.Fatalf("color: %v", i)
		}
	}
	// SVG wird angezeigt, aber ohne Skripte.
	w := p.raw("GET", "/v1/portal/documents/"+svg+"/file?inline", "otto", tenantA, p.customer, "", nil)
	if csp := w.Header().Get("Content-Security-Policy"); w.Code != 200 || !strings.Contains(csp, "sandbox;") || strings.Contains(csp, "script-src") {
		t.Fatalf("svg: %d %v", w.Code, w.Header())
	}
	// Brand-Dateien tauchen nicht in den Dokumenten auf.
	if l := p.as(200, "GET", "/documents", ""); l["total"] != float64(0) {
		t.Fatalf("documents: %v", l)
	}
	status, link := p.portal("GET", "/brand-kit/archive-link", "otto", "")
	e.expect(200, status, link)
	for _, archive := range []*httptest.ResponseRecorder{
		p.raw("GET", "/v1/portal/brand-kit/archive", "otto", tenantA, p.customer, "", nil),
		p.raw("POST", "/v1/downloads/redeem", "", "", "", "", []byte(fmt.Sprintf(`{"token":%q}`, link["token"]))),
	} {
		if archive.Code != 200 || archive.Header().Get("Content-Type") != "application/zip" {
			t.Fatalf("archive response: %d %v", archive.Code, archive.Header())
		}
		z, err := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, f := range z.File {
			names[f.Name] = true
		}
		if !names["Logos/primary/logo.svg"] || !names["Logos/primary/logo.png"] || !names["Farben/Farben.txt"] {
			t.Fatalf("archive: %v", names)
		}
	}
	// Im Portal nur Eigenes löschen.
	status, body := p.portal("DELETE", "/brand-items/"+staffItem, "otto", "")
	e.expect(403, status, body)
	status, body = p.portal("DELETE", "/brand-items/"+own, "otto", "")
	e.expect(200, status, body)
	p.as(200, "DELETE", "/brand-items/"+staffItem, "")
	if n := e.count(`SELECT count(*) FROM documents`); n != 1 {
		t.Fatalf("%d files", n)
	}
	status, body = e.do("GET", "/v1"+kit, userB, tenantB, "")
	e.expect(404, status, body)
	p.exec(`UPDATE contacts SET role = 'readonly' WHERE last_name = 'Otto'`)
	p.put(403, "otto", "/brand-kit", `{"kind":"color","variant":"primary","name":"x","data":{"hex":"#000000"}}`, "", "")
}

func TestSearchAndFilters(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv
	p.as(201, "POST", "/customers", `{"kind":"person","firstName":"Eva","lastName":"Privat","city":"Köln"}`)
	e.quote(100, "")
	p.as(201, "POST", "/quotes", quoteBody(p.customer, 100, ""))
	for path, want := range map[string]float64{
		"/customers?kind=person": 1, "/customers?kind=person,organization": 2, "/customers?kind=person&search=k%C3%B6ln": 1, "/customers?kind=organization&search=privat": 0,
		"/customers?kind=x'%20OR%201=1": 0, "/customers?search=%25": 0, "/customers?unbekannt=1": 2,
		"/quotes?status=draft": 1, "/quotes?status=sent": 1, "/quotes?status=sent,draft": 2, "/quotes?search=AN-": 1,
		"/customers/" + p.customer + "/contacts?role=admin": 1, "/customers/" + p.customer + "/contacts?search=otto%20otto": 1,
		"/invoices?status=overdue": 0, "/external-quotes?status=open&search=x": 0, "/orders?search=x": 0, "/requests?status=open": 0,
		"/tickets?assignee=none&status=open": 0, "/documents?type=pdf": 0, "/projects?billing=hourly": 0, "/integrations/sevdesk/runs?result=error": 0,
	} {
		if l := p.as(200, "GET", path, ""); l["total"] != want {
			t.Errorf("%s: %v, want %v", path, l["total"], want)
		}
	}
	p.as(400, "GET", "/customers?search="+strings.Repeat("x", 201), "")
	// Filter umgehen keine Sichtbarkeit.
	status, body := p.portal("GET", "/quotes?status=draft", "otto", "")
	e.expect(200, status, body)
	if body["total"] != float64(0) {
		t.Fatal("drafts visible")
	}
}

func TestProjectConversation(t *testing.T) {
	p, _ := setupPortal(t)
	otto := p.addOtto()
	project := p.as(201, "POST", "/projects", fmt.Sprintf(`{"customerId":%q,"title":"Chat","billing":"fixed"}`, p.customer))
	path := "/projects/" + project["id"].(string) + "/messages"
	headers := []string{"Idempotency-Key", "project-message"}
	message := p.as(201, "POST", path, `{"body":"Öffentliche Antwort"}`, headers...)
	if retry := p.as(201, "POST", path, `{"body":"Öffentliche Antwort"}`, headers...); retry["id"] != message["id"] {
		t.Fatal("duplicate message on retry")
	}
	p.as(201, "POST", path, `{"body":"Für das Team","internal":true}`)
	status, out := p.portal("POST", path, "otto", `{"body":"Vielen Dank"}`)
	p.expect(201, status, out)
	if out["own"] != true || out["side"] != "customer" {
		t.Fatalf("author: %v", out)
	}
	status, out = p.portal("POST", path, "otto", `{"body":"Interne Nachricht","internal":true}`)
	p.expect(422, status, out)
	status, out = p.portal("GET", path, "muster", "")
	p.expect(200, status, out)
	if out["total"] != float64(2) || strings.Contains(fmt.Sprint(out), "Für das Team") {
		t.Fatalf("public project conversation: %v", out)
	}
	if staff := p.as(200, "GET", path, ""); staff["total"] != float64(3) {
		t.Fatalf("staff project conversation: %v", staff)
	}
	other := p.as(201, "POST", "/customers", `{"kind":"organization","name":"Andere Firma"}`)
	otherProject := p.as(201, "POST", "/projects", fmt.Sprintf(`{"customerId":%q,"title":"Privat","billing":"fixed"}`, other["id"]))
	status, out = p.portal("GET", "/projects/"+otherProject["id"].(string)+"/messages", "otto", "")
	p.expect(404, status, out)
	p.exec("UPDATE contacts SET role = 'readonly' WHERE id = '" + otto + "'")
	status, out = p.portal("POST", path, "otto", `{"body":"Kein Schreibzugriff"}`)
	p.expect(403, status, out)
	p.as(200, "POST", "/projects/"+project["id"].(string)+"/archive", "")
	p.as(409, "POST", path, `{"body":"Zu spät"}`)
}

func TestDocumentContactAccess(t *testing.T) {
	p, muster := setupPortal(t)
	otto := p.addOtto()
	otherCustomer := p.as(201, "POST", "/customers", `{"kind":"organization","name":"Andere AG"}`)
	other := portalEnv{env: p.env, customer: otherCustomer["id"].(string)}
	foreign := other.staff(201, "POST", "/contacts",
		`{"firstName":"Externer","lastName":"Kontakt","email":"fremd@example.invalid"}`)["id"].(string)
	other.accept(200, "foreign", tenantA, other.staff(201, "POST", "/contacts/"+foreign+"/invitation", "")["token"].(string))

	doc := p.put(201, userA, "/documents", fmt.Sprintf(`{"customerId":%q,"visibility":"customer","name":"Entwurf"}`, p.customer), "entwurf.txt", "alt")
	id := doc["id"].(string)
	path := "/documents/" + id
	p.put(201, userA, path+"/versions", `{}`, "entwurf-neu.txt", "neu")
	p.as(422, "PUT", path+"/access", `{"visibility":"contacts","contactIds":[]}`)
	p.as(200, "PUT", path+"/access", fmt.Sprintf(`{"visibility":"contacts","contactIds":[%q]}`, muster))
	p.as(422, "PUT", path+"/access", fmt.Sprintf(`{"visibility":"contacts","contactIds":[%q,%q]}`, muster, foreign))

	check := func(user string, want, visible int) {
		t.Helper()
		status, body := p.portal("GET", "/documents?search=Entwurf", user, "")
		p.expect(200, status, body)
		if body["total"] != float64(visible) {
			t.Fatalf("search for %s: %v", user, body)
		}
		for _, suffix := range []string{"", "/versions"} {
			status, out := p.portal("GET", path+suffix, user, "")
			p.expect(want, status, out)
		}
		file := p.raw("GET", "/v1/portal"+path+"/file?version=1", user, tenantA, p.customer, "", nil)
		if file.Code != want || (want == 200 && file.Body.String() != "alt") {
			t.Fatalf("file for %s: %d %q", user, file.Code, file.Body.String())
		}
	}
	check("muster", 200, 1)
	check("otto", 404, 0)
	p.as(200, "PUT", path, `{"name":"Entwurf aktualisiert","retention":0}`)
	check("otto", 404, 0)
	p.as(200, "POST", path+"/archive", "")
	check("muster", 404, 0)
	p.as(200, "POST", path+"/restore", "")
	check("muster", 200, 1)
	p.as(200, "PUT", path+"/access", fmt.Sprintf(`{"visibility":"contacts","contactIds":[%q,%q]}`, otto, otto))
	check("muster", 404, 0)
	check("otto", 200, 1)
	p.as(200, "PUT", path+"/access", `{"visibility":"customer"}`)
	check("muster", 200, 1)
	check("otto", 200, 1)
	p.as(200, "PUT", path+"/access", `{"visibility":"internal"}`)
	check("muster", 404, 0)
	check("otto", 404, 0)
}
