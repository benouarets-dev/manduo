package outlook

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// LoggedMail ist ein Eintrag im E-Mail-Protokoll.
type LoggedMail struct {
	ID           uuid.UUID        `json:"id"`
	Direction    string           `json:"direction"` // outgoing | incoming
	Status       string           `json:"status"`    // sent | failed | received
	Mailbox      string           `json:"mailbox"`
	Purpose      string           `json:"purpose"`
	SentBy       string           `json:"sentBy"`
	FromAddress  string           `json:"fromAddress"`
	FromName     string           `json:"fromName"`
	To           []string         `json:"to"`
	Cc           []string         `json:"cc"`
	Subject      string           `json:"subject"`
	Preview      string           `json:"preview"`
	Attachments  []attachmentInfo `json:"attachments"`
	Error        string           `json:"error"`
	TicketID     *uuid.UUID       `json:"ticketId,omitempty"`
	TicketNumber string           `json:"ticketNumber"`
	TicketTitle  string           `json:"ticketSubject"`
	// AssignedManually: ein Mitarbeiter hat die E-Mail dem Ticket zugeordnet.
	AssignedManually  bool       `json:"assignedManually"`
	DocumentKind      string     `json:"documentKind"`
	DocumentID        *uuid.UUID `json:"documentId,omitempty"`
	InternetMessageID string     `json:"internetMessageId"`
	OccurredAt        time.Time  `json:"occurredAt"`
	// HTML steht nur in der Einzelansicht und ist bereinigt.
	HTML string `json:"html,omitempty"`
}

const loggedColumns = `m.id, m.direction, m.status, m.mailbox, m.purpose, COALESCE(u.display_name, ''), m.from_address,
       m.from_name, m.to_addresses, m.cc_addresses, m.subject, m.preview, m.attachments, m.error, m.ticket_id,
       COALESCE(t.number, ''), COALESCE(t.subject, ''), m.assigned_by IS NOT NULL, m.document_kind, m.document_id,
       m.internet_message_id, m.occurred_at`

const loggedFrom = `
FROM mail_messages m
LEFT JOIN users u ON u.id = m.user_id
LEFT JOIN tickets t ON t.tenant_id = m.tenant_id AND t.id = m.ticket_id
WHERE m.tenant_id = $1`

func scanLogged(row pgx.Row, extra ...any) (LoggedMail, error) {
	var (
		l   LoggedMail
		raw []byte
	)
	dst := append([]any{&l.ID, &l.Direction, &l.Status, &l.Mailbox, &l.Purpose, &l.SentBy, &l.FromAddress,
		&l.FromName, &l.To, &l.Cc, &l.Subject, &l.Preview, &raw, &l.Error, &l.TicketID, &l.TicketNumber, &l.TicketTitle,
		&l.AssignedManually, &l.DocumentKind, &l.DocumentID, &l.InternetMessageID, &l.OccurredAt}, extra...)
	if err := row.Scan(dst...); err != nil {
		return l, err
	}
	l.Attachments = []attachmentInfo{}
	_ = json.Unmarshal(raw, &l.Attachments)
	return l, nil
}

// ListMails liefert das Protokoll seitenweise, jüngste zuerst. Filter: direction, status,
// assignment (assigned/unassigned) und ticket.
func ListMails(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[LoggedMail], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `SELECT ` + loggedColumns + loggedFrom,
		Order:  "m.occurred_at DESC, m.id DESC",
		Search: []string{"m.subject", "m.from_address", "m.from_name", "array_to_string(m.to_addresses, ' ')",
			"m.preview", "m.internet_message_id", "COALESCE(t.number, '')", "m.mailbox"},
		Filters: map[string]string{
			"direction":  "m.direction",
			"status":     "m.status",
			"assignment": "CASE WHEN m.ticket_id IS NULL THEN 'unassigned' ELSE 'assigned' END",
			"ticket":     "m.ticket_id::text",
		},
	}, []any{a.TenantID}, func(row pgx.CollectableRow) (LoggedMail, error) { return scanLogged(row) }, func(l LoggedMail) uuid.UUID { return l.ID })
}

// GetMail liefert eine E-Mail mit bereinigtem HTML.
func GetMail(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (LoggedMail, error) {
	var body string
	l, err := scanLogged(tx.QueryRow(ctx, `SELECT `+loggedColumns+`, m.body_html`+loggedFrom+` AND m.id = $2`, a.TenantID, id), &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, customers.ErrNotFound
	}
	l.HTML = SafeHTML.Sanitize(body)
	return l, err
}

// AssignMail ordnet eine E-Mail einem Ticket zu oder löst die Zuordnung (ticket nil).
func AssignMail(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, ticket *uuid.UUID) (LoggedMail, error) {
	if ticket != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tickets WHERE tenant_id = $1 AND id = $2)`, a.TenantID, *ticket).Scan(&exists); err != nil {
			return LoggedMail{}, err
		}
		if !exists {
			return LoggedMail{}, customers.ValidationError{"ticketId": "Ticket nicht gefunden."}
		}
	}
	var assignedBy *uuid.UUID
	if ticket != nil {
		assignedBy = &a.UserID
	}
	tag, err := tx.Exec(ctx, `UPDATE mail_messages SET ticket_id = $3, assigned_by = $4 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, ticket, assignedBy)
	if err != nil {
		return LoggedMail{}, err
	}
	if tag.RowsAffected() == 0 {
		return LoggedMail{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "mail.ticket_assigned", "mail_message", id); err != nil {
		return LoggedMail{}, err
	}
	return GetMail(ctx, tx, a, id)
}
