package stalwart

import (
	"context"
	"errors"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type MailboxPackageInput struct {
	PackageID     uuid.UUID `json:"packageId"`
	StartsOn      string    `json:"startsOn"`
	EndsOn        *string   `json:"endsOn"`
	NextPaymentOn *string   `json:"nextPaymentOn"`
}

type MailboxPackage struct {
	MailboxPackageInput
	LicensedQuotaMB int64     `json:"licensedQuotaMb,omitempty"`
	Name            string    `json:"name"`
	SubscriptionID  uuid.UUID `json:"subscriptionId"`
	BillingCycle    string    `json:"billingCycle"`
	Status          string    `json:"status"`
}

// These aliases are shared by the read model and storage fulfillment.
const licensedMailboxQuotaSQL = `
CASE WHEN s.status='active' AND p.service='E-Mail' AND p.kind='mailbox' AND p.mailbox_count>0
  AND NOT EXISTS (SELECT 1 FROM mail_storage_orders purchase
    WHERE purchase.tenant_id=s.tenant_id AND purchase.subscription_id=s.id AND purchase.status='payment')
THEN p.quota_mb / NULLIF(p.mailbox_count, 0) + (
  SELECT COALESCE(sum(o.quota_mb), 0)::bigint FROM mail_storage_orders o
  WHERE o.tenant_id=x.tenant_id AND o.customer_id=x.customer_id AND o.mailbox_id=x.mailbox_id
    AND o.package_kind='storage_addon' AND o.status IN ('active','revoking')
) ELSE 0 END`

func attachMailboxPackages(ctx context.Context, tx pgx.Tx, a database.Actor, mailboxes []Mailbox) error {
	if len(mailboxes) == 0 {
		return nil
	}
	index := make(map[uuid.UUID]int, len(mailboxes))
	ids := make([]uuid.UUID, 0, len(mailboxes))
	for i, mb := range mailboxes {
		index[mb.ID] = i
		ids = append(ids, mb.ID)
	}
	rows, err := tx.Query(ctx, `
SELECT x.mailbox_id, p.id, p.name, p.billing_cycle, s.status, s.id,
       to_char(x.starts_on, 'YYYY-MM-DD'), to_char(x.ends_on, 'YYYY-MM-DD'),
       CASE WHEN billing.has_schedule THEN to_char(billing.due_on, 'YYYY-MM-DD')
            ELSE to_char(x.next_payment_on, 'YYYY-MM-DD') END, `+licensedMailboxQuotaSQL+`
FROM stalwart_mailbox_packages x
JOIN customer_stalwart_subscriptions s ON s.tenant_id = x.tenant_id AND s.id = x.subscription_id
JOIN stalwart_packages p ON p.tenant_id = s.tenant_id AND p.id = s.package_id
LEFT JOIN LATERAL (
  SELECT true AS has_schedule, due_on FROM subscription_next_payment(s.id)
) billing ON true
WHERE x.tenant_id = $1 AND x.mailbox_id = ANY($2)`, a.TenantID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var p MailboxPackage
		if err := rows.Scan(&id, &p.PackageID, &p.Name, &p.BillingCycle, &p.Status, &p.SubscriptionID, &p.StartsOn, &p.EndsOn, &p.NextPaymentOn, &p.LicensedQuotaMB); err != nil {
			return err
		}
		mailboxes[index[id]].Package = &p
	}
	return rows.Err()
}

func SetMailboxPackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in MailboxPackageInput) (MailboxPackage, error) {
	v := customers.ValidationError{}
	validDate := func(field, date string) {
		if parsed, err := time.Parse(time.DateOnly, date); err != nil || parsed.Year() < 1 {
			v[field] = "Bitte gib ein gültiges Datum an."
		}
	}
	validDate("startsOn", in.StartsOn)
	for field, date := range map[string]*string{"endsOn": in.EndsOn, "nextPaymentOn": in.NextPaymentOn} {
		if date == nil {
			continue
		}
		validDate(field, *date)
		if v[field] == "" && v["startsOn"] == "" && *date < in.StartsOn {
			v[field] = "Das Datum darf nicht vor dem Vertragsbeginn liegen."
		}
	}
	if len(v) != 0 {
		return MailboxPackage{}, v
	}
	var customer *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT customer_id FROM customer_stalwart_mailboxes WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id).Scan(&customer)
	if errors.Is(err, pgx.ErrNoRows) {
		return MailboxPackage{}, customers.ErrNotFound
	}
	if err != nil {
		return MailboxPackage{}, err
	}
	if customer == nil {
		return MailboxPackage{}, customers.ValidationError{"customerId": "Ordne das Postfach zuerst einem Kunden zu."}
	}
	p := MailboxPackage{MailboxPackageInput: in, Status: "active"}
	err = tx.QueryRow(ctx, `
SELECT name, billing_cycle
FROM stalwart_packages
WHERE tenant_id = $1 AND id = $2 AND kind = 'mailbox' AND service = 'E-Mail' AND mailbox_count > 0
FOR UPDATE`, a.TenantID, in.PackageID).Scan(&p.Name, &p.BillingCycle)
	if errors.Is(err, pgx.ErrNoRows) {
		return MailboxPackage{}, customers.ValidationError{"packageId": "Wähle ein Postfachpaket dieses Mandanten."}
	}
	if err != nil {
		return MailboxPackage{}, err
	}
	var subscription uuid.UUID
	err = tx.QueryRow(ctx, `
SELECT s.id, s.status
FROM customer_stalwart_subscriptions s
JOIN stalwart_packages p ON p.tenant_id = s.tenant_id AND p.id = s.package_id
LEFT JOIN stalwart_mailbox_packages current_package
  ON current_package.tenant_id = s.tenant_id AND current_package.subscription_id = s.id AND current_package.mailbox_id = $4
WHERE s.tenant_id = $1 AND s.customer_id = $2 AND s.package_id = $3
  AND (s.status = 'active' AND (current_package.mailbox_id IS NOT NULL OR
       (SELECT count(*) FROM stalwart_mailbox_packages x
        WHERE x.tenant_id = s.tenant_id AND x.subscription_id = s.id) < p.mailbox_count::bigint * s.quantity))
ORDER BY (current_package.mailbox_id IS NOT NULL) DESC, s.created_at, s.id
LIMIT 1 FOR UPDATE OF s`, a.TenantID, customer, in.PackageID, id).Scan(&subscription, &p.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO customer_stalwart_subscriptions (tenant_id, customer_id, package_id)
VALUES ($1, $2, $3) RETURNING id`, a.TenantID, customer, in.PackageID).Scan(&subscription)
		if err == nil {
			err = createSubscriptionBilling(ctx, tx, a, *customer, subscription, in.PackageID, 1, in.StartsOn, in.EndsOn)
		}
	}
	if err != nil {
		return MailboxPackage{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO stalwart_mailbox_packages (tenant_id, customer_id, mailbox_id, subscription_id, starts_on, ends_on, next_payment_on)
VALUES ($1, $2, $3, $4, $5::text::date, $6::text::date, $7::text::date)
ON CONFLICT (tenant_id, mailbox_id) DO UPDATE
SET subscription_id = EXCLUDED.subscription_id, starts_on = EXCLUDED.starts_on,
    ends_on = EXCLUDED.ends_on, next_payment_on = EXCLUDED.next_payment_on`,
		a.TenantID, customer, id, subscription, in.StartsOn, in.EndsOn, in.NextPaymentOn); err != nil {
		return MailboxPackage{}, err
	}
	p.SubscriptionID = subscription
	p.NextPaymentOn, err = mailboxNextPayment(ctx, tx, subscription, in.NextPaymentOn)
	if err != nil {
		return MailboxPackage{}, err
	}
	return p, database.Audit(ctx, tx, a, "stalwart.mailbox_package_saved", "stalwart_mailbox", id)
}

func DeleteMailboxPackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM stalwart_mailbox_packages WHERE tenant_id = $1 AND mailbox_id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "stalwart.mailbox_package_removed", "stalwart_mailbox", id)
}

func mailboxAssignmentError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "stalwart_mailbox_package_customer_fk" {
		return customers.ValidationError{"customerId": "Löse zuerst die Paketzuordnung des Postfachs."}
	}
	return err
}
