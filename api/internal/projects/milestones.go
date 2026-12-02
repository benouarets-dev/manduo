package projects

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type MilestoneInput struct {
	Title       string  `json:"title"`
	DueDate     *string `json:"dueDate"`
	AmountCents *int64  `json:"amountCents"`
}

type Milestone struct {
	ID          uuid.UUID  `json:"id"`
	ProjectID   uuid.UUID  `json:"projectId"`
	Title       string     `json:"title"`
	DueDate     *string    `json:"dueDate"`
	CompletedAt *time.Time `json:"completedAt"`
	AmountCents *int64     `json:"amountCents"`
	Position    int        `json:"position"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type MilestoneList struct {
	Items []Milestone `json:"items"`
}

type GlobalTask struct {
	Task
	ProjectID     uuid.UUID `json:"projectId"`
	ProjectNumber string    `json:"projectNumber"`
	ProjectTitle  string    `json:"projectTitle"`
	Customer      string    `json:"customer"`
}

type GlobalBoard struct {
	Items []GlobalTask `json:"items"`
}

// ListGlobalBoard lädt alle Aufgaben offener, nicht archivierter Projekte des Mandanten.
func ListGlobalBoard(ctx context.Context, tx pgx.Tx, a database.Actor) (GlobalBoard, error) {
	rows, err := tx.Query(ctx, `
SELECT k.id, k.title, k.description, k.status, k.priority, k.due_date::text, k.assignee_id, k.public, k.number, u.display_name, k.version,
       p.id, p.number, p.title, c.display_name
FROM project_tasks k
JOIN projects p ON p.tenant_id = k.tenant_id AND p.id = k.project_id
JOIN customers c ON c.tenant_id = p.tenant_id AND c.id = p.customer_id
LEFT JOIN users u ON u.id = k.assignee_id
WHERE k.tenant_id = $1 AND p.archived_at IS NULL AND p.status = 'open'
  AND (c.source = 'sevdesk' OR NOT app_managed())
ORDER BY k.status, k.position, k.id`, a.TenantID)
	if err != nil {
		return GlobalBoard{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t GlobalTask, err error) {
		err = row.Scan(
			&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.DueDate, &t.AssigneeID, &t.Public, &t.Number, &t.Assignee, &t.Version,
			&t.ProjectID, &t.ProjectNumber, &t.ProjectTitle, &t.Customer,
		)
		return t, err
	})
	if err != nil {
		return GlobalBoard{}, err
	}
	if items == nil {
		items = []GlobalTask{}
	}
	return GlobalBoard{Items: items}, nil
}

func ListMilestones(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID) (MilestoneList, error) {
	if _, err := Get(ctx, tx, a, project); err != nil {
		return MilestoneList{}, err
	}
	rows, err := tx.Query(ctx, `
SELECT id, project_id, title, due_date::text, completed_at, amount_cents, position, created_at
FROM project_milestones
WHERE tenant_id = $1 AND project_id = $2
ORDER BY position, due_date NULLS LAST, id`, a.TenantID, project)
	if err != nil {
		return MilestoneList{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m Milestone, err error) {
		err = row.Scan(&m.ID, &m.ProjectID, &m.Title, &m.DueDate, &m.CompletedAt, &m.AmountCents, &m.Position, &m.CreatedAt)
		return m, err
	})
	if err != nil {
		return MilestoneList{}, err
	}
	if items == nil {
		items = []Milestone{}
	}
	return MilestoneList{Items: items}, nil
}

func CreateMilestone(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, in MilestoneInput) (Milestone, error) {
	v := customers.ValidationError{}
	text(v, "title", &in.Title, 200, true)
	if in.DueDate != nil && *in.DueDate != "" {
		if _, err := time.Parse(time.DateOnly, *in.DueDate); err != nil {
			v["dueDate"] = "Ungültiges Datum."
		}
	} else {
		in.DueDate = nil
	}
	if in.AmountCents != nil && *in.AmountCents < 0 {
		v["amountCents"] = "Darf nicht negativ sein."
	}
	if err := checked(v); err != nil {
		return Milestone{}, err
	}
	p, err := lockOpen(ctx, tx, a, project)
	if err != nil {
		return Milestone{}, err
	}
	var m Milestone
	err = tx.QueryRow(ctx, `
INSERT INTO project_milestones (tenant_id, customer_id, project_id, title, due_date, amount_cents, position)
VALUES (
  $1, $2, $3, $4, $5::text::date, $6,
  (SELECT coalesce(max(position), 0) + 1 FROM project_milestones WHERE tenant_id = $1 AND project_id = $3)
)
RETURNING id, project_id, title, due_date::text, completed_at, amount_cents, position, created_at`,
		a.TenantID, p.CustomerID, project, in.Title, in.DueDate, in.AmountCents).
		Scan(&m.ID, &m.ProjectID, &m.Title, &m.DueDate, &m.CompletedAt, &m.AmountCents, &m.Position, &m.CreatedAt)
	if err != nil {
		return Milestone{}, err
	}
	if err := database.Audit(ctx, tx, a, "milestone.created", "project_milestone", m.ID); err != nil {
		return Milestone{}, err
	}
	return m, nil
}

func ToggleMilestone(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) (Milestone, error) {
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return Milestone{}, err
	}
	var m Milestone
	err := tx.QueryRow(ctx, `
UPDATE project_milestones
SET completed_at = CASE WHEN completed_at IS NULL THEN now() ELSE NULL END
WHERE tenant_id = $1 AND project_id = $2 AND id = $3
RETURNING id, project_id, title, due_date::text, completed_at, amount_cents, position, created_at`,
		a.TenantID, project, id).
		Scan(&m.ID, &m.ProjectID, &m.Title, &m.DueDate, &m.CompletedAt, &m.AmountCents, &m.Position, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Milestone{}, customers.ErrNotFound
	}
	if err != nil {
		return Milestone{}, err
	}
	if err := database.Audit(ctx, tx, a, "milestone.toggled", "project_milestone", m.ID); err != nil {
		return Milestone{}, err
	}
	return m, nil
}

func DeleteMilestone(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) (Milestone, error) {
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return Milestone{}, err
	}
	var m Milestone
	err := tx.QueryRow(ctx, `
DELETE FROM project_milestones
WHERE tenant_id = $1 AND project_id = $2 AND id = $3
RETURNING id, project_id, title, due_date::text, completed_at, amount_cents, position, created_at`,
		a.TenantID, project, id).
		Scan(&m.ID, &m.ProjectID, &m.Title, &m.DueDate, &m.CompletedAt, &m.AmountCents, &m.Position, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Milestone{}, customers.ErrNotFound
	}
	if err != nil {
		return Milestone{}, err
	}
	if err := database.Audit(ctx, tx, a, "milestone.deleted", "project_milestone", m.ID); err != nil {
		return Milestone{}, err
	}
	return m, nil
}
