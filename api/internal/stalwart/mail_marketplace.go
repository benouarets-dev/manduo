package stalwart

import (
	"context"
	"errors"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const MaxMarketplaceCartItems = 20

func validateMarketplaceCart(size int) error {
	if size < 1 || size > MaxMarketplaceCartItems {
		return customers.ValidationError{"cart": "Der Warenkorb muss 1 bis 20 Pakete enthalten."}
	}
	return nil
}

func PreviewMarketplaceCart(ctx context.Context, tx pgx.Tx, a database.Actor, packages []uuid.UUID) ([]StorageQuote, error) {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return nil, database.ErrNoAccess
	}
	if err := validateMarketplaceCart(len(packages)); err != nil {
		return nil, err
	}
	quotes := make([]StorageQuote, 0, len(packages))
	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var earlier billing.SubscriptionChargeProjection
		for _, pack := range packages {
			quote, _, err := quoteStorageProjected(ctx, tx, staff, a.CustomerID, pack, true, &earlier)
			if err != nil {
				return err
			}
			quotes = append(quotes, quote)
		}
		return nil
	})
	return quotes, err
}

// PurchaseMarketplaceCart runs within the portal transaction. Any failed item rolls back the whole cart.
func PurchaseMarketplaceCart(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, quotes []StorageQuote) ([]StorageOrder, error) {
	if err := validateMarketplaceCart(len(quotes)); err != nil {
		return nil, err
	}
	orders := make([]StorageOrder, 0, len(quotes))
	for _, quote := range quotes {
		order, err := PurchaseMailMarketplace(ctx, tx, a, box, quote)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, nil
}

func ListMailMarketplace(ctx context.Context, tx pgx.Tx, a database.Actor) (StoragePortal, error) {
	out := StoragePortal{CanApprove: true, Offers: []StorageOffer{}, Orders: []StorageOrder{}, Availability: "no_offers"}
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return out, database.ErrNoAccess
	}
	rows, err := tx.Query(ctx, storageSelect+" AND (o.package_kind='mailbox' OR o.marketplace) ORDER BY o.created_at DESC,o.id DESC", a.TenantID, a.CustomerID)
	if err != nil {
		return out, err
	}
	out.Orders, err = pgx.CollectRows(rows, scanStorage)
	if err != nil {
		return out, err
	}
	if out.Orders == nil {
		out.Orders = []StorageOrder{}
	}
	err = listPortalMailCatalog(ctx, tx, a, &out, true)
	return out, err
}

func PreviewMailMarketplace(ctx context.Context, tx pgx.Tx, a database.Actor, pack uuid.UUID) (StorageQuote, error) {
	var quote StorageQuote
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return quote, database.ErrNoAccess
	}
	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var err error
		quote, _, err = quoteStorage(ctx, tx, staff, a.CustomerID, pack, true)
		return err
	})
	return quote, err
}

func PurchaseMailMarketplace(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, quote StorageQuote) (StorageOrder, error) {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return StorageOrder{}, database.ErrNoAccess
	}
	var id uuid.UUID
	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		return tx.QueryRow(ctx, `
INSERT INTO mail_storage_orders (tenant_id,customer_id,mailbox_email,requested_by,package_id,package_kind,marketplace)
SELECT $1,$2,'',$3,p.id,p.kind,true `+storageCatalog+` AND p.id=$4
RETURNING id`, staff.TenantID, a.CustomerID, a.UserID, quote.ID).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return StorageOrder{}, ErrStorageCheckoutChanged
	}
	if err != nil {
		return StorageOrder{}, err
	}
	return ConfirmStorage(ctx, tx, a, box, id, quote)
}

func AssignMailMarketplace(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id, mailboxID uuid.UUID) (StorageOrder, error) {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return StorageOrder{}, database.ErrNoAccess
	}
	var mailboxLicense *uuid.UUID
	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		// Serialize existing mailbox assignment against new mailbox creation and subscription changes.
		var customer uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, a.CustomerID).Scan(&customer); err != nil {
			return err
		}
		var m Mailbox
		m.ID = mailboxID
		err := tx.QueryRow(ctx, `SELECT email,quota_mb,principal_name FROM customer_stalwart_mailboxes
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active' FOR UPDATE`, a.TenantID, customer, mailboxID).Scan(&m.Email, &m.QuotaMB, &m.PrincipalName)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		var kind, state, subState, service string
		var subscription uuid.UUID
		var amount int64
		err = tx.QueryRow(ctx, `
SELECT o.package_kind,o.status,s.id,s.status,p.service,o.quota_mb
FROM mail_storage_orders o JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
JOIN stalwart_packages p ON p.tenant_id=o.tenant_id AND p.id=o.package_id
WHERE o.tenant_id=$1 AND o.customer_id=$2 AND o.id=$3 AND o.marketplace
FOR UPDATE OF o,s`, a.TenantID, customer, id).Scan(&kind, &state, &subscription, &subState, &service, &amount)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		if subState != "active" || service != "E-Mail" {
			return ErrStorageCheckoutChanged
		}
		if kind == "storage_addon" && state == "available" {
			client, err := loadClient(ctx, tx, staff, box)
			if err != nil || client == nil {
				return ErrMailboxService
			}
			account, err := client.mailboxAccount(ctx, m, "usedDiskQuota")
			if err != nil {
				return ErrMailboxService
			}
			if quota := mailboxQuotaMB(account.quotaBytes()); m.QuotaMB == 0 && quota > 0 {
				m.QuotaMB = quota
				if _, err := tx.Exec(ctx, `UPDATE customer_stalwart_mailboxes
SET quota_mb=$3 WHERE tenant_id=$1 AND id=$2`, a.TenantID, mailboxID, quota); err != nil {
					return err
				}
			}
			target, err := mailboxStorageTarget(ctx, tx, a, m, amount)
			if err != nil {
				return err
			}
			if account.usedBytes() > target*1024*1024 {
				return customers.ValidationError{"mailboxId": "Der belegte Speicher überschreitet das Limit nach der Erweiterung."}
			}
			_, err = tx.Exec(ctx, `UPDATE mail_storage_orders SET mailbox_id=$2,mailbox_email=$3,status='assigned' WHERE id=$1`, id, mailboxID, m.Email)
			var conflict *pgconn.PgError
			if errors.As(err, &conflict) && conflict.ConstraintName == "mail_storage_open_order" {
				return ErrStorageOrderOpen
			}
			return err
		}
		if kind != "mailbox" || state != "active" {
			return ErrStorageCheckoutChanged
		}
		var assigned bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stalwart_mailbox_packages
WHERE tenant_id=$1 AND mailbox_id=$2)`, a.TenantID, mailboxID).Scan(&assigned)
		if err != nil {
			return err
		}
		if assigned {
			return customers.ValidationError{"mailboxId": "Dem Postfach ist bereits ein Paket zugewiesen."}
		}
		mailboxLicense = &subscription
		return nil
	})
	if err != nil {
		return StorageOrder{}, err
	}
	if mailboxLicense != nil {
		if err := SetPortalMailboxLicense(ctx, tx, a, box, mailboxID, PortalMailboxLicenseInput{SubscriptionID: mailboxLicense}); err != nil {
			return StorageOrder{}, err
		}
	}
	if err := database.Audit(ctx, tx, a, "stalwart.marketplace_package_assigned", "stalwart_mail_order", id); err != nil {
		return StorageOrder{}, err
	}
	return storageOrder(ctx, tx, a, id)
}
