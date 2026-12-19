// Package alerts erzeugt zeitgesteuerte Benachrichtigungen (überfällige Rechnungen, Fristen) und
// versendet Benachrichtigungen per E-Mail an Mitarbeiter, die das eingestellt haben.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/analytics"
	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/netguard"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// Check ist eine stündliche Prüfung je Mandant.
type Check func(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error

type Worker struct {
	Pool   *pgxpool.Pool
	Mailer outlook.Mailer
	Log    *slog.Logger
	// WebURL ist die Adresse der Verwaltung für Links in E-Mails (MANDUO_WEB_URL); leer heißt ohne Link.
	WebURL string
	// Checks laufen stündlich für jeden Mandanten; Standard sind alle Prüfungen dieses Pakets.
	Checks []Check
	// MailChecks erzeugen zusätzlich E-Mails an Kunden; sie gehen nach dem Commit raus.
	MailChecks []MailCheck
	// FrequentChecks laufen alle fünf Minuten (Website-Überwachung).
	FrequentChecks []Check
}

// Mail ist eine E-Mail an Kunden aus einer Prüfung.
type Mail struct {
	To            []msgraph.Recipient
	Subject, Text string
}

// MailCheck ist eine stündliche Prüfung je Mandant, die Kunden per E-Mail informiert.
type MailCheck func(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) ([]Mail, error)

// DefaultMailChecks sind die stündlichen Prüfungen mit Kundenmails.
var DefaultMailChecks = []MailCheck{PrintLowCredit, WebsiteReports}

// WebsiteReports versendet montags die Analytics-Wochenberichte an die eingetragenen Empfänger.
func WebsiteReports(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) ([]Mail, error) {
	reports, err := analytics.WeeklyReports(ctx, tx, a, now)
	mails := make([]Mail, 0, len(reports))
	for _, r := range reports {
		to := make([]msgraph.Recipient, 0, len(r.Recipients))
		for _, e := range r.Recipients {
			to = append(to, msgraph.Recipient{Email: e})
		}
		mails = append(mails, Mail{To: to, Subject: r.Subject, Text: r.Text})
	}
	return mails, err
}

// DefaultFrequentChecks laufen alle fünf Minuten: Erreichbarkeit und SSL der Websites.
var DefaultFrequentChecks = []Check{analytics.CheckWebsites(netguard.Client(15 * time.Second))}

// PrintLowCredit warnt Kunden, deren Druckguthaben unter die Schwelle fällt.
func PrintLowCredit(ctx context.Context, tx pgx.Tx, a database.Actor, _ time.Time) ([]Mail, error) {
	found, err := printing.LowCredit(ctx, tx, a)
	mails := make([]Mail, 0, len(found))
	for _, m := range found {
		mails = append(mails, Mail{To: []msgraph.Recipient{{Name: m.Name, Email: m.Email}}, Subject: m.Subject, Text: m.Text})
	}
	return mails, err
}

var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}()

func (w Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var lastChecks, lastFrequent time.Time
	for {
		if n, err := w.SendEmails(ctx); err != nil {
			w.Log.Error("notification emails", "err", err)
		} else if n > 0 {
			w.Log.Info("notification emails sent", "count", n)
		}
		if time.Since(lastFrequent) >= 5*time.Minute {
			frequent := w.FrequentChecks
			if frequent == nil {
				frequent = DefaultFrequentChecks
			}
			if err := w.run(ctx, time.Now(), frequent, []MailCheck{}); err != nil {
				w.Log.Error("frequent alert checks", "err", err)
			}
			lastFrequent = time.Now()
		}
		if time.Since(lastChecks) >= time.Hour {
			if err := w.RunChecks(ctx, time.Now()); err != nil {
				w.Log.Error("alert checks", "err", err)
			}
			lastChecks = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunChecks führt alle Prüfungen für jeden Mandanten in einer eigenen Transaktion aus; der Fehler
// eines Mandanten hält die übrigen nicht auf.
func (w Worker) RunChecks(ctx context.Context, now time.Time) error {
	checks := w.Checks
	if checks == nil {
		checks = DefaultChecks
	}
	mailChecks := w.MailChecks
	if mailChecks == nil {
		mailChecks = DefaultMailChecks
	}
	return w.run(ctx, now, checks, mailChecks)
}

func (w Worker) run(ctx context.Context, now time.Time, checks []Check, mailChecks []MailCheck) error {
	var tenants []uuid.UUID
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM tenants ORDER BY id`)
		if err != nil {
			return err
		}
		tenants, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, tenant := range tenants {
		for _, check := range checks {
			if err := database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, a database.Actor) error {
				return check(ctx, tx, a, now)
			}); err != nil {
				errs = append(errs, err)
			}
		}
		for _, check := range mailChecks {
			var mails []Mail
			if err := database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, a database.Actor) error {
				var err error
				mails, err = check(ctx, tx, a, now)
				return err
			}); err != nil {
				errs = append(errs, err)
				continue
			}
			for _, m := range mails {
				w.sendCustomerMail(ctx, tenant, m)
			}
		}
	}
	return errors.Join(errs...)
}

// DefaultChecks sind die stündlichen Prüfungen.
var DefaultChecks = []Check{OverdueInvoices, billing.DuePayables, collab.ContractDeadlines}

// OverdueInvoices meldet Rechnungen einmal, sobald sie überfällig werden. Ältere Rückstände
// (mehr als 14 Tage über dem Ziel) gelten als bekannt und lösen keine Meldung mehr aus.
func OverdueInvoices(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error {
	today := now.In(berlin).Format(time.DateOnly)
	rows, err := tx.Query(ctx, `
SELECT i.id, i.number, coalesce(c.display_name, ''), i.gross_cents - i.paid_cents, to_char(i.due_date, 'DD.MM.YYYY')
FROM invoices i
LEFT JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1 AND i.kind <> 'quote' AND i.issuer = 'manduo'
  AND i.status IN ('open', 'partially_paid') AND i.gross_cents > i.paid_cents
  AND i.due_date < $2::date AND i.due_date >= $2::date - 14`, a.TenantID, today)
	if err != nil {
		return err
	}
	type overdue struct {
		id                    uuid.UUID
		number, customer, due string
		open                  int64
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (o overdue, err error) {
		err = r.Scan(&o.id, &o.number, &o.customer, &o.open, &o.due)
		return o, err
	})
	if err != nil {
		return err
	}
	for _, o := range items {
		body := o.customer + ": " + euro(o.open) + " offen, fällig seit " + o.due + "."
		if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "invoice.overdue:"+o.id.String(), "invoice.overdue",
			"Rechnung überfällig: "+o.number, body, "/invoices/"+o.id.String()); err != nil {
			return err
		}
	}
	return nil
}

// euro formatiert Cent-Beträge deutsch ("1.234,50 €").
func euro(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole, frac := cents/100, cents%100
	digits := strconv.FormatInt(whole, 10)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(d)
	}
	out := fmt.Sprintf("%s,%02d €", b.String(), frac)
	if neg {
		return "-" + out
	}
	return out
}

// sendCustomerMail versendet über das allgemeine Postfach; ohne Postfach entfällt die E-Mail,
// die Portal-Benachrichtigung bleibt.
func (w Worker) sendCustomerMail(ctx context.Context, tenant uuid.UUID, m Mail) {
	if w.Mailer.Pool == nil {
		return
	}
	msg := msgraph.Message{Subject: m.Subject, HTML: outlook.TextHTML(m.Text), To: m.To}
	if _, err := w.Mailer.SendFor(ctx, tenant, "default", outlook.Outgoing{Message: msg}); err != nil && !errors.Is(err, outlook.ErrNotConfigured) && w.Log != nil {
		w.Log.Warn("customer alert email", "tenant", tenant, "err", err)
	}
}

// SendEmails stellt Benachrichtigungen per E-Mail zu, für die der Empfänger das eingestellt hat.
// Versendet wird über das allgemeine Outlook-Postfach des Mandanten; ohne eingerichtetes Postfach
// entfällt die E-Mail (die Meldung bleibt in der Glocke).
func (w Worker) SendEmails(ctx context.Context) (int, error) {
	type pending struct {
		tenant, id                           uuid.UUID
		email, name, kind, title, body, href string
	}
	var items []pending
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT tenant_id, id, email, display_name, kind, title, body, href FROM claim_notification_emails(50)`)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p pending, err error) {
			err = r.Scan(&p.tenant, &p.id, &p.email, &p.name, &p.kind, &p.title, &p.body, &p.href)
			return p, err
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, p := range items {
		if strings.TrimSpace(p.email) == "" {
			continue
		}
		var link string
		if w.WebURL != "" && p.href != "" {
			link = strings.TrimRight(w.WebURL, "/") + p.href
		}
		msg := msgraph.Message{
			Subject: p.title,
			HTML:    outlook.NotificationHTML(p.body, link),
			To:      []msgraph.Recipient{{Name: p.name, Email: p.email}},
		}
		if _, err := w.Mailer.SendFor(ctx, p.tenant, "default", outlook.Outgoing{Message: msg, Internal: true}); err != nil {
			if !errors.Is(err, outlook.ErrNotConfigured) {
				w.Log.Warn("notification email", "tenant", p.tenant, "kind", p.kind, "err", err)
			}
			continue
		}
		sent++
	}
	return sent, nil
}
