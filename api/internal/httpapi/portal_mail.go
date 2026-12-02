package httpapi

import (
	"errors"
	"mime"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/printing"
	"github.com/benouarets-dev/manduo/api/internal/stalwart"
	"github.com/google/uuid"
)

func (s *server) portalVerifiedEmail(c call) string {
	if c.principal.Issuer == "dev" {
		var address string
		_ = c.tx.QueryRow(c.ctx, "SELECT email FROM users WHERE id=$1", c.actor.UserID).Scan(&address)
		return address
	}
	if verifier, ok := s.auth.(interface {
		VerifiedEmail(*http.Request, identity.Principal) string
	}); ok {
		return verifier.VerifiedEmail(c.req, c.principal)
	}
	return ""
}

func portalMailResult(status int, body any, err error) (result, error) {
	switch {
	case errors.Is(err, stalwart.ErrMailboxService):
		err = fail(http.StatusBadGateway, "mailbox_service_unavailable")
	case errors.Is(err, stalwart.ErrStorageOrderOpen):
		err = fail(http.StatusConflict, "storage_order_open")
	case errors.Is(err, stalwart.ErrStorageCheckoutChanged):
		err = fail(http.StatusConflict, "storage_checkout_changed")
	}
	return result{status: status, body: body}, err
}

func (s *server) portalMailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/portal/mailboxes", s.portal(adminContact, func(c call) (result, error) {
		var in stalwart.PortalMailboxInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.CreatePortalMailbox(c.ctx, c.tx, c.actor, s.box, in)
		return portalMailResult(http.StatusCreated, item, err)
	}))
	mux.HandleFunc("POST /v1/portal/mailboxes/{id}/reset-password", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		item, err := stalwart.ResetPortalMailboxPassword(c.ctx, c.tx, c.actor, s.box, id)
		return portalMailResult(http.StatusOK, item, err)
	}))

	mux.HandleFunc("PUT /v1/portal/mailboxes/{id}/license", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.PortalMailboxLicenseInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		if in.SubscriptionID == nil || *in.SubscriptionID == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.SetPortalMailboxLicense(c.ctx, c.tx, c.actor, s.box, id, in))
	}))
	mux.HandleFunc("DELETE /v1/portal/mailboxes/{id}/license", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.SetPortalMailboxLicense(c.ctx, c.tx, c.actor, s.box, id, stalwart.PortalMailboxLicenseInput{}))
	}))

	mux.HandleFunc("GET /v1/portal/mailboxes/{id}/export", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		export, err := stalwart.PrepareMailboxExport(c.ctx, c.tx, c.actor, s.box, id)
		if errors.Is(err, stalwart.ErrMailboxExportUnavailable) {
			return result{}, fail(http.StatusBadGateway, "mailbox_export_unavailable")
		}
		if err != nil {
			return result{}, err
		}
		return result{
			status: http.StatusOK,
			header: map[string]string{
				"Content-Type":           "application/zip",
				"Content-Disposition":    mime.FormatMediaType("attachment", map[string]string{"filename": export.Email + ".zip"}),
				"X-Content-Type-Options": "nosniff",
			},
			stream: func(w http.ResponseWriter) error { return export.WriteZIP(c.ctx, w) },
		}, nil
	}))

	const appPasswords = "/v1/portal/mailboxes/{id}/app-passwords"
	mux.HandleFunc("GET "+appPasswords, s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := stalwart.ListAppPasswords(c.ctx, c.tx, c.actor, s.box, id, s.portalVerifiedEmail(c))
		return portalMailResult(http.StatusOK, map[string]any{"items": items}, err)
	}))
	mux.HandleFunc("POST "+appPasswords, s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Description string `json:"description"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := stalwart.CreateAppPassword(c.ctx, c.tx, c.actor, s.box, id, s.portalVerifiedEmail(c), in.Description)
		return portalMailResult(http.StatusCreated, item, err)
	}))
	mux.HandleFunc("DELETE "+appPasswords+"/{password}", s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.DeleteAppPassword(c.ctx, c.tx, c.actor, s.box, id, s.portalVerifiedEmail(c), c.req.PathValue("password")))
	}))

	const market = "/v1/portal/mail-marketplace"
	mux.HandleFunc("GET "+market, s.portal(adminContact, func(c call) (result, error) {
		out, err := stalwart.ListMailMarketplace(c.ctx, c.tx, c.actor)
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("GET "+market+"/checkout", s.portal(adminContact, func(c call) (result, error) {
		pack, err := uuid.Parse(c.req.URL.Query().Get("packageId"))
		if err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		out, err := stalwart.PreviewMailMarketplace(c.ctx, c.tx, c.actor, pack)
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("POST "+market+"/checkout", s.portal(adminContact, func(c call) (result, error) {
		var quote stalwart.StorageQuote
		if err := decode(c, &quote); err != nil {
			return result{}, err
		}
		out, err := stalwart.PurchaseMailMarketplace(c.ctx, c.tx, c.actor, s.box, quote)
		return portalMailResult(http.StatusCreated, out, err)
	}))
	// Der Warenkorb enthält Mail-Pakete und Druckguthaben; beides wird gemeinsam geprüft
	// und in einer Transaktion gekauft.
	mux.HandleFunc("GET "+market+"/cart/checkout", s.portal(adminContact, func(c call) (result, error) {
		ids := func(name string) ([]uuid.UUID, error) {
			values := c.req.URL.Query()[name]
			out := make([]uuid.UUID, 0, len(values))
			for _, value := range values {
				id, err := uuid.Parse(value)
				if err != nil || id == uuid.Nil {
					return nil, fail(http.StatusBadRequest, "invalid_id")
				}
				out = append(out, id)
			}
			return out, nil
		}
		packages, err := ids("packageId")
		if err != nil {
			return result{}, err
		}
		credits, err := ids("creditPackId")
		if err != nil {
			return result{}, err
		}
		if err := validateCart(len(packages) + len(credits)); err != nil {
			return result{}, err
		}
		quotes := []stalwart.StorageQuote{}
		if len(packages) > 0 {
			if quotes, err = stalwart.PreviewMarketplaceCart(c.ctx, c.tx, c.actor, packages); err != nil {
				return portalMailResult(http.StatusOK, nil, err)
			}
		}
		creditQuotes := make([]printing.CreditOffer, 0, len(credits))
		for _, id := range credits {
			offer, err := printing.PreviewCreditPack(c.ctx, c.tx, c.actor, id)
			if err != nil {
				return result{}, mapPrintError(err)
			}
			creditQuotes = append(creditQuotes, offer)
		}
		return result{status: http.StatusOK, body: map[string]any{"quotes": quotes, "creditQuotes": creditQuotes}}, nil
	}))
	mux.HandleFunc("POST "+market+"/cart/checkout", s.portal(adminContact, func(c call) (result, error) {
		if c.req.Header.Get("Idempotency-Key") == "" {
			return result{}, fail(http.StatusBadRequest, "idempotency_key_required")
		}
		var in struct {
			Quotes       []stalwart.StorageQuote `json:"quotes"`
			CreditQuotes []printing.CreditOffer  `json:"creditQuotes"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		if err := validateCart(len(in.Quotes) + len(in.CreditQuotes)); err != nil {
			return result{}, err
		}
		orders := []stalwart.StorageOrder{}
		if len(in.Quotes) > 0 {
			var err error
			if orders, err = stalwart.PurchaseMarketplaceCart(c.ctx, c.tx, c.actor, s.box, in.Quotes); err != nil {
				return portalMailResult(http.StatusCreated, nil, err)
			}
		}
		creditOrders := make([]printing.CreditOrder, 0, len(in.CreditQuotes))
		for _, offer := range in.CreditQuotes {
			order, err := printing.PurchaseCreditPack(c.ctx, c.tx, c.actor, offer)
			if err != nil {
				return result{}, mapPrintError(err)
			}
			creditOrders = append(creditOrders, order)
		}
		return result{status: http.StatusCreated, body: map[string]any{"orders": orders, "creditOrders": creditOrders}}, nil
	}))
	mux.HandleFunc("PUT "+market+"/orders/{id}/assignment", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var input struct {
			MailboxID uuid.UUID `json:"mailboxId"`
		}
		if err := decode(c, &input); err != nil {
			return result{}, err
		}
		out, err := stalwart.AssignMailMarketplace(c.ctx, c.tx, c.actor, s.box, id, input.MailboxID)
		return portalMailResult(http.StatusOK, out, err)
	}))

	const storage = "/v1/portal/mail-storage"
	mux.HandleFunc("GET "+storage, s.portal(anyContact, func(c call) (result, error) {
		out, err := stalwart.PortalStorage(c.ctx, c.tx, c.actor)
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("POST "+storage, s.portal(anyContact, func(c call) (result, error) {
		var in stalwart.StorageRequest
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := stalwart.RequestStorage(c.ctx, c.tx, c.actor, s.portalVerifiedEmail(c), in)
		return portalMailResult(http.StatusCreated, out, err)
	}))
	mux.HandleFunc("GET "+storage+"/checkout", s.portal(adminContact, func(c call) (result, error) {
		query := c.req.URL.Query()
		mailbox, mailboxErr := uuid.Parse(query.Get("mailboxId"))
		pack, packageErr := uuid.Parse(query.Get("packageId"))
		if mailboxErr != nil || packageErr != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		out, err := stalwart.PreviewDirectStorage(c.ctx, c.tx, c.actor, stalwart.StorageRequest{MailboxID: mailbox, PackageID: pack})
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("POST "+storage+"/checkout", s.portal(adminContact, func(c call) (result, error) {
		var in struct {
			stalwart.StorageRequest
			Quote stalwart.StorageQuote `json:"quote"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := stalwart.ConfirmDirectStorage(c.ctx, c.tx, c.actor, s.box, in.StorageRequest, in.Quote)
		return portalMailResult(http.StatusCreated, out, err)
	}))
	mux.HandleFunc("GET "+storage+"/{id}/checkout", s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := stalwart.StorageCheckoutPreview(c.ctx, c.tx, c.actor, id)
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("POST "+storage+"/{id}/checkout", s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in stalwart.StorageQuote
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := stalwart.ConfirmStorage(c.ctx, c.tx, c.actor, s.box, id, in)
		return portalMailResult(http.StatusOK, out, err)
	}))
	mux.HandleFunc("POST "+storage+"/{id}/reject", s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return portalMailResult(http.StatusNoContent, nil, stalwart.RejectStorage(c.ctx, c.tx, c.actor, id))
	}))
}

// validateCart begrenzt den Warenkorb auf 1 bis 20 Positionen (Mail-Pakete und Druckguthaben).
func validateCart(size int) error {
	if size < 1 || size > stalwart.MaxMarketplaceCartItems {
		return customers.ValidationError{"cart": "Der Warenkorb muss 1 bis 20 Pakete enthalten."}
	}
	return nil
}
