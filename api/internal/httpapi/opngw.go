package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
)

func (s *server) opngwRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/tenant/opngw-organization", s.staff(identity.Role.CanManage, getOpngwOrganization))
	mux.HandleFunc("POST /v1/tenant/opngw-organization/sync", s.staff(identity.Role.CanManage, syncOpngwOrganization))
}

func getOpngwOrganization(c call) (result, error) {
	var issuer *string
	var orgID *uuid.UUID
	if err := c.tx.QueryRow(c.ctx, `
SELECT opngw_issuer, opngw_organization_id
FROM tenants
WHERE id = $1`, c.actor.TenantID).Scan(&issuer, &orgID); err != nil {
		return result{}, err
	}
	var pending bool
	if err := c.tx.QueryRow(c.ctx, `
SELECT EXISTS (
  SELECT 1 FROM outbox_jobs
  WHERE tenant_id = $1 AND kind = $2 AND status = 'pending'
)`, c.actor.TenantID, opngw.JobKindSyncOrg).Scan(&pending); err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		body: map[string]any{
			"issuer":         issuer,
			"organizationId": orgID,
			"linked":         orgID != nil,
			"pendingSync":    pending,
		},
	}, nil
}

func syncOpngwOrganization(c call) (result, error) {
	jobID, err := opngw.EnqueueOrganizationSync(c.ctx, c.tx, c.actor)
	if err != nil {
		return result{}, err
	}
	var issuer *string
	var orgID *uuid.UUID
	if err := c.tx.QueryRow(c.ctx, `
SELECT opngw_issuer, opngw_organization_id
FROM tenants
WHERE id = $1`, c.actor.TenantID).Scan(&issuer, &orgID); err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusAccepted,
		body: map[string]any{
			"jobId":          jobID,
			"issuer":         issuer,
			"organizationId": orgID,
			"linked":         orgID != nil,
		},
	}, nil
}
