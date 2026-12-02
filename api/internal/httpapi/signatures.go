package httpapi

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

func (s *server) signatureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/signatures", s.staff(identity.Role.CanTrack, listSignatures))
	mux.HandleFunc("POST /v1/signatures", s.staff(identity.Role.CanTrack, createSignature))
	mux.HandleFunc("POST /v1/signatures/{id}/sign", s.staff(identity.Role.CanTrack, signSignature))

	mux.HandleFunc("GET /v1/portal/signatures", s.portal(anyContact, listSignatures))
	mux.HandleFunc("POST /v1/portal/signatures/{id}/sign", s.portal(sales.CanOrder, signSignature))
}

func listSignatures(c call) (result, error) {
	scopeType := c.req.URL.Query().Get("scopeType")
	var scopeID uuid.UUID
	if raw := c.req.URL.Query().Get("scopeId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		scopeID = parsed
	}
	items, err := collab.ListSignatureRequests(c.ctx, c.tx, c.actor, scopeType, scopeID)
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
}

func createSignature(c call) (result, error) {
	var in collab.SignatureRequestInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	out, err := collab.CreateSignatureRequest(c.ctx, c.tx, c.actor, in)
	return result{status: http.StatusCreated, body: out}, err
}

func signSignature(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in collab.SignInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	ip := c.req.Header.Get("X-Forwarded-For")
	if ip != "" {
		ip, _, _ = strings.Cut(ip, ",")
		ip = strings.TrimSpace(ip)
	} else {
		ip = c.req.RemoteAddr
	}
	ua := c.req.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	out, err := collab.SignRequest(c.ctx, c.tx, c.actor, id, in, ip, ua)
	return result{status: http.StatusOK, body: out}, err
}
