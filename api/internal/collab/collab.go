// Package collab verwaltet Dokumente, Tickets und Brand-Kits.
package collab

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrNotArchived = errors.New("not archived")
	ErrRetained    = errors.New("retention period has not ended")
	ErrInUse       = errors.New("still in use")
	ErrArchived    = errors.New("archived")
)

// visible: führt sevDesk die Daten, zählt nur, was von dort stammt.
const visible = `(c.source = 'sevdesk' OR NOT app_managed())`

func text(v customers.ValidationError, field string, value *string, limit int, required bool) {
	*value = strings.TrimSpace(*value)
	if required && *value == "" {
		v[field] = "Pflichtfeld."
	} else if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
		v[field] = "Der Text ist zu lang oder ungültig."
	}
}

func checked(v customers.ValidationError) error {
	if len(v) > 0 {
		return v
	}
	return nil
}

func oneOf(v customers.ValidationError, field, value string, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v[field] = "Unbekannter Wert."
}

// side und name des Handelnden werden festgehalten: Endkunden sehen keine Nutzerdaten des Auftragnehmers.
func author(ctx context.Context, tx pgx.Tx, a database.Actor) (side, name string, err error) {
	side = "staff"
	if a.IsPortal() {
		side = "customer"
	}
	err = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&name)
	return side, name, err
}

// target ist der Kunde, für den gehandelt wird; im Portal nie aus der Anfrage.
func target(a database.Actor, requested uuid.UUID) uuid.UUID {
	if a.IsPortal() {
		return a.CustomerID
	}
	return requested
}

func lockCustomer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	_, err := customers.Lock(ctx, tx, a, id)
	if errors.Is(err, customers.ErrNotFound) {
		return customers.ValidationError{"customerId": "Unbekannter Kunde."}
	}
	return err
}

// refError ordnet Verweise auf fremde Projekte, Tickets oder Personen ihrem Feld zu.
func refError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		for _, f := range []struct{ part, field string }{{"project", "projectId"}, {"ticket", "ticketId"}, {"assignee", "assigneeId"}} {
			if strings.Contains(pgErr.ConstraintName, f.part) {
				return customers.ValidationError{f.field: "Gehört nicht zu diesem Kunden."}
			}
		}
	}
	return err
}

func one[T any](rows pgx.Rows, err error, scan pgx.RowToFunc[T]) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return out, err
}

// DeleteCustomer löscht einen archivierten Kunden ohne aufzubewahrende Daten.
func DeleteCustomer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (struct{}, error) {
	return remove(ctx, tx, a, "customer", `SELECT delete_customer($1)`, id)
}

// DeleteProject löscht ein archiviertes Projekt ohne aufzubewahrende Daten.
func DeleteProject(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (struct{}, error) {
	return remove(ctx, tx, a, "project", `SELECT delete_project($1)`, id)
}

func remove(ctx context.Context, tx pgx.Tx, a database.Actor, kind, sql string, id uuid.UUID) (struct{}, error) {
	var result string
	if err := tx.QueryRow(ctx, sql, id).Scan(&result); err != nil {
		return struct{}{}, err
	}
	switch result {
	case "not_archived":
		return struct{}{}, ErrNotArchived
	case "retained":
		return struct{}{}, ErrRetained
	case "in_use":
		return struct{}{}, ErrInUse
	case "managed":
		return struct{}{}, customers.ErrManaged
	}
	return struct{}{}, database.Audit(ctx, tx, a, kind+".deleted", kind, id)
}
