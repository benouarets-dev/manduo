package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/saas"
)

func (s *server) saasRoutes(mux *http.ServeMux) {
	// Öffentliche Status- und Tarif-Endpunkte (ohne Mandantenkontext).
	mux.HandleFunc("GET /v1/status", s.public(s.publicStatus))
	mux.HandleFunc("GET /v1/plans", s.public(s.publicPlans))

	// Self-Service-Registrierung eines neuen Mandanten (verifizierte Identität, noch kein Mandant nötig).
	mux.HandleFunc("POST /v1/signup", s.public(s.selfServiceSignup))

	// Mandanten-Abonnement, Limits, Kündigung, Komplettexport & Support-Freigabe (nur Owner/Admin).
	mux.HandleFunc("GET /v1/subscription", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		sub, err := saas.GetSubscription(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: sub}, mapSaaSError(err)
	}))
	mux.HandleFunc("PUT /v1/subscription/plan", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in saas.PlanChangeInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		sub, err := saas.ChangePlan(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: sub}, mapSaaSError(err)
	}))
	mux.HandleFunc("POST /v1/subscription/cancel", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in saas.CancelInput
		if len(c.body) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		sub, err := saas.CancelSubscription(c.ctx, c.tx, c.actor, in.Reason)
		return result{status: http.StatusOK, body: sub}, mapSaaSError(err)
	}))
	mux.HandleFunc("POST /v1/subscription/reactivate", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		sub, err := saas.ReactivateSubscription(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: sub}, mapSaaSError(err)
	}))
	addon := func(fn func(context.Context, pgx.Tx, database.Actor, string) (saas.Addon, error)) http.HandlerFunc {
		return s.staff(identity.Role.CanManage, func(c call) (result, error) {
			out, err := fn(c.ctx, c.tx, c.actor, c.req.PathValue("code"))
			switch {
			case errors.Is(err, saas.ErrUnknownAddon):
				return result{}, fail(http.StatusNotFound, "not_found")
			case errors.Is(err, saas.ErrAddonActive), errors.Is(err, saas.ErrAddonState):
				return result{}, fail(http.StatusConflict, "addon_state")
			}
			return result{status: http.StatusOK, body: out}, mapSaaSError(err)
		})
	}
	mux.HandleFunc("POST /v1/subscription/addons/{code}", addon(saas.RequestAddon))
	mux.HandleFunc("POST /v1/subscription/addons/{code}/cancel", addon(saas.CancelAddon))
	mux.HandleFunc("GET /v1/tenant/export", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		name, data, err := saas.ExportTenantData(c.ctx, c.tx, c.actor)
		if err != nil {
			return result{}, mapSaaSError(err)
		}
		return zipDownloadResult(name, data), nil
	}))
	mux.HandleFunc("GET /v1/support-access", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		out, err := saas.ListSupportAccess(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, mapSaaSError(err)
	}))
	mux.HandleFunc("POST /v1/support-access", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in saas.SupportGrantInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := saas.GrantSupportAccess(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapSaaSError(err)
	}))
	mux.HandleFunc("DELETE /v1/support-access/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := saas.RevokeSupportAccess(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, mapSaaSError(err)
	}))

	// Betreiberkonsole (nur für explizit autorisierte Betreiber-Identitäten, ohne Mandantenkontext).
	mux.HandleFunc("GET /v1/operator/tenants", s.public(s.operatorTenants))
	mux.HandleFunc("POST /v1/operator/support-access/{id}/inspect", s.public(s.operatorInspect))
	mux.HandleFunc("POST /v1/operator/tenants/{tenant}/saas-invoices/{invoice}/paid", s.public(s.operatorConfirmPayment))
}

func (s *server) publicStatus(_ http.ResponseWriter, r *http.Request) (result, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	start := time.Now()
	dbStatus := "operational"
	if err := s.pool.Ping(ctx); err != nil {
		dbStatus = "degraded"
	}
	latencyMs := time.Since(start).Milliseconds()
	overall := "operational"
	if dbStatus != "operational" {
		overall = "degraded"
	}
	return result{
		status: http.StatusOK,
		body: map[string]any{
			"status":    overall,
			"checkedAt": time.Now().UTC().Format(time.RFC3339),
			"components": []map[string]any{
				{"name": "API", "status": "operational", "latencyMs": latencyMs},
				{"name": "PostgreSQL", "status": dbStatus, "latencyMs": latencyMs},
				{"name": "Dokumentenarchiv & E-Rechnung", "status": dbStatus},
				{"name": "Hintergrund-Worker & Webhooks", "status": dbStatus},
			},
		},
	}, nil
}

func (s *server) publicPlans(_ http.ResponseWriter, r *http.Request) (result, error) {
	plans, err := saas.ListPlans(r.Context(), s.pool)
	if err != nil {
		return result{}, err
	}
	return result{status: http.StatusOK, body: map[string]any{"items": plans}}, nil
}

func (s *server) selfServiceSignup(w http.ResponseWriter, r *http.Request) (result, error) {
	principal, err := s.auth.Authenticate(r)
	if err != nil {
		return result{}, err
	}
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in saas.SignupInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	out, err := saas.Signup(r.Context(), s.pool, principal, in)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	return result{status: http.StatusCreated, body: out}, nil
}

func (s *server) operatorTenants(_ http.ResponseWriter, r *http.Request) (result, error) {
	principal, err := s.auth.Authenticate(r)
	if err != nil {
		return result{}, err
	}
	uid, err := saas.ResolveOperator(r.Context(), s.pool, principal)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	items, err := saas.OperatorListTenants(r.Context(), s.pool, uid)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, nil
}

func (s *server) operatorInspect(w http.ResponseWriter, r *http.Request) (result, error) {
	principal, err := s.auth.Authenticate(r)
	if err != nil {
		return result{}, err
	}
	uid, err := saas.ResolveOperator(r.Context(), s.pool, principal)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	grantID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || grantID == uuid.Nil {
		return result{}, fail(http.StatusBadRequest, "invalid_id")
	}
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in struct {
		Note string `json:"note"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_json")
		}
	}
	out, err := saas.OperatorInspectWithGrant(r.Context(), s.pool, uid, grantID, in.Note)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	return result{status: http.StatusOK, body: out}, nil
}

// operatorConfirmPayment: Der Betreiber bestätigt den Zahlungseingang; ein vorgemerktes Upgrade
// des Mandanten wird damit aktiv.
func (s *server) operatorConfirmPayment(_ http.ResponseWriter, r *http.Request) (result, error) {
	principal, err := s.auth.Authenticate(r)
	if err != nil {
		return result{}, err
	}
	uid, err := saas.ResolveOperator(r.Context(), s.pool, principal)
	if err != nil {
		return result{}, mapSaaSError(err)
	}
	tenant, err := uuid.Parse(r.PathValue("tenant"))
	if err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_id")
	}
	invoice, err := uuid.Parse(r.PathValue("invoice"))
	if err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_id")
	}
	return result{status: http.StatusNoContent}, mapSaaSError(saas.OperatorConfirmPayment(r.Context(), s.pool, uid, tenant, invoice))
}

func mapSaaSError(err error) error {
	switch {
	case errors.Is(err, saas.ErrSlugTaken):
		return fail(http.StatusConflict, "slug_taken")
	case errors.Is(err, saas.ErrInvalidSlug):
		return fail(http.StatusUnprocessableEntity, "invalid_slug")
	case errors.Is(err, saas.ErrInvalidPlan):
		return fail(http.StatusUnprocessableEntity, "invalid_plan")
	case errors.Is(err, saas.ErrPlanLimitExceeded):
		return fail(http.StatusConflict, "plan_limit_exceeded")
	case errors.Is(err, saas.ErrOperatorForbidden):
		return fail(http.StatusForbidden, "operator_forbidden")
	case errors.Is(err, saas.ErrSupportAccessDenied):
		return fail(http.StatusForbidden, "support_access_not_granted")
	case errors.Is(err, saas.ErrSupportGrantNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, saas.ErrSubscriptionCancelled):
		return fail(http.StatusConflict, "subscription_cancelled")
	case errors.Is(err, saas.ErrInvoiceNotOpen):
		return fail(http.StatusConflict, "invoice_not_open")
	default:
		return err
	}
}
