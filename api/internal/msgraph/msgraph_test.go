package msgraph

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeGraph struct {
	tokenCalls   atomic.Int32
	tokenForms   []url.Values
	tokenTenants []string
	created      map[string]any
	cancelled    string
	patched      map[string]any
}

func newFake(t *testing.T) (*Client, *fakeGraph) {
	t.Helper()
	f := &fakeGraph{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{tenant}/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokenCalls.Add(1)
		_ = r.ParseForm()
		f.tokenForms = append(f.tokenForms, r.Form)
		f.tokenTenants = append(f.tokenTenants, r.PathValue("tenant"))
		if r.Form.Get("client_secret") != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"AADSTS7000215: Invalid client secret.\r\nTrace ID: x"}`))
			return
		}
		if r.Form.Get("refresh_token") == "revoked" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"AADSTS700082: The refresh token has expired."}`))
			return
		}
		// ID-Token mit tid; die Signatur prüft Manduo nicht.
		claims := base64.RawURLEncoding.EncodeToString([]byte(`{"tid":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}`))
		_, _ = w.Write([]byte(`{"access_token":"tok","refresh_token":"rt-2","expires_in":3600,"id_token":"x.` + claims + `.y"}`))
	})
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("missing bearer token on %s", r.URL.Path)
			}
			next(w, r)
		}
	}
	var srv *httptest.Server
	mux.HandleFunc("GET /v1.0/users/{mailbox}/calendar/calendarView", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("mailbox") == "missing@contoso.com" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"ErrorInvalidUser","message":"not found"}}`))
			return
		}
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte(`{"value":[{"id":"e3","showAs":"oof","start":{"dateTime":"2026-12-01T14:00:00.0000000","timeZone":"UTC"},"end":{"dateTime":"2026-12-01T15:00:00.0000000","timeZone":"UTC"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"value":[
			{"id":"e1","showAs":"busy","start":{"dateTime":"2026-12-01T09:00:00.0000000","timeZone":"UTC"},"end":{"dateTime":"2026-12-01T10:00:00.0000000","timeZone":"UTC"}},
			{"id":"e2","showAs":"free","start":{"dateTime":"2026-12-01T11:00:00.0000000","timeZone":"UTC"},"end":{"dateTime":"2026-12-01T12:00:00.0000000","timeZone":"UTC"}},
			{"id":"e4","showAs":"busy","isCancelled":true,"start":{"dateTime":"2026-12-01T12:00:00.0000000","timeZone":"UTC"},"end":{"dateTime":"2026-12-01T13:00:00.0000000","timeZone":"UTC"}}
		],"@odata.nextLink":"` + srv.URL + `/v1.0/users/team@contoso.com/calendar/calendarView?page=2"}`))
	}))
	mux.HandleFunc("POST /v1.0/users/{mailbox}/calendar/events", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&f.created)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"evt-1","webLink":"https://outlook/evt-1","onlineMeeting":{"joinUrl":"https://teams.microsoft.com/l/meetup-join/abc"}}`))
	}))
	mux.HandleFunc("PATCH /v1.0/users/{mailbox}/events/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&f.patched)
		_, _ = w.Write([]byte(`{"id":"` + r.PathValue("id") + `","onlineMeeting":{"joinUrl":"https://teams.microsoft.com/l/meetup-join/abc"}}`))
	}))
	mux.HandleFunc("POST /v1.0/users/{mailbox}/events/{id}/cancel", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "gone" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.cancelled = r.PathValue("id")
		w.WriteHeader(http.StatusAccepted)
	}))
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New()
	c.LoginURL = srv.URL
	c.GraphURL = srv.URL + "/v1.0"
	return c, f
}

var cred = StaticToken("tok")

func TestBusyTimesFiltersFreeAndCancelledAndFollowsNextLink(t *testing.T) {
	c, f := newFake(t)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	busy, err := c.BusyTimes(context.Background(), cred, "team@contoso.com", from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(busy) != 2 || busy[0].ID != "e1" || busy[1].ID != "e3" {
		t.Fatalf("busy = %+v", busy)
	}
	if !busy[0].Start.Equal(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("start = %v", busy[0].Start)
	}
	if n := f.tokenCalls.Load(); n != 0 {
		t.Fatalf("token requested %d times, want 0", n)
	}
}

func TestDelegatedSignIn(t *testing.T) {
	c, f := newFake(t)
	app := App{ClientID: "app", ClientSecret: "secret"}
	scopes := []string{"offline_access", "openid", "https://graph.microsoft.com/Calendars.ReadWrite"}
	verifier, challenge := PKCE([]byte("0123456789abcdef0123456789abcdef"))
	u, err := url.Parse(c.AuthorizeURL(app, "https://app.example/cb", "st", challenge, scopes))
	if err != nil || u.Path != "/organizations/oauth2/v2.0/authorize" {
		t.Fatalf("authorize url %v", u)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != challenge || q.Get("response_type") != "code" ||
		!strings.Contains(q.Get("scope"), "offline_access") {
		t.Fatalf("authorize query %v", q)
	}
	set, err := c.ExchangeCode(context.Background(), app, "code-1", "https://app.example/cb", verifier, scopes)
	if err != nil || set.AccessToken != "tok" || set.RefreshToken != "rt-2" || set.TenantID != "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" {
		t.Fatalf("exchange = %+v, %v", set, err)
	}
	form := f.tokenForms[0]
	if f.tokenTenants[0] != "organizations" || form.Get("grant_type") != "authorization_code" || form.Get("code_verifier") != verifier {
		t.Fatalf("exchange form %v at %s", form, f.tokenTenants[0])
	}
	// Erneuern läuft gegen das Verzeichnis des Kontos.
	if _, err := c.Refresh(context.Background(), app, set.TenantID, "rt-1", scopes); err != nil {
		t.Fatal(err)
	}
	if f.tokenTenants[1] != set.TenantID || f.tokenForms[1].Get("grant_type") != "refresh_token" {
		t.Fatalf("refresh form %v at %s", f.tokenForms[1], f.tokenTenants[1])
	}
	if _, err := c.Refresh(context.Background(), app, set.TenantID, "revoked", scopes); !errors.Is(err, ErrReauthenticate) {
		t.Fatalf("revoked refresh err = %v", err)
	}
}

func TestErrors(t *testing.T) {
	c, _ := newFake(t)
	from := time.Now()
	if _, err := c.BusyTimes(context.Background(), cred, "missing@contoso.com", from, from.Add(time.Hour)); err != ErrNotFound {
		t.Fatalf("missing mailbox err = %v", err)
	}
	_, err := c.Refresh(context.Background(), App{ClientID: "app", ClientSecret: "wrong"}, "contoso", "rt", nil)
	gErr, ok := err.(*Error)
	if !ok || gErr.Code != "invalid_client" || strings.Contains(gErr.Message, "Trace") {
		t.Fatalf("token err = %#v", err)
	}
}

func TestCreateRescheduleCancelTeamsEvent(t *testing.T) {
	c, f := newFake(t)
	start := time.Date(2026, 12, 2, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	ev, err := c.CreateEvent(context.Background(), cred, "max@contoso.com", EventInput{
		TransactionID: "booking-1",
		Subject:       "Erstgespräch",
		Body:          "Notizen",
		Start:         start,
		End:           start.Add(30 * time.Minute),
		Location:      "Büro",
		Attendees:     []Attendee{{Name: "Erika", Email: "erika@example.com"}},
		TeamsMeeting:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "evt-1" || !strings.HasPrefix(ev.JoinURL, "https://teams.microsoft.com/") {
		t.Fatalf("event = %+v", ev)
	}
	if f.created["isOnlineMeeting"] != true || f.created["onlineMeetingProvider"] != "teamsForBusiness" || f.created["transactionId"] != "booking-1" {
		t.Fatalf("payload = %+v", f.created)
	}
	if st := f.created["start"].(map[string]any); st["dateTime"] != "2026-12-02T08:30:00.0000000" || st["timeZone"] != "UTC" {
		t.Fatalf("start = %+v", st)
	}
	att := f.created["attendees"].([]any)[0].(map[string]any)["emailAddress"].(map[string]any)
	if att["address"] != "erika@example.com" {
		t.Fatalf("attendee = %+v", att)
	}
	if _, ok := f.created["location"]; ok {
		t.Fatal("Teams-Besprechungen tragen keinen eigenen Ort")
	}

	if _, err := c.RescheduleEvent(context.Background(), cred, "max@contoso.com", "evt-1", start.Add(time.Hour), start.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if f.patched["end"].(map[string]any)["dateTime"] != "2026-12-02T10:00:00.0000000" {
		t.Fatalf("patch = %+v", f.patched)
	}

	if err := c.CancelEvent(context.Background(), cred, "max@contoso.com", "evt-1", "Abgesagt"); err != nil || f.cancelled != "evt-1" {
		t.Fatalf("cancel: %v %q", err, f.cancelled)
	}
	if err := c.CancelEvent(context.Background(), cred, "max@contoso.com", "gone", ""); err != nil {
		t.Fatalf("cancel deleted event: %v", err)
	}
}
