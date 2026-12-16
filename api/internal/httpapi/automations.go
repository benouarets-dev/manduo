package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/automations"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

type automationSummary struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Active      bool      `json:"active"`
	TriggerType string    `json:"triggerType"`
}

func (s *server) automationRoutes(mux *http.ServeMux) {
	svc := s.automations
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}
	withID := func(fn func(call, uuid.UUID) (result, error)) func(call) (result, error) {
		return func(c call) (result, error) {
			id, err := pathID(c, "id")
			if err != nil {
				return result{}, err
			}
			return fn(c, id)
		}
	}
	ok := func(body any, err error) (result, error) { return result{status: http.StatusOK, body: body}, err }

	mux.HandleFunc("GET /v1/automations/catalog", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		return ok(svc.Registry.Catalog(), nil)
	}))
	// Auswahllisten für Felder mit Lookup im Editor; ids löst gespeicherte Werte in Namen auf.
	manage("GET /v1/automation-lookups/{kind}", func(c call) (result, error) {
		q := c.req.URL.Query()
		var ids []string
		for _, raw := range q["ids"] {
			ids = append(ids, strings.Split(raw, ",")...)
		}
		items, err := automations.Lookup(c.ctx, c.tx, c.actor, c.req.PathValue("kind"), q.Get("search"), ids)
		if errors.Is(err, automations.ErrUnknownLookup) {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		return ok(map[string]any{"items": items}, err)
	})
	// Ohne Verwaltungsrechte zeigt die Liste nur Namen und Auslöser, damit Integrationen wie n8n
	// Flows starten können, ohne Definitionen (mit möglichen Zugangsdaten in Headern) zu sehen.
	mux.HandleFunc("GET /v1/automations", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		items, err := automations.List(c.ctx, c.tx, c.actor)
		if err != nil || c.actor.Role.CanManage() {
			return ok(map[string]any{"items": items}, err)
		}
		summaries := make([]automationSummary, 0, len(items))
		for _, f := range items {
			summaries = append(summaries, automationSummary{f.ID, f.Name, f.Description, f.Active, f.TriggerType})
		}
		return ok(map[string]any{"items": summaries}, nil)
	}))
	manage("POST /v1/automations", func(c call) (result, error) {
		var in automations.Input
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := svc.Create(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, err
	})
	manage("GET /v1/automations/{id}", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(automations.Get(c.ctx, c.tx, c.actor, id))
	}))
	manage("PUT /v1/automations/{id}", withID(func(c call, id uuid.UUID) (result, error) {
		var in automations.Input
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return ok(svc.Update(c.ctx, c.tx, c.actor, id, in))
	}))
	manage("DELETE /v1/automations/{id}", withID(func(c call, id uuid.UUID) (result, error) {
		return result{status: http.StatusNoContent}, automations.Delete(c.ctx, c.tx, c.actor, id)
	}))
	manage("POST /v1/automations/{id}/activate", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(svc.SetActive(c.ctx, c.tx, c.actor, id, true))
	}))
	manage("POST /v1/automations/{id}/deactivate", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(svc.SetActive(c.ctx, c.tx, c.actor, id, false))
	}))
	manage("POST /v1/automations/{id}/credentials", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(svc.RotateCredentials(c.ctx, c.tx, c.actor, id))
	}))
	// Starten dürfen auch Schlüssel mit Schreibrecht, etwa aus n8n.
	mux.HandleFunc("POST /v1/automations/{id}/run", s.handle(withID(func(c call, id uuid.UUID) (result, error) {
		var in struct {
			Input map[string]any `json:"input"`
		}
		if len(c.body) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		run, err := automations.StartManual(c.ctx, c.tx, c.actor, id, in.Input)
		return result{status: http.StatusAccepted, body: run}, err
	})))
	manage("GET /v1/automations/{id}/runs", withID(func(c call, id uuid.UUID) (result, error) {
		var before *uuid.UUID
		if raw := c.req.URL.Query().Get("before"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_cursor")
			}
			before = &parsed
		}
		items, err := automations.ListRuns(c.ctx, c.tx, c.actor, id, c.req.URL.Query().Get("status"), before)
		return ok(map[string]any{"items": items}, err)
	}))
	manage("GET /v1/automation-runs/{id}", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(automations.GetRun(c.ctx, c.tx, c.actor, id))
	}))
	manage("POST /v1/automation-runs/{id}/retry", withID(func(c call, id uuid.UUID) (result, error) {
		run, err := automations.Retry(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusAccepted, body: run}, err
	}))
	manage("POST /v1/automation-runs/{id}/cancel", withID(func(c call, id uuid.UUID) (result, error) {
		return ok(svc.Cancel(c.ctx, c.tx, c.actor, id))
	}))

	// Eingehende Webhooks: das Token in der Adresse ist die Berechtigung, optional zusätzlich
	// eine HMAC-Signatur. Antwortet sofort, der Lauf folgt im Worker.
	mux.HandleFunc("POST /v1/automation-hooks/{token}", s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		body, err := s.readBody(w, r)
		if err != nil {
			return result{}, err
		}
		if len(body) > automations.MaxInputBytes {
			return result{}, fail(http.StatusRequestEntityTooLarge, "body_too_large")
		}
		runID, err := svc.Receive(r.Context(), s.pool, automations.Hook{
			Token: r.PathValue("token"), Method: r.Method, Body: body, Header: r.Header, Query: r.URL.Query(),
		})
		if errors.Is(err, automations.ErrSignature) {
			return result{}, fail(http.StatusUnauthorized, "invalid_webhook_signature")
		}
		return result{status: http.StatusAccepted, body: map[string]any{"runId": runID}}, err
	}))
}
