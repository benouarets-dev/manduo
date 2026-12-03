package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/enterprise"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) enterpriseRoutes(mux *http.ServeMux) {
	// Individuelle Rollen je Mandant.
	mux.HandleFunc("GET /v1/roles", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		items, err := enterprise.ListRoles(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("POST /v1/roles", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in enterprise.CustomRoleInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := enterprise.CreateRole(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("PUT /v1/roles/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in enterprise.CustomRoleInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := enterprise.UpdateRole(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("DELETE /v1/roles/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := enterprise.DeleteRole(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapEnterpriseError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))

	// Mandanten-SSO (OIDC/SAML), SCIM & Gruppen-Mapping.
	mux.HandleFunc("GET /v1/enterprise/sso", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		cfg, err := enterprise.GetSSOConfig(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: cfg}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("PUT /v1/enterprise/sso", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in enterprise.SSOConfigInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		cfg, err := enterprise.UpdateSSOConfig(c.ctx, c.tx, s.box, c.actor, in)
		return result{status: http.StatusOK, body: cfg}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("POST /v1/enterprise/sso/scim-token", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		out, err := enterprise.RotateSCIMToken(c.ctx, c.tx, c.actor)
		return result{status: http.StatusCreated, body: out}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("GET /v1/enterprise/group-mappings", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		items, err := enterprise.ListGroupMappings(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("POST /v1/enterprise/group-mappings", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in enterprise.GroupMappingInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := enterprise.CreateGroupMapping(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapEnterpriseError(err)
	}))
	mux.HandleFunc("DELETE /v1/enterprise/group-mappings/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := enterprise.DeleteGroupMapping(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapEnterpriseError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))

	// Protokoll zum Durchsehen, neueste Einträge zuerst, mit Filtern.
	mux.HandleFunc("GET /v1/audit/events", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		q := c.req.URL.Query()
		f := enterprise.AuditFilter{From: q.Get("from"), To: q.Get("to"), Action: q.Get("action")}
		if raw := q.Get("userId"); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			f.UserID = &id
		}
		f.Before, _ = strconv.ParseInt(q.Get("before"), 10, 64)
		f.Limit, _ = strconv.Atoi(q.Get("limit"))
		page, err := enterprise.ListAuditEvents(c.ctx, c.tx, c.actor, f)
		return result{status: http.StatusOK, body: page}, err
	}))
	// Revisionssicherer Audit-Log-Export (CSV / JSON inkl. SHA-256-Hashkette).
	mux.HandleFunc("GET /v1/audit/export", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		q := c.req.URL.Query()
		name, ct, data, err := enterprise.ExportAuditLog(
			c.ctx, c.tx, c.actor,
			q.Get("format"), q.Get("from"), q.Get("to"), q.Get("action"),
		)
		if err != nil {
			return result{}, mapEnterpriseError(err)
		}
		return result{
			status: http.StatusOK,
			body:   data,
			header: map[string]string{
				"Content-Type":            ct,
				"Content-Length":          strconv.Itoa(len(data)),
				"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": name}),
				"X-Content-Type-Options":  "nosniff",
				"Content-Security-Policy": "sandbox; default-src 'none'",
			},
		}, nil
	}))
}

func mapEnterpriseError(err error) error {
	switch {
	case errors.Is(err, enterprise.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, enterprise.ErrDuplicate):
		return fail(http.StatusConflict, "already_exists")
	default:
		return err
	}
}
