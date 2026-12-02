package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strconv"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) gdprRoutes(mux *http.ServeMux) {
	// Mandanten-Verwaltung (nur Owner/Admin).
	mux.HandleFunc("GET /v1/gdpr/requests", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		items, err := customers.ListGDPRRequests(c.ctx, c.tx, c.actor, nil)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/gdpr/requests/{id}/process", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.GDPRProcessInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := customers.ProcessGDPRRequest(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapGDPRError(err)
	}))
	mux.HandleFunc("GET /v1/customers/{id}/gdpr-retention", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := customers.AssessRetention(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, mapGDPRError(err)
	}))
	mux.HandleFunc("GET /v1/customers/{id}/gdpr-export", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		name, data, err := customers.ExportCustomerGDPR(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, mapGDPRError(err)
		}
		return zipDownloadResult(name, data), nil
	}))
	mux.HandleFunc("POST /v1/customers/{id}/gdpr-erasure", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.GDPRErasureInput
		if len(c.body) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		out, err := customers.ExecuteCustomerGDPRErasure(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapGDPRError(err)
	}))

	// Kundenportal (Art. 15, 17, 20 DSGVO für Kunden-Admin bzw. Privatkunde).
	mux.HandleFunc("GET /v1/portal/privacy/requests", s.portal(anyContact, func(c call) (result, error) {
		cid := c.actor.CustomerID
		items, err := customers.ListGDPRRequests(c.ctx, c.tx, c.actor, &cid)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("GET /v1/portal/privacy/retention", s.portal(anyContact, func(c call) (result, error) {
		out, err := customers.AssessRetention(c.ctx, c.tx, c.actor, c.actor.CustomerID)
		return result{status: http.StatusOK, body: out}, mapGDPRError(err)
	}))
	mux.HandleFunc("GET /v1/portal/privacy/export", s.portal(adminContact, func(c call) (result, error) {
		name, data, err := customers.ExportCustomerGDPR(c.ctx, c.tx, c.actor, c.actor.CustomerID)
		if err != nil {
			return result{}, mapGDPRError(err)
		}
		return zipDownloadResult(name, data), nil
	}))
	mux.HandleFunc("POST /v1/portal/privacy/erasure-request", s.portal(adminContact, func(c call) (result, error) {
		var in struct {
			Reason string `json:"reason"`
		}
		if len(c.body) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		out, err := customers.CreatePortalErasureRequest(c.ctx, c.tx, c.actor, in.Reason)
		return result{status: http.StatusCreated, body: out}, mapGDPRError(err)
	}))
}

func zipDownloadResult(name string, data []byte) result {
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":            "application/zip",
			"Content-Length":          strconv.Itoa(len(data)),
			"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": name}),
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": "sandbox; default-src 'none'",
		},
	}
}

func mapGDPRError(err error) error {
	switch {
	case errors.Is(err, customers.ErrGDPRRequestProcessed):
		return fail(http.StatusConflict, "gdpr_request_already_processed")
	case errors.Is(err, customers.ErrGDPRAlreadyErased):
		return fail(http.StatusConflict, "customer_already_erased")
	default:
		return err
	}
}
