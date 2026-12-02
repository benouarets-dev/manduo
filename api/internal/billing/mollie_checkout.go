package billing

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrHostedPaymentPending = errors.New("a hosted payment is pending")

const onlinePaymentFields = `id, invoice_id, customer_id, provider, external_id, status,
amount_cents, fee_cents, refunded_cents, currency, checkout_url, sevdesk_synced, paid_at, created_at`

func scanOnlinePayment(row pgx.Row, p *OnlinePayment) error {
	return row.Scan(&p.ID, &p.InvoiceID, &p.CustomerID, &p.Provider, &p.ExternalID, &p.Status,
		&p.AmountCents, &p.FeeCents, &p.RefundedCents, &p.Currency, &p.CheckoutURL,
		&p.SevdeskSynced, &p.PaidAt, &p.CreatedAt)
}

type mollieCheckoutPayment struct {
	ID, Status string
	Amount     mollieAmount
	PaidAt     *time.Time
	Metadata   struct {
		Invoice string `json:"manduo_invoice"`
	}
	Links struct {
		Checkout struct{ Href string } `json:"checkout"`
	} `json:"_links"`
}

func checkoutGateway(transport http.RoundTripper) cardGateway {
	gateway := hostedCards
	if transport != nil {
		client := *gateway.client
		client.Transport = transport
		gateway.client = &client
	}
	return gateway
}

func mollieInvoiceAmount(currency string, amount int64) (mollieAmount, error) {
	// Manduo stores two decimal places. Refuse other currency formats here.
	if currency != "EUR" {
		return mollieAmount{}, customers.ValidationError{"currency": "Mollie-Rechnungszahlungen sind nur in EUR verfügbar."}
	}
	return mollieAmount{Currency: currency, Value: fmt.Sprintf("%d.%02d", amount/100, amount%100)}, nil
}

func mollieCheckoutReturnURL(ctx context.Context, tx pgx.Tx, a database.Actor, origin string) (string, error) {
	var slug string
	if err := tx.QueryRow(ctx, `SELECT slug FROM tenants WHERE id=$1`, a.TenantID).Scan(&slug); err != nil {
		return "", err
	}
	if origin == "" {
		host := os.Getenv("MANDUO_BASE_HOST")
		if host == "" {
			if root, err := url.Parse(os.Getenv("APP_ORIGIN")); err == nil {
				host = root.Hostname()
			}
		}
		if host == "" {
			host = "manduo.app"
		}
		origin = "https://" + slug + "." + host
	}
	u, err := portalPaymentOrigin(ctx, tx, a, origin, slug)
	if err != nil {
		return "", err
	}
	u.Path = "/billing/invoices"
	return u.String(), nil
}

func createMollieCheckout(ctx context.Context, tx pgx.Tx, a database.Actor, inv Invoice, amount int64, origin string, box *secrets.Box, transport http.RoundTripper) (OnlinePayment, error) {
	var out OnlinePayment
	expected, err := mollieInvoiceAmount(inv.Currency, amount)
	if err != nil {
		return out, err
	}
	p, err := loadCardProvider(ctx, tx, a, box, "mollie")
	if err != nil {
		return out, err
	}
	var revision *uuid.UUID
	// The invoice row is already locked by CreateCheckout. Reuse an existing
	// payment instead of creating multiple live checkout links.
	err = tx.QueryRow(ctx, `SELECT id, provider_revision FROM online_payments
WHERE tenant_id=$1 AND invoice_id=$2 AND status='pending'
ORDER BY created_at DESC,id DESC LIMIT 1`, a.TenantID, inv.ID).Scan(&out.ID, &revision)
	if err == nil {
		if revision == nil || *revision != p.revision {
			return out, ErrHostedPaymentPending
		}
		err := scanOnlinePayment(tx.QueryRow(ctx, `SELECT `+onlinePaymentFields+` FROM online_payments WHERE tenant_id=$1 AND id=$2`, a.TenantID, out.ID), &out)
		if err == nil && (out.Provider != "mollie" || out.AmountCents != amount) {
			return out, ErrHostedPaymentPending
		}
		return out, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}

	callback, err := mollieCheckoutReturnURL(ctx, tx, a, origin)
	if err != nil {
		return out, err
	}
	var previous string
	if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT id::text FROM online_payments
WHERE tenant_id=$1 AND invoice_id=$2 ORDER BY created_at DESC,id DESC LIMIT 1),'')`, a.TenantID, inv.ID).Scan(&previous); err != nil {
		return out, err
	}
	key := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "invoice-checkout/%s/%s/%s/%d", p.revision, inv.ID, previous, amount)))
	payload := map[string]any{
		"amount": expected, "description": "Rechnung " + inv.Number, "redirectUrl": callback,
		"metadata": map[string]string{"manduo_invoice": inv.ID.String()},
	}
	if strings.HasPrefix(p.account, "pfl_") && !strings.HasPrefix(p.key, "live_") && !strings.HasPrefix(p.key, "test_") {
		payload["profileId"] = p.account
	}
	var remote mollieCheckoutPayment
	if err := checkoutGateway(transport).request(ctx, p, http.MethodPost, "/payments", key, nil, payload, &remote); err != nil {
		return out, fmt.Errorf("%w: %v", ErrCardProvider, err)
	}
	if !strings.HasPrefix(remote.ID, "tr_") || !providerID.MatchString(remote.ID) ||
		remote.Amount != expected || remote.Metadata.Invoice != inv.ID.String() || !validHostedCardURL("mollie", remote.Links.Checkout.Href) {
		return out, ErrCardProvider
	}
	err = scanOnlinePayment(tx.QueryRow(ctx, `INSERT INTO online_payments
  (tenant_id, customer_id, invoice_id, provider, external_id, status, amount_cents, currency, checkout_url, provider_revision, next_provider_check_at)
VALUES ($1,$2,$3,'mollie',$4,'pending',$5,$6,$7,$8,now())
RETURNING `+onlinePaymentFields, a.TenantID, inv.CustomerID, inv.ID, remote.ID, amount, inv.Currency, remote.Links.Checkout.Href, p.revision), &out)
	if err != nil {
		return out, err
	}
	return out, database.Audit(ctx, tx, a, "payment.checkout_created", "online_payment", out.ID)
}

func (w CardCollectionWorker) pollMollieCheckouts(ctx context.Context, gateway cardGateway) error {
	type due struct{ Tenant, ID, Invoice uuid.UUID }
	var jobs []due
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker','on',true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT tenant_id,id,invoice_id FROM online_payments
WHERE provider='mollie' AND status='pending' AND provider_revision IS NOT NULL AND next_provider_check_at<=now()
ORDER BY next_provider_check_at LIMIT 10`)
		if err != nil {
			return err
		}
		jobs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[due])
		return err
	})
	if err != nil {
		return err
	}
	var batch error
	for _, job := range jobs {
		// Claim the row for this polling interval without holding a DB lock during the GET.
		var payment OnlinePayment
		var provider cardProvider
		var clearing string
		err := database.WithWorkerTenant(ctx, w.Pool, job.Tenant, func(tx pgx.Tx, a database.Actor) error {
			err := scanOnlinePayment(tx.QueryRow(ctx, `UPDATE online_payments SET next_provider_check_at=now()+interval '30 seconds'
WHERE tenant_id=$1 AND id=$2 AND status='pending' AND next_provider_check_at<=now() RETURNING `+onlinePaymentFields, job.Tenant, job.ID), &payment)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			var revision uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT o.provider_revision,p.clearing_account FROM online_payments o
JOIN payment_providers p ON p.tenant_id=o.tenant_id AND p.provider=o.provider AND p.active
WHERE o.tenant_id=$1 AND o.id=$2`, job.Tenant, job.ID).Scan(&revision, &clearing); err != nil {
				return err
			}
			provider, err = loadCardProvider(ctx, tx, a, w.Box, "mollie")
			if err == nil && provider.revision != revision {
				return ErrCardProvider
			}
			return err
		})
		if err != nil || payment.InvoiceID == uuid.Nil {
			batch = errors.Join(batch, err)
			continue
		}
		var remote mollieCheckoutPayment
		err = gateway.request(ctx, provider, http.MethodGet, "/payments/"+url.PathEscape(payment.ExternalID), "", nil, nil, &remote)
		if err != nil {
			batch = errors.Join(batch, err)
			continue
		}
		expected, err := mollieInvoiceAmount(payment.Currency, payment.AmountCents)
		if err != nil || remote.ID != payment.ExternalID || remote.Amount != expected || remote.Metadata.Invoice != job.Invoice.String() {
			batch = errors.Join(batch, ErrCardProvider)
			continue
		}
		err = database.WithWorkerTenant(ctx, w.Pool, job.Tenant, func(tx pgx.Tx, a database.Actor) error {
			switch remote.Status {
			case "paid":
				// Use the same lock order as checkout creation.
				var locked uuid.UUID
				if err := tx.QueryRow(ctx, `SELECT id FROM invoices WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, job.Tenant, job.Invoice).Scan(&locked); err != nil {
					return err
				}
				err := scanOnlinePayment(tx.QueryRow(ctx, `SELECT `+onlinePaymentFields+` FROM online_payments
WHERE tenant_id=$1 AND id=$2 AND status='pending' FOR UPDATE`, job.Tenant, job.ID), &payment)
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				if err != nil {
					return err
				}
				return settleOnlinePayment(ctx, tx, a, &payment, 0, clearing, remote.PaidAt)
			case "canceled", "expired", "failed":
				tag, err := tx.Exec(ctx, `UPDATE online_payments SET status='failed', updated_at=now()
WHERE tenant_id=$1 AND id=$2 AND status='pending'`, job.Tenant, job.ID)
				if err != nil || tag.RowsAffected() == 0 {
					return err
				}
				return database.Audit(ctx, tx, a, "payment.failed", "online_payment", job.ID)
			}
			return nil
		})
		batch = errors.Join(batch, err)
	}
	return batch
}
