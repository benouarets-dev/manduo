package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// addStaff legt einen weiteren Mitarbeiter mit Dev-Anmeldung im Mandanten an.
func addStaff(t *testing.T, e env, subject, role string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	ctx := context.Background()
	if err := e.owner.QueryRow(ctx, `INSERT INTO users (email, display_name) VALUES ($1, $1) RETURNING id`, subject+"@example.test").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(ctx, `INSERT INTO identities (issuer, subject, user_id) VALUES ('dev', $1, $2)`, subject, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, tenantA, id, role); err != nil {
		t.Fatal(err)
	}
	return id
}

func notificationKinds(t *testing.T, e env, user string) []string {
	t.Helper()
	st, body := e.do("GET", "/v1/notifications", user, tenantA, "")
	e.expect(http.StatusOK, st, body)
	var kinds []string
	for _, it := range body["items"].([]any) {
		kinds = append(kinds, it.(map[string]any)["kind"].(string))
	}
	return kinds
}

func TestNotificationPreferencesPaidAndOverdue(t *testing.T) {
	e := setupSales(t)
	addStaff(t, e.env, "kollegin", "admin")

	// Standard: alles in der Glocke, nichts per E-Mail.
	st, prefs := e.do("GET", "/v1/notifications/preferences", "kollegin", tenantA, "")
	e.expect(http.StatusOK, st, prefs)
	if items := prefs["items"].([]any); len(items) != len(database.NotificationCategories) || items[0].(map[string]any)["inApp"] != true {
		t.Fatalf("default preferences: %v", prefs)
	}
	// Buchhaltung nur per E-Mail.
	st, prefs = e.do("PUT", "/v1/notifications/preferences", "kollegin", tenantA, `{"items":[{"category":"billing","inApp":false,"email":true}]}`)
	e.expect(http.StatusOK, st, prefs)
	if st, _ := e.do("PUT", "/v1/notifications/preferences", "kollegin", tenantA, `{"items":[{"category":"nope","inApp":true,"email":false}]}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("unknown category: %d", st)
	}

	// Zahlung erfassen: Die Kollegin bekommt eine E-Mail-Meldung, aber nichts in der Glocke.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Zahler GmbH","email":"z@example.test","street":"Weg 1","postalCode":"80331","city":"München","country":"DE"}`)
	e.expect(http.StatusCreated, st, cust)
	today := time.Now().Format(time.DateOnly)
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{"customerId":"`+cust["id"].(string)+`","type":"invoice","title":"Test","date":"`+today+`","dueDate":"`+today+`",
		"items":[{"name":"Leistung","unit":"Stk","quantityMilli":1000,"priceCents":10000,"taxRate":1900}]}`)
	e.expect(http.StatusCreated, st, inv)
	st, paid := e.do("POST", "/v1/invoices/"+inv["id"].(string)+"/payment", userA, tenantA, `{"amountCents":11900}`)
	e.expect(http.StatusOK, st, paid)
	ctx := context.Background()
	var hidden, pending bool
	if err := e.owner.QueryRow(ctx, `SELECT hidden, email_pending FROM notifications WHERE kind = 'invoice.paid' AND user_id = (SELECT user_id FROM identities WHERE subject = 'kollegin')`).Scan(&hidden, &pending); err != nil {
		t.Fatal(err)
	}
	if !hidden || !pending {
		t.Fatalf("paid notification: hidden=%v pending=%v", hidden, pending)
	}
	for _, k := range notificationKinds(t, e.env, "kollegin") {
		if k == "invoice.paid" {
			t.Fatal("email-only notification shows in the bell")
		}
	}
	// Wer selbst bucht, wird nicht benachrichtigt.
	for _, k := range notificationKinds(t, e.env, userA) {
		if k == "invoice.paid" {
			t.Fatal("actor got own payment notification")
		}
	}

	// Der Worker holt die E-Mail genau einmal ab (ohne Outlook-Postfach entfällt der Versand).
	claim := func() int {
		n := 0
		_ = pgx.BeginFunc(ctx, e.app, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `SELECT count(*) FROM claim_notification_emails(50)`).Scan(&n)
		})
		return n
	}
	if n := claim(); n != 1 {
		t.Fatalf("claimed %d emails", n)
	}
	if n := claim(); n != 0 {
		t.Fatalf("claimed again: %d", n)
	}

	// Überfällige Rechnung: einmal melden, auch bei mehreren Läufen.
	st, late := e.do("POST", "/v1/invoices", userA, tenantA, `{"customerId":"`+cust["id"].(string)+`","type":"invoice","title":"Spät","date":"`+today+`","dueDate":"`+today+`",
		"items":[{"name":"Leistung","unit":"Stk","quantityMilli":1000,"priceCents":5000,"taxRate":1900}]}`)
	e.expect(http.StatusCreated, st, late)
	w := alerts.Worker{Pool: e.app, Checks: []alerts.Check{alerts.OverdueInvoices}}
	for range 2 {
		if err := w.RunChecks(ctx, time.Now().Add(72*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	overdue := 0
	for _, k := range notificationKinds(t, e.env, userA) {
		if k == "invoice.overdue" {
			overdue++
		}
	}
	if overdue != 1 {
		t.Fatalf("overdue notifications for userA: %d", overdue)
	}
}
