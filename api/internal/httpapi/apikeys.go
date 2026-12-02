package httpapi

import (
	"net/http"
	"strings"

	"github.com/benouarets-dev/manduo/api/internal/apikeys"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func bearerAPIKey(r *http.Request) (string, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	if !strings.HasPrefix(token, apikeys.KeyPrefix) {
		return "", false
	}
	return token, true
}

func (s *server) platformRoutes(mux *http.ServeMux) {
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, fn))
	}
	manage("GET /v1/api-keys", func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		out, err := apikeys.List(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("POST /v1/api-keys", func(c call) (result, error) {
		var in apikeys.Input
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := apikeys.Create(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, err
	})
	manage("POST /v1/api-keys/{id}/revoke", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := apikeys.Revoke(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("GET /v1/audit/verify", func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		out, err := database.VerifyAuditChain(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, err
	})
}
