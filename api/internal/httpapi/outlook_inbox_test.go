package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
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

func TestMailSignatureLogInboxAndTickets(t *testing.T) {
	e := setup(t)
	var (
		mu    sync.Mutex
		sent  []sentMIME
		inbox string
	)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{tenant}/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		claims := base64.RawURLEncoding.EncodeToString([]byte(`{"tid":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}`))
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt","expires_in":3600,"id_token":"x.` + claims + `.y"}`))
	})
	mux.HandleFunc("GET /v1.0/me", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"svc","displayName":"Dienstkonto","mail":"manduo@contoso.com"}`))
	})
	mux.HandleFunc("POST /v1.0/users/{mailbox}/sendMail", func(w http.ResponseWriter, r *http.Request) {
		m := readSentMIME(t, r)
		mu.Lock()
		sent = append(sent, m)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /v1.0/users/{mailbox}/mailFolders/inbox/messages/delta", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte(`{"value":[` + inbox + `],"@odata.deltaLink":"http://` + r.Host + `/v1.0/delta-next"}`))
	})
	mux.HandleFunc("GET /v1.0/delta-next", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte(`{"value":[` + inbox + `],"@odata.deltaLink":"http://` + r.Host + `/v1.0/delta-next"}`))
	})
	mux.HandleFunc("GET /v1.0/users/{mailbox}/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reply := ""
		if len(sent) > 0 {
			reply = sent[0].MessageID
		}
		mu.Unlock()
		if r.PathValue("id") == "auto" {
			_, _ = w.Write([]byte(`{"internetMessageHeaders":[{"name":"Auto-Submitted","value":"auto-replied"}]}`))
			return
		}
		if r.PathValue("id") == "in-reply" {
			_, _ = w.Write([]byte(`{"internetMessageHeaders":[{"name":"In-Reply-To","value":"` + reply + `"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"internetMessageHeaders":[]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	g := msgraph.New()
	g.LoginURL, g.GraphURL = srv.URL, srv.URL+"/v1.0"
	t.Cleanup(outlook.UseGraph(g))
	t.Cleanup(outlook.UsePlatform(outlook.Platforms{MailShared: outlook.Platform{ClientID: "c", ClientSecret: "s"}}))

	st, body := e.do("POST", "/v1/integrations/outlook/connect", userA, tenantA, `{"redirectUri":"https://app.example/cb","app":"mail_shared"}`)
	e.expect(http.StatusOK, st, body)
	u, _ := url.Parse(body["url"].(string))
	if !strings.Contains(u.Query().Get("scope"), "Mail.Read.Shared") {
		t.Fatalf("scope: %s", u.Query().Get("scope"))
	}
	st, body = e.do("POST", "/v1/integrations/outlook/callback", userA, tenantA, `{"state":"`+u.Query().Get("state")+`","code":"x"}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support", userA, tenantA, `{"mailbox":"support@contoso.com","displayName":"Support"}`)
	e.expect(http.StatusOK, st, body)

	// Eigenes Profil: Platzhalter der Signatur kommen daher.
	st, body = e.do("PUT", "/v1/me", userA, tenantA, `{"displayName":"Björn B.","email":"Bjoern@Benouarets.Example","phone":"+49 9831 1","jobTitle":"Geschäftsführer"}`)
	e.expect(http.StatusOK, st, body)
	if body["user"] != "Björn B." || body["email"] != "bjoern@benouarets.example" || body["jobTitle"] != "Geschäftsführer" {
		t.Fatalf("profil: %+v", body)
	}
	st, body = e.do("PUT", "/v1/me", userA, tenantA, `{"displayName":"","email":"kaputt"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)

	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support/signature", userA, tenantA,
		`{"html":"<p style=\"color:#123456\" onclick=\"x()\">{{name}} · {{position}}</p><script>alert(1)</script>"}`)
	e.expect(http.StatusOK, st, body)
	if html := body["html"].(string); strings.Contains(html, "script") || strings.Contains(html, "onclick") || !strings.Contains(html, "color") {
		t.Fatalf("signatur nicht bereinigt: %s", html)
	}
	// Ohne eigene Fassung gilt die Standard-Fußzeile mit dem Vertraulichkeitshinweis.
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	standard := body["legalFooterHtml"].(string)
	if body["legalFooterCustom"] != false || !strings.Contains(standard, "vertrauliche") {
		t.Fatalf("standard-fußzeile: %+v", body)
	}
	// Unverändert gespeichert bleibt es beim Standard.
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/legal-footer", userA, tenantA, `{"html":`+jsonString(standard)+`}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if body["legalFooterCustom"] != false {
		t.Fatalf("standard unverändert gespeichert: %+v", body)
	}
	// Eigene rechtliche Fußzeile, getrennt von der Signatur und darunter.
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/legal-footer", userA, tenantA,
		`{"html":"<p>Inhaber: Björn B. · <a href=\"https://example.com/impressum\">Impressum</a></p><script>x()</script>"}`)
	e.expect(http.StatusOK, st, body)
	if html := body["html"].(string); strings.Contains(html, "script") || !strings.Contains(html, "Impressum") {
		t.Fatalf("fußzeile nicht bereinigt: %s", html)
	}
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if !strings.Contains(body["legalFooterHtml"].(string), "Inhaber: Björn B.") || body["legalFooterCustom"] != true {
		t.Fatalf("übersicht: %+v", body["legalFooterHtml"])
	}
	// Testmail an eine frei gewählte Adresse, mit Signatur, Fußzeile und im Protokoll.
	st, body = e.do("POST", "/v1/integrations/outlook/mail/senders/support/test", userA, tenantA, `{"to":"pruefung@example.com"}`)
	e.expect(http.StatusOK, st, body)
	if body["ok"] != true || sent[0].To[0] != "pruefung@example.com" || !strings.Contains(sent[0].HTML, "Björn B. · Geschäftsführer") {
		t.Fatalf("testmail: %+v %+v", body, sent)
	}
	if sig, legal := strings.Index(sent[0].HTML, "Björn B. · Geschäftsführer"), strings.Index(sent[0].HTML, "manduo-legal"); legal < sig {
		t.Fatalf("fußzeile fehlt oder steht vor der Signatur: %s", sent[0].HTML)
	}

	// Absendername im Kopf der E-Mail, statt des Namens aus dem Verzeichnis.
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support/name", userA, tenantA, `{"displayName":"Support von Benouarets DigITal"}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support/name", userA, tenantA, `{"displayName":"Böse <x@y>"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)
	st, body = e.do("POST", "/v1/integrations/outlook/mail/senders/support/test", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if from := sent[len(sent)-1].FromName; from != "Support von Benouarets DigITal" {
		t.Fatalf("absendername: %q", from)
	}

	// Ein Ticket; die Testmail wird ihm nachträglich zugeordnet.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Kunde Mail GmbH","email":"info@firma.example"}`)
	e.expect(http.StatusCreated, st, cust)
	st, ticket := e.do("POST", "/v1/tickets", userA, tenantA, `{"customerId":"`+cust["id"].(string)+`","type":"support","subject":"Drucker","body":"Geht nicht"}`)
	e.expect(http.StatusCreated, st, ticket)
	ticketID, number := ticket["id"].(string), ticket["number"].(string)
	st, body = e.do("GET", "/v1/mail-messages?assignment=unassigned", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	items := body["items"].([]any)
	if len(items) != 2 || body["total"].(float64) != 2 || items[0].(map[string]any)["subject"] != "Testnachricht von Manduo" {
		t.Fatalf("protokoll: %+v", body)
	}
	// Die erste Testmail; auf sie antwortet der Kunde gleich (In-Reply-To).
	mailID := items[1].(map[string]any)["id"].(string)
	st, body = e.do("PUT", "/v1/mail-messages/"+mailID+"/ticket", userA, tenantA, `{"ticketId":"`+uuid.NewString()+`"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)
	st, body = e.do("PUT", "/v1/mail-messages/"+mailID+"/ticket", userA, tenantA, `{"ticketId":"`+ticketID+`"}`)
	e.expect(http.StatusOK, st, body)
	if body["ticketNumber"] != number || body["assignedManually"] != true {
		t.Fatalf("zuordnung: %+v", body)
	}

	// Eingang: Antwort per In-Reply-To, Folgemail derselben Unterhaltung, Betreff mit Ticketnummer, Fremdes.
	when := time.Now().UTC().Format(time.RFC3339)
	msg := func(id, subject, conversation string) string {
		from := "kunde@example.com"
		if id == "new-request" || id == "auto" {
			from = "anna@firma.example"
		}
		return `{"id":"` + id + `","subject":"` + subject + `","bodyPreview":"x","body":{"contentType":"html","content":"<p>Antwort</p><script>x</script>"},` +
			`"from":{"emailAddress":{"address":"` + from + `","name":"Kunde"}},"toRecipients":[{"emailAddress":{"address":"support@contoso.com"}}],` +
			`"internetMessageId":"<` + id + `@example.com>","conversationId":"` + conversation + `","receivedDateTime":"` + when + `"}`
	}
	mu.Lock()
	inbox = msg("in-reply", "AW: Testnachricht", "conv-1") + "," + msg("same-conv", "AW: AW: Testnachricht", "conv-1") + "," +
		msg("by-number", "Frage zu "+number, "conv-2") + "," + msg("unrelated", "Newsletter", "conv-3") + "," +
		msg("new-request", "Neue Anfrage", "conv-4") + "," + msg("auto", "Abwesend", "conv-5")
	mu.Unlock()
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support/inbox", userA, tenantA, `{"sync":true,"intervalMinutes":0}`)
	e.expect(http.StatusUnprocessableEntity, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/support/inbox", userA, tenantA, `{"sync":true,"intervalMinutes":15}`)
	e.expect(http.StatusOK, st, body)
	worker := outlook.InboxWorker{Pool: e.app, Box: testBox(t), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	n, err := worker.SyncAll(context.Background())
	if err != nil || n != 6 {
		t.Fatalf("sync: %d %v", n, err)
	}
	// Vor Ablauf des Intervalls wird nicht erneut gelesen.
	if n, err := worker.SyncAll(context.Background()); err != nil || n != 0 {
		t.Fatalf("vor dem intervall: %d %v", n, err)
	}
	// Danach liefert der Abruf dieselben Nachrichten, sie werden nicht doppelt protokolliert.
	if _, err := e.owner.Exec(context.Background(), `UPDATE outlook_mail_senders SET sync_attempted_at = now() - interval '16 minutes'`); err != nil {
		t.Fatal(err)
	}
	if n, err := worker.SyncAll(context.Background()); err != nil || n != 0 {
		t.Fatalf("zweiter sync: %d %v", n, err)
	}
	if n := e.count(`SELECT count(*) FROM outlook_mail_senders WHERE sync_attempted_at > now() - interval '1 minute'`); n != 1 {
		t.Fatalf("zweiter abruf lief nicht: %d", n)
	}
	st, body = e.do("GET", "/v1/mail-messages?ticket="+ticketID, userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if got := len(body["items"].([]any)); got != 4 { // zugeordnete Testmail + drei Antworten
		t.Fatalf("ticket hat %d E-Mails, want 4: %+v", got, body)
	}
	// Antworten stehen als Kundennachrichten im Ticket, das wieder offen ist.
	if n := e.count(`SELECT count(*) FROM ticket_messages WHERE ticket_id = '` + ticketID + `' AND side = 'customer' AND user_id IS NULL`); n != 3 {
		t.Fatalf("antworten im ticket: %d", n)
	}
	st, body = e.do("GET", "/v1/tickets/"+ticketID+"/messages", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	// Neue E-Mail an Support von der Firmen-Domain des Kunden: neues Ticket.
	if n := e.count(`SELECT count(*) FROM tickets t JOIN mail_messages m ON m.ticket_id = t.id
		WHERE t.subject = 'Neue Anfrage' AND t.customer_id = '` + cust["id"].(string) + `' AND t.status = 'open' AND m.graph_message_id = 'new-request'`); n != 1 {
		t.Fatalf("neues ticket fehlt")
	}
	// Newsletter ohne bekannten Absender und Abwesenheitsnotiz bleiben ohne Ticket.
	st, body = e.do("GET", "/v1/mail-messages?assignment=unassigned&direction=incoming&search=Newsletter", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if items := body["items"].([]any); len(items) != 1 {
		t.Fatalf("unzugeordnet: %+v", body)
	}
	if n := e.count(`SELECT count(*) FROM mail_messages WHERE graph_message_id = 'auto' AND ticket_id IS NULL`); n != 1 {
		t.Fatalf("abwesenheitsnotiz wurde ticket")
	}
	unrelated := body["items"].([]any)[0].(map[string]any)["id"].(string)
	st, body = e.do("GET", "/v1/mail-messages/"+unrelated, userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	if strings.Contains(body["html"].(string), "script") {
		t.Fatalf("html nicht bereinigt: %v", body["html"])
	}
	st, body = e.do("GET", "/v1/integrations/outlook/mail", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)
	support := body["senders"].([]any)[0].(map[string]any)
	if support["syncInbox"] != true || support["syncIntervalMinutes"] != float64(15) || support["syncError"] != "" || support["syncedAt"] == nil {
		t.Fatalf("sync-stand: %+v", support)
	}
}

// jsonString kodiert einen Text als JSON-Zeichenkette für Request-Bodies.
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
