package collab

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type TicketInput struct {
	CustomerID uuid.UUID  `json:"customerId"`
	ProjectID  *uuid.UUID `json:"projectId"`
	Type       string     `json:"type"`
	Subject    string     `json:"subject"`
	Priority   string     `json:"priority"`
	Body       string     `json:"body"`
}

type TicketUpdate struct {
	Status     string     `json:"status"`
	Priority   string     `json:"priority"`
	AssigneeID *uuid.UUID `json:"assigneeId"`
}

type Ticket struct {
	ID            uuid.UUID  `json:"id"`
	CustomerID    uuid.UUID  `json:"customerId"`
	Customer      string     `json:"customer"`
	ProjectID     *uuid.UUID `json:"projectId"`
	Project       *string    `json:"project"`
	Number        string     `json:"number"`
	Type          string     `json:"type"`
	Subject       string     `json:"subject"`
	Status        string     `json:"status"`
	Priority      string     `json:"priority"`
	AssigneeID    *uuid.UUID `json:"assigneeId"`
	Assignee      *string    `json:"assignee"`
	Author        string     `json:"author"`
	Version       int        `json:"version"`
	ArchivedAt    *time.Time `json:"archivedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	ResponseDueAt *time.Time `json:"responseDueAt,omitempty"`
}

type MessageInput struct {
	Body     string        `json:"body"`
	Internal bool          `json:"internal"`
	Files    []MessageFile `json:"-"`
}

func (in *MessageInput) validate(a database.Actor) error {
	v := customers.ValidationError{}
	text(v, "body", &in.Body, 10000, true)
	if in.Internal && a.IsPortal() {
		v["internal"] = "Nur für Mitarbeiter."
	}
	return checked(v)
}

type Message struct {
	ID        uuid.UUID `json:"id"`
	Side      string    `json:"side"`
	Author    string    `json:"author"`
	Own       bool      `json:"own"`
	Internal  bool      `json:"internal"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

const responseDue = `CASE WHEN app_customer_id() IS NULL AND t.status <> 'closed' AND t.archived_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM ticket_messages m WHERE m.tenant_id = t.tenant_id AND m.ticket_id = t.id
      AND m.side = 'staff' AND NOT m.internal
  ) THEN t.created_at + interval '24 hours' END`

const selectTicket = `
SELECT t.id, t.customer_id, c.display_name, t.project_id, p.title, t.number, t.type, t.subject, t.status, t.priority,
       CASE WHEN app_customer_id() IS NULL THEN t.assignee_id END, u.display_name, t.author, t.version, t.archived_at, t.created_at, t.updated_at,
       ` + responseDue + ` AS response_due_at
FROM tickets t
JOIN customers c ON c.tenant_id = t.tenant_id AND c.id = t.customer_id
LEFT JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
LEFT JOIN users u ON u.id = t.assignee_id AND app_customer_id() IS NULL
WHERE t.tenant_id = $1 AND ` + visible + ` `

func scanTicket(row pgx.CollectableRow) (t Ticket, err error) {
	err = row.Scan(&t.ID, &t.CustomerID, &t.Customer, &t.ProjectID, &t.Project, &t.Number, &t.Type, &t.Subject, &t.Status, &t.Priority,
		&t.AssigneeID, &t.Assignee, &t.Author, &t.Version, &t.ArchivedAt, &t.CreatedAt, &t.UpdatedAt, &t.ResponseDueAt)
	return t, err
}

func ListTickets(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Ticket], error) {
	query := selectTicket
	if !a.IsPortal() {
		switch p.Filter["queue"] {
		case "new":
			query += " AND t.status = 'open' AND t.assignee_id IS NULL AND t.archived_at IS NULL"
		case "waiting":
			query += " AND t.status = 'waiting' AND t.archived_at IS NULL"
		case "due":
			query += " AND (" + responseDue + ") < ((date_trunc('day', now() AT TIME ZONE 'Europe/Berlin') + interval '1 day') AT TIME ZONE 'Europe/Berlin')"
		}
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: query, After: "t.id < $%d", Order: "t.id DESC",
		Search: []string{"t.number", "t.subject", "c.display_name", "t.author"},
		SearchPredicate: `EXISTS (
			SELECT 1 FROM ticket_messages m
			WHERE m.tenant_id = t.tenant_id AND m.ticket_id = t.id
			  AND (app_customer_id() IS NULL OR NOT m.internal)
			  AND strpos(lower(m.body), lower($%d)) > 0
		)`,
		Filters: map[string]string{
			"status": "t.status", "type": "t.type", "priority": "t.priority", "customer": "t.customer_id::text", "project": "t.project_id::text",
			"assignee": "CASE WHEN app_customer_id() IS NULL THEN coalesce(t.assignee_id::text, 'none') END", "archived": "(t.archived_at IS NOT NULL)::text",
		},
		Defaults: map[string]string{"archived": "false"},
	}, []any{a.TenantID}, scanTicket, func(t Ticket) uuid.UUID { return t.ID })
}

func GetTicket(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Ticket, error) {
	rows, err := tx.Query(ctx, selectTicket+`AND t.id = $2`, a.TenantID, id)
	return one(rows, err, scanTicket)
}

func lockTicket(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Ticket, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM tickets WHERE tenant_id = $1 AND id = $2 FOR NO KEY UPDATE`, a.TenantID, id); err != nil {
		return Ticket{}, err
	}
	return GetTicket(ctx, tx, a, id)
}

func CreateTicket(ctx context.Context, tx pgx.Tx, a database.Actor, in TicketInput) (Ticket, error) {
	in.CustomerID = target(a, in.CustomerID)
	v := customers.ValidationError{}
	text(v, "subject", &in.Subject, 200, true)
	text(v, "body", &in.Body, 10000, true)
	if in.Priority == "" {
		in.Priority = "medium"
	}
	oneOf(v, "type", in.Type, "support", "bug", "message", "billing")
	oneOf(v, "priority", in.Priority, "low", "medium", "high")
	if err := checked(v); err != nil {
		return Ticket{}, err
	}
	if err := lockCustomer(ctx, tx, a, in.CustomerID); err != nil {
		return Ticket{}, err
	}
	number, err := database.Number(ctx, tx, a, "TK")
	if err != nil {
		return Ticket{}, err
	}
	side, name, err := author(ctx, tx, a)
	if err != nil {
		return Ticket{}, err
	}
	status := "open"
	if side == "staff" {
		status = "waiting"
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO tickets (tenant_id, customer_id, project_id, number, type, subject, priority, author, status) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		a.TenantID, in.CustomerID, in.ProjectID, number, in.Type, in.Subject, in.Priority, name, status).Scan(&id)
	if err != nil {
		return Ticket{}, refError(err)
	}
	if err := insertMessage(ctx, tx, a, in.CustomerID, id, MessageInput{Body: in.Body}); err != nil {
		return Ticket{}, err
	}
	if err := database.Audit(ctx, tx, a, "ticket.created", "ticket", id); err != nil {
		return Ticket{}, err
	}
	return GetTicket(ctx, tx, a, id)
}

func insertMessage(ctx context.Context, tx pgx.Tx, a database.Actor, customer, ticket uuid.UUID, in MessageInput) error {
	side, name, err := author(ctx, tx, a)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO ticket_messages (tenant_id, customer_id, ticket_id, side, author, user_id, internal, body) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.TenantID, customer, ticket, side, name, a.UserID, in.Internal, in.Body)
	return err
}

// Reply: eine Antwort des Kunden öffnet das Ticket wieder, eine des Auftragnehmers wartet auf ihn.
// Interne Notizen ändern nichts.
func Reply(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in MessageInput) (Ticket, error) {
	if err := in.validate(a); err != nil {
		return Ticket{}, err
	}
	t, err := lockTicket(ctx, tx, a, id)
	if err != nil {
		return t, err
	}
	if t.ArchivedAt != nil {
		return t, ErrArchived
	}
	if err := insertMessage(ctx, tx, a, t.CustomerID, id, in); err != nil {
		return t, err
	}
	if err := messageAttachments(ctx, tx, a, t.CustomerID, nil, &id, in); err != nil {
		return t, err
	}
	if !in.Internal {
		status := "waiting"
		if a.IsPortal() {
			status = "open"
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET status = $3, updated_at = now(), version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status); err != nil {
			return t, err
		}
	}
	if err := database.Audit(ctx, tx, a, "ticket.replied", "ticket", id); err != nil {
		return t, err
	}
	return GetTicket(ctx, tx, a, id)
}

func ListMessages(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, p database.Paging) (database.List[Message], error) {
	if _, err := GetTicket(ctx, tx, a, id); err != nil {
		return database.List[Message]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `SELECT id, side, author, COALESCE(user_id = $3, false), internal, body, created_at FROM ticket_messages WHERE tenant_id = $1 AND ticket_id = $2`, Order: "id DESC",
	}, []any{a.TenantID, id, a.UserID}, pgx.RowToStructByPos[Message], nil)
}

func UpdateTicket(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int, in TicketUpdate) (Ticket, error) {
	v := customers.ValidationError{}
	oneOf(v, "status", in.Status, "open", "in_progress", "waiting", "closed")
	oneOf(v, "priority", in.Priority, "low", "medium", "high")
	if err := checked(v); err != nil {
		return Ticket{}, err
	}
	t, err := lockTicket(ctx, tx, a, id)
	switch {
	case err != nil:
		return t, err
	case t.ArchivedAt != nil:
		return t, ErrArchived
	case t.Version != version:
		return t, customers.ErrStale
	}
	_, err = tx.Exec(ctx, `UPDATE tickets SET status = $3, priority = $4, assignee_id = $5, updated_at = now(), version = version + 1 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Status, in.Priority, in.AssigneeID)
	if err != nil {
		return t, refError(err)
	}
	if err := database.Audit(ctx, tx, a, "ticket.updated", "ticket", id); err != nil {
		return t, err
	}
	return GetTicket(ctx, tx, a, id)
}

// CloseTicket können beide Seiten.
func CloseTicket(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Ticket, error) {
	t, err := lockTicket(ctx, tx, a, id)
	if err != nil {
		return t, err
	}
	if t.ArchivedAt != nil {
		return t, ErrArchived
	}
	if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'closed', updated_at = now(), version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return t, err
	}
	if err := database.Audit(ctx, tx, a, "ticket.closed", "ticket", id); err != nil {
		return t, err
	}
	return GetTicket(ctx, tx, a, id)
}

// ArchiveTicket schließt ein Ticket dabei.
func ArchiveTicket(archived bool) func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (Ticket, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Ticket, error) {
		if _, err := lockTicket(ctx, tx, a, id); err != nil {
			return Ticket{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET archived_at = CASE WHEN $3 THEN now() END, status = CASE WHEN $3 THEN 'closed' ELSE status END, version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, archived); err != nil {
			return Ticket{}, err
		}
		action := "ticket.restored"
		if archived {
			action = "ticket.archived"
		}
		if err := database.Audit(ctx, tx, a, action, "ticket", id); err != nil {
			return Ticket{}, err
		}
		return GetTicket(ctx, tx, a, id)
	}
}

// DeleteTicket löscht auch die Nachrichten. Anhänge bleiben als Dokumente bestehen.
func DeleteTicket(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (struct{}, error) {
	t, err := lockTicket(ctx, tx, a, id)
	if err != nil {
		return struct{}{}, err
	}
	if t.ArchivedAt == nil {
		return struct{}{}, ErrNotArchived
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET ticket_id = NULL WHERE tenant_id = $1 AND ticket_id = $2`, a.TenantID, id); err != nil {
		return struct{}{}, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM tickets WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return struct{}{}, err
	}
	if tag.RowsAffected() == 0 {
		return struct{}{}, ErrNotArchived
	}
	return struct{}{}, database.Audit(ctx, tx, a, "ticket.deleted", "ticket", id)
}
