package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/projects"
	"github.com/benouarets-dev/manduo/api/internal/realtime"
)

type readReceipt struct {
	UserID            uuid.UUID  `json:"userId"`
	Name              string     `json:"name"`
	Side              string     `json:"side"`
	LastReadMessageID *uuid.UUID `json:"lastReadMessageId"`
	ReadAt            time.Time  `json:"readAt"`
}

type readInput struct {
	LastReadMessageID uuid.UUID `json:"lastReadMessageId"`
}

func (s *server) realtimeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/conversations/{scope}/{id}/events", s.conversationEvents(false))
	mux.HandleFunc("GET /v1/portal/conversations/{scope}/{id}/events", s.conversationEvents(true))

	mux.HandleFunc("GET /v1/conversations/{scope}/{id}/reads", s.staff(identity.Role.CanTrack, s.listConversationReads))
	mux.HandleFunc("GET /v1/portal/conversations/{scope}/{id}/reads", s.portal(anyContact, s.listConversationReads))

	mux.HandleFunc("POST /v1/conversations/{scope}/{id}/read", s.staff(identity.Role.CanTrack, s.markConversationRead))
	mux.HandleFunc("POST /v1/portal/conversations/{scope}/{id}/read", s.portal(anyContact, s.markConversationRead))
}

func parseConversationScope(r *http.Request) (string, uuid.UUID, error) {
	scope := r.PathValue("scope")
	if scope != "ticket" && scope != "project" {
		return "", uuid.Nil, fail(http.StatusBadRequest, "invalid_scope")
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		return "", uuid.Nil, fail(http.StatusBadRequest, "invalid_id")
	}
	return scope, id, nil
}

func verifyConversationAccess(ctx context.Context, tx pgx.Tx, a database.Actor, scope string, id uuid.UUID) (string, error) {
	if scope == "ticket" {
		if _, err := collab.GetTicket(ctx, tx, a, id); err != nil {
			return "", err
		}
	} else {
		if _, err := projects.Get(ctx, tx, a, id); err != nil {
			return "", err
		}
	}
	var name string
	_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&name)
	return name, nil
}

func (s *server) listConversationReads(c call) (result, error) {
	scope, id, err := parseConversationScope(c.req)
	if err != nil {
		return result{}, err
	}
	if _, err := verifyConversationAccess(c.ctx, c.tx, c.actor, scope, id); err != nil {
		return result{}, err
	}
	rows, err := c.tx.Query(c.ctx, `
SELECT r.user_id, coalesce(u.display_name, ''), r.side, r.last_read_message_id, r.read_at
FROM conversation_reads r
LEFT JOIN users u ON u.id = r.user_id
WHERE r.tenant_id = $1 AND r.scope_type = $2 AND r.scope_id = $3
ORDER BY r.read_at DESC`, c.actor.TenantID, scope, id)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r readReceipt, err error) {
		err = row.Scan(&r.UserID, &r.Name, &r.Side, &r.LastReadMessageID, &r.ReadAt)
		return r, err
	})
	if err != nil {
		return result{}, err
	}
	if items == nil {
		items = []readReceipt{}
	}
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, nil
}

func (s *server) markConversationRead(c call) (result, error) {
	scope, id, err := parseConversationScope(c.req)
	if err != nil {
		return result{}, err
	}
	name, err := verifyConversationAccess(c.ctx, c.tx, c.actor, scope, id)
	if err != nil {
		return result{}, err
	}
	var in readInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if in.LastReadMessageID == uuid.Nil {
		return result{}, fail(http.StatusBadRequest, "invalid_id")
	}
	side := "staff"
	if c.actor.IsPortal() {
		side = "customer"
	}
	var readAt time.Time
	err = c.tx.QueryRow(c.ctx, `
INSERT INTO conversation_reads (tenant_id, scope_type, scope_id, user_id, side, last_read_message_id, read_at)
VALUES ($1, $2, $3, $4, $5, $6, now())
ON CONFLICT (tenant_id, scope_type, scope_id, user_id)
DO UPDATE SET last_read_message_id = EXCLUDED.last_read_message_id, read_at = now(), side = EXCLUDED.side
RETURNING read_at`, c.actor.TenantID, scope, id, c.actor.UserID, side, in.LastReadMessageID).Scan(&readAt)
	if err != nil {
		return result{}, err
	}
	s.hub.PublishRead(
		realtime.RoomKey{TenantID: c.actor.TenantID, ScopeType: scope, ScopeID: id},
		realtime.PresenceUser{UserID: c.actor.UserID, Name: name, Side: side},
		in.LastReadMessageID,
		readAt,
	)
	return result{
		status: http.StatusOK,
		body: readReceipt{
			UserID:            c.actor.UserID,
			Name:              name,
			Side:              side,
			LastReadMessageID: &in.LastReadMessageID,
			ReadAt:            readAt,
		},
	}, nil
}

func (s *server) conversationEvents(isPortal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, id, err := parseConversationScope(r)
		if err != nil {
			s.writeProblem(w, err)
			return
		}
		principal, tenant, _, err := s.prepare(w, r)
		if err != nil {
			s.writeProblem(w, err)
			return
		}

		var (
			actor database.Actor
			name  string
		)
		if isPortal {
			customer, err := uuid.Parse(r.Header.Get("X-Manduo-Customer"))
			if err != nil || customer == uuid.Nil {
				s.writeProblem(w, fail(http.StatusBadRequest, "customer_required"))
				return
			}
			err = database.WithPortal(r.Context(), s.pool, principal, tenant, customer, func(tx pgx.Tx, a database.Actor) error {
				actor = a
				var verr error
				name, verr = verifyConversationAccess(r.Context(), tx, a, scope, id)
				return verr
			})
			if err != nil {
				s.writeProblem(w, err)
				return
			}
		} else {
			err = database.WithTenant(r.Context(), s.pool, principal, tenant, func(tx pgx.Tx, a database.Actor) error {
				actor = a
				var verr error
				name, verr = verifyConversationAccess(r.Context(), tx, a, scope, id)
				return verr
			})
			if err != nil {
				s.writeProblem(w, err)
				return
			}
		}

		flusher, ok := w.(http.Flusher)
		if !ok {
			s.writeProblem(w, fail(http.StatusInternalServerError, "streaming_unsupported"))
			return
		}

		side := "staff"
		if isPortal {
			side = "customer"
		}
		key := realtime.RoomKey{TenantID: actor.TenantID, ScopeType: scope, ScopeID: id}
		sub, users := s.hub.Subscribe(key, realtime.PresenceUser{UserID: actor.UserID, Name: name, Side: side})
		defer s.hub.Unsubscribe(key, sub)

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)

		if initial, err := json.Marshal(realtime.Event{Type: "presence", Users: users}); err == nil {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", initial)
			flusher.Flush()
		}

		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case payload := <-sub.Events():
				_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
				flusher.Flush()
			case <-heartbeat.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			}
		}
	}
}

func (s *server) writeProblem(w http.ResponseWriter, err error) {
	p := toProblem(err)
	data, _ := json.Marshal(p)
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	_, _ = w.Write(data)
}
