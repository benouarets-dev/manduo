package collab

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/projects"
)

func ListProjectMessages(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, p database.Paging) (database.List[Message], error) {
	if _, err := projects.Get(ctx, tx, a, id); err != nil {
		return database.List[Message]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `SELECT id, side, author, user_id = $3, internal, body, created_at
FROM project_messages WHERE tenant_id = $1 AND project_id = $2`,
		Order: "id DESC",
	}, []any{a.TenantID, id, a.UserID}, pgx.RowToStructByPos[Message], nil)
}

func ReplyProject(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in MessageInput) (m Message, err error) {
	if err := in.validate(a); err != nil {
		return m, err
	}
	p, err := projects.Get(ctx, tx, a, id)
	if err != nil {
		return m, err
	}
	// Die Archivsperre muss auch bei parallelem Archivieren gelten.
	var archived bool
	if err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM projects
WHERE tenant_id = $1 AND id = $2 FOR SHARE`, a.TenantID, id).Scan(&archived); err != nil {
		return m, err
	}
	if archived {
		return m, ErrArchived
	}
	m.Side, m.Author, err = author(ctx, tx, a)
	if err != nil {
		return m, err
	}
	m.Own, m.Internal, m.Body = true, in.Internal, in.Body
	err = tx.QueryRow(ctx, `INSERT INTO project_messages
(tenant_id, customer_id, project_id, side, author, user_id, internal, body)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, created_at`,
		a.TenantID, p.CustomerID, id, m.Side, m.Author, a.UserID, m.Internal, m.Body).Scan(&m.ID, &m.CreatedAt)
	if err != nil {
		return m, err
	}
	if err := messageAttachments(ctx, tx, a, p.CustomerID, &id, nil, in); err != nil {
		return m, err
	}
	return m, database.Audit(ctx, tx, a, "project.message_added", "project", id)
}
