package outlook

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/microcosm-cc/bluemonday"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
)

// Outgoing ist eine E-Mail, die Manduo über Outlook versendet, samt Bezug für das Protokoll.
type Outgoing struct {
	msgraph.Message
	// UserID ist der Mitarbeiter, der sendet: für Signatur-Platzhalter und Protokoll.
	UserID       uuid.UUID
	DocumentKind string
	DocumentID   *uuid.UUID
	// TicketID ordnet die E-Mail einem Ticket zu; ohne Angabe sucht Manduo selbst.
	TicketID   *uuid.UUID
	InReplyTo  string
	References string
	// Internal: E-Mail an Mitarbeiter (Benachrichtigung), ohne rechtliche Fußzeile.
	Internal bool
}

// SafeHTML bereinigt HTML aus Signaturen und empfangenen E-Mails: Formatierung, Tabellen,
// Links und Bilder bleiben, Skripte und Ereignisse fallen weg.
var SafeHTML = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowDataURIImages()
	p.AllowAttrs("style").Globally()
	p.AllowStyles("color", "background-color", "font-family", "font-size", "font-weight", "font-style",
		"text-decoration", "text-align", "vertical-align", "line-height", "margin", "margin-top", "margin-bottom",
		"margin-left", "margin-right", "padding", "padding-top", "padding-bottom", "padding-left", "padding-right",
		"border", "border-top", "border-bottom", "border-left", "border-right", "border-collapse", "border-radius",
		"width", "max-width", "height", "max-height", "display").Globally()
	p.AllowAttrs("width", "height", "align", "valign", "cellpadding", "cellspacing", "border", "bgcolor").Globally()
	p.AllowAttrs("target").OnElements("a")
	return p
}()

// TextHTML setzt einen eingegebenen Nachrichtentext als einfaches HTML: Absätze bei
// Leerzeilen, Zeilenumbrüche bleiben erhalten.
func TextHTML(message string) string {
	var b strings.Builder
	b.WriteString(`<div style="font-family:Segoe UI,Arial,sans-serif;font-size:14px;line-height:1.5">`)
	for i, para := range strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n\n") {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(para), "\n", "<br>") + "</p>")
	}
	b.WriteString("</div>")
	return b.String()
}

// NotificationHTML ist der Inhalt einer Benachrichtigung per E-Mail an Mitarbeiter: Text, optional
// ein Link in die Verwaltung und der Hinweis, warum die E-Mail kommt.
func NotificationHTML(body, link string) string {
	out := TextHTML(body)
	if link != "" {
		out += `<p><a href="` + html.EscapeString(link) + `">In Manduo öffnen</a></p>`
	}
	return out + `<p style="font-size:12px;color:#6b7280">Diese Benachrichtigung kommt, weil du sie in Manduo in der Glocke unter Einstellungen per E-Mail gewünscht hast.</p>`
}

// profile sind die Angaben des sendenden Mitarbeiters für Signatur-Platzhalter.
type profile struct{ name, email, phone, title, company string }

func loadProfile(ctx context.Context, tx pgx.Tx, tenant, user uuid.UUID) (profile, error) {
	var p profile
	if err := tx.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, tenant).Scan(&p.company); err != nil {
		return p, err
	}
	if user == uuid.Nil {
		return p, nil
	}
	err := tx.QueryRow(ctx, `SELECT display_name, email, phone, job_title FROM users WHERE id = $1`, user).
		Scan(&p.name, &p.email, &p.phone, &p.title)
	if err == pgx.ErrNoRows {
		err = nil
	}
	return p, err
}

// withSignature hängt die Signatur an; Platzhalter wie {{name}} füllt der sendende Mitarbeiter.
func withSignature(body, signature string, p profile) string {
	signature = strings.TrimSpace(signature)
	if signature == "" {
		return body
	}
	signature = strings.NewReplacer(
		"{{name}}", html.EscapeString(p.name),
		"{{email}}", html.EscapeString(p.email),
		"{{telefon}}", html.EscapeString(p.phone),
		"{{position}}", html.EscapeString(p.title),
		"{{firma}}", html.EscapeString(p.company),
	).Replace(signature)
	return body + `<div class="manduo-signature" style="margin-top:16px">` + signature + `</div>`
}

// messageID erzeugt eine eindeutige Message-ID unter der Domain des Absenders.
func messageID(from string) string {
	domain := "manduo.local"
	if _, d, ok := strings.Cut(from, "@"); ok && d != "" {
		domain = d
	}
	return "<" + uuid.NewString() + ".manduo@" + domain + ">"
}

func header(b *bytes.Buffer, name, value string) {
	if value != "" {
		fmt.Fprintf(b, "%s: %s\r\n", name, value)
	}
}

func addressList(in []msgraph.Recipient) string {
	out := make([]string, 0, len(in))
	for _, r := range in {
		out = append(out, (&mail.Address{Name: r.Name, Address: r.Email}).String())
	}
	return strings.Join(out, ", ")
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

// buildMIME setzt die Nachricht als multipart/mixed mit HTML-Teil und Anhängen zusammen.
func buildMIME(from msgraph.Recipient, m msgraph.Message, id, inReplyTo, references string, now time.Time) []byte {
	var b bytes.Buffer
	boundary := "manduo-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	header(&b, "From", (&mail.Address{Name: from.Name, Address: from.Email}).String())
	header(&b, "To", addressList(m.To))
	header(&b, "Cc", addressList(m.Cc))
	header(&b, "Bcc", addressList(m.Bcc))
	header(&b, "Reply-To", addressList(m.ReplyTo))
	header(&b, "Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header(&b, "Date", now.Format(time.RFC1123Z))
	header(&b, "Message-ID", id)
	header(&b, "In-Reply-To", inReplyTo)
	header(&b, "References", references)
	header(&b, "MIME-Version", "1.0")
	header(&b, "Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	b.WriteString("\r\n")

	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary)
	qp := quotedprintable.NewWriter(&b)
	_, _ = qp.Write([]byte(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>` + m.HTML + `</body></html>`))
	_ = qp.Close()
	b.WriteString("\r\n")
	for _, a := range m.Attachments {
		name := mime.QEncoding.Encode("utf-8", a.Name)
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=\"%s\"\r\nContent-Disposition: attachment; filename=\"%s\"\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n",
			boundary, a.ContentType, name, name, wrap76(base64.StdEncoding.EncodeToString(a.Content)))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

var reTags = regexp.MustCompile(`(?s)<style.*?</style>|<[^>]+>`)

// preview ist der Textanfang einer HTML-Nachricht für Listen.
func preview(body string) string {
	text := strings.Join(strings.Fields(html.UnescapeString(reTags.ReplaceAllString(body, " "))), " ")
	if utf8.RuneCountInString(text) > 240 {
		text = string([]rune(text)[:240]) + " …"
	}
	return text
}

// MatchTicket sucht das Ticket einer E-Mail: zuerst über Message-IDs aus In-Reply-To und
// References, dann über die Unterhaltung (Conversation-ID), zuletzt über die Ticketnummer im Betreff.
func MatchTicket(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, subject, inReplyTo, references, conversation string) (*uuid.UUID, error) {
	var id uuid.UUID
	ids := strings.Fields(inReplyTo + " " + references)
	if len(ids) > 0 {
		err := tx.QueryRow(ctx, `
SELECT ticket_id FROM mail_messages
WHERE tenant_id = $1 AND internet_message_id = ANY($2) AND ticket_id IS NOT NULL
ORDER BY occurred_at DESC LIMIT 1`, tenant, ids).Scan(&id)
		if err == nil {
			return &id, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
	}
	if conversation != "" {
		err := tx.QueryRow(ctx, `
SELECT ticket_id FROM mail_messages
WHERE tenant_id = $1 AND conversation_id = $2 AND ticket_id IS NOT NULL
ORDER BY occurred_at DESC LIMIT 1`, tenant, conversation).Scan(&id)
		if err == nil {
			return &id, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
	}
	if strings.TrimSpace(subject) == "" {
		return nil, nil
	}
	err := tx.QueryRow(ctx, `
SELECT id FROM tickets
WHERE tenant_id = $1 AND length(number) >= 5 AND position(lower(number) IN lower($2)) > 0
ORDER BY length(number) DESC, created_at DESC LIMIT 1`, tenant, subject).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

type attachmentInfo struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

// sendAndLog versendet die Nachricht aus dem Postfach und hält sie im Protokoll fest, auch
// wenn der Versand scheitert.
func (m Mailer) sendAndLog(ctx context.Context, tenant uuid.UUID, purpose string, from msgraph.Recipient, target, signature string,
	cred msgraph.Credentials, out Outgoing) error {
	var (
		p      profile
		footer string
	)
	err := database.WithWorkerTenant(ctx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) (err error) {
		if p, err = loadProfile(ctx, tx, tenant, out.UserID); err != nil || out.Internal {
			return err
		}
		footer, _, err = legalFooter(ctx, tx, tenant)
		return err
	})
	if err != nil {
		return err
	}
	msg := out.Message
	msg.HTML = withLegalFooter(withSignature(msg.HTML, signature, p), footer)
	now := time.Now().UTC()
	id := messageID(from.Email)
	sendErr := client().SendMIME(ctx, cred, target, buildMIME(from, msg, id, out.InReplyTo, out.References, now))

	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", DescribeMail(sendErr)
	}
	attachments := make([]attachmentInfo, 0, len(msg.Attachments))
	for _, a := range msg.Attachments {
		attachments = append(attachments, attachmentInfo{a.Name, len(a.Content)})
	}
	attachJSON, _ := json.Marshal(attachments)
	emails := func(in []msgraph.Recipient) []string {
		out := make([]string, 0, len(in))
		for _, r := range in {
			out = append(out, r.Email)
		}
		return out
	}
	var user *uuid.UUID
	if out.UserID != uuid.Nil {
		user = &out.UserID
	}
	saveCtx := context.WithoutCancel(ctx)
	logErr := database.WithWorkerTenant(saveCtx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		ticket := out.TicketID
		if ticket == nil {
			var err error
			if ticket, err = MatchTicket(saveCtx, tx, tenant, msg.Subject, out.InReplyTo, out.References, ""); err != nil {
				return err
			}
		}
		_, err := tx.Exec(saveCtx, `
INSERT INTO mail_messages (tenant_id, direction, status, mailbox, purpose, user_id, from_address, from_name,
  to_addresses, cc_addresses, bcc_addresses, subject, body_html, preview, attachments, internet_message_id,
  in_reply_to, message_references, error, ticket_id, document_kind, document_id, occurred_at)
VALUES ($1, 'outgoing', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)`,
			tenant, status, from.Email, purpose, user, from.Email, from.Name, emails(msg.To), emails(msg.Cc), emails(msg.Bcc),
			msg.Subject, msg.HTML, preview(msg.HTML), attachJSON, id, out.InReplyTo, out.References, errText, ticket,
			out.DocumentKind, out.DocumentID, now)
		return err
	})
	if sendErr != nil {
		return sendErr
	}
	return logErr
}
