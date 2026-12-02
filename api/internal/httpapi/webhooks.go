package httpapi

import (
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

func (s *server) webhookRoutes(mux *http.ServeMux) {
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}
	manage("GET /v1/webhooks", func(c call) (result, error) {
		items, err := webhooks.List(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})
	manage("POST /v1/webhooks", func(c call) (result, error) {
		var in webhooks.Input
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := webhooks.Create(c.ctx, c.tx, c.actor, s.box, s.webhookSender, in)
		return result{status: http.StatusCreated, body: out}, err
	})
	manage("POST /v1/webhooks/{id}/toggle", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := webhooks.Toggle(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("DELETE /v1/webhooks/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := webhooks.Delete(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("POST /v1/webhooks/{id}/test", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := webhooks.SendTest(c.ctx, c.tx, c.actor, s.box, id, s.webhookSender)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("GET /v1/webhooks/{id}/deliveries", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := webhooks.ListDeliveries(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})
}
