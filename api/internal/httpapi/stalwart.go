package httpapi

import (
	"errors"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/stalwart"
)

func (s *server) stalwartRoutes(mux *http.ServeMux) {
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}

	// Mandanten-Konfiguration (Stalwart Mail-Server)
	manage("GET /v1/integrations/stalwart", func(c call) (result, error) {
		cfg, err := stalwart.GetConfig(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: cfg}, err
	})
	manage("PUT /v1/integrations/stalwart", func(c call) (result, error) {
		var in stalwart.ConfigInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		cfg, err := stalwart.Configure(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusOK, body: cfg}, err
	})
	manage("DELETE /v1/integrations/stalwart", func(c call) (result, error) {
		if err := stalwart.Disconnect(c.ctx, c.tx, c.actor); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	})
	manage("POST /v1/integrations/stalwart/test", func(c call) (result, error) {
		res, err := stalwart.TestConnection(c.ctx, c.tx, c.actor, s.box)
		return result{status: http.StatusOK, body: res}, err
	})

	// Stalwart-Pakete (mit Manduo-Artikeln verknüpft)
	mux.HandleFunc("GET /v1/stalwart/packages", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := stalwart.ListPackages(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	manage("POST /v1/stalwart/packages", func(c call) (result, error) {
		var in stalwart.PackageInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.CreatePackage(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	})
	manage("PUT /v1/stalwart/packages/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.PackageInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.UpdatePackage(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	})
	manage("DELETE /v1/stalwart/packages/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := stalwart.DeletePackage(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	})

	// Zentrales E-Mail- & Domain-Verzeichnis (alle Stalwart-Domains & Postfächer + Kundenzuordnung)
	mux.HandleFunc("GET /v1/stalwart/directory", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		ov, err := stalwart.GetDirectoryOverview(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: ov}, err
	}))
	manage("GET /v1/stalwart/tenants", func(c call) (result, error) {
		directory, err := stalwart.ListTenants(c.ctx, c.tx, c.actor, s.box)
		return result{status: http.StatusOK, body: directory}, err
	})
	manage("POST /v1/stalwart/tenants", func(c call) (result, error) {
		var in stalwart.TenantInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		tenant, err := stalwart.CreateTenant(c.ctx, c.tx, c.actor, s.box, in)
		switch {
		case errors.Is(err, stalwart.ErrTenantDisconnected):
			return result{}, fail(http.StatusConflict, "stalwart_disconnected")
		case errors.Is(err, stalwart.ErrTenantUnsupported):
			return result{}, fail(http.StatusConflict, "stalwart_tenants_unsupported")
		case errors.Is(err, stalwart.ErrTenantForbidden):
			return result{}, fail(http.StatusForbidden, "stalwart_tenant_create_forbidden")
		case errors.Is(err, stalwart.ErrTenantUnavailable):
			return result{}, fail(http.StatusBadGateway, "stalwart_tenant_create_unconfirmed")
		}
		return result{status: http.StatusCreated, body: tenant}, err
	})
	manage("PUT /v1/stalwart/tenants/{id}", func(c call) (result, error) {
		var in stalwart.TenantSettings
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.UpdateTenant(c.ctx, c.tx, c.actor, s.box, c.req.PathValue("id"), in))
	})
	manage("PUT /v1/stalwart/domains/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.DomainSettings
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.UpdateDomain(c.ctx, c.tx, c.actor, s.box, id, in))
	})

	mux.HandleFunc("POST /v1/stalwart/sync", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		ov, err := stalwart.SyncAll(c.ctx, c.tx, c.actor, s.box)
		return result{status: http.StatusOK, body: ov}, err
	}))
	mux.HandleFunc("POST /v1/stalwart/domains", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in stalwart.DomainInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.CreateDomain(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("PUT /v1/stalwart/domains/{id}/assign", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.AssignDomainInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.AssignDomain(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/stalwart/domains/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := stalwart.DeleteDomain(c.ctx, c.tx, c.actor, s.box, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("POST /v1/stalwart/mailboxes", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in stalwart.MailboxInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.CreateDirectoryMailbox(c.ctx, c.tx, c.actor, s.box, in.CustomerID, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("PUT /v1/stalwart/mailboxes/{id}/assign", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.AssignMailboxInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.AssignMailbox(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	// Abwesenheitsnotiz und Weiterleitung eines Postfachs.
	mux.HandleFunc("GET /v1/stalwart/mailboxes/{id}/rules", s.staff(identity.Role.CanTrack, act(stalwart.GetMailRules)))
	mux.HandleFunc("PUT /v1/stalwart/mailboxes/{id}/rules", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.MailRules
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.SaveMailRules(c.ctx, c.tx, c.actor, s.box, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/stalwart/mailboxes/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := stalwart.DeleteMailboxByID(c.ctx, c.tx, c.actor, s.box, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("PUT /v1/stalwart/mailboxes/{id}/package", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.MailboxPackageInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		p, err := stalwart.SetMailboxPackage(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: p}, err
	}))
	mux.HandleFunc("DELETE /v1/stalwart/mailboxes/{id}/package", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, stalwart.DeleteMailboxPackage(c.ctx, c.tx, c.actor, id)
	}))

	// Kunden-Stalwart-Verwaltung (Mitarbeiter)
	mux.HandleFunc("GET /v1/customers/{id}/stalwart", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		ov, err := stalwart.GetCustomerOverview(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: ov}, err
	}))
	mux.HandleFunc("POST /v1/customers/{id}/stalwart/subscriptions", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.CustomerSubscriptionInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		sub, err := stalwart.AddSubscription(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: sub}, err
	}))
	mux.HandleFunc("DELETE /v1/customers/{id}/stalwart/subscriptions/{subId}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		subID, err := pathID(c, "subId")
		if err != nil {
			return result{}, err
		}
		if err := stalwart.DeleteSubscription(c.ctx, c.tx, c.actor, id, subID); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("POST /v1/customers/{id}/stalwart/mailboxes", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.MailboxInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		mb, err := stalwart.CreateMailbox(c.ctx, c.tx, c.actor, s.box, id, in)
		return result{status: http.StatusCreated, body: mb}, err
	}))
	mux.HandleFunc("PUT /v1/customers/{id}/stalwart/mailboxes/{mailboxId}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		mbID, err := pathID(c, "mailboxId")
		if err != nil {
			return result{}, err
		}
		var in stalwart.MailboxInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		mb, err := stalwart.UpdateMailbox(c.ctx, c.tx, c.actor, s.box, id, mbID, in)
		return result{status: http.StatusOK, body: mb}, err
	}))
	mux.HandleFunc("DELETE /v1/customers/{id}/stalwart/mailboxes/{mailboxId}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		mbID, err := pathID(c, "mailboxId")
		if err != nil {
			return result{}, err
		}
		if err := stalwart.DeleteMailbox(c.ctx, c.tx, c.actor, s.box, id, mbID); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("POST /v1/customers/{id}/stalwart/sync", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		ov, err := stalwart.SyncCustomerMailboxes(c.ctx, c.tx, c.actor, s.box, id)
		return result{status: http.StatusOK, body: ov}, err
	}))

	// Kundenportal Self-Service: Eigene E-Mail-Postfächer, Speicher-Kontingente & gebuchte Pakete ansehen
	mux.HandleFunc("GET /v1/portal/stalwart", s.portal(anyContact, func(c call) (result, error) {
		ov, err := stalwart.PortalMailOverview(c.ctx, c.tx, c.actor, s.portalVerifiedEmail(c))
		return result{status: http.StatusOK, body: ov}, err
	}))
	s.portalMailRoutes(mux)
	mux.HandleFunc("POST /v1/portal/subscriptions/{id}/cancel", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		err = stalwart.CancelSubscription(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusNoContent}, err
	}))
}
