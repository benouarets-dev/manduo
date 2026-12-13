package httpapi

import (
	"errors"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/mcpoauth"
)

func (s *server) mcpOAuthRoutes(mux *http.ServeMux, oauth *mcpoauth.Provider) {
	oauth.Routes(mux)
	staff := func(pattern string, run func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(func(_ identity.Role) bool { return true }, func(c call) (result, error) {
			if c.principal.Issuer == "" || c.actor.IsSandbox() {
				return result{}, fail(http.StatusForbidden, "staff_session_required")
			}
			return run(c)
		}))
	}
	getFlow := func(c call) (mcpoauth.Flow, bool, error) {
		var input struct {
			Request string `json:"request"`
			Approve bool   `json:"approve"`
		}
		if err := decode(c, &input); err != nil {
			return mcpoauth.Flow{}, false, err
		}
		flow, err := oauth.Flow(input.Request)
		if err != nil {
			return flow, false, fail(400, "invalid_oauth_request")
		}
		return flow, input.Approve, nil
	}
	staff("POST /v1/mcp/oauth/preview", func(c call) (result, error) {
		flow, _, err := getFlow(c)
		if err != nil {
			return result{}, err
		}
		allowed := true
		for _, scope := range flow.Scopes {
			allowed = allowed && mcpoauth.Allow(c.actor.Role, scope)
		}
		return result{status: 200, body: map[string]any{"provider": flow.Provider, "scopes": flow.Scopes, "allowed": allowed}}, nil
	})
	staff("POST /v1/mcp/oauth/consent", func(c call) (result, error) {
		flow, approve, err := getFlow(c)
		if err != nil {
			return result{}, err
		}
		if !approve {
			return result{status: 200, body: map[string]string{"redirect": oauth.Redirect(flow, "", "access_denied")}}, nil
		}
		code, err := oauth.Approve(c.ctx, c.tx, c.actor, c.principal, flow)
		if errors.Is(err, mcpoauth.ErrScope) {
			return result{}, fail(403, "insufficient_scope")
		}
		if errors.Is(err, mcpoauth.ErrInvalid) {
			return result{}, fail(409, "oauth_request_already_used")
		}
		if err != nil {
			return result{}, err
		}
		return result{status: 200, body: map[string]string{"redirect": oauth.Redirect(flow, code, "")}}, nil
	})
	staff("GET /v1/mcp/oauth/connections", func(c call) (result, error) {
		items, err := oauth.List(c.ctx, c.tx, c.actor)
		return result{status: 200, body: map[string]any{"items": items}}, err
	})
	staff("POST /v1/mcp/oauth/connections/{id}/revoke", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err = oauth.Disconnect(c.ctx, c.tx, c.actor, id); errors.Is(err, mcpoauth.ErrInvalid) {
			return result{}, fail(404, "not_found")
		}
		return result{status: http.StatusNoContent}, err
	})
}
