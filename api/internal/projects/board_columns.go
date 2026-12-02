package projects

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type BoardColumn struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status"`
}

type BoardColumnName struct {
	Name string `json:"name"`
}

type BoardColumnInput struct {
	BoardColumnName
	Status string `json:"status"`
}

type BoardData struct {
	Items   []Task        `json:"items"`
	Columns []BoardColumn `json:"columns"`
}

func sameBoardColumn(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func boardColumns(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID) ([]BoardColumn, error) {
	rows, err := tx.Query(ctx, `SELECT id, name, status FROM project_board_columns
WHERE tenant_id = $1 AND project_id = $2 ORDER BY id`, a.TenantID, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BoardColumn])
}

func checkBoardColumn(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, status string, column *uuid.UUID) error {
	if column == nil {
		return nil
	}
	var actual string
	err := tx.QueryRow(ctx, `SELECT status FROM project_board_columns WHERE tenant_id = $1 AND project_id = $2 AND id = $3`,
		a.TenantID, project, *column).Scan(&actual)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && actual != status {
		return customers.ValidationError{"boardColumnId": "Die Spalte gehört nicht zu diesem Projekt und Status."}
	}
	return err
}

func boardColumnNameError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "project_board_columns_name" {
		return customers.ValidationError{"name": "Eine Spalte mit diesem Namen gibt es bereits."}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	return err
}

func CreateBoardColumn(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, in BoardColumnInput) (column BoardColumn, err error) {
	v := customers.ValidationError{}
	text(v, "name", &in.Name, 80, true)
	if !validStatus(in.Status) {
		v["status"] = "Unbekannter Status."
	}
	if err := checked(v); err != nil {
		return column, err
	}
	p, err := lockOpen(ctx, tx, a, project)
	if err != nil {
		return column, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO project_board_columns (tenant_id, customer_id, project_id, name, status)
VALUES ($1, $2, $3, $4, $5) RETURNING id, name, status`, a.TenantID, p.CustomerID, project, in.Name, in.Status).
		Scan(&column.ID, &column.Name, &column.Status)
	if err != nil {
		return column, boardColumnNameError(err)
	}
	return column, database.Audit(ctx, tx, a, "board_column.created", "project_board_column", column.ID)
}

func RenameBoardColumn(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID, in BoardColumnName) (column BoardColumn, err error) {
	v := customers.ValidationError{}
	text(v, "name", &in.Name, 80, true)
	if err := checked(v); err != nil {
		return column, err
	}
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return column, err
	}
	err = tx.QueryRow(ctx, `UPDATE project_board_columns SET name = $4
WHERE tenant_id = $1 AND project_id = $2 AND id = $3 RETURNING id, name, status`,
		a.TenantID, project, id, in.Name).Scan(&column.ID, &column.Name, &column.Status)
	if err != nil {
		return column, boardColumnNameError(err)
	}
	return column, database.Audit(ctx, tx, a, "board_column.renamed", "project_board_column", id)
}

func DeleteBoardColumn(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) error {
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return err
	}
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM project_board_columns WHERE tenant_id = $1 AND project_id = $2 AND id = $3`,
		a.TenantID, project, id).Scan(&status)
	if err != nil {
		return boardColumnNameError(err)
	}
	if _, err := tx.Exec(ctx, `
WITH moved AS (
  SELECT id, row_number() OVER (ORDER BY position, id) AS position
  FROM project_tasks WHERE tenant_id = $1 AND project_id = $2 AND board_column_id = $3
), tail AS (
  SELECT coalesce(max(position), 0) AS position FROM project_tasks
  WHERE tenant_id = $1 AND project_id = $2 AND status = $4 AND board_column_id IS NULL
)
UPDATE project_tasks t SET board_column_id = NULL, position = tail.position + moved.position, version = t.version + 1
FROM moved, tail WHERE t.tenant_id = $1 AND t.project_id = $2 AND t.id = moved.id`, a.TenantID, project, id, status); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM project_board_columns WHERE tenant_id = $1 AND project_id = $2 AND id = $3`, a.TenantID, project, id); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "board_column.deleted", "project_board_column", id)
}
