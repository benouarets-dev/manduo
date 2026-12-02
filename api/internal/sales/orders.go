package sales

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/projects"
)

func getOrder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Order, error) {
	rows, err := tx.Query(ctx, selectOrder+" AND o.id = $2", a.TenantID, id)
	if err != nil {
		return Order{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanOrder)
}

func lockActiveOrder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Order, error) {
	if a.IsPortal() || !a.Role.CanWriteSales() {
		return Order{}, database.ErrNoAccess
	}
	var locked uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM orders WHERE tenant_id = $1 AND id = $2 AND NOT app_managed() FOR UPDATE`, a.TenantID, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, customers.ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	order, err := getOrder(ctx, tx, a, id)
	if err == nil && order.Status != "active" {
		err = ErrStatus
	}
	return order, err
}

func CreateOrderProject(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (projects.Project, error) {
	order, err := lockActiveOrder(ctx, tx, a, id)
	if err != nil {
		return projects.Project{}, err
	}
	if order.ProjectID != nil {
		return projects.Get(ctx, tx, a, *order.ProjectID)
	}
	var billing string
	err = tx.QueryRow(ctx, `
SELECT r.billing FROM orders o
JOIN quote_revisions r ON r.tenant_id = o.tenant_id AND r.quote_id = o.quote_id AND r.revision = o.revision
WHERE o.tenant_id = $1 AND o.id = $2`, a.TenantID, id).Scan(&billing)
	if err != nil {
		return projects.Project{}, err
	}
	title := order.Title
	if title == "" {
		title = "Auftrag " + order.Number
	}
	projectID, err := projects.Insert(ctx, tx, a, projects.Input{CustomerID: order.CustomerID, Title: title, Billing: billing}, &id)
	if err != nil {
		return projects.Project{}, err
	}
	return projects.Get(ctx, tx, a, projectID)
}

func CompleteOrder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Order, error) {
	order, err := lockActiveOrder(ctx, tx, a, id)
	if err != nil {
		return order, err
	}
	if order.ProjectID != nil {
		if _, err := projects.SetStatus(ctx, tx, a, *order.ProjectID, "completed"); err != nil {
			return order, err
		}
	}
	return setOrderStatus(ctx, tx, a, id, "completed")
}

func CancelOrder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Order, error) {
	if order, err := lockActiveOrder(ctx, tx, a, id); err != nil {
		return order, err
	}
	return setOrderStatus(ctx, tx, a, id, "cancelled")
}

func setOrderStatus(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status string) (Order, error) {
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status); err != nil {
		return Order{}, err
	}
	if err := database.Audit(ctx, tx, a, "order."+status, "order", id); err != nil {
		return Order{}, err
	}
	return getOrder(ctx, tx, a, id)
}
