package httpapi

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) portalInfo(_ http.ResponseWriter, r *http.Request) (result, error) {
	id, name, organization, err := database.Tenant(r.Context(), s.pool, r.PathValue("slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	accent := ""
	if err == nil {
		// Ohne gesetzte Farbe bleibt das Portal in den neutralen Manduo-Farben.
		accent, _ = database.PortalAccent(r.Context(), s.pool, r.PathValue("slug"))
	}
	body := struct {
		ID             uuid.UUID  `json:"id"`
		Name           string     `json:"name"`
		OrganizationID *uuid.UUID `json:"organizationId,omitempty"`
		Accent         string     `json:"accent"`
	}{id, name, organization, accent}
	return result{status: http.StatusOK, body: body}, err
}

func (s *server) portalByHost(_ http.ResponseWriter, r *http.Request) (result, error) {
	out, err := customers.ResolvePortalHost(r.Context(), s.pool, r.PathValue("host"))
	return result{status: http.StatusOK, body: out}, err
}

// accept ist ohne Zugang erreichbar, verlangt aber eine angemeldete Identität.
func (s *server) accept(w http.ResponseWriter, r *http.Request) (result, error) {
	principal, tenant, body, err := s.prepare(w, r)
	if err != nil {
		return result{}, err
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(call{body: body}, &in); err != nil {
		return result{}, err
	}
	// Mit OIDC: Die bestätigte E-Mail der Anmeldung muss zur Einladung passen.
	email := ""
	if verifier, ok := s.auth.(interface {
		VerifiedEmail(*http.Request, identity.Principal) string
	}); ok {
		email = verifier.VerifiedEmail(r, principal)
	}
	out, err := customers.Accept(r.Context(), s.pool, principal, tenant, in.Token, email)
	return result{status: http.StatusOK, body: out}, err
}

func (s *server) portalAccess(w http.ResponseWriter, r *http.Request) (result, error) {
	principal, tenant, _, err := s.prepare(w, r)
	if err != nil {
		return result{}, err
	}
	ctx := r.Context()
	choices := []struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}{}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, database.Actor{TenantID: tenant}); err != nil {
			return err
		}
		if err := database.CheckOrganization(ctx, tx, principal, tenant); err != nil {
			return err
		}
		user, err := database.ResolveUser(ctx, tx, principal)
		if errors.Is(err, database.ErrUnknownUser) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT customer_id FROM contacts
WHERE tenant_id = $1 AND user_id = $2 AND status = 'active' ORDER BY customer_id`, tenant, user)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := database.Enter(ctx, tx, database.Actor{UserID: user, TenantID: tenant, CustomerID: id}); err != nil {
				return err
			}
			var name string
			err := tx.QueryRow(ctx, `SELECT display_name FROM customers WHERE tenant_id = $1 AND id = $2
AND archived_at IS NULL AND (source = 'sevdesk' OR NOT app_managed())`, tenant, id).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			choices = append(choices, struct {
				ID   uuid.UUID `json:"id"`
				Name string    `json:"name"`
			}{id, name})
		}
		return nil
	})
	return result{status: http.StatusOK, body: choices}, err
}

func portalMe(c call) (result, error) {
	customer, err := customers.Get(c.ctx, c.tx, c.actor, c.actor.CustomerID)
	if err != nil {
		return result{}, err
	}
	contact, err := customers.GetContact(c.ctx, c.tx, c.actor, c.actor.CustomerID, c.actor.ContactID)
	if err != nil {
		return result{}, err
	}
	body := struct {
		Tenant   string             `json:"tenant"`
		Customer customers.Customer `json:"customer"`
		Contact  customers.Contact  `json:"contact"`
		Managed  bool               `json:"managed"`
	}{Customer: customer, Contact: contact}
	err = c.tx.QueryRow(c.ctx, `SELECT name, app_managed() FROM tenants WHERE id = $1`, c.actor.TenantID).Scan(&body.Tenant, &body.Managed)
	return result{status: http.StatusOK, body: body}, err
}

func portalPaymentMethod(c call) (result, error) {
	var body struct {
		Name *string `json:"name"`
	}
	err := c.tx.QueryRow(c.ctx, `
SELECT (
  SELECT p.name
  FROM customers c
  JOIN payment_methods p ON p.tenant_id = c.tenant_id AND p.id = c.payment_method_id
  WHERE c.tenant_id = $1 AND c.id = $2
)`, c.actor.TenantID, c.actor.CustomerID).Scan(&body.Name)
	return result{status: http.StatusOK, body: body}, err
}
