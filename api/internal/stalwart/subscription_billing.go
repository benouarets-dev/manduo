package stalwart

import (
	"context"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func createSubscriptionBilling(ctx context.Context, tx pgx.Tx, a database.Actor, customer, subscription, packageID uuid.UUID, quantity int, start string, end *string) error {
	var pkg Package
	var unit string
	var tax int64
	err := tx.QueryRow(ctx, `
SELECT p.name, p.description, p.billing_cycle, p.article_id, ar.price_cents,
       COALESCE(ar.unit, ''), COALESCE(ar.tax_rate, 0)
FROM stalwart_packages p
LEFT JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE p.tenant_id = $1 AND p.id = $2`, a.TenantID, packageID).
		Scan(&pkg.Name, &pkg.Description, &pkg.BillingCycle, &pkg.ArticleID, &pkg.ArticlePrice, &unit, &tax)
	if err != nil {
		return err
	}
	if pkg.ArticlePrice == nil || *pkg.ArticlePrice == 0 || pkg.BillingCycle == "one_time" {
		return nil
	}
	managed, err := database.Managed(ctx, tx, a)
	if err != nil || managed {
		return err
	}
	if start == "" {
		if err := tx.QueryRow(ctx, `
SELECT to_char(created_at AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD')
FROM customer_stalwart_subscriptions WHERE tenant_id = $1 AND id = $2`, a.TenantID, subscription).Scan(&start); err != nil {
			return err
		}
	}
	_, err = billing.CreateRecurringInvoice(ctx, tx, a, billing.RecurringInvoiceInput{
		CustomerID: customer, SubscriptionID: &subscription, Title: pkg.Name,
		Interval: pkg.BillingCycle, NextRunDate: start, EndDate: end,
		Items: []billing.NativeInvoiceItemInput{{
			ArticleID: pkg.ArticleID, Name: pkg.Name, Text: pkg.Description, Unit: unit,
			QuantityMilli: int64(quantity) * 1000, PriceCents: *pkg.ArticlePrice, TaxRate: tax,
		}},
	})
	return err
}

func mailboxNextPayment(ctx context.Context, tx pgx.Tx, subscription uuid.UUID, manual *string) (*string, error) {
	var next *string
	err := tx.QueryRow(ctx, `
WITH schedule AS (SELECT due_on FROM subscription_next_payment($1))
SELECT CASE WHEN EXISTS (SELECT 1 FROM schedule)
            THEN (SELECT to_char(due_on, 'YYYY-MM-DD') FROM schedule)
            ELSE $2 END`, subscription, manual).Scan(&next)
	return next, err
}
