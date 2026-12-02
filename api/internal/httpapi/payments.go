package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) paymentRoutes(mux *http.ServeMux) {
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}

	manage("GET /v1/payment-card/legal", func(c call) (result, error) {
		legal, err := billing.GetCardLegal(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: legal}, err
	})
	manage("PUT /v1/payment-card/legal", func(c call) (result, error) {
		var in billing.CardLegalInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		legal, err := billing.SaveCardLegal(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: legal}, err
	})

	manage("PATCH /v1/payment-card/legal", func(c call) (result, error) {
		var in billing.CardLegalPatch
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		legal, err := billing.UpdateCardLegal(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: legal}, err
	})

	manage("GET /v1/payment-providers", func(c call) (result, error) {
		items, err := billing.ListPaymentProviders(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})
	manage("PUT /v1/payment-providers", func(c call) (result, error) {
		var in billing.PaymentProviderInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := billing.ConfigurePaymentProvider(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("DELETE /v1/payment-providers/{provider}", func(c call) (result, error) {
		if err := billing.DisconnectPaymentProvider(c.ctx, c.tx, c.actor, c.req.PathValue("provider")); err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, nil
	})

	mux.HandleFunc("GET /v1/payments", s.staff(nobody, readable(func(c call) (result, error) {
		var invoiceID uuid.UUID
		if raw := c.req.URL.Query().Get("invoiceId"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_invoice_id")
			}
			invoiceID = parsed
		}
		items, err := billing.ListOnlinePayments(c.ctx, c.tx, c.actor, invoiceID)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))

	mux.HandleFunc("POST /v1/invoices/{id}/checkout", s.staff(identity.Role.CanBill, s.createCheckout))
	mux.HandleFunc("POST /v1/payments/{id}/refund", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.RefundInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := billing.RefundPayment(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, err
	}))

	// Portal: verfügbare Zahlungsanbieter & Checkout starten
	mux.HandleFunc("GET /v1/portal/payment-providers", s.portal(billing.CanSee, func(c call) (result, error) {
		items, err := billing.ListPaymentProviders(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/portal/invoices/{id}/checkout", s.portal(billing.CanSee, s.createCheckout))
	mux.HandleFunc("POST /v1/portal/invoices/{id}/retry-card-payment", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, billing.RetryPortalCardCharge(c.ctx, c.tx, c.actor, id)
	}))
	mux.HandleFunc("GET /v1/portal/payment-card", s.portal(billing.CanSee, func(c call) (result, error) {
		methods, err := billing.GetPortalCardMethods(c.ctx, c.tx, c.actor, s.box)
		return result{status: http.StatusOK, body: methods}, err
	}))
	mux.HandleFunc("POST /v1/portal/payment-card/setup", s.portal(adminContact, func(c call) (result, error) {
		var in billing.CardSetupInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		setup, err := billing.StartPortalCardSetup(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusCreated, body: setup}, err
	}))
	mux.HandleFunc("POST /v1/portal/payment-card/setup/{id}/confirm", s.portal(adminContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, billing.ConfirmPortalCardSetup(c.ctx, c.tx, c.actor, s.box, id)
	}))
	mux.HandleFunc("DELETE /v1/portal/payment-card", s.portal(adminContact, func(c call) (result, error) {
		return result{status: http.StatusNoContent}, billing.RemovePortalCards(c.ctx, c.tx, c.actor)
	}))

	// Signierter eingehender Zahlungs-Webhook (Stripe / Mollie)
	mux.HandleFunc("POST /v1/webhooks/payments/{provider}/{tenantId}", s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		body, err := s.readBody(w, r)
		if err != nil {
			return result{}, err
		}
		tenantID, err := uuid.Parse(r.PathValue("tenantId"))
		if err != nil || tenantID == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_tenant_id")
		}
		sig := r.Header.Get("X-Payment-Signature")
		out, err := billing.ProcessPaymentWebhook(r.Context(), s.pool, s.box, r.PathValue("provider"), tenantID, body, sig)
		return result{status: http.StatusOK, body: out}, err
	}))
}

func (s *server) createCheckout(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in billing.CheckoutInput
	if len(c.body) > 0 {
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
	}
	out, err := billing.CreateCheckout(c.ctx, c.tx, c.actor, id, in, s.box, s.paymentTransport)
	return result{status: http.StatusCreated, body: out}, err
}
