package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
)

// fakeOutlook ist ein Graph-Ersatz mit einem Kalender, der Manduo-Termine mitführt.
type fakeOutlook struct {
	mu         sync.Mutex
	busy       [][2]time.Time
	events     map[string][2]time.Time
	created    []map[string]any
	cancelled  []string
	failView   bool
	failCreate bool
	mailboxes  []string
	clients    []string
	grants     []string
	createdIn  []string
	// eventMailbox ordnet angelegte Termine ihrem Postfach zu; calendarView liefert nur diese.
	eventMailbox map[string]string
	scopes       []string
	revoked      bool
}

func (f *fakeOutlook) handler() http.Handler {
	mux := http.NewServeMux()
	// Anmeldung: Der Code benennt das Konto; Zugriffs- und Refresh-Token tragen es weiter.
	mux.HandleFunc("POST /{tenant}/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = r.ParseForm()
		f.clients = append(f.clients, r.Form.Get("client_id"))
		f.grants = append(f.grants, r.Form.Get("grant_type"))
		f.scopes = append(f.scopes, r.Form.Get("scope"))
		account := strings.TrimPrefix(r.Form.Get("code"), "code-")
		if r.Form.Get("grant_type") == "refresh_token" {
			account = strings.TrimPrefix(r.Form.Get("refresh_token"), "rt-")
			if f.revoked {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"AADSTS50173: The provided grant has expired."}`))
				return
			}
		}
		claims := base64.RawURLEncoding.EncodeToString([]byte(`{"tid":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}`))
		_, _ = w.Write([]byte(`{"access_token":"at-` + account + `","refresh_token":"rt-` + account + `","expires_in":3600,"id_token":"x.` + claims + `.y"}`))
	})
	mux.HandleFunc("GET /v1.0/me", func(w http.ResponseWriter, r *http.Request) {
		accounts := map[string]string{
			"service": `{"id":"svc-id","displayName":"Manduo Dienstkonto","mail":"manduo@contoso.com"}`,
			"admin":   `{"id":"admin-id","displayName":"Chefin","mail":"chefin@contoso.com"}`,
			"sales":   `{"id":"sales-id","displayName":"Max Muster","mail":null,"userPrincipalName":"max@contoso.com"}`,
		}
		body, found := accounts[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer at-")]
		if !found {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(body))
	})
	mux.HandleFunc("GET /v1.0/users", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("$filter"), "'team'") {
			_, _ = w.Write([]byte(`{"value":[]}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer at-service" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"value":[{"id":"team-id","displayName":"Team-Kalender","mail":"team@contoso.com"},{"id":"x","displayName":"Ohne Postfach","mail":null}]}`))
	})
	mux.HandleFunc("GET /v1.0/users/{mailbox}/calendar/calendarView", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.mailboxes = append(f.mailboxes, r.PathValue("mailbox"))
		if f.failView {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		items := []string{}
		item := func(id string, iv [2]time.Time) string {
			return fmt.Sprintf(`{"id":%q,"showAs":"busy","start":{"dateTime":%q,"timeZone":"UTC"},"end":{"dateTime":%q,"timeZone":"UTC"}}`,
				id, iv[0].UTC().Format("2006-01-02T15:04:05.0000000"), iv[1].UTC().Format("2006-01-02T15:04:05.0000000"))
		}
		for i, iv := range f.busy {
			items = append(items, item(fmt.Sprintf("external-%d", i), iv))
		}
		for id, iv := range f.events {
			if f.eventMailbox[id] == r.PathValue("mailbox") {
				items = append(items, item(id, iv))
			}
		}
		_, _ = w.Write([]byte(`{"value":[` + strings.Join(items, ",") + `]}`))
	})
	mux.HandleFunc("POST /v1.0/users/{mailbox}/calendar/events", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.failCreate {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"ErrorAccessDenied","message":"Access is denied."}}`))
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.created = append(f.created, body)
		f.createdIn = append(f.createdIn, r.PathValue("mailbox"))
		f.eventMailbox[fmt.Sprintf("evt-%d", len(f.created))] = r.PathValue("mailbox")
		id := fmt.Sprintf("evt-%d", len(f.created))
		start, _ := time.Parse("2006-01-02T15:04:05.0000000", body["start"].(map[string]any)["dateTime"].(string))
		end, _ := time.Parse("2006-01-02T15:04:05.0000000", body["end"].(map[string]any)["dateTime"].(string))
		f.events[id] = [2]time.Time{start, end}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"` + id + `","onlineMeeting":{"joinUrl":"https://teams.microsoft.com/l/meetup-join/` + id + `"}}`))
	})
	mux.HandleFunc("PATCH /v1.0/users/{mailbox}/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		start, _ := time.Parse("2006-01-02T15:04:05.0000000", body["start"].(map[string]any)["dateTime"].(string))
		end, _ := time.Parse("2006-01-02T15:04:05.0000000", body["end"].(map[string]any)["dateTime"].(string))
		f.events[r.PathValue("id")] = [2]time.Time{start, end}
		_, _ = w.Write([]byte(`{"id":"` + r.PathValue("id") + `"}`))
	})
	mux.HandleFunc("POST /v1.0/users/{mailbox}/events/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.cancelled = append(f.cancelled, r.PathValue("id"))
		delete(f.events, r.PathValue("id"))
		w.WriteHeader(http.StatusAccepted)
	})
	return mux
}

func TestOutlookCalendarBooking(t *testing.T) {
	e := setup(t)
	fake := &fakeOutlook{events: map[string][2]time.Time{}, eventMailbox: map[string]string{}}
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	g := msgraph.New()
	g.LoginURL, g.GraphURL = srv.URL, srv.URL+"/v1.0"
	t.Cleanup(outlook.UseGraph(g))

	ok := func(want, got int, body map[string]any) {
		t.Helper()
		if want != got {
			t.Fatalf("status %d, want %d: %+v", got, want, body)
		}
	}

	const callback = "https://app.example/integrationen/outlook/callback"
	connect := func(user, app string) (int, map[string]any) {
		return e.do("POST", "/v1/integrations/outlook/connect", user, tenantA, `{"redirectUri":"`+callback+`","app":"`+app+`"}`)
	}
	restorePlatform := outlook.UsePlatform(outlook.Platforms{})
	st, body := connect(userA, "shared")
	ok(http.StatusServiceUnavailable, st, body)
	restorePlatform()
	const sharedClient, personalClient = "11111111-2222-3333-4444-555555555555", "66666666-7777-8888-9999-000000000000"
	t.Cleanup(outlook.UsePlatform(outlook.Platforms{
		Shared:   outlook.Platform{ClientID: sharedClient, ClientSecret: "s3cret"},
		Personal: outlook.Platform{ClientID: personalClient, ClientSecret: "p3rsonal"},
	}))
	st, body = e.do("POST", "/v1/integrations/outlook/connect", userA, tenantA, `{"redirectUri":"`+callback+`?x=1","app":"shared"}`)
	ok(http.StatusUnprocessableEntity, st, body)

	// signIn startet die Anmeldung und prüft die delegierten Berechtigungen der jeweiligen App.
	signIn := func(user, app, client, scope string) string {
		t.Helper()
		st, body := connect(user, app)
		ok(http.StatusOK, st, body)
		u, err := url.Parse(body["url"].(string))
		q := u.Query()
		if err != nil || u.Path != "/organizations/oauth2/v2.0/authorize" || q.Get("client_id") != client ||
			q.Get("redirect_uri") != callback || q.Get("code_challenge_method") != "S256" ||
			!strings.Contains(q.Get("scope"), "offline_access") || !strings.Contains(q.Get("scope"), scope) {
			t.Fatalf("authorize url: %v", body["url"])
		}
		return q.Get("state")
	}
	finish := func(user, state, code string) (int, map[string]any) {
		return e.do("POST", "/v1/integrations/outlook/callback", user, tenantA, `{"state":"`+state+`","code":"`+code+`"}`)
	}

	// Gruppenkalender: Ein Admin meldet das Dienstkonto an.
	sharedState := signIn(userA, "shared", sharedClient, "Calendars.ReadWrite.Shared")
	st, body = finish(userA, "falsch", "code-service")
	ok(http.StatusUnprocessableEntity, st, body)
	st, body = finish(userA, sharedState, "code-service")
	ok(http.StatusOK, st, body)
	if body["app"] != "shared" || body["shared"].(map[string]any)["accountEmail"] != "manduo@contoso.com" {
		t.Fatalf("shared connect: %+v", body)
	}
	if fake.grants[len(fake.grants)-1] != "authorization_code" || fake.clients[len(fake.clients)-1] != sharedClient {
		t.Fatalf("token exchange: %v %v", fake.grants, fake.clients)
	}
	// Ein Zufallswert gilt nur einmal.
	st, body = finish(userA, sharedState, "code-service")
	ok(http.StatusUnprocessableEntity, st, body)
	st, body = e.do("POST", "/v1/integrations/outlook/apps/shared/test", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	if body["ok"] != true {
		t.Fatalf("shared test: %+v", body)
	}
	st, body = e.do("GET", "/v1/integrations/outlook/mailboxes?q=team", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != "team-id" {
		t.Fatalf("mailboxes: %+v", body)
	}
	st, shared := e.do("POST", "/v1/integrations/outlook/calendars", userA, tenantA, `{"mailbox":"team@contoso.com","displayName":"Team-Kalender","graphId":"team-id"}`)
	ok(http.StatusCreated, st, shared)
	sharedID := shared["id"].(string)

	// Persönlicher Kalender: Jeder meldet sich mit dem eigenen Konto an, auch ohne Adminrechte.
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, '00000000-0000-7000-8000-000000000012', 'sales')`, tenantA); err != nil {
		t.Fatal(err)
	}
	st, body = connect(userB, "shared")
	ok(http.StatusForbidden, st, body)
	adminState := signIn(userA, "personal", personalClient, "Calendars.ReadWrite")
	salesState := signIn(userB, "personal", personalClient, "Calendars.ReadWrite")
	// Den Zufallswert eines anderen Mitarbeiters kann niemand einlösen.
	st, body = finish(userB, adminState, "code-sales")
	ok(http.StatusUnprocessableEntity, st, body)
	st, body = finish(userA, adminState, "code-admin")
	ok(http.StatusOK, st, body)
	if p := body["personal"].(map[string]any); p["mailbox"] != "chefin@contoso.com" || p["kind"] != "personal" {
		t.Fatalf("personal: %+v", body)
	}
	st, body = finish(userB, salesState, "code-sales")
	ok(http.StatusOK, st, body)
	if body["personal"].(map[string]any)["mailbox"] != "max@contoso.com" {
		t.Fatalf("sales personal: %+v", body)
	}
	st, body = e.do("POST", "/v1/integrations/outlook/calendars", userB, tenantA, `{"mailbox":"other@contoso.com"}`)
	ok(http.StatusForbidden, st, body)
	st, body = e.do("DELETE", "/v1/integrations/outlook/calendars/"+sharedID, userB, tenantA, "")
	ok(http.StatusForbidden, st, body)
	st, overview := e.do("GET", "/v1/integrations/outlook", userB, tenantA, "")
	ok(http.StatusOK, st, overview)
	if len(overview["calendars"].([]any)) != 3 || overview["personal"].(map[string]any)["mailbox"] != "max@contoso.com" || overview["canManage"] != false {
		t.Fatalf("overview: %+v", overview)
	}
	// Tokens liegen nur verschlüsselt in der Datenbank.
	var leaked bool
	if err := e.owner.QueryRow(context.Background(), `
SELECT EXISTS (SELECT 1 FROM outlook_calendars WHERE position('rt-sales'::bytea IN refresh_token_encrypted) > 0)
    OR EXISTS (SELECT 1 FROM outlook_app_registrations WHERE position('rt-service'::bytea IN refresh_token_encrypted) > 0)`).Scan(&leaked); err != nil || leaked {
		t.Fatalf("plain refresh token stored: %v %v", leaked, err)
	}

	// Abgelaufenes Zugriffstoken wird per Refresh-Token erneuert.
	if _, err := e.owner.Exec(context.Background(), `UPDATE outlook_app_registrations SET access_expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	grants := len(fake.grants)
	st, body = e.do("POST", "/v1/integrations/outlook/calendars/"+sharedID+"/test", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	if body["ok"] != true || len(fake.grants) != grants+1 || fake.grants[grants] != "refresh_token" ||
		!strings.Contains(fake.scopes[grants], "Calendars.ReadWrite.Shared") {
		t.Fatalf("refresh: %+v grants %v", body, fake.grants)
	}
	// Widerrufene Anmeldung: Der Kalender meldet, dass neu verbunden werden muss.
	if _, err := e.owner.Exec(context.Background(), `UPDATE outlook_calendars SET access_expires_at = now() - interval '1 minute' WHERE kind = 'personal'`); err != nil {
		t.Fatal(err)
	}
	fake.revoked = true
	st, body = e.do("POST", "/v1/integrations/outlook/calendars/"+overview["personal"].(map[string]any)["id"].(string)+"/test", userB, tenantA, "")
	ok(http.StatusOK, st, body)
	if body["ok"] != false || !strings.Contains(body["error"].(string), "erneut verbinden") {
		t.Fatalf("revoked: %+v", body)
	}
	fake.revoked = false

	st, ev := e.do("POST", "/v1/booking/event-types", userA, tenantA, `{
		"slug": "beratung", "title": "Beratung", "durationMinutes": 30, "slotIntervalMinutes": 30,
		"locationType": "video", "outlookCalendarId": "`+sharedID+`"
	}`)
	ok(http.StatusCreated, st, ev)
	if ev["outlookCalendarId"] != sharedID || ev["teamsMeeting"] != true {
		t.Fatalf("event type: %+v", ev)
	}
	st, body = e.do("PUT", "/v1/booking/availability", userA, tenantA, `{"items":[
		{"weekday":0,"startMinute":540,"endMinute":720},{"weekday":1,"startMinute":540,"endMinute":720},
		{"weekday":2,"startMinute":540,"endMinute":720},{"weekday":3,"startMinute":540,"endMinute":720},
		{"weekday":4,"startMinute":540,"endMinute":720},{"weekday":5,"startMinute":540,"endMinute":720},
		{"weekday":6,"startMinute":540,"endMinute":720}]}`)
	ok(http.StatusOK, st, body)

	berlin, _ := time.LoadLocation("Europe/Berlin")
	day := time.Now().In(berlin).AddDate(0, 0, 5)
	at := func(h, m int) time.Time { return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, berlin) }
	fake.busy = [][2]time.Time{{at(10, 0), at(11, 0)}}

	_, me := e.do("GET", "/v1/me", userA, tenantA, "")
	base := "/v1/public/booking/" + me["tenantSlug"].(string) + "/beratung"
	dateKey := day.Format(time.DateOnly)
	slots := func() []string {
		t.Helper()
		st, body := e.do("GET", base+"/slots?from="+dateKey+"&to="+dateKey, "", "", "")
		ok(http.StatusOK, st, body)
		out := []string{}
		for _, s := range body["slots"].([]any) {
			out = append(out, s.(map[string]any)["label"].(string))
		}
		return out
	}
	if got := strings.Join(slots(), ","); got != "09:00,09:30,11:00,11:30" {
		t.Fatalf("Outlook-Termin 10–11 Uhr muss Slots blockieren, got %s", got)
	}
	if fake.mailboxes[len(fake.mailboxes)-1] != "team-id" {
		t.Fatalf("queried mailbox %v", fake.mailboxes)
	}

	book := func(start time.Time) (int, map[string]any) {
		return e.do("POST", base+"/book", "", "", `{"startsAt":"`+start.Format(time.RFC3339)+`","guestName":"Erika Muster","guestEmail":"erika@example.com"}`)
	}
	// Direktbuchung eines in Outlook belegten Zeitraums wird abgelehnt.
	st, body = book(at(10, 0))
	ok(http.StatusConflict, st, body)

	st, receipt := book(at(9, 0))
	ok(http.StatusCreated, st, receipt)
	if receipt["location"] != "https://teams.microsoft.com/l/meetup-join/evt-1" {
		t.Fatalf("receipt location: %+v", receipt)
	}
	created := fake.created[0]
	if created["isOnlineMeeting"] != true || created["onlineMeetingProvider"] != "teamsForBusiness" || created["transactionId"] != receipt["id"] {
		t.Fatalf("created event: %+v", created)
	}
	bookingByID := func(id string) map[string]any {
		t.Helper()
		st, body := e.do("GET", "/v1/bookings", userA, tenantA, "")
		ok(http.StatusOK, st, body)
		for _, item := range body["items"].([]any) {
			if b := item.(map[string]any); b["id"] == id {
				return b
			}
		}
		t.Fatalf("booking %s missing", id)
		return nil
	}
	if b := bookingByID(receipt["id"].(string)); b["outlookSyncStatus"] != "synced" || b["teamsJoinUrl"] != receipt["location"] {
		t.Fatalf("booking: %+v", b)
	}

	// Verschieben in eine Überschneidung mit dem eigenen Outlook-Termin ist erlaubt und wird übertragen.
	st, body = e.do("POST", "/v1/public/booking/manage/"+receipt["manageToken"].(string)+"/reschedule", "", "",
		`{"startsAt":"`+at(9, 15).Format(time.RFC3339)+`"}`)
	ok(http.StatusOK, st, body)
	if got := fake.events["evt-1"][0]; !got.Equal(at(9, 15)) {
		t.Fatalf("rescheduled event starts at %v", got)
	}

	// Scheitert das Anlegen, bleibt die Buchung bestehen und lässt sich erneut übertragen.
	fake.failCreate = true
	st, second := book(at(11, 30))
	ok(http.StatusCreated, st, second)
	if b := bookingByID(second["id"].(string)); b["outlookSyncStatus"] != "failed" || !strings.Contains(b["outlookSyncError"].(string), "Zugriff verweigert") {
		t.Fatalf("failed sync: %+v", b)
	}
	fake.failCreate = false
	st, body = e.do("POST", "/v1/bookings/"+second["id"].(string)+"/outlook-sync", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	if body["status"] != "synced" || body["teamsJoinUrl"] != "https://teams.microsoft.com/l/meetup-join/evt-2" {
		t.Fatalf("retry: %+v", body)
	}

	st, body = e.do("POST", "/v1/bookings/"+second["id"].(string)+"/cancel", userA, tenantA, `{"reason":"Krank"}`)
	ok(http.StatusOK, st, body)
	if len(fake.cancelled) != 1 || fake.cancelled[0] != "evt-2" {
		t.Fatalf("cancelled: %v", fake.cancelled)
	}

	// Ist Outlook nicht erreichbar, bietet Manduo keine Zeiten an (keine Doppelbuchung).
	fake.failView = true
	st, body = e.do("GET", base+"/slots?from="+dateKey+"&to="+dateKey, "", "", "")
	ok(http.StatusServiceUnavailable, st, body)
	st, body = book(at(11, 0))
	ok(http.StatusServiceUnavailable, st, body)
	fake.failView = false
	st, body = e.do("GET", "/v1/integrations/outlook", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	for _, c := range body["calendars"].([]any) {
		if c := c.(map[string]any); c["id"] == sharedID && c["lastError"] == "" {
			t.Fatalf("calendar error not recorded: %+v", c)
		}
	}

	// Terminart mit Mitarbeitern: Der Termin landet im persönlichen Kalender des zugewiesenen Mitarbeiters.
	st, body = e.do("POST", "/v1/booking/event-types", userA, tenantA, `{"slug":"team","title":"Team","durationMinutes":30,
		"slotIntervalMinutes":30,"locationType":"video",
		"hostUserIds":["00000000-0000-7000-8000-000000000011","00000000-0000-7000-8000-000000000012"]}`)
	ok(http.StatusCreated, st, body)
	next := day.AddDate(0, 0, 1).Format(time.DateOnly)
	teamBase := "/v1/public/booking/" + me["tenantSlug"].(string) + "/team"
	slotRec := e.raw("GET", teamBase+"/slots?from="+next+"&to="+next, "", "", "", "", nil)
	var teamSlots struct {
		Slots []struct {
			StartsAt string `json:"startsAt"`
		} `json:"slots"`
	}
	if slotRec.Code != http.StatusOK || json.Unmarshal(slotRec.Body.Bytes(), &teamSlots) != nil || len(teamSlots.Slots) == 0 {
		t.Fatalf("team slots: %d %s", slotRec.Code, slotRec.Body.String())
	}
	teamAt := teamSlots.Slots[0].StartsAt
	for _, want := range []string{"admin-id", "sales-id"} {
		rec := e.raw("POST", teamBase+"/book", "", "", "", "", []byte(`{"startsAt":"`+teamAt+`","guestName":"Team Gast","guestEmail":"team@example.com"}`))
		if rec.Code != http.StatusCreated {
			t.Fatalf("team booking: %d %s", rec.Code, rec.Body.String())
		}
		if got := fake.createdIn[len(fake.createdIn)-1]; got != want {
			t.Fatalf("Termin im Kalender %s, erwartet %s", got, want)
		}
	}

	// Gelöschter Kalender: Terminart bleibt bestehen, ohne Outlook-Abgleich.
	st, body = e.do("DELETE", "/v1/integrations/outlook/calendars/"+sharedID, userA, tenantA, "")
	ok(http.StatusOK, st, body)
	st, body = e.do("GET", "/v1/booking/event-types", userA, tenantA, "")
	ok(http.StatusOK, st, body)
	if _, has := body["items"].([]any)[0].(map[string]any)["outlookCalendarId"]; has {
		t.Fatalf("event type keeps deleted calendar: %+v", body)
	}
}
