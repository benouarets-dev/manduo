package httpapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
)

func TestDeliverInvoiceByMailPostAndManually(t *testing.T) {
	e := setup(t)
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Securepoint GmbH","email":"rechnung@securepoint.example",
		"street":"Bleckeder Landstraße 28","postalCode":"21337","city":"Lüneburg","country":"DE","vatId":"DE188528597"}`)
	e.expect(http.StatusCreated, st, cust)
	custID := cust["id"].(string)
	st, bp := e.do("PUT", "/v1/billing-profile", userA, tenantA, `{"name":"Manduo Test GmbH","street":"Musterstraße 1","postalCode":"10115",
		"city":"Berlin","vatId":"DE123456789","email":"billing@manduo.test","iban":"DE89370400440532013000"}`)
	e.expect(http.StatusOK, st, bp)
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{"customerId":"`+custID+`","type":"invoice","title":"Wartung","date":"2026-12-01",
		"dueDate":"2026-12-08","draft":true,"items":[{"name":"Wartung","unit":"pauschal","quantityMilli":1000,"priceCents":35400,"taxRate":1900}]}`)
	e.expect(http.StatusCreated, st, inv)
	path := "/v1/invoices/" + inv["id"].(string) + "/deliver"

	// Entwürfe werden erst ausgestellt.
	st, body := e.do("POST", path, userA, tenantA, `{"channel":"manual"}`)
	e.expect(http.StatusConflict, st, body)
	st, body = e.do("POST", "/v1/invoices/"+inv["id"].(string)+"/send", userA, tenantA, "")
	e.expect(http.StatusOK, st, body)

	st, body = e.do("POST", path, userA, tenantA, `{"channel":"manual"}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("POST", path, userA, tenantA, `{"channel":"fax"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)

	// Per Post: nur mit Druck-Gateway, kostenlos und unsichtbar im Kundenportal.
	st, body = e.do("POST", path, userA, tenantA, `{"channel":"post"}`)
	e.expect(http.StatusConflict, st, body)
	if body["code"] != "print_gateway_missing" {
		t.Fatalf("code = %v", body["code"])
	}
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO print_gateways (tenant_id, name, status) VALUES ($1, 'Büro', 'active')`, tenantA); err != nil {
		t.Fatal(err)
	}
	st, body = e.do("POST", path, userA, tenantA, `{"channel":"post"}`)
	e.expect(http.StatusOK, st, body)
	if body["recipient"] != "Securepoint GmbH\nBleckeder Landstraße 28\n21337 Lüneburg" || body["printJobId"] == nil {
		t.Fatalf("post: %+v", body)
	}
	if n := e.count(`SELECT count(*) FROM print_jobs WHERE origin = 'staff' AND total_cents = 0 AND status = 'queued' AND booking_name = 'Eigene Post'`); n != 1 {
		t.Fatalf("eigene Post: %d", n)
	}
	var visible int
	err := pgx.BeginFunc(context.Background(), e.app, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), `SELECT set_config('app.tenant_id', $1, true), set_config('app.customer_id', $2, true)`, tenantA, custID); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(), `SELECT count(*) FROM print_jobs`).Scan(&visible)
	})
	if err != nil || visible != 0 {
		t.Fatalf("Kunde sieht %d Aufträge der Verwaltung (%v)", visible, err)
	}

	// Per E-Mail: ohne Outlook-Anbindung abgelehnt, danach aus dem Postfach des Rechnungswesens.
	mailBody := `{"channel":"email","to":["Buchhaltung <rechnung@securepoint.example>"],"subject":"Rechnung","message":"Guten Tag,\n\nanbei die Rechnung."}`
	st, body = e.do("POST", path, userA, tenantA, mailBody)
	e.expect(http.StatusConflict, st, body)
	if body["code"] != "outlook_mail_not_configured" {
		t.Fatalf("code = %v", body["code"])
	}
	var (
		mu   sync.Mutex
		sent []sentMIME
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
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	g := msgraph.New()
	g.LoginURL, g.GraphURL = srv.URL, srv.URL+"/v1.0"
	t.Cleanup(outlook.UseGraph(g))
	t.Cleanup(outlook.UsePlatform(outlook.Platforms{MailShared: outlook.Platform{ClientID: "c", ClientSecret: "s"}}))
	st, body = e.do("POST", "/v1/integrations/outlook/connect", userA, tenantA, `{"redirectUri":"https://app.example/cb","app":"mail_shared"}`)
	e.expect(http.StatusOK, st, body)
	u, _ := url.Parse(body["url"].(string))
	st, body = e.do("POST", "/v1/integrations/outlook/callback", userA, tenantA, `{"state":"`+u.Query().Get("state")+`","code":"x"}`)
	e.expect(http.StatusOK, st, body)
	st, body = e.do("PUT", "/v1/integrations/outlook/mail/senders/accounting", userA, tenantA, `{"mailbox":"buchhaltung@contoso.com"}`)
	e.expect(http.StatusOK, st, body)

	st, body = e.do("POST", path, userA, tenantA, `{"channel":"email","to":["kaputt"],"subject":"x"}`)
	e.expect(http.StatusUnprocessableEntity, st, body)
	st, body = e.do("POST", path, userA, tenantA, mailBody)
	e.expect(http.StatusOK, st, body)
	if body["sender"] != "buchhaltung@contoso.com" || body["recipient"] != "rechnung@securepoint.example" {
		t.Fatalf("email: %+v", body)
	}
	var pdf []byte
	for name, content := range sent[0].Attachments {
		if strings.HasPrefix(name, "Rechnung-RE-") {
			pdf = content
		}
	}
	if sent[0].Mailbox != "buchhaltung@contoso.com" || !strings.HasPrefix(string(pdf), "%PDF-") ||
		!strings.Contains(sent[0].HTML, "anbei die Rechnung.") || sent[0].MessageID == "" {
		t.Fatalf("message: %+v", sent[0])
	}
	// Jede E-Mail steht im Protokoll, mit Bezug zur Rechnung und derselben Message-ID.
	if n := e.count(`SELECT count(*) FROM mail_messages WHERE direction = 'outgoing' AND status = 'sent' AND document_kind = 'invoice'
		AND internet_message_id = '` + sent[0].MessageID + `'`); n != 1 {
		t.Fatalf("Protokoll: %d", n)
	}

	if n := e.count(`SELECT count(*) FROM document_deliveries WHERE document_kind = 'invoice'`); n != 3 {
		t.Fatalf("Protokoll: %d Einträge", n)
	}
}
