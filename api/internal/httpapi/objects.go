package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/objects"
)

// objectRoutes: offenes Datenmodell (eigene Felder, Werte) und Apps.
func (s *server) objectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/objects", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := objects.List(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, err
	}))
	mux.HandleFunc("POST /v1/objects/{object}/fields", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in objects.Field
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.CreateField(c.ctx, c.tx, c.actor, c.req.PathValue("object"), in)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/objects/{object}/fields/order", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Keys []string `json:"keys"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.OrderFields(c.ctx, c.tx, c.actor, c.req.PathValue("object"), in.Keys)
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, err
	}))
	mux.HandleFunc("PUT /v1/objects/{object}/fields/{key}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in objects.Field
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.UpdateField(c.ctx, c.tx, c.actor, c.req.PathValue("object"), c.req.PathValue("key"), in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("DELETE /v1/objects/{object}/fields/{key}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		return result{status: http.StatusNoContent}, objects.DeleteField(c.ctx, c.tx, c.actor, c.req.PathValue("object"), c.req.PathValue("key"))
	}))
	// Werte folgen den Rechten des Objekts (etwa Rechnungen nur mit Abrechnungsrecht).
	mux.HandleFunc("GET /v1/objects/{object}/records/{id}/values", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		std, ok := objects.StandardObject(c.req.PathValue("object"))
		if !ok {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		if !std.Read(c.actor.Role) {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := objects.GetValues(c.ctx, c.tx, c.actor, std.Key, id)
		return result{status: http.StatusOK, body: map[string]any{"values": out}}, err
	}))
	mux.HandleFunc("PATCH /v1/objects/{object}/records/{id}/values", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		std, ok := objects.StandardObject(c.req.PathValue("object"))
		if !ok {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		if !std.Write(c.actor.Role) {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Values map[string]json.RawMessage `json:"values"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.SetValues(c.ctx, c.tx, c.actor, std.Key, id, in.Values)
		return result{status: http.StatusOK, body: map[string]any{"values": out}}, err
	}))
	mux.HandleFunc("GET /v1/objects/{object}/values", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		std, ok := objects.StandardObject(c.req.PathValue("object"))
		if !ok {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		if !std.Read(c.actor.Role) {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		var ids []uuid.UUID
		for _, raw := range strings.Split(c.req.URL.Query().Get("ids"), ",") {
			if raw = strings.TrimSpace(raw); raw == "" {
				continue
			}
			id, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_ids")
			}
			ids = append(ids, id)
		}
		if len(ids) > 200 {
			return result{}, fail(http.StatusBadRequest, "too_many_ids")
		}
		out, err := objects.ValuesFor(c.ctx, c.tx, c.actor, std.Key, ids)
		return result{status: http.StatusOK, body: map[string]any{"values": out}}, err
	}))
	mux.HandleFunc("POST /v1/objects/{object}/records/query", s.staff(func(identity.Role) bool { return true }, func(c call) (result, error) {
		// Lesende Abfrage: per POST, weil Filter und Sortierung strukturiert sind.
		std, ok := objects.StandardObject(c.req.PathValue("object"))
		if !ok || !objects.Queryable(std.Key) {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		if !std.Read(c.actor.Role) {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		var in objects.Query
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.QueryRecords(c.ctx, c.tx, c.actor, std.Key, in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("GET /v1/objects/{object}/views", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := objects.Views(c.ctx, c.tx, c.actor, c.req.PathValue("object"))
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, err
	}))
	mux.HandleFunc("POST /v1/objects/{object}/views", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in objects.ViewInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.CreateView(c.ctx, c.tx, c.actor, c.req.PathValue("object"), in)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/objects/{object}/views/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in objects.ViewInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.UpdateView(c.ctx, c.tx, c.actor, c.req.PathValue("object"), id, in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("DELETE /v1/objects/{object}/views/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, objects.DeleteView(c.ctx, c.tx, c.actor, c.req.PathValue("object"), id)
	}))
	mux.HandleFunc("GET /v1/apps", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		out, err := objects.Apps(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, err
	}))
	mux.HandleFunc("PUT /v1/apps/{key}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := objects.SetApp(c.ctx, c.tx, c.actor, c.req.PathValue("key"), in.Enabled)
		return result{status: http.StatusOK, body: out}, err
	}))
}
