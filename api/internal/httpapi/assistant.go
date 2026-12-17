package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/assistant"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/mcpoauth"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

// assistantKey markiert Anfragen des KI-Assistenten; prepare prüft sie gegen assistant.Permitted.
type assistantKey struct{}

func newAssistantService() *assistant.Service {
	svc := &assistant.Service{}
	if g := assistant.GatewayFromEnv(); g != nil {
		svc.Model = g
	}
	return svc
}

func (s *server) assistantRoutes(mux *http.ServeMux) {
	svc := s.assistant
	everyone := func(identity.Role) bool { return true }
	ok := func(body any, err error) (result, error) { return result{status: http.StatusOK, body: body}, err }
	session := func(fn func(call, uuid.UUID) (result, error)) func(call) (result, error) {
		return func(c call) (result, error) {
			id, err := pathID(c, "id")
			if err != nil {
				return result{}, err
			}
			return fn(c, id)
		}
	}

	mux.HandleFunc("GET /v1/assistant/status", s.staff(everyone, func(c call) (result, error) {
		return ok(svc.GetStatus(c.ctx, c.tx, c.actor))
	}))
	mux.HandleFunc("GET /v1/assistant/sessions", s.staff(everyone, func(c call) (result, error) {
		items, err := svc.List(c.ctx, c.tx, c.actor)
		return ok(map[string]any{"items": items}, err)
	}))
	mux.HandleFunc("POST /v1/assistant/sessions", s.staff(everyone, func(c call) (result, error) {
		// Aufträge laufen im Namen einer angemeldeten Person, nicht eines API-Schlüssels.
		if c.principal.Subject == "" {
			return result{}, fail(http.StatusForbidden, "assistant_requires_user")
		}
		var in assistant.StartInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		sess, err := svc.Start(c.ctx, c.tx, c.actor, c.principal, in)
		return result{status: http.StatusCreated, body: sess}, err
	}))
	mux.HandleFunc("GET /v1/assistant/sessions/{id}", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		since, _ := strconv.ParseInt(c.req.URL.Query().Get("since"), 10, 64)
		return ok(svc.Get(c.ctx, c.tx, c.actor, id, since))
	})))
	mux.HandleFunc("DELETE /v1/assistant/sessions/{id}", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		return result{status: http.StatusNoContent}, svc.Delete(c.ctx, c.tx, c.actor, id)
	})))
	mux.HandleFunc("POST /v1/assistant/sessions/{id}/messages", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		var in assistant.StartInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return ok(svc.Send(c.ctx, c.tx, c.actor, id, in))
	})))
	mux.HandleFunc("POST /v1/assistant/sessions/{id}/answer", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		var in struct {
			Answer string `json:"answer"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return ok(svc.Answer(c.ctx, c.tx, c.actor, id, in.Answer))
	})))
	mux.HandleFunc("POST /v1/assistant/sessions/{id}/approval", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		var in struct {
			Approve bool              `json:"approve"`
			Note    string            `json:"note"`
			Changes map[string]string `json:"changes"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return ok(svc.Decide(c.ctx, c.tx, c.actor, id, in.Approve, in.Note, in.Changes))
	})))
	mux.HandleFunc("POST /v1/assistant/sessions/{id}/cancel", s.staff(everyone, session(func(c call, id uuid.UUID) (result, error) {
		return ok(svc.Cancel(c.ctx, c.tx, c.actor, id))
	})))
	mux.HandleFunc("GET /v1/assistant/sessions/{id}/events", s.assistantStream)
}

// assistantStream schickt neue und geänderte Protokolleinträge eines Auftrags als SSE
// (`data: <Detail>`), sobald der Worker etwas schreibt.
func (s *server) assistantStream(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		s.writeProblem(w, fail(http.StatusBadRequest, "invalid_id"))
		return
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	principal, tenant, _, err := s.prepare(w, r)
	if err != nil {
		s.writeProblem(w, err)
		return
	}
	var tenantID uuid.UUID
	load := func() (assistant.Detail, error) {
		var out assistant.Detail
		err := database.WithTenant(r.Context(), s.pool, principal, tenant, func(tx pgx.Tx, a database.Actor) error {
			var err error
			tenantID = a.TenantID
			out, err = s.assistant.Get(r.Context(), tx, a, id, since)
			return err
		})
		return out, err
	}
	first, err := load()
	if err != nil {
		s.writeProblem(w, toProblem(err))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeProblem(w, fail(http.StatusInternalServerError, "streaming_unsupported"))
		return
	}
	key := tenantID.String() + ":" + id.String()
	ch := s.assistantEvents.subscribe(key)
	defer s.assistantEvents.unsubscribe(key, ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(d assistant.Detail) {
		for _, e := range d.Events {
			since = max(since, e.Rev)
		}
		raw, _ := json.Marshal(d)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		flusher.Flush()
	}
	send(first)

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	// Falls ein Signal verloren geht, gleicht der Strom regelmäßig ab.
	resync := time.NewTicker(10 * time.Second)
	defer resync.Stop()
	last := first.Session
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-ch:
		case <-resync.C:
		}
		d, err := load()
		if err != nil {
			return
		}
		if len(d.Events) > 0 || d.Session.Status != last.Status || d.Session.UpdatedAt != last.UpdatedAt {
			last = d.Session
			send(d)
		}
	}
}

// denyAuthenticator lässt keine Anmeldung per Header zu; der interne Handler nimmt nur
// Identitäten aus dem Kontext an.
type denyAuthenticator struct{}

func (denyAuthenticator) Authenticate(*http.Request) (identity.Principal, error) {
	return identity.Principal{}, identity.ErrUnauthenticated
}

// NewAssistantCaller liefert den API-Zugang des Assistenten für den Worker: ein eigener
// Handler ohne öffentliche Anmeldung, der jede Anfrage im Namen der Person ausführt.
func NewAssistantCaller(pool *pgxpool.Pool, box *secrets.Box, log *slog.Logger, sender *webhooks.Sender) assistant.Caller {
	handler, _ := newHandlerWithServer(pool, denyAuthenticator{}, box, log, sender, nil)
	return func(ctx context.Context, id assistant.Identity, req assistant.Request) (int, []byte, error) {
		var body []byte
		if req.Body != nil {
			var err error
			if body, err = json.Marshal(req.Body); err != nil {
				return 0, nil, err
			}
		}
		ctx = context.WithValue(ctx, mcpStaffKey{}, mcpoauth.Grant{Tenant: id.Tenant, User: id.User, Principal: id.Principal})
		ctx = context.WithValue(ctx, assistantKey{}, id)
		target := url.URL{Path: req.Path, RawQuery: req.Query.Encode()}
		r, err := http.NewRequestWithContext(ctx, req.Method, target.String(), bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		r.RemoteAddr = "127.0.0.1:0"
		r.Header.Set("Accept", "application/json")
		if req.Body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		if req.Key != "" && req.Method == http.MethodPost {
			r.Header.Set("Idempotency-Key", req.Key)
		}
		if req.IfMatch != "" {
			r.Header.Set("If-Match", req.IfMatch)
		}
		out := &mcpAPIResponse{header: make(http.Header)}
		handler.ServeHTTP(out, r)
		if out.tooLarge {
			return out.status, nil, fmt.Errorf("Antwort zu groß; bitte enger suchen.")
		}
		return out.status, out.body.Bytes(), nil
	}
}
