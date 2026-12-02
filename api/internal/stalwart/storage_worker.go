package stalwart

import (
	"context"
	"errors"
	"math"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type storageWork struct{ tenant, order uuid.UUID }

func (w SyncWorker) provisionStorage(ctx context.Context) {
	var work []storageWork
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker','on',true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT o.tenant_id,o.id
FROM mail_storage_orders o
JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
LEFT JOIN invoices i ON i.tenant_id=o.tenant_id AND i.id=o.invoice_id
WHERE o.status IN ('assigned','applying','revoking')
   OR (o.status='payment' AND (i.status='paid' OR i.gross_cents=0 OR s.status='cancelled'))
   OR (o.status IN ('active','available') AND s.status='cancelled')
ORDER BY o.created_at,o.id LIMIT 50`)
		if err != nil {
			return err
		}
		work, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (x storageWork, err error) {
			err = row.Scan(&x.tenant, &x.order)
			return
		})
		return err
	})
	if err != nil {
		if w.Log != nil {
			w.Log.Warn("mail storage order scan failed", "error", err)
		}
		return
	}

	for _, task := range work {
		if ctx.Err() != nil {
			return
		}
		err := database.WithWorkerTenant(ctx, w.Pool, task.tenant, func(tx pgx.Tx, a database.Actor) error {
			return planStorage(ctx, tx, a, task.order)
		})
		if err == nil {
			err = database.WithWorkerTenant(ctx, w.Pool, task.tenant, func(tx pgx.Tx, a database.Actor) error {
				return w.applyStorage(ctx, tx, a, task.order)
			})
		}
		if err != nil && w.Log != nil {
			w.Log.Warn("mail storage order pending", "order", task.order, "error", err)
		}
	}
}

func lockStorageMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Mailbox, error) {
	var m Mailbox
	err := tx.QueryRow(ctx, `
SELECT m.id,m.email,m.principal_name,m.quota_mb,m.status
FROM mail_storage_orders o JOIN customer_stalwart_mailboxes m
  ON m.tenant_id=o.tenant_id AND m.id=o.mailbox_id AND m.customer_id=o.customer_id AND m.email=o.mailbox_email
WHERE o.tenant_id=$1 AND o.id=$2
FOR UPDATE OF m`, a.TenantID, id).Scan(&m.ID, &m.Email, &m.PrincipalName, &m.QuotaMB, &m.Status)
	return m, err
}

func mailboxStorageTarget(ctx context.Context, tx pgx.Tx, a database.Actor, m Mailbox, amount int64) (int64, error) {
	base := m.QuotaMB
	if base <= 0 {
		// Imported mailboxes can have a valid assignment before Stalwart reports a limit.
		err := tx.QueryRow(ctx, `
SELECT `+licensedMailboxQuotaSQL+`
FROM stalwart_mailbox_packages x
JOIN customer_stalwart_subscriptions s ON s.tenant_id=x.tenant_id AND s.id=x.subscription_id
JOIN stalwart_packages p ON p.tenant_id=s.tenant_id AND p.id=s.package_id
WHERE x.tenant_id=$1 AND x.mailbox_id=$2`, a.TenantID, m.ID).Scan(&base)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	if base <= 0 {
		return 0, customers.ValidationError{"mailboxId": "Das Postfach braucht ein Speicherlimit oder eine aktive Postfachlizenz mit Kontingent."}
	}
	if amount <= 0 || base > math.MaxInt64/(1024*1024)-amount {
		return 0, customers.ValidationError{"mailboxId": "Das abgeleitete Speicherlimit ist ungültig."}
	}
	return base + amount, nil
}

func planStorage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
UPDATE mail_storage_orders o
SET status = CASE WHEN s.status='cancelled' THEN 'ended'
                  WHEN o.package_kind='mailbox' THEN 'active' ELSE 'available' END
FROM customer_stalwart_subscriptions s, invoices i
WHERE o.tenant_id=$1 AND o.id=$2 AND o.mailbox_id IS NULL
  AND s.tenant_id=o.tenant_id AND s.id=o.subscription_id
  AND i.tenant_id=o.tenant_id AND i.id=o.invoice_id
  AND ((s.status='cancelled' AND o.status IN ('payment','available','active'))
       OR (s.status='active' AND o.status='payment' AND (i.status='paid' OR i.gross_cents=0)))`, a.TenantID, id)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	m, err := lockStorageMailbox(ctx, tx, a, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var status, subscriptionStatus string
	var amount int64
	var paid bool
	err = tx.QueryRow(ctx, `
SELECT o.status,s.status,o.quota_mb,(i.status='paid' OR i.gross_cents=0)
FROM mail_storage_orders o
JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
JOIN invoices i ON i.tenant_id=o.tenant_id AND i.id=o.invoice_id
WHERE o.tenant_id=$1 AND o.id=$2 FOR UPDATE OF o`, a.TenantID, id).Scan(&status, &subscriptionStatus, &amount, &paid)
	if err != nil {
		return err
	}
	if (status == "payment" || status == "assigned") && subscriptionStatus == "cancelled" {
		_, err = tx.Exec(ctx, `UPDATE mail_storage_orders SET status='ended' WHERE id=$1`, id)
		return err
	}
	var next string
	target := m.QuotaMB
	switch {
	case (status == "payment" || status == "assigned") && paid && subscriptionStatus == "active":
		if m.Status != "active" {
			return ErrMailboxService
		}
		target, err = mailboxStorageTarget(ctx, tx, a, m, amount)
		if err != nil {
			return err
		}
		next = "applying"
	case status == "active" && subscriptionStatus == "cancelled":
		next, target = "revoking", max(1, target-amount)
	default:
		return nil
	}
	// A committed target makes an upstream write safe to replay after a lost response.
	_, err = tx.Exec(ctx, `UPDATE mail_storage_orders SET status=$2,target_mb=$3
WHERE id=$1 AND NOT EXISTS (SELECT 1 FROM mail_storage_orders
 WHERE tenant_id=$4 AND mailbox_id=$5 AND status IN ('applying','revoking') AND id<>$1)`, id, next, target, a.TenantID, m.ID)
	return err
}

func (w SyncWorker) applyStorage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var applicable bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mail_storage_orders
WHERE tenant_id=$1 AND id=$2 AND status IN ('applying','revoking'))`, a.TenantID, id).Scan(&applicable); err != nil || !applicable {
		return err
	}
	m, err := lockStorageMailbox(ctx, tx, a, id)
	if err != nil {
		return err
	}
	var state string
	var target int64
	err = tx.QueryRow(ctx, `SELECT status,target_mb FROM mail_storage_orders
WHERE tenant_id=$1 AND id=$2 AND status IN ('applying','revoking') FOR UPDATE`, a.TenantID, id).Scan(&state, &target)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cli, err := loadClient(ctx, tx, a, w.Box)
	if err != nil || cli == nil {
		return ErrMailboxService
	}
	account, err := cli.mailboxAccount(ctx, m, "usedDiskQuota")
	if err != nil {
		return err
	}
	if state == "applying" && account.usedBytes() > target*1024*1024 {
		return ErrMailboxService
	}
	if account.quotaBytes() != target*1024*1024 {
		if err := cli.updateJMAP(ctx, "x:Account/set", account.ID, map[string]any{"quotas/maxDiskQuota": target * 1024 * 1024}); err != nil {
			return ErrMailboxService
		}
	}
	next := "active"
	if state == "revoking" {
		next = "ended"
	}
	if _, err := tx.Exec(ctx, `UPDATE customer_stalwart_mailboxes SET quota_mb=$3,last_synced_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, a.TenantID, m.ID, target); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE mail_storage_orders SET status=$2,target_mb=NULL WHERE id=$1`, id, next); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "stalwart.storage_"+next, "mail_storage_order", id)
}
