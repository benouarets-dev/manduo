package outlook

import (
	"context"
	"errors"
	"html"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

// inboxStart begrenzt den ersten Abgleich eines Postfachs auf die letzten Tage.
const inboxStart = 7 * 24 * time.Hour

// InboxWorker liest die Posteingänge der Bereichs-Postfächer mit „Eingang mitlesen“: neue
// E-Mails landen im Protokoll und werden, wenn möglich, ihrem Ticket zugeordnet.
type InboxWorker struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
	Log  *slog.Logger
}

func (w InboxWorker) Run(ctx context.Context) {
	// Jede Minute prüfen; gelesen wird nur, was nach seinem Intervall fällig ist.
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if n, err := w.SyncAll(ctx); err != nil {
			w.Log.Error("outlook inbox sync", "err", err)
		} else if n > 0 {
			w.Log.Info("outlook inbox synced", "messages", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type inbox struct {
	// support: Das Postfach ist dem Bereich Support zugewiesen; neue E-Mails werden Tickets.
	support         bool
	tenant          uuid.UUID
	mailbox, target string
	deltaLink       string
	syncedAt        *time.Time
}

// SyncAll gleicht alle fälligen Postfächer mit „Eingang mitlesen“ ab und liefert die Zahl neuer E-Mails.
func (w InboxWorker) SyncAll(ctx context.Context) (int, error) {
	if !currentPlatform(AppMailShared).available() {
		return 0, nil
	}
	var boxes []inbox
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		// Ein Postfach kann mehreren Bereichen zugewiesen sein; es wird nur einmal gelesen.
		rows, err := tx.Query(ctx, `
SELECT tenant_id, min(mailbox), min(COALESCE(NULLIF(graph_user_id, ''), mailbox)), max(delta_link), max(synced_at),
       bool_or(purpose = 'support')
FROM outlook_mail_senders WHERE sync_inbox
GROUP BY tenant_id, lower(mailbox)
HAVING max(sync_attempted_at) IS NULL
    OR max(sync_attempted_at) <= now() - make_interval(mins => min(sync_interval_minutes)) + interval '10 seconds'`)
		if err != nil {
			return err
		}
		boxes, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (inbox, error) {
			var b inbox
			return b, r.Scan(&b.tenant, &b.mailbox, &b.target, &b.deltaLink, &b.syncedAt, &b.support)
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	for _, b := range boxes {
		n, err := w.sync(ctx, b)
		total += n
		if err != nil {
			w.Log.Warn("outlook inbox", "tenant", b.tenant, "mailbox", b.mailbox, "err", err)
		}
	}
	return total, nil
}

func (w InboxWorker) sync(ctx context.Context, b inbox) (int, error) {
	m := Mailer{w.Pool, w.Box}
	cred, err := m.sharedCredentials(ctx, b.tenant)
	if err != nil {
		return 0, w.record(ctx, b, "", err)
	}
	messages, delta, err := client().InboxDelta(ctx, cred, b.target, b.deltaLink, time.Now().Add(-inboxStart))
	if err != nil {
		return 0, w.record(ctx, b, "", err)
	}
	added := 0
	for _, msg := range messages {
		headers, err := client().MessageHeaders(ctx, cred, b.target, msg.ID)
		if err != nil {
			headers = map[string]string{}
		}
		ok, err := w.store(ctx, b, msg, headers)
		if err != nil {
			return added, w.record(ctx, b, "", err)
		}
		if ok {
			added++
		}
	}
	return added, w.record(ctx, b, delta, nil)
}

// store legt eine empfangene E-Mail im Protokoll ab; doppelte Abrufe ändern nichts.
func (w InboxWorker) store(ctx context.Context, b inbox, msg msgraph.InboxMessage, headers map[string]string) (bool, error) {
	body := msg.Body.Content
	if !strings.EqualFold(msg.Body.ContentType, "html") {
		body = "<pre>" + htmlEscape(body) + "</pre>"
	}
	received, err := time.Parse(time.RFC3339, msg.ReceivedDateTime)
	if err != nil {
		received = time.Now().UTC()
	}
	from, name := msg.FromAddress()
	inserted := false
	err = database.WithWorkerTenant(ctx, w.Pool, b.tenant, func(tx pgx.Tx, _ database.Actor) error {
		ticket, err := MatchTicket(ctx, tx, b.tenant, msg.Subject, headers["in-reply-to"], headers["references"], msg.ConversationID)
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
INSERT INTO mail_messages (tenant_id, direction, status, mailbox, from_address, from_name, to_addresses, cc_addresses,
  subject, body_html, preview, graph_message_id, internet_message_id, conversation_id, in_reply_to, message_references,
  ticket_id, occurred_at, attachments)
VALUES ($1, 'incoming', 'received', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
  CASE WHEN $17 THEN '[{"name":"Anhang"}]'::jsonb ELSE '[]'::jsonb END)
ON CONFLICT DO NOTHING RETURNING id`,
			b.tenant, b.mailbox, from, name, msgraph.Addresses(msg.ToRecipients), msgraph.Addresses(msg.CcRecipients),
			msg.Subject, body, preview(body), msg.ID, msg.InternetMessageID, msg.ConversationID,
			headers["in-reply-to"], headers["references"], ticket, received, msg.HasAttachments).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		inserted = true
		return w.toTicket(ctx, tx, b, id, ticket, msg, headers, body)
	})
	return inserted, err
}

// record hält den Stand des Abgleichs fest; ein neuer deltaLink gilt für den nächsten Abruf.
func (w InboxWorker) record(ctx context.Context, b inbox, delta string, syncErr error) error {
	msg := ""
	if syncErr != nil {
		msg = DescribeMail(syncErr)
	}
	saveCtx := context.WithoutCancel(ctx)
	err := database.WithWorkerTenant(saveCtx, w.Pool, b.tenant, func(tx pgx.Tx, _ database.Actor) error {
		// Ein Fehler wird einmal gemeldet, bis der Abgleich wieder klappt.
		key := "mail.sync_failed:" + strings.ToLower(b.mailbox)
		if msg != "" {
			if _, err := database.NotifyStaffOnce(saveCtx, tx, b.tenant, key, "mail.sync_failed", "E-Mail-Abgleich fehlgeschlagen: "+b.mailbox,
				msg, "/integrations?tab=email"); err != nil {
				return err
			}
		} else if _, err := database.ClearNotificationMark(saveCtx, tx, b.tenant, key); err != nil {
			return err
		}
		_, err := tx.Exec(saveCtx, `
UPDATE outlook_mail_senders
SET delta_link = CASE WHEN $3 <> '' THEN $3 ELSE delta_link END, sync_error = $4, sync_attempted_at = now(),
    synced_at = CASE WHEN $4 = '' THEN now() ELSE synced_at END
WHERE tenant_id = $1 AND lower(mailbox) = lower($2) AND sync_inbox`, b.tenant, b.mailbox, delta, msg)
		return err
	})
	if syncErr != nil {
		return syncErr
	}
	return err
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// toTicket führt eine neue E-Mail im Ticket weiter: Antworten auf ein Ticket werden dort eine
// Nachricht, alle übrigen E-Mails an das Support-Postfach ein neues Ticket des Kunden, den
// Manduo über die Absenderadresse findet. Automatische Antworten bleiben im Protokoll.
func (w InboxWorker) toTicket(ctx context.Context, tx pgx.Tx, b inbox, mailID uuid.UUID, ticket *uuid.UUID,
	msg msgraph.InboxMessage, headers map[string]string, body string) error {
	from, name := msg.FromAddress()
	author := name
	if author == "" {
		author = from
	}
	if automated(from, headers) {
		return nil
	}
	a := database.Actor{TenantID: b.tenant}
	if ticket != nil {
		return collab.AppendMailToTicket(ctx, tx, a, *ticket, htmlText(body), author)
	}
	if !b.support || strings.EqualFold(from, b.mailbox) {
		return nil
	}
	customer, err := matchCustomer(ctx, tx, b.tenant, from)
	if err != nil || customer == nil {
		return err
	}
	id, _, err := collab.CreateTicketFromMail(ctx, tx, a, collab.MailInput{
		CustomerID: *customer, Subject: msg.Subject, Body: htmlText(body), From: author,
	})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE mail_messages SET ticket_id = $3 WHERE tenant_id = $1 AND id = $2`, b.tenant, mailID, id); err != nil {
		return err
	}
	return database.NotifyStaff(ctx, tx, b.tenant, "ticket.from_mail", "Neues Ticket aus E-Mail: "+msg.Subject,
		"Von "+author+" an "+b.mailbox, "/tickets/"+id.String())
}

// automated erkennt Abwesenheitsnotizen, Rückläufer und Massenmails.
func automated(from string, headers map[string]string) bool {
	if v := strings.ToLower(strings.TrimSpace(headers["auto-submitted"])); v != "" && v != "no" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(headers["precedence"])) {
	case "bulk", "junk", "list", "auto_reply":
		return true
	}
	if headers["list-id"] != "" || headers["x-autoreply"] != "" || headers["x-autorespond"] != "" {
		return true
	}
	local, _, _ := strings.Cut(strings.ToLower(from), "@")
	for _, p := range []string{"noreply", "no-reply", "donotreply", "do-not-reply", "mailer-daemon", "postmaster"} {
		if strings.Contains(local, p) {
			return true
		}
	}
	return false
}

// Freemail-Domains sagen nichts über den Kunden aus.
var freemail = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "gmx.de": true, "gmx.net": true, "gmx.at": true, "web.de": true,
	"outlook.com": true, "outlook.de": true, "hotmail.com": true, "hotmail.de": true, "live.com": true, "live.de": true,
	"yahoo.com": true, "yahoo.de": true, "icloud.com": true, "me.com": true, "t-online.de": true, "posteo.de": true,
	"mail.de": true, "aol.com": true, "freenet.de": true, "protonmail.com": true, "proton.me": true,
}

// matchCustomer sucht den Kunden zur Absenderadresse: Ansprechpartner, dann Kunden-E-Mail, dann
// eindeutig dieselbe Firmen-Domain.
func matchCustomer(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, from string) (*uuid.UUID, error) {
	from = strings.ToLower(strings.TrimSpace(from))
	if from == "" {
		return nil, nil
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT c.id FROM customers c
WHERE c.tenant_id = $1 AND c.archived_at IS NULL AND (
  lower(c.email) = $2 OR EXISTS (
    SELECT 1 FROM contacts k WHERE k.tenant_id = c.tenant_id AND k.customer_id = c.id AND lower(k.email) = $2))
ORDER BY EXISTS (SELECT 1 FROM contacts k WHERE k.tenant_id = c.tenant_id AND k.customer_id = c.id AND lower(k.email) = $2) DESC,
         c.created_at
LIMIT 1`, tenant, from).Scan(&id)
	if err == nil {
		return &id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	_, domain, ok := strings.Cut(from, "@")
	if !ok || domain == "" || freemail[domain] {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
SELECT DISTINCT c.id FROM customers c
WHERE c.tenant_id = $1 AND c.archived_at IS NULL AND (
  split_part(lower(c.email), '@', 2) = $2 OR EXISTS (
    SELECT 1 FROM contacts k WHERE k.tenant_id = c.tenant_id AND k.customer_id = c.id AND split_part(lower(k.email), '@', 2) = $2))
LIMIT 2`, tenant, domain)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) != 1 {
		return nil, err
	}
	return &ids[0], nil
}

var (
	reBreaks = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|tr|h[1-6])>`)
	reBlank  = regexp.MustCompile(`\n{3,}`)
)

// htmlText macht aus dem HTML einer E-Mail lesbaren Text für die Ticket-Unterhaltung.
func htmlText(body string) string {
	text := reBreaks.ReplaceAllString(body, "\n")
	text = html.UnescapeString(reTags.ReplaceAllString(text, ""))
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(strings.Join(strings.Fields(l), " "), " ")
	}
	return strings.TrimSpace(reBlank.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}
