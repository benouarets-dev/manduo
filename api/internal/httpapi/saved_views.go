package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

// savedView ist eine gespeicherte Suche einer Liste: Query-String der Adresse unter einem Namen.
type savedView struct {
	ID        uuid.UUID `json:"id"`
	List      string    `json:"list"`
	Name      string    `json:"name"`
	Query     string    `json:"query"`
	CreatedAt time.Time `json:"createdAt"`
}

const maxSavedViews = 30

func (s *server) savedViewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/saved-views", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		rows, err := c.tx.Query(c.ctx, `
SELECT id, list, name, query, created_at FROM saved_views
WHERE tenant_id = $1 AND user_id = $2 AND ($3 = '' OR list = $3)
ORDER BY list, name`, c.actor.TenantID, c.actor.UserID, c.req.URL.Query().Get("list"))
		if err != nil {
			return result{}, err
		}
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v savedView, err error) {
			err = r.Scan(&v.ID, &v.List, &v.Name, &v.Query, &v.CreatedAt)
			return v, err
		})
		if items == nil {
			items = []savedView{}
		}
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/saved-views", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in savedView
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		in.Name = strings.TrimSpace(in.Name)
		in.Query = strings.TrimPrefix(strings.TrimSpace(in.Query), "?")
		v := customers.ValidationError{}
		if in.List == "" || len(in.List) > 40 {
			v["list"] = "Unbekannte Liste."
		}
		if in.Name == "" || len([]rune(in.Name)) > 60 {
			v["name"] = "Bitte einen Namen mit höchstens 60 Zeichen angeben."
		}
		if len(in.Query) > 2000 {
			v["query"] = "Die Ansicht ist zu lang."
		}
		if len(v) > 0 {
			return result{}, v
		}
		var count int
		if err := c.tx.QueryRow(c.ctx, `SELECT count(*) FROM saved_views WHERE tenant_id = $1 AND user_id = $2 AND list = $3`,
			c.actor.TenantID, c.actor.UserID, in.List).Scan(&count); err != nil {
			return result{}, err
		}
		if count >= maxSavedViews {
			return result{}, customers.ValidationError{"name": "Höchstens 30 Ansichten je Liste."}
		}
		err := c.tx.QueryRow(c.ctx, `
INSERT INTO saved_views (tenant_id, user_id, list, name, query) VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at`, c.actor.TenantID, c.actor.UserID, in.List, in.Name, in.Query).Scan(&in.ID, &in.CreatedAt)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return result{}, customers.ValidationError{"name": "Eine Ansicht mit diesem Namen gibt es schon."}
		}
		return result{status: http.StatusCreated, body: in}, err
	}))
	mux.HandleFunc("DELETE /v1/saved-views/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		tag, err := c.tx.Exec(c.ctx, `DELETE FROM saved_views WHERE tenant_id = $1 AND user_id = $2 AND id = $3`, c.actor.TenantID, c.actor.UserID, id)
		if err == nil && tag.RowsAffected() == 0 {
			err = customers.ErrNotFound
		}
		return result{status: http.StatusNoContent}, err
	}))
}
