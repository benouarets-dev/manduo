package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

var ErrInvoiceCardChargePending = errors.New("automatic card charge has not been resolved")

func queueRecurringCardCharge(ctx context.Context, tx pgx.Tx, a database.Actor, inv Invoice) error {
	if !inv.SubscriptionInvoice || inv.GrossCents <= 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
INSERT INTO subscription_card_charges (tenant_id,customer_id,invoice_id,card_id,currency,next_check_at)
SELECT i.tenant_id,i.customer_id,i.id,c.id,i.currency,
       coalesce(i.due_date,i.invoice_date)::timestamp AT TIME ZONE 'Europe/Berlin'
FROM invoices i
JOIN customer_payment_cards c ON c.tenant_id=i.tenant_id AND c.customer_id=i.customer_id AND c.status='active'
JOIN payment_providers p ON p.tenant_id=c.tenant_id AND p.provider=c.provider AND p.revision=c.provider_revision AND p.active
WHERE i.tenant_id=$1 AND i.id=$2 AND i.currency='EUR'`, a.TenantID, inv.ID)
	return err
}

func lockManualInvoicePayment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	if err := lockCardInvoicePayment(ctx, tx, a, id); err != nil {
		return err
	}
	var hostedPending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM online_payments
WHERE tenant_id=$1 AND invoice_id=$2 AND status='pending' AND provider_revision IS NOT NULL)`, a.TenantID, id).Scan(&hostedPending); err != nil {
		return err
	}
	if hostedPending {
		return ErrHostedPaymentPending
	}
	return nil
}

func lockCardInvoicePayment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var key uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM invoices WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	var unresolved bool
	err = tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM subscription_card_charges WHERE tenant_id=$1 AND invoice_id=$2
AND (state IN ('submitting','pending','review') OR (state='queued' AND checkout_started_at IS NOT NULL AND next_check_at<=now())))`, a.TenantID, id).Scan(&unresolved)
	if err == nil && unresolved {
		return ErrInvoiceCardChargePending
	}
	return err
}

type cardChargeTask struct {
	invoiceID                                      uuid.UUID
	provider                                       cardProvider
	customer, method, currency, number, externalID string
	amount                                         int64
	attempt                                        int
	checkoutStartedAt                              *time.Time
}

type CardCollectionWorker struct {
	Pool      *pgxpool.Pool
	Box       *secrets.Box
	Log       *slog.Logger
	Transport http.RoundTripper
}

func (w CardCollectionWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := w.Tick(ctx); err != nil && ctx.Err() == nil && w.Log != nil {
			w.Log.Warn("recurring card collection", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w CardCollectionWorker) Tick(ctx context.Context) error {
	gateway := checkoutGateway(w.Transport)
	type dueCharge struct{ Tenant, Invoice uuid.UUID }
	var due []dueCharge
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT tenant_id, invoice_id FROM subscription_card_charges
WHERE (state IN ('queued','submitting','pending') OR (state='failed' AND checkout_started_at IS NOT NULL AND attempt < 3))
AND next_check_at <= now()
ORDER BY next_check_at, invoice_id LIMIT 25`)
		if err != nil {
			return err
		}
		due, err = pgx.CollectRows(rows, pgx.RowToStructByPos[dueCharge])
		return err
	})
	if err != nil {
		return err
	}
	var batchErr error
	for _, job := range due {
		if err := w.collect(ctx, gateway, job.Tenant, job.Invoice); err != nil {
			batchErr = errors.Join(batchErr, err)
		}
	}
	return errors.Join(batchErr, w.pollMollieCheckouts(ctx, gateway))
}

func (w CardCollectionWorker) collect(ctx context.Context, gateway cardGateway, tenant, invoice uuid.UUID) error {
	var task *cardChargeTask
	err := database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		var err error
		task, err = w.prepare(ctx, tx, a, invoice)
		return err
	})
	if err != nil || task == nil {
		return err
	}
	result, err := gateway.charge(ctx, *task)
	if err != nil {
		// The persisted lease and idempotency key survive ambiguous network failures.
		// A submitted payment with no known ID is never retried beyond the provider's key window.
		return err
	}
	return database.WithWorkerTenant(ctx, w.Pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		return finishCardCharge(ctx, tx, a, invoice, *task, result)
	})
}

func (w CardCollectionWorker) prepare(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID) (*cardChargeTask, error) {
	var customerID uuid.UUID
	var number, invoiceStatus string
	var remaining int64
	err := tx.QueryRow(ctx, `
SELECT customer_id, number, status, gross_cents-paid_cents FROM invoices
WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, invoice).Scan(&customerID, &number, &invoiceStatus, &remaining)
	if err != nil {
		return nil, err
	}
	var cardID uuid.UUID
	var state, currency, externalID string
	var amount *int64
	var started, checkoutStartedAt *time.Time
	var attempt int
	err = tx.QueryRow(ctx, `
SELECT card_id, state, currency, external_id, amount_cents, started_at, checkout_started_at, attempt FROM subscription_card_charges
WHERE tenant_id=$1 AND invoice_id=$2
AND (state IN ('queued','submitting','pending') OR (state='failed' AND checkout_started_at IS NOT NULL AND attempt < 3))
AND next_check_at <= now() FOR UPDATE`, a.TenantID, invoice).
		Scan(&cardID, &state, &currency, &externalID, &amount, &started, &checkoutStartedAt, &attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stop := func(next string) (*cardChargeTask, error) {
		_, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET state=$3
WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, next)
		return nil, err
	}
	newAttempt := state == "queued" || state == "failed"
	if newAttempt {
		if remaining <= 0 || (invoiceStatus != "open" && invoiceStatus != "partially_paid") {
			return stop("skipped")
		}
		if checkoutStartedAt != nil {
			var active bool
			// Der Marktplatz-Kauf wartet noch auf Zahlung: Mail-Paket oder Druckguthaben.
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
  SELECT 1 FROM mail_storage_orders o JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
  WHERE o.tenant_id=$1 AND o.invoice_id=$2 AND o.status='payment' AND s.status='active'
) OR EXISTS (
  SELECT 1 FROM print_credit_orders o WHERE o.tenant_id=$1 AND o.invoice_id=$2 AND o.status='payment'
)`, a.TenantID, invoice).Scan(&active); err != nil {
				return nil, err
			}
			if !active {
				return stop("skipped")
			}
		}
		var manualPending bool
		err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM online_payments WHERE tenant_id=$1 AND invoice_id=$2 AND status='pending')`,
			a.TenantID, invoice).Scan(&manualPending)
		if err != nil {
			return nil, err
		}
		if manualPending {
			if checkoutStartedAt != nil {
				_, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET next_check_at=now()+interval '5 minutes' WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice)
				return nil, err
			}
			return stop("skipped")
		}
	} else if state == "submitting" && (started == nil || time.Since(*started) > 30*time.Minute) {
		return stop("review")
	}
	var provider, providerCustomer, method string
	var revision uuid.UUID
	err = tx.QueryRow(ctx, `
SELECT c.id, c.provider, c.provider_revision, c.provider_customer, c.provider_method
FROM customer_payment_cards c
JOIN payment_providers p ON p.tenant_id=c.tenant_id AND p.provider=c.provider AND p.revision=c.provider_revision AND p.active
WHERE c.tenant_id=$1 AND c.customer_id=$2
AND (($4='failed' AND c.status='active') OR ($4<>'failed' AND c.id=$3 AND ($4<>'queued' OR c.status='active')))
FOR SHARE OF c,p`, a.TenantID, customerID, cardID, state).
		Scan(&cardID, &provider, &revision, &providerCustomer, &method)
	if errors.Is(err, pgx.ErrNoRows) {
		if newAttempt && checkoutStartedAt != nil {
			if state == "failed" {
				attempt++
			}
			return nil, failCheckoutCard(ctx, tx, a, invoice, attempt, *checkoutStartedAt)
		}
		if newAttempt {
			return stop("skipped")
		}
		return stop("review")
	}
	if err != nil {
		return nil, err
	}
	p, err := loadCardProvider(ctx, tx, a, w.Box, provider)
	if err != nil {
		return nil, err
	}
	if p.revision != revision {
		return stop("review")
	}
	if newAttempt {
		amount = &remaining
		externalID = ""
		if state == "failed" {
			attempt++
		}
	}
	if amount == nil || *amount <= 0 {
		return stop("review")
	}
	_, err = tx.Exec(ctx, `
UPDATE subscription_card_charges SET card_id=$3, amount_cents=$4, attempt=$5, external_id=$6,
  state=CASE WHEN $7 THEN 'submitting' ELSE state END,
  started_at=CASE WHEN $7 THEN now() ELSE started_at END, next_check_at=now()+interval '2 minutes'
WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, cardID, *amount, attempt, externalID, newAttempt)
	if err != nil {
		return nil, err
	}
	return &cardChargeTask{invoiceID: invoice, provider: p, customer: providerCustomer, method: method,
		currency: currency, number: number, externalID: externalID, amount: *amount, attempt: attempt, checkoutStartedAt: checkoutStartedAt}, nil
}

func finishCardCharge(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID, task cardChargeTask, result cardChargeResult) error {
	var customerID uuid.UUID
	var paid, gross int64
	var status string
	err := tx.QueryRow(ctx, `
SELECT customer_id, paid_cents, gross_cents, status FROM invoices
WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, invoice).
		Scan(&customerID, &paid, &gross, &status)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
UPDATE subscription_card_charges SET state=$3, external_id=coalesce(nullif($4,''),external_id),
  next_check_at=now()+interval '5 minutes'
WHERE tenant_id=$1 AND invoice_id=$2 AND attempt=$5 AND state IN ('submitting','pending')`,
		a.TenantID, invoice, result.state, result.id, task.attempt)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if result.state == "failed" && task.checkoutStartedAt != nil {
		return failCheckoutCard(ctx, tx, a, invoice, task.attempt, *task.checkoutStartedAt)
	}
	if result.state != "paid" {
		return nil
	}
	var paymentID uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO online_payments (tenant_id,customer_id,invoice_id,provider,external_id,status,amount_cents,currency,paid_at)
VALUES($1,$2,$3,$4,$5,'paid',$6,$7,now())
ON CONFLICT (tenant_id,provider,external_id) DO NOTHING RETURNING id`,
		a.TenantID, customerID, invoice, task.provider.name, result.id, task.amount, task.currency).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "cancelled" {
		next := min(gross, paid+task.amount)
		nextStatus := "partially_paid"
		if next >= gross {
			nextStatus = "paid"
		}
		if err := bookInvoicePayment(ctx, tx, a, invoice, next-paid, nil, "card", nil, &paymentID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE invoices SET paid_cents=$3,status=$4 WHERE tenant_id=$1 AND id=$2`,
			a.TenantID, invoice, next, nextStatus); err != nil {
			return err
		}
	}
	return database.Audit(ctx, tx, a, "payment.card_collected", "online_payment", paymentID)
}

// failCheckoutCard schedules a new attempt only after a definitive failure.
func failCheckoutCard(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID, attempt int, booked time.Time) error {
	if err := database.Audit(ctx, tx, a, "payment.checkout_card_failed", "invoice", invoice); err != nil {
		return err
	}
	delays := [...]time.Duration{4 * time.Hour, 12 * time.Hour, 24 * time.Hour}
	if attempt < len(delays) {
		_, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET state='failed', attempt=$3, next_check_at=$4
WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, attempt, booked.Add(delays[attempt]))
		return err
	}

	var safeToCancel bool
	err := tx.QueryRow(ctx, `SELECT i.status='open' AND i.paid_cents=0 AND NOT EXISTS (
  SELECT 1 FROM online_payments p WHERE p.tenant_id=i.tenant_id AND p.invoice_id=i.id AND p.status='pending'
) FROM invoices i WHERE i.tenant_id=$1 AND i.id=$2`, a.TenantID, invoice).Scan(&safeToCancel)
	if err != nil {
		return err
	}
	if !safeToCancel {
		_, err = tx.Exec(ctx, `UPDATE subscription_card_charges SET state='review', attempt=$3 WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, attempt)
		return err
	}

	// Druckguthaben: Kauf stornieren, Rechnung stornieren; gutgeschrieben wurde noch nichts.
	var creditOrder uuid.UUID
	err = tx.QueryRow(ctx, `UPDATE print_credit_orders SET status='cancelled'
WHERE tenant_id=$1 AND invoice_id=$2 AND status='payment' RETURNING id`, a.TenantID, invoice).Scan(&creditOrder)
	if err == nil {
		if _, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET state='failed', attempt=$3 WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, attempt); err != nil {
			return err
		}
		_, err = CancelInvoice(ctx, tx, a, invoice)
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	var subscription, order uuid.UUID
	err = tx.QueryRow(ctx, `UPDATE mail_storage_orders SET status='ended'
WHERE tenant_id=$1 AND invoice_id=$2 AND status='payment' RETURNING id, subscription_id`, a.TenantID, invoice).Scan(&order, &subscription)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `UPDATE subscription_card_charges SET state='review', attempt=$3 WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, attempt)
		return err
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE subscription_card_charges SET state='failed', attempt=$3 WHERE tenant_id=$1 AND invoice_id=$2`, a.TenantID, invoice, attempt)
	if err != nil {
		return err
	}
	if _, err := CancelInvoice(ctx, tx, a, invoice); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE customer_stalwart_subscriptions SET status='cancelled', cancelled_at=coalesce(cancelled_at,now()) WHERE tenant_id=$1 AND id=$2`, a.TenantID, subscription); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE recurring_invoices SET active=false, updated_at=now() WHERE tenant_id=$1 AND subscription_id=$2`, a.TenantID, subscription); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "stalwart.checkout_cancelled_for_payment_failure", "mail_storage_order", order)
}

// RetryPortalCardCharge reuses the open invoice with the customer's current
// authorized card. An unresolved provider response must be reconciled first.
func RetryPortalCardCharge(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID) error {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return database.ErrNoAccess
	}
	if _, err := GetInvoice(ctx, tx, a, invoice); err != nil {
		return err
	}
	staff := a
	staff.CustomerID = uuid.Nil
	if err := database.Enter(ctx, tx, staff); err != nil {
		return err
	}
	if err := lockManualInvoicePayment(ctx, tx, staff, invoice); err != nil {
		return err
	}
	var cardID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT c.id FROM customer_payment_cards c
JOIN payment_providers p ON p.tenant_id=c.tenant_id AND p.provider=c.provider AND p.revision=c.provider_revision AND p.active
WHERE c.tenant_id=$1 AND c.customer_id=$2 AND c.status='active' FOR SHARE OF c,p`, a.TenantID, a.CustomerID).Scan(&cardID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPaymentProviderMissing
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE subscription_card_charges c SET card_id=$4, state='queued', attempt=c.attempt+1,
  started_at=NULL, amount_cents=NULL, external_id='', next_check_at=now()
FROM invoices i
WHERE c.tenant_id=$1 AND c.customer_id=$2 AND c.invoice_id=$3
  AND c.state IN ('failed','skipped') AND (c.checkout_started_at IS NULL OR c.attempt<3)
  AND (c.checkout_started_at IS NULL OR EXISTS (
    SELECT 1 FROM mail_storage_orders o JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
    WHERE o.tenant_id=c.tenant_id AND o.invoice_id=c.invoice_id AND o.status='payment' AND s.status='active'
  ) OR EXISTS (
    SELECT 1 FROM print_credit_orders o WHERE o.tenant_id=c.tenant_id AND o.invoice_id=c.invoice_id AND o.status='payment'
  ))
  AND i.tenant_id=c.tenant_id AND i.id=c.invoice_id AND i.customer_id=c.customer_id
  AND i.status IN ('open','partially_paid') AND i.gross_cents>i.paid_cents
  AND NOT EXISTS (SELECT 1 FROM online_payments p WHERE p.tenant_id=i.tenant_id AND p.invoice_id=i.id AND p.status='pending')`,
		a.TenantID, a.CustomerID, invoice, cardID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidInvoiceState
	}
	if err := database.Audit(ctx, tx, a, "payment.card_retry_requested", "invoice", invoice); err != nil {
		return err
	}
	return database.Enter(ctx, tx, a)
}
