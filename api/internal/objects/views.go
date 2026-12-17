package objects

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// View ist eine gespeicherte Ansicht einer Objektliste (Tabelle, Board, Kalender).
type View struct {
	ID        uuid.UUID       `json:"id"`
	Object    string          `json:"object"`
	Name      string          `json:"name"`
	Layout    string          `json:"layout"`
	Config    json.RawMessage `json:"config"`
	Position  int             `json:"position"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// ViewInput legt eine Ansicht an oder ändert sie.
type ViewInput struct {
	Name     string          `json:"name"`
	Layout   string          `json:"layout"`
	Config   json.RawMessage `json:"config"`
	Position *int            `json:"position"`
}

var layouts = []string{"table", "board", "calendar"}

const maxViews = 30

func knownObject(ctx context.Context, tx pgx.Tx, a database.Actor, object string) (bool, error) {
	if _, ok := StandardObject(object); ok {
		return true, nil
	}
	return targetExists(ctx, tx, a, object)
}

func validateView(in *ViewInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return invalid("name", "Bitte gib einen Namen mit höchstens 80 Zeichen an.")
	}
	if !slices.Contains(layouts, in.Layout) {
		return invalid("layout", "Unbekannte Darstellung.")
	}
	if len(in.Config) == 0 || string(in.Config) == "null" {
		in.Config = json.RawMessage(`{}`)
	}
	var config map[string]any
	if err := json.Unmarshal(in.Config, &config); err != nil || config == nil {
		return invalid("config", "Die Einstellungen der Ansicht sind ungültig.")
	}
	if len(in.Config) > 16000 {
		return invalid("config", "Die Einstellungen der Ansicht sind zu groß.")
	}
	return nil
}

const viewColumns = `id, object, name, layout, config, position, updated_at`

func scanView(row pgx.CollectableRow) (v View, err error) {
	err = row.Scan(&v.ID, &v.Object, &v.Name, &v.Layout, &v.Config, &v.Position, &v.UpdatedAt)
	return v, err
}

// Views liefert die gespeicherten Ansichten eines Objekts.
func Views(ctx context.Context, tx pgx.Tx, a database.Actor, object string) ([]View, error) {
	rows, err := tx.Query(ctx, `SELECT `+viewColumns+` FROM object_views WHERE tenant_id = $1 AND object = $2 ORDER BY position, created_at`,
		a.TenantID, object)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scanView)
	if out == nil {
		out = []View{}
	}
	return out, err
}

// CreateView speichert eine neue Ansicht am Ende der Reiter.
func CreateView(ctx context.Context, tx pgx.Tx, a database.Actor, object string, in ViewInput) (View, error) {
	ok, err := knownObject(ctx, tx, a, object)
	if err != nil {
		return View{}, err
	}
	if !ok {
		return View{}, customers.ErrNotFound
	}
	if err := validateView(&in); err != nil {
		return View{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM object_views WHERE tenant_id = $1 AND object = $2`, a.TenantID, object).Scan(&count); err != nil {
		return View{}, err
	}
	if count >= maxViews {
		return View{}, invalid("name", "Ein Objekt kann höchstens %d Ansichten haben.", maxViews)
	}
	row, err := tx.Query(ctx, `INSERT INTO object_views (tenant_id, object, name, layout, config, position, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+viewColumns,
		a.TenantID, object, in.Name, in.Layout, in.Config, count, uuid.NullUUID{UUID: a.UserID, Valid: a.UserID != uuid.Nil})
	if err != nil {
		return View{}, err
	}
	return pgx.CollectExactlyOneRow(row, scanView)
}

// UpdateView ändert Name, Darstellung, Einstellungen oder Position.
func UpdateView(ctx context.Context, tx pgx.Tx, a database.Actor, object string, id uuid.UUID, in ViewInput) (View, error) {
	if err := validateView(&in); err != nil {
		return View{}, err
	}
	row, err := tx.Query(ctx, `UPDATE object_views SET name = $4, layout = $5, config = $6,
  position = coalesce($7, position), updated_at = now()
WHERE tenant_id = $1 AND object = $2 AND id = $3 RETURNING `+viewColumns,
		a.TenantID, object, id, in.Name, in.Layout, in.Config, in.Position)
	if err != nil {
		return View{}, err
	}
	v, err := pgx.CollectExactlyOneRow(row, scanView)
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, customers.ErrNotFound
	}
	return v, err
}

// DeleteView löscht eine Ansicht; die Datensätze bleiben unberührt.
func DeleteView(ctx context.Context, tx pgx.Tx, a database.Actor, object string, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM object_views WHERE tenant_id = $1 AND object = $2 AND id = $3`, a.TenantID, object, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = customers.ErrNotFound
	}
	return err
}

// ValuesFor liefert die Werte vieler Datensätze auf einmal (für Tabellen und Boards).
func ValuesFor(ctx context.Context, tx pgx.Tx, a database.Actor, object string, ids []uuid.UUID) (map[uuid.UUID]Values, error) {
	if _, ok := StandardObject(object); !ok {
		return nil, customers.ErrNotFound
	}
	fields, err := Fields(ctx, tx, a, object)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Values{}
	if len(fields) == 0 || len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT record_id, values FROM object_values WHERE tenant_id = $1 AND object = $2 AND record_id = ANY($3)`,
		a.TenantID, object, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		stored := Values{}
		if err := rows.Scan(&id, &stored); err != nil {
			return nil, err
		}
		v := Values{}
		for _, f := range fields {
			if x, ok := stored[f.Key]; ok {
				v[f.Key] = x
			}
		}
		if len(v) > 0 {
			out[id] = v
		}
	}
	return out, rows.Err()
}
