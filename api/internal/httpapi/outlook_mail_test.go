package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
)

func TestOutlookMailSendersPerPurpose(t *testing.T) {
	e := setup(t)
	fake := &fakeOutlook{events: map[string][2]time.Time{}, eventMailbox: map[string]string{}}
	var mu sync.Mutex
	mux := http.NewServeMux()
	var sent []sentMIME
	record := func(w http.ResponseWriter, r *http.Request) {
		// Das Dienstkonto darf nicht aus jedem Postfach senden.
		if r.PathValue("mailbox") == "fremd@contoso.com" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"ErrorSendAsDenied","message":"Not allowed."}}`))
			return
		}
		m := readSentMIME(t, r)
		mu.Lock()
		sent = append(sent, m)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}
	mux.HandleFunc("POST /v1.0/users/{mailbox}/sendMail", record)
	mux.HandleFunc("POST /v1.0/me/sendMail", record)
	mux.Handle("/", fake.handler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	g := msgraph.New()
	g.LoginURL, g.GraphURL = srv.URL, srv.URL+"/v1.0"
	t.Cleanup(outlook.UseGraph(g))
	const mailShared, mailPersonal = "11111111-2222-3333-4444-555555555555", "66666666-7777-8888-9999-000000000000"
	// Nur die Mail-Apps: Kalender-Apps bleiben davon getrennt.
	t.Cleanup(outlook.UsePlatform(outlook.Platforms{
		MailShared:   outlook.Platform{ClientID: mailShared, ClientSecret: "s3cret"},
		MailPersonal: outlook.Platform{ClientID: mailPersonal, ClientSecret: "p3rsonal"},
	}))

	const callback = "https://app.example/integrations/outlook/callback"
	signIn := func(user, app, scope, code string) map[string]any {
		t.Helper()
		st, body := e.do("POST", "/v1/integrations/outlook/connect", user, tenantA, `{"redirectUri":"`+callback+`","app":"`+app+`"}`)
		e.expect(http.StatusOK, st, body)
		u, _ := url.Parse(body["url"].(string))
		client := mailShared
		if app == "mail_personal" {
			client = mailPersonal
		}
		if !strings.Contains(u.Query().Get("scope"), scope) || u.Query().Get("client_id") != client {
			t.Fatalf("scope %q fehlt: %s", scope, u.Query().Get("scope"))
		}
		st, body = e.do("POST", "/v1/integrations/outlook/callback", user, tenantA, `{"state":"`+u.Query().Get("state")+`","code":"`+code+`"}`)
		e.expect(http.StatusOK, st, body)
		return body
	}

	// Ohne Dienstkonto lässt sich kein Bereich belegen.
	st, body := e.do("PUT", "/v1/integrations/outlook/mail/senders/accounting", userA, tenantA, `{"mailbox":"buchhaltung@contoso.com"}`)
	e.expect(http.StatusConflict, st, body)

	out := signIn(userA, "mail_shared", "Mail.Send.Shared", "code-service")
	if out["app"] != "mail_shared" || out["mail"].(map[string]any)["accountEmail"] != "manduo@contoso.com" {
		t.Fatalf("mail_shared: %+v", out)
	}
	// Die Kalender-Anbindung bleibt davon unberührt.
	st, body = e.do("GET", "/v1/integrations/outlook", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["apps"].(map[string]any)["shared"].(map[string]any)["configured"] != false {
		t.Fatalf("Kalender ungewollt verbunden: %+v", body)
	}

	st, body = e.do("GET", "/v1/integrations/outlook/mail/mailboxes?q=team", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if len(body["items"].([]any)) != 1 {
		t.Fatalf("mailboxes: %+v", body)
	}
	for _, tt := range []struct{ purpose, body string }{
		{"default", `{"mailbox":"Info@Contoso.com","displayName":"Info"}`},
		{"accounting", `{"mailbox":"buchhaltung@contoso.com","displayName":"Buchhaltung"}`},
	} {
		st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/"+tt.purpose, userA, tenantA, tt.body)
		e.expect(http.StatusOK, st, body)
	}
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/unbekannt", userA, tenantA, `{"mailbox":"x@contoso.com"}`)
	e.expect(http.StatusNotFound, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support", userA, tenantA, `{"mailbox":"kein postfach"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)

	// Versand: Rechnungswesen aus buchhaltung@, Vertrieb ohne eigenes Postfach aus info@.
	mailer := outlook.Mailer{Pool: e.app, Box: testBox(t)}
	tenant := uuid.MustParse(tenantA)
	msg := outlook.Outgoing{Message: msgraph.Message{Subject: "Rechnung", HTML: "<p>Hallo</p>", To: []msgraph.Recipient{{Email: "kunde@example.com"}}}}
	if from, err := mailer.SendFor(context.Background(), tenant, "accounting", msg); err != nil || from != "buchhaltung@contoso.com" {
		t.Fatal(from, err)
	}
	msg.Subject = "Angebot"
	if _, err := mailer.SendFor(context.Background(), tenant, "sales", msg); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[0].Token != "at-service" || sent[0].Mailbox != "buchhaltung@contoso.com" ||
		sent[0].From != "buchhaltung@contoso.com" || sent[0].To[0] != "kunde@example.com" || sent[0].Subject != "Rechnung" ||
		sent[1].Mailbox != "info@contoso.com" {
		t.Fatalf("sent: %+v", sent)
	}

	// Testmail an den angemeldeten Admin; fehlende Senderechte werden erklärt und vermerkt.
	st, body = e.do("POST", "/v1/integrations/outlook/mail/senders/accounting/test", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["ok"] != true || sent[2].To[0] != "admin@benouarets.example" {
		t.Fatalf("test: %+v %+v", body, sent)
	}
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support", userA, tenantA, `{"mailbox":"fremd@contoso.com"}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("POST", "/v1/integrations/outlook/mail/senders/support/test", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["ok"] != false || !strings.Contains(body["error"].(string), "Senden als") {
		t.Fatalf("denied test: %+v", body)
	}

	// Persönliches Postfach: Mitarbeiter ohne Adminrechte verbinden sich selbst und senden als sie selbst.
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, '00000000-0000-7000-8000-000000000012', 'sales')`, tenantA); err != nil {
		t.Fatal(err)
	}
	st, body = e.do("POST", "/v1/integrations/outlook/connect", userB, tenantA, `{"redirectUri":"`+callback+`","app":"mail_shared"}`)
	e.expect(http.StatusForbidden, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/sales", userB, tenantA, `{"mailbox":"vertrieb@contoso.com"}`)
	e.expect(http.StatusForbidden, st, body)
	personal := signIn(userB, "mail_personal", "Mail.Send", "code-sales")["mail"].(map[string]any)
	if personal["kind"] != "personal" || personal["accountEmail"] != "max@contoso.com" {
		t.Fatalf("personal: %+v", personal)
	}
	if from, err := mailer.SendAsUser(context.Background(), tenant, uuid.MustParse("00000000-0000-7000-8000-000000000012"), msg); err != nil || from != "max@contoso.com" {
		t.Fatal(from, err)
	}
	if last := sent[len(sent)-1]; last.Token != "at-sales" || last.Mailbox != "" || last.From != "max@contoso.com" {
		t.Fatalf("personal send: %+v", last)
	}
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userB, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["personal"].(map[string]any)["accountEmail"] != "max@contoso.com" || len(body["personalAccounts"].([]any)) != 0 || len(body["senders"].([]any)) != 3 {
		t.Fatalf("overview: %+v", body)
	}
	// Ein Admin darf das persönliche Postfach eines anderen nicht zum Senden testen.
	st, body = e.do("POST", "/v1/integrations/outlook/mail/accounts/"+personal["id"].(string)+"/test", userA, tenantA, "")
	e.expect(http.StatusForbidden, st, body)

	// Tokens liegen nur verschlüsselt vor.
	if n := e.count(`SELECT count(*) FROM outlook_mail_accounts WHERE position('rt-'::bytea in refresh_token_encrypted) > 0`); n != 0 {
		t.Fatalf("%d Tokens im Klartext", n)
	}
	// Trennen des Dienstkontos entfernt die Bereichs-Postfächer.
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	st, body = e.do("DELETE", "/v1/integrations/outlook/mail/accounts/"+body["shared"].(map[string]any)["id"].(string), userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if n := e.count(`SELECT count(*) FROM outlook_mail_senders`); n != 0 {
		t.Fatalf("senders nach Trennen: %d", n)
	}
	if _, err := mailer.SendFor(context.Background(), tenant, "accounting", msg); err == nil {
		t.Fatal("Versand ohne Dienstkonto")
	}
}
