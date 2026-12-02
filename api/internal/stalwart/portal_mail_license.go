package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type PortalMailboxLicenseInput struct {
	SubscriptionID *uuid.UUID `json:"subscriptionId"`
}

// SetPortalMailboxLicense keeps the booking and its billing separate from seat assignment.
func SetPortalMailboxLicense(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailboxID uuid.UUID, in PortalMailboxLicenseInput) error {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return database.ErrNoAccess
	}
	return withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var customer uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE tenant_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE`, a.TenantID, a.CustomerID).Scan(&customer); err != nil {
			return err
		}
		var m Mailbox
		var current *uuid.UUID
		var suspended bool
		var resume *accountPermissions
		err := tx.QueryRow(ctx, `
SELECT m.email,m.principal_name,m.status,x.subscription_id,m.license_suspended,m.license_resume_permissions
FROM customer_stalwart_mailboxes m
LEFT JOIN stalwart_mailbox_packages x ON x.tenant_id=m.tenant_id AND x.mailbox_id=m.id
WHERE m.tenant_id=$1 AND m.customer_id=$2 AND m.id=$3 FOR UPDATE OF m`, a.TenantID, customer, mailboxID).
			Scan(&m.Email, &m.PrincipalName, &m.Status, &current, &suspended, &resume)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		if in.SubscriptionID == nil && current == nil || in.SubscriptionID != nil && current != nil && *in.SubscriptionID == *current {
			return nil
		}
		if m.Status != "active" && !suspended {
			return customers.ValidationError{"subscriptionId": "Dieses Postfach ist unabhängig von der Lizenz pausiert."}
		}
		var addonQuota int64
		var pending bool
		err = tx.QueryRow(ctx, `
SELECT COALESCE(sum(quota_mb) FILTER (WHERE status='active'),0),
       COALESCE(bool_or(status IN ('payment','assigned','applying','revoking')),false)
FROM mail_storage_orders WHERE tenant_id=$1 AND customer_id=$2 AND mailbox_id=$3
AND package_kind='storage_addon'`, a.TenantID, customer, mailboxID).Scan(&addonQuota, &pending)
		if err != nil {
			return err
		}
		if pending && in.SubscriptionID != nil {
			return customers.ValidationError{"subscriptionId": "Warte laufende Speicheränderungen ab und versuche es erneut."}
		}

		client, err := loadClient(ctx, tx, staff, box)
		if err != nil || client == nil {
			return ErrMailboxService
		}
		if in.SubscriptionID == nil {
			// A retry may find Stalwart already paused after losing the previous response.
			m.Status = "suspended"
		}
		account, err := client.mailboxAccount(ctx, m, "usedDiskQuota", "permissions")
		if err != nil {
			return err
		}
		patch := map[string]any{}
		action := "stalwart.mailbox_license_revoked"
		if in.SubscriptionID == nil {
			if account.Permissions != nil {
				if !account.Permissions.suspend(patch) {
					return ErrMailboxService
				}
			} else {
				patch["enable"] = false
			}
			if err := releaseMailboxAddons(ctx, tx, a, mailboxID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM stalwart_mailbox_packages WHERE tenant_id=$1 AND mailbox_id=$2`, a.TenantID, mailboxID); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
UPDATE customer_stalwart_mailboxes SET status='suspended',license_suspended=true,
 license_export_until=clock_timestamp()+interval '720 hours',license_export_customer_id=$3,
 license_export_principal=$4,license_resume_permissions=$5
WHERE tenant_id=$1 AND id=$2`, a.TenantID, mailboxID, customer, account.ID, account.Permissions)
		} else {
			var quota int64
			err = tx.QueryRow(ctx, `SELECT p.quota_mb / p.mailbox_count `+portalMailboxLicensePlans+`
AND s.id=$3 FOR UPDATE OF p,s`, a.TenantID, customer, in.SubscriptionID).Scan(&quota)
			if errors.Is(err, pgx.ErrNoRows) {
				return customers.ValidationError{"subscriptionId": "Diese Lizenz ist noch nicht freigegeben oder hat keinen freien Platz."}
			}
			if err != nil {
				return err
			}
			if quota <= 0 || addonQuota > math.MaxInt64/(1024*1024)-quota {
				return customers.ValidationError{"subscriptionId": "Das abgeleitete Speicherlimit ist ungültig."}
			}
			quota += addonQuota
			if account.usedBytes() > quota*1024*1024 {
				return customers.ValidationError{"subscriptionId": "Der belegte Speicher überschreitet das Limit der gewählten Lizenz."}
			}
			patch["quotas/maxDiskQuota"] = quota * 1024 * 1024
			if suspended {
				if resume != nil {
					if account.Permissions == nil || !resume.restore(account.Permissions, patch) {
						return ErrMailboxService
					}
				} else {
					patch["enable"] = true
				}
			}
			action = "stalwart.mailbox_license_assigned"
			if _, err := tx.Exec(ctx, `
INSERT INTO stalwart_mailbox_packages (tenant_id,customer_id,mailbox_id,subscription_id,starts_on)
VALUES ($1,$2,$3,$4,(now() AT TIME ZONE 'Europe/Berlin')::date)
ON CONFLICT (tenant_id,mailbox_id) DO UPDATE SET subscription_id=EXCLUDED.subscription_id,
starts_on=EXCLUDED.starts_on,ends_on=NULL,next_payment_on=NULL`, a.TenantID, customer, mailboxID, in.SubscriptionID); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
UPDATE customer_stalwart_mailboxes SET status='active',license_suspended=false,quota_mb=$3,
 license_export_until=NULL,license_export_customer_id=NULL,license_export_principal=NULL,license_resume_permissions=NULL
WHERE tenant_id=$1 AND id=$2`, a.TenantID, mailboxID, quota)
		}
		if err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, a, action, "stalwart_mailbox", mailboxID); err != nil {
			return err
		}
		if err := client.updateJMAP(ctx, "x:Account/set", account.ID, patch); err != nil {
			return ErrMailboxService
		}
		_, err = tx.Exec(ctx, `UPDATE customer_stalwart_mailboxes SET last_synced_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, a.TenantID, mailboxID)
		return err
	})
}

func releaseMailboxAddons(ctx context.Context, tx pgx.Tx, a database.Actor, mailboxID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
WITH items AS (
 SELECT o.id,
 CASE WHEN o.status='requested' THEN 'rejected'
      WHEN s.status IS DISTINCT FROM 'active' OR i.id IS NULL OR i.status='cancelled' THEN 'ended'
      WHEN i.status='paid' OR i.gross_cents=0 THEN 'available'
      ELSE 'payment' END AS next_status
 FROM mail_storage_orders o
 LEFT JOIN customer_stalwart_subscriptions s ON s.tenant_id=o.tenant_id AND s.id=o.subscription_id
 LEFT JOIN invoices i ON i.tenant_id=o.tenant_id AND i.id=o.invoice_id
 WHERE o.tenant_id=$1 AND o.customer_id=$2 AND o.mailbox_id=$3 AND o.package_kind='storage_addon'
  AND o.status IN ('requested','payment','assigned','applying','active','revoking')
 FOR UPDATE OF o
)
UPDATE mail_storage_orders o SET mailbox_id=NULL,mailbox_email='',target_mb=NULL,
 status=items.next_status,marketplace=o.marketplace OR items.next_status IN ('available','payment')
FROM items WHERE o.id=items.id`, a.TenantID, a.CustomerID, mailboxID)
	return err
}

type accountPermissions struct {
	Type     string          `json:"@type"`
	Enabled  map[string]bool `json:"enabledPermissions,omitempty"`
	Disabled map[string]bool `json:"disabledPermissions,omitempty"`
}

var suspensionPermissions = []string{"authenticate", "emailReceive", "emailSend"}

func (p accountPermissions) suspend(patch map[string]any) bool {
	switch p.Type {
	case "Inherit":
		disabled := make(map[string]bool, len(suspensionPermissions))
		for _, permission := range suspensionPermissions {
			disabled[permission] = true
		}
		patch["permissions"] = map[string]any{"@type": "Merge", "enabledPermissions": map[string]bool{}, "disabledPermissions": disabled}
	case "Merge", "Replace":
		for _, permission := range suspensionPermissions {
			patch["permissions/disabledPermissions/"+permission] = true
		}
	default:
		return false
	}
	return true
}

func (p accountPermissions) restore(current *accountPermissions, patch map[string]any) bool {
	if p.Type == "Inherit" && current.Type == "Inherit" {
		return true
	}
	if p.Type == "Inherit" && current.Type == "Merge" && len(current.Enabled) == 0 && len(current.Disabled) == len(suspensionPermissions) {
		onlySuspension := true
		for _, permission := range suspensionPermissions {
			onlySuspension = onlySuspension && current.Disabled[permission]
		}
		if onlySuspension {
			patch["permissions"] = json.RawMessage(`{"@type":"Inherit"}`)
			return true
		}
	}
	if current.Type != "Merge" && current.Type != "Replace" {
		return false
	}
	for _, permission := range suspensionPermissions {
		if !p.Disabled[permission] && current.Disabled[permission] {
			patch["permissions/disabledPermissions/"+permission] = nil
		}
	}
	return true
}
