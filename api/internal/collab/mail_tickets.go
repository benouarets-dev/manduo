package collab

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// MailInput ist eine empfangene E-Mail, die als Kundennachricht in ein Ticket geht.
type MailInput struct {
	CustomerID uuid.UUID
	Subject    string
	Body       string
	// From ist der Absender, wie er im Ticket als Autor erscheint.
	From string
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// CreateTicketFromMail legt aus einer E-Mail ein Support-Ticket an; die E-Mail wird die erste
// Nachricht der Kundenseite. a ist der Worker im Mandanten, ohne Nutzer.
func CreateTicketFromMail(ctx context.Context, tx pgx.Tx, a database.Actor, in MailInput) (uuid.UUID, string, error) {
	subject := clip(strings.TrimSpace(in.Subject), 200)
	if subject == "" {
		subject = "(ohne Betreff)"
	}
	body := clip(strings.TrimSpace(in.Body), 10000)
	if body == "" {
		body = "(leere E-Mail)"
	}
	number, err := database.Number(ctx, tx, a, "TK")
	if err != nil {
		return uuid.Nil, "", err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO tickets (tenant_id, customer_id, number, type, subject, priority, author, status)
VALUES ($1, $2, $3, 'support', $4, 'medium', $5, 'open') RETURNING id`,
		a.TenantID, in.CustomerID, number, subject, clip(in.From, 200)).Scan(&id); err != nil {
		return uuid.Nil, "", err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO ticket_messages (tenant_id, customer_id, ticket_id, side, author, internal, body)
VALUES ($1, $2, $3, 'customer', $4, false, $5)`, a.TenantID, in.CustomerID, id, clip(in.From, 200), body); err != nil {
		return uuid.Nil, "", err
	}
	return id, number, database.Audit(ctx, tx, a, "ticket.created_from_mail", "ticket", id)
}

// AppendMailToTicket hängt eine Antwort per E-Mail an ein Ticket und öffnet es wieder.
// Archivierte Tickets bleiben unverändert.
func AppendMailToTicket(ctx context.Context, tx pgx.Tx, a database.Actor, ticket uuid.UUID, body, from string) error {
	var customer uuid.UUID
	err := tx.QueryRow(ctx, `SELECT customer_id FROM tickets WHERE tenant_id = $1 AND id = $2 AND archived_at IS NULL FOR UPDATE`,
		a.TenantID, ticket).Scan(&customer)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	body = clip(strings.TrimSpace(body), 10000)
	if body == "" {
		body = "(leere E-Mail)"
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO ticket_messages (tenant_id, customer_id, ticket_id, side, author, internal, body)
VALUES ($1, $2, $3, 'customer', $4, false, $5)`, a.TenantID, customer, ticket, clip(from, 200), body); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'open', updated_at = now(), version = version + 1 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, ticket); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "ticket.replied_by_mail", "ticket", ticket)
}
