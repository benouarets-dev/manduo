package httpapi

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// Graph nimmt Anhänge in einer Nachricht nur bis etwa 3 MB an.
const maxMailAttachment = 3 << 20

const mailSendTimeout = 30 * time.Second

// deliverInput wählt den Versandweg eines ausgestellten Dokuments.
type deliverInput struct {
	Channel string   `json:"channel"` // email | post | manual
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	// From ist "purpose" (Postfach des Bereichs) oder "personal" (eigenes Postfach).
	From string `json:"from"`
	// Recipient ersetzt bei Post die Anschrift aus den Stammdaten.
	Recipient string `json:"recipient"`
}

type delivery struct {
	Channel    string     `json:"channel"`
	Recipient  string     `json:"recipient"`
	Sender     string     `json:"sender"`
	PrintJobID *uuid.UUID `json:"printJobId,omitempty"`
}

// deliverable ist ein ausgestelltes Dokument samt PDF und Kunde.
type deliverable struct {
	kind, purpose string
	id            uuid.UUID
	number        string
	filename      string
	pdf           []byte
	customer      customers.Customer
}

var errDocumentDraft = fail(http.StatusConflict, "document_draft")

func loadDeliverable(c call, kind string) (deliverable, error) {
	d := deliverable{kind: kind}
	var customerID uuid.UUID
	switch kind {
	case "invoice":
		d.purpose = "accounting"
		id, err := pathID(c, "id")
		if err != nil {
			return d, err
		}
		inv, err := billing.GetInvoice(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return d, err
		}
		if inv.Status == "draft" {
			return d, errDocumentDraft
		}
		d.id, d.number, customerID = id, inv.Number, inv.CustomerID
		number, content, err := billing.Document(c.ctx, c.tx, c.actor, "invoice", id)
		if err != nil {
			_, content, err = billing.GenerateZUGFeRDPDF(c.ctx, c.tx, c.actor, id)
		} else if number != "" {
			d.number = number
		}
		if err != nil {
			return d, err
		}
		d.pdf, d.filename = content, "Rechnung-"+d.number+".pdf"
	case "letter":
		d.purpose = "default"
		id, err := pathID(c, "id")
		if err != nil {
			return d, err
		}
		var status string
		if err := c.tx.QueryRow(c.ctx, `SELECT status, number, customer_id FROM business_letters WHERE tenant_id = $1 AND id = $2`,
			c.actor.TenantID, id).Scan(&status, &d.number, &customerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return d, customers.ErrNotFound
			}
			return d, err
		}
		if status == "draft" {
			return d, errDocumentDraft
		}
		f, err := collab.GetBusinessLetterPDF(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return d, err
		}
		d.id, d.pdf, d.filename = id, f.Content, "Schreiben-"+d.number+".pdf"
	case "quote":
		d.purpose = "sales"
		o, err := offerFromRequest(c)
		if err != nil {
			return d, err
		}
		if o.Status == "draft" || o.Number == nil {
			return d, errDocumentDraft
		}
		d.id, d.number, customerID = o.ID, *o.Number, o.CustomerID
		if d.pdf, err = renderOffer(c, o); err != nil {
			return d, err
		}
		d.filename = fmt.Sprintf("Angebot-%s.pdf", d.number)
	}
	var err error
	d.customer, err = customers.Get(c.ctx, c.tx, c.actor, customerID)
	return d, err
}

// postalAddress setzt die Anschrift für das Fenster des Briefs zusammen.
func postalAddress(cu customers.Customer) string {
	lines := []string{cu.DisplayName}
	if cu.PrimaryContact != "" && cu.PrimaryContact != cu.DisplayName {
		lines = append(lines, cu.PrimaryContact)
	}
	lines = append(lines, cu.Street, strings.TrimSpace(cu.PostalCode+" "+cu.City))
	if cu.Country != "" && cu.Country != "DE" {
		lines = append(lines, cu.Country)
	}
	out := lines[:0]
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func recipients(in []string, field string, required bool, v customers.ValidationError) []msgraph.Recipient {
	var out []msgraph.Recipient
	for _, raw := range in {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		addr, err := mail.ParseAddress(raw)
		if err != nil {
			v[field] = "Ungültige E-Mail-Adresse: " + raw
			return nil
		}
		out = append(out, msgraph.Recipient{Name: addr.Name, Email: addr.Address})
	}
	if required && len(out) == 0 {
		v[field] = "Mindestens einen Empfänger angeben."
	}
	if len(out) > 10 {
		v[field] = "Höchstens 10 Empfänger."
	}
	return out
}

// mailHTML setzt den Nachrichtentext als einfaches HTML mit Zeilenumbrüchen.
func mailHTML(message string) string {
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

func recordDelivery(c call, d deliverable, out delivery) error {
	if _, err := c.tx.Exec(c.ctx, `
INSERT INTO document_deliveries (tenant_id, document_kind, document_id, channel, recipient, sender, print_job_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		c.actor.TenantID, d.kind, d.id, out.Channel, out.Recipient, out.Sender, out.PrintJobID, c.actor.UserID); err != nil {
		return err
	}
	return database.Audit(c.ctx, c.tx, c.actor, d.kind+".delivered."+out.Channel, d.kind, d.id)
}

// deliver versendet ein ausgestelltes Dokument per E-Mail über Outlook, per Post über das
// Druck-Gateway oder vermerkt den manuellen Versand (Herunterladen).
func (s *server) deliver(kind string) func(call) (result, error) {
	return func(c call) (result, error) {
		var in deliverInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		d, err := loadDeliverable(c, kind)
		if err != nil {
			return result{}, err
		}
		out := delivery{Channel: in.Channel}
		switch in.Channel {
		case "manual":
		case "post":
			out.Recipient = strings.TrimSpace(in.Recipient)
			if out.Recipient == "" {
				out.Recipient = postalAddress(d.customer)
			}
			// Ältere Rechnungs-PDFs verweisen im Trailer falsch auf die Dokumentinfo; der Druck prüft streng.
			job, err := printing.CreateOwnJob(c.ctx, c.tx, c.actor, printing.OwnJobInput{
				CustomerID: d.customer.ID, Title: strings.TrimSuffix(d.filename, ".pdf"),
				Recipient: out.Recipient, Filename: d.filename, Content: billing.RepairInfoReference(d.pdf),
			})
			if errors.Is(err, printing.ErrNoGateway) {
				return result{}, fail(http.StatusConflict, "print_gateway_missing")
			}
			if err != nil {
				return result{}, err
			}
			out.PrintJobID, out.Sender = &job.ID, "Druck-Gateway"
		case "email":
			v := customers.ValidationError{}
			to := recipients(in.To, "to", true, v)
			cc := recipients(in.Cc, "cc", false, v)
			in.Subject = strings.TrimSpace(in.Subject)
			if in.Subject == "" || utf8.RuneCountInString(in.Subject) > 200 {
				v["subject"] = "Betreff mit höchstens 200 Zeichen angeben."
			}
			if utf8.RuneCountInString(in.Message) > 10000 {
				v["message"] = "Höchstens 10.000 Zeichen."
			}
			if len(d.pdf) > maxMailAttachment {
				v["to"] = "Das PDF ist für den Versand per E-Mail zu groß (höchstens 3 MB)."
			}
			if len(v) > 0 {
				return result{}, v
			}
			msg := outlook.Outgoing{
				Message: msgraph.Message{
					Subject: in.Subject, HTML: mailHTML(in.Message), To: to, Cc: cc,
					Attachments: []msgraph.Attachment{{Name: d.filename, ContentType: "application/pdf", Content: d.pdf}},
				},
				UserID: c.actor.UserID, DocumentKind: d.kind, DocumentID: &d.id,
			}
			ctx, cancel := context.WithTimeout(c.ctx, mailSendTimeout)
			defer cancel()
			mailer := outlook.Mailer{Pool: s.pool, Box: s.box}
			if in.From == "personal" {
				out.Sender, err = mailer.SendAsUser(ctx, c.actor.TenantID, c.actor.UserID, msg)
			} else {
				out.Sender, err = mailer.SendFor(ctx, c.actor.TenantID, d.purpose, msg)
			}
			if errors.Is(err, outlook.ErrNotConfigured) {
				return result{}, fail(http.StatusConflict, "outlook_mail_not_configured")
			}
			if errors.Is(err, outlook.ErrUnavailable) {
				return result{}, fail(http.StatusServiceUnavailable, "outlook_unavailable")
			}
			if err != nil {
				return result{}, customers.ValidationError{"send": outlook.DescribeMail(err)}
			}
			addrs := make([]string, len(to))
			for i, r := range to {
				addrs[i] = r.Email
			}
			out.Recipient = strings.Join(addrs, ", ")
		default:
			return result{}, customers.ValidationError{"channel": "Versandweg email, post oder manual wählen."}
		}
		return result{status: http.StatusOK, body: out}, recordDelivery(c, d, out)
	}
}

func (s *server) deliveryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/invoices/{id}/deliver", s.staff(identity.Role.CanBill, s.deliver("invoice")))
	mux.HandleFunc("POST /v1/quotes/{id}/deliver", s.staff(identity.Role.CanWriteSales, s.deliver("quote")))
	mux.HandleFunc("POST /v1/letters/{id}/deliver", s.staff(identity.Role.CanTrack, s.deliver("letter")))
}
