package billing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

var (
	ErrPaymentProviderMissing = errors.New("payment provider not configured")
	ErrInvalidPaymentWebhook  = errors.New("invalid payment webhook signature")
	ErrRefundExceedsPaid      = errors.New("refund exceeds paid amount")
	ErrCardRefundAtProvider   = errors.New("recurring card refunds require the payment provider")
)

type PaymentProviderInput struct {
	Provider        string `json:"provider"`
	AccountID       string `json:"accountId"`
	APIKey          string `json:"apiKey"`
	WebhookSecret   string `json:"webhookSecret"`
	ClearingAccount string `json:"clearingAccount"`
}

type PaymentProvider struct {
	Provider        string    `json:"provider"`
	AccountID       string    `json:"accountId"`
	ClearingAccount string    `json:"clearingAccount"`
	Active          bool      `json:"active"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type PaymentProviderConfigured struct {
	Provider      PaymentProvider `json:"provider"`
	WebhookSecret string          `json:"webhookSecret"`
}

type CheckoutInput struct {
	Provider     string `json:"provider"`
	AmountCents  int64  `json:"amountCents"`
	ReturnOrigin string `json:"returnOrigin"`
}

type RefundInput struct {
	AmountCents int64 `json:"amountCents"`
}

type OnlinePayment struct {
	ID            uuid.UUID  `json:"id"`
	InvoiceID     uuid.UUID  `json:"invoiceId"`
	CustomerID    uuid.UUID  `json:"customerId"`
	Provider      string     `json:"provider"`
	ExternalID    string     `json:"externalId"`
	Status        string     `json:"status"`
	AmountCents   int64      `json:"amountCents"`
	FeeCents      int64      `json:"feeCents"`
	RefundedCents int64      `json:"refundedCents"`
	Currency      string     `json:"currency"`
	CheckoutURL   string     `json:"checkoutUrl"`
	SevdeskSynced bool       `json:"sevdeskSynced"`
	PaidAt        *time.Time `json:"paidAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type PaymentWebhookPayload struct {
	EventType   string    `json:"eventType"`
	ExternalID  string    `json:"externalId"`
	InvoiceID   uuid.UUID `json:"invoiceId"`
	AmountCents int64     `json:"amountCents"`
	FeeCents    int64     `json:"feeCents"`
}

func validPaymentProvider(p string) bool {
	return p == "stripe" || p == "mollie"
}

func ListPaymentProviders(ctx context.Context, tx pgx.Tx, a database.Actor) ([]PaymentProvider, error) {
	rows, err := tx.Query(ctx, `
SELECT provider, account_id, clearing_account, active, updated_at
FROM payment_providers
WHERE tenant_id = $1 AND active = true
ORDER BY provider ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p PaymentProvider, err error) {
		err = row.Scan(&p.Provider, &p.AccountID, &p.ClearingAccount, &p.Active, &p.UpdatedAt)
		return p, err
	})
	if items == nil {
		items = []PaymentProvider{}
	}
	return items, err
}

func ConfigurePaymentProvider(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in PaymentProviderInput) (PaymentProviderConfigured, error) {
	v := customers.ValidationError{}
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.AccountID = strings.TrimSpace(in.AccountID)
	in.APIKey = strings.TrimSpace(in.APIKey)
	in.WebhookSecret = strings.TrimSpace(in.WebhookSecret)
	in.ClearingAccount = strings.TrimSpace(in.ClearingAccount)

	if !validPaymentProvider(in.Provider) {
		v["provider"] = "Erlaubt sind stripe oder mollie."
	}
	if in.APIKey == "" || utf8.RuneCountInString(in.APIKey) > 300 {
		v["apiKey"] = "API-Schlüssel erforderlich."
	}
	if utf8.RuneCountInString(in.AccountID) > 120 {
		v["accountId"] = "Account-ID zu lang."
	}
	if utf8.RuneCountInString(in.ClearingAccount) > 80 {
		v["clearingAccount"] = "Verrechnungskonto zu lang."
	}
	if len(v) > 0 {
		return PaymentProviderConfigured{}, v
	}

	if in.WebhookSecret == "" {
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			return PaymentProviderConfigured{}, err
		}
		in.WebhookSecret = "whsec_" + hex.EncodeToString(raw)
	}

	aad := a.TenantID.String()
	encKey := box.Seal(in.APIKey, aad)
	encSecret := box.Seal(in.WebhookSecret, aad)

	var revision *uuid.UUID
	var previousID uuid.UUID
	var previousAccount string
	var previousKey []byte
	err := tx.QueryRow(ctx, `
SELECT revision, account_id, api_key_encrypted FROM payment_providers
WHERE tenant_id=$1 AND provider=$2 FOR UPDATE`, a.TenantID, in.Provider).
		Scan(&previousID, &previousAccount, &previousKey)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return PaymentProviderConfigured{}, err
	}
	if err == nil && previousAccount == in.AccountID {
		if old, err := box.Open(previousKey, aad); err == nil && old == in.APIKey {
			revision = &previousID
		}
	}

	var out PaymentProvider
	err = tx.QueryRow(ctx, `
INSERT INTO payment_providers (tenant_id, provider, account_id, api_key_encrypted, webhook_secret_encrypted, clearing_account, active, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, true, now())
ON CONFLICT (tenant_id, provider) DO UPDATE
SET account_id = EXCLUDED.account_id,
    api_key_encrypted = EXCLUDED.api_key_encrypted,
    webhook_secret_encrypted = EXCLUDED.webhook_secret_encrypted,
    clearing_account = EXCLUDED.clearing_account,
    revision = coalesce($7::uuid, uuidv7()),
    active = true,
    updated_at = now()
RETURNING provider, account_id, clearing_account, active, updated_at`,
		a.TenantID, in.Provider, in.AccountID, encKey, encSecret, in.ClearingAccount, revision).
		Scan(&out.Provider, &out.AccountID, &out.ClearingAccount, &out.Active, &out.UpdatedAt)
	if err != nil {
		return PaymentProviderConfigured{}, err
	}
	if err := database.Audit(ctx, tx, a, "payment_provider.configured", "tenant", a.TenantID); err != nil {
		return PaymentProviderConfigured{}, err
	}
	return PaymentProviderConfigured{Provider: out, WebhookSecret: in.WebhookSecret}, nil
}

func DisconnectPaymentProvider(ctx context.Context, tx pgx.Tx, a database.Actor, provider string) error {
	provider = strings.ToLower(strings.TrimSpace(provider))
	tag, err := tx.Exec(ctx, `DELETE FROM payment_providers WHERE tenant_id = $1 AND provider = $2`, a.TenantID, provider)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "payment_provider.disconnected", "tenant", a.TenantID)
}

func ListOnlinePayments(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID uuid.UUID) ([]OnlinePayment, error) {
	query := `
SELECT id, invoice_id, customer_id, provider, external_id, status,
       amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at
FROM online_payments
WHERE tenant_id = $1`
	args := []any{a.TenantID}
	if invoiceID != uuid.Nil {
		query += ` AND invoice_id = $2`
		args = append(args, invoiceID)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT 100`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p OnlinePayment, err error) {
		err = row.Scan(&p.ID, &p.InvoiceID, &p.CustomerID, &p.Provider, &p.ExternalID, &p.Status,
			&p.AmountCents, &p.FeeCents, &p.RefundedCents, &p.Currency, &p.CheckoutURL, &p.SevdeskSynced, &p.PaidAt, &p.CreatedAt)
		return p, err
	})
	if items == nil {
		items = []OnlinePayment{}
	}
	return items, err
}

// CreateCheckout startet eine Online-Zahlung für eine offene Rechnung (nativ oder sevDesk).
func CreateCheckout(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID uuid.UUID, in CheckoutInput, box *secrets.Box, transport http.RoundTripper) (OnlinePayment, error) {
	if err := lockCardInvoicePayment(ctx, tx, a, invoiceID); err != nil {
		return OnlinePayment{}, err
	}
	inv, err := GetInvoice(ctx, tx, a, invoiceID)
	if err != nil {
		return OnlinePayment{}, err
	}
	if inv.Type == "cancellation" || inv.Status == "cancelled" || inv.Status == "paid" || inv.Status == "draft" {
		return OnlinePayment{}, ErrInvalidInvoiceState
	}
	remaining := inv.GrossCents - inv.PaidCents
	if remaining <= 0 {
		return OnlinePayment{}, ErrInvalidInvoiceState
	}
	amount := in.AmountCents
	if amount == 0 {
		amount = remaining
	}
	if amount <= 0 || amount > remaining {
		return OnlinePayment{}, customers.ValidationError{"amountCents": "Betrag muss zwischen 0,01 € und dem offenen Restbetrag liegen."}
	}

	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider != "" && !validPaymentProvider(provider) {
		return OnlinePayment{}, customers.ValidationError{"provider": "Erlaubt sind stripe oder mollie."}
	}

	var accountID string
	if provider == "" {
		err = tx.QueryRow(ctx, `
SELECT provider, account_id
FROM payment_providers
WHERE tenant_id = $1 AND active = true
ORDER BY CASE provider WHEN 'stripe' THEN 0 ELSE 1 END
LIMIT 1`, a.TenantID).Scan(&provider, &accountID)
	} else {
		err = tx.QueryRow(ctx, `
SELECT provider, account_id
FROM payment_providers
WHERE tenant_id = $1 AND provider = $2 AND active = true`, a.TenantID, provider).Scan(&provider, &accountID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return OnlinePayment{}, ErrPaymentProviderMissing
	}
	if err != nil {
		return OnlinePayment{}, err
	}

	if provider == "mollie" {
		return createMollieCheckout(ctx, tx, a, inv, amount, in.ReturnOrigin, box, transport)
	}
	var molliePending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM online_payments
WHERE tenant_id=$1 AND invoice_id=$2 AND status='pending' AND provider_revision IS NOT NULL)`,
		a.TenantID, inv.ID).Scan(&molliePending); err != nil {
		return OnlinePayment{}, err
	}
	if molliePending {
		return OnlinePayment{}, ErrHostedPaymentPending
	}

	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return OnlinePayment{}, err
	}
	token := hex.EncodeToString(raw)
	externalID := "cs_" + token
	checkoutURL := fmt.Sprintf("https://checkout.stripe.com/c/pay/%s", externalID)

	var out OnlinePayment
	err = tx.QueryRow(ctx, `
INSERT INTO online_payments (
  tenant_id, customer_id, invoice_id, provider, external_id, status, amount_cents, currency, checkout_url
) VALUES ($1, $2, $3, $4, $5, 'pending', $6, $7, $8)
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
		a.TenantID, inv.CustomerID, inv.ID, provider, externalID, amount, inv.Currency, checkoutURL).
		Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
			&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
	if err != nil {
		return OnlinePayment{}, err
	}
	if err := database.Audit(ctx, tx, a, "payment.checkout_created", "online_payment", out.ID); err != nil {
		return OnlinePayment{}, err
	}
	return out, nil
}

// SignPaymentWebhook berechnet die HMAC-SHA256-Signatur für eingehende Zahlungs-Webhooks.
func SignPaymentWebhook(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// ProcessPaymentWebhook verarbeitet signierte Stripe-/Mollie-Events strikt idempotent (genau einmaliger Ausgleich).
func ProcessPaymentWebhook(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, provider string, tenantID uuid.UUID, rawBody []byte, signature string) (OnlinePayment, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if !validPaymentProvider(provider) || tenantID == uuid.Nil {
		return OnlinePayment{}, customers.ErrNotFound
	}
	var out OnlinePayment
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		actor := database.Actor{TenantID: tenantID}
		if err := database.Enter(ctx, tx, actor); err != nil {
			return err
		}

		var (
			encSecret       []byte
			clearingAccount string
		)
		err := tx.QueryRow(ctx, `
SELECT webhook_secret_encrypted, clearing_account
FROM payment_providers
WHERE tenant_id = $1 AND provider = $2 AND active = true`, tenantID, provider).Scan(&encSecret, &clearingAccount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPaymentProviderMissing
		}
		if err != nil {
			return err
		}

		secret, err := box.Open(encSecret, tenantID.String())
		if err != nil {
			return ErrInvalidPaymentWebhook
		}
		expected := SignPaymentWebhook(secret, rawBody)
		if !hmac.Equal([]byte(strings.TrimSpace(signature)), []byte(expected)) {
			return ErrInvalidPaymentWebhook
		}

		var payload PaymentWebhookPayload
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			return customers.ValidationError{"payload": "Ungültige JSON-Nutzlast."}
		}
		payload.ExternalID = strings.TrimSpace(payload.ExternalID)
		if payload.ExternalID == "" {
			return customers.ValidationError{"externalId": "Externe Zahlungs-ID erforderlich."}
		}

		var nativeCheckout bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM online_payments
WHERE tenant_id=$1 AND provider=$2 AND external_id=$3 AND provider_revision IS NOT NULL)`,
			tenantID, provider, payload.ExternalID).Scan(&nativeCheckout); err != nil {
			return err
		}
		if nativeCheckout && (payload.EventType == "payment.succeeded" || payload.EventType == "payment.failed") {
			return nil
		}

		// Bestehende Zahlung sperren oder bei rein extern initiierter Zahlung anlegen.
		err = tx.QueryRow(ctx, `
SELECT id, invoice_id, customer_id, provider, external_id, status,
       amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at
FROM online_payments
WHERE tenant_id = $1 AND provider = $2 AND external_id = $3
FOR UPDATE`, tenantID, provider, payload.ExternalID).
			Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
				&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			if payload.InvoiceID == uuid.Nil || payload.AmountCents <= 0 {
				return customers.ErrNotFound
			}
			inv, invErr := GetInvoice(ctx, tx, actor, payload.InvoiceID)
			if invErr != nil {
				return invErr
			}
			err = tx.QueryRow(ctx, `
INSERT INTO online_payments (
  tenant_id, customer_id, invoice_id, provider, external_id, status, amount_cents, currency
) VALUES ($1, $2, $3, $4, $5, 'pending', $6, $7)
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
				tenantID, inv.CustomerID, inv.ID, provider, payload.ExternalID, payload.AmountCents, inv.Currency).
				Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
					&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
		}
		if err != nil {
			return err
		}

		switch payload.EventType {
		case "payment.succeeded":
			return settleOnlinePayment(ctx, tx, actor, &out, payload.FeeCents, clearingAccount, nil)

		case "payment.failed":
			if out.Status != "pending" {
				return nil
			}
			err = tx.QueryRow(ctx, `
UPDATE online_payments
SET status = 'failed', updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
				tenantID, out.ID).
				Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
					&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
			if err != nil {
				return err
			}
			return database.Audit(ctx, tx, actor, "payment.failed", "online_payment", out.ID)

		case "payment.disputed":
			if out.Status == "disputed" {
				return nil
			}
			err = tx.QueryRow(ctx, `
UPDATE online_payments
SET status = 'disputed', updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
				tenantID, out.ID).
				Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
					&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
			if err != nil {
				return err
			}
			return database.Audit(ctx, tx, actor, "payment.disputed", "online_payment", out.ID)

		default:
			return customers.ValidationError{"eventType": "Unbekannter Webhook-Ereignistyp."}
		}
	})
	return out, err
}

// RefundPayment erstattet eine Online-Zahlung ganz oder teilweise und korrigiert den Zahlungsstatus der Rechnung.
func RefundPayment(ctx context.Context, tx pgx.Tx, a database.Actor, paymentID uuid.UUID, in RefundInput) (OnlinePayment, error) {
	if in.AmountCents <= 0 {
		return OnlinePayment{}, customers.ValidationError{"amountCents": "Erstattungsbetrag muss größer als 0 sein."}
	}
	var out OnlinePayment
	err := tx.QueryRow(ctx, `
SELECT id, invoice_id, customer_id, provider, external_id, status,
       amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at
FROM online_payments
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, paymentID).
		Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
			&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return OnlinePayment{}, customers.ErrNotFound
	}
	if err != nil {
		return OnlinePayment{}, err
	}
	if out.Status != "paid" && out.Status != "partially_refunded" {
		return OnlinePayment{}, ErrInvalidInvoiceState
	}
	var providerCardCharge bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM online_payments WHERE tenant_id=$1 AND id=$5 AND provider_revision IS NOT NULL) OR EXISTS (
 SELECT 1 FROM subscription_card_charges ch
 JOIN customer_payment_cards c ON c.tenant_id=ch.tenant_id AND c.customer_id=ch.customer_id AND c.id=ch.card_id
 WHERE ch.tenant_id=$1 AND ch.invoice_id=$2 AND ch.external_id=$3 AND c.provider=$4
)`, a.TenantID, out.InvoiceID, out.ExternalID, out.Provider, out.ID).Scan(&providerCardCharge); err != nil {
		return OnlinePayment{}, err
	}
	if providerCardCharge {
		return OnlinePayment{}, ErrCardRefundAtProvider
	}
	nextRefunded := out.RefundedCents + in.AmountCents
	if nextRefunded > out.AmountCents {
		return OnlinePayment{}, ErrRefundExceedsPaid
	}
	nextPayStatus := "partially_refunded"
	if nextRefunded == out.AmountCents {
		nextPayStatus = "refunded"
	}

	var grossCents, paidCents int64
	if err := tx.QueryRow(ctx, `
SELECT gross_cents, paid_cents
FROM invoices
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, out.InvoiceID).Scan(&grossCents, &paidCents); err != nil {
		return OnlinePayment{}, err
	}
	nextPaid := paidCents - in.AmountCents
	if nextPaid < 0 {
		nextPaid = 0
	}
	nextInvStatus := "open"
	if nextPaid >= grossCents {
		nextInvStatus = "paid"
	} else if nextPaid > 0 {
		nextInvStatus = "partially_paid"
	}
	if err := bookInvoicePayment(ctx, tx, a, out.InvoiceID, nextPaid-paidCents, nil, "refund", nil, &out.ID); err != nil {
		return OnlinePayment{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET paid_cents = $3, status = $4 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, out.InvoiceID, nextPaid, nextInvStatus); err != nil {
		return OnlinePayment{}, err
	}

	err = tx.QueryRow(ctx, `
UPDATE online_payments
SET refunded_cents = $3, status = $4, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
		a.TenantID, out.ID, nextRefunded, nextPayStatus).
		Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
			&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
	if err != nil {
		return OnlinePayment{}, err
	}
	if err := database.Audit(ctx, tx, a, "payment.refunded", "online_payment", out.ID); err != nil {
		return OnlinePayment{}, err
	}
	return out, nil
}

func settleOnlinePayment(ctx context.Context, tx pgx.Tx, actor database.Actor, out *OnlinePayment, feeCents int64, clearingAccount string, paidAt *time.Time) error {
	// Strikt idempotent: bereits beglichene Zahlung kein zweites Mal auf die Rechnung anrechnen.
	if out.Status == "paid" || out.Status == "partially_refunded" || out.Status == "refunded" {
		return nil
	}
	fee := feeCents
	if fee < 0 {
		fee = 0
	}
	var (
		issuer     string
		grossCents int64
		paidCents  int64
		invStatus  string
	)
	if err := tx.QueryRow(ctx, `
SELECT issuer, gross_cents, paid_cents, status
FROM invoices
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, actor.TenantID, out.InvoiceID).Scan(&issuer, &grossCents, &paidCents, &invStatus); err != nil {
		return err
	}
	nextPaid := paidCents + out.AmountCents
	if nextPaid > grossCents {
		nextPaid = grossCents
	}
	nextInvStatus := "partially_paid"
	if nextPaid >= grossCents {
		nextInvStatus = "paid"
	}
	if invStatus == "cancelled" {
		nextInvStatus = invStatus
	}
	var paidOn *string
	if paidAt != nil {
		day := paidAt.In(berlin()).Format(time.DateOnly)
		paidOn = &day
	}
	if err := bookInvoicePayment(ctx, tx, actor, out.InvoiceID, nextPaid-paidCents, paidOn, "online", nil, &out.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE invoices SET paid_cents = $3, status = $4 WHERE tenant_id = $1 AND id = $2`,
		actor.TenantID, out.InvoiceID, nextPaid, nextInvStatus); err != nil {
		return err
	}
	// Bei sevDesk-Rechnungen übernimmt der Syncer die eigentliche Buchung auf das Verrechnungskonto
	// (PUT /Invoice/{id}/bookAmount) und setzt erst danach sevdesk_synced = true.
	if issuer == Provider && clearingAccount != "" {
		if _, err := tx.Exec(ctx, `UPDATE integrations SET next_run_at = now() WHERE tenant_id = $1 AND provider = $2 AND secret IS NOT NULL`,
			actor.TenantID, Provider); err != nil {
			return err
		}
	}
	err := tx.QueryRow(ctx, `
UPDATE online_payments
SET status = 'paid', fee_cents = $3, sevdesk_synced = false, paid_at = coalesce($4,now()), updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, invoice_id, customer_id, provider, external_id, status,
          amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`,
		actor.TenantID, out.ID, fee, paidAt).
		Scan(&out.ID, &out.InvoiceID, &out.CustomerID, &out.Provider, &out.ExternalID, &out.Status,
			&out.AmountCents, &out.FeeCents, &out.RefundedCents, &out.Currency, &out.CheckoutURL, &out.SevdeskSynced, &out.PaidAt, &out.CreatedAt)
	if err != nil {
		return err
	}
	return database.Audit(ctx, tx, actor, "payment.settled", "online_payment", out.ID)
}
