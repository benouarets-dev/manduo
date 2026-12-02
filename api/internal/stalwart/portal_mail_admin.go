package stalwart

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"math"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type PortalMailboxInput struct {
	SubscriptionID *uuid.UUID `json:"subscriptionId,omitempty"`
	DomainID       uuid.UUID  `json:"domainId"`
	LocalPart      string     `json:"localPart"`
	DisplayName    string     `json:"displayName"`
}

type MailboxCredential struct {
	Email  string `json:"email"`
	Secret string `json:"secret"`
}

func newMailboxPassword() (string, error) {
	var data [24]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data[:]), nil
}

// The same eligibility rules drive both the license list and the locked allocation.
const portalMailboxLicensePlans = `
FROM customer_stalwart_subscriptions s
JOIN stalwart_packages p ON p.tenant_id=s.tenant_id AND p.id=s.package_id
CROSS JOIN LATERAL (
  SELECT count(*) AS used FROM stalwart_mailbox_packages x
  WHERE x.tenant_id=s.tenant_id AND x.subscription_id=s.id
) assigned
WHERE s.tenant_id=$1 AND s.customer_id=$2 AND s.status='active'
  AND NOT EXISTS (SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=s.tenant_id AND o.subscription_id=s.id AND o.status='payment')
  AND p.service='E-Mail' AND p.kind='mailbox' AND p.mailbox_count>0 AND p.quota_mb>=p.mailbox_count
  AND assigned.used < p.mailbox_count::bigint * s.quantity
`

type PortalMailboxLicenseAvailability struct {
	Available                int64               `json:"available"`
	BySubscription           map[uuid.UUID]int64 `json:"bySubscription"`
	AssignableBySubscription map[uuid.UUID]int64 `json:"assignableBySubscription"`
}

func portalMailboxLicenses(ctx context.Context, tx pgx.Tx, a database.Actor) (*PortalMailboxLicenseAvailability, error) {
	seats, used, storage, err := portalMailboxCapacity(ctx, tx, a.TenantID, a.CustomerID)
	if err != nil {
		return nil, err
	}
	out := &PortalMailboxLicenseAvailability{BySubscription: make(map[uuid.UUID]int64), AssignableBySubscription: make(map[uuid.UUID]int64)}
	remaining := max(0, min(seats-used, storage))
	rows, err := tx.Query(ctx, `SELECT s.id, p.mailbox_count::bigint * s.quantity - assigned.used `+portalMailboxLicensePlans,
		a.TenantID, a.CustomerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var free int64
		if err := rows.Scan(&id, &free); err != nil {
			return nil, err
		}
		out.AssignableBySubscription[id] = free
		if remaining > 0 {
			out.BySubscription[id] = min(free, remaining)
		}
		out.Available = min(remaining, out.Available+out.BySubscription[id])
	}
	return out, rows.Err()
}

func portalMailboxCapacity(ctx context.Context, tx pgx.Tx, tenant, customer uuid.UUID) (seats, used, available int64, err error) {
	err = tx.QueryRow(ctx, `
SELECT (SELECT COALESCE(sum(p.mailbox_count::bigint*s.quantity),0)
        FROM customer_stalwart_subscriptions s JOIN stalwart_packages p ON p.tenant_id=s.tenant_id AND p.id=s.package_id
        WHERE s.tenant_id=$1 AND s.customer_id=$2 AND s.status='active' AND p.service='E-Mail' AND p.kind='mailbox'
          AND NOT EXISTS (SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=s.tenant_id AND o.subscription_id=s.id AND o.status='payment')),
       count(*),
       (SELECT COALESCE(sum(p.quota_mb*s.quantity),0)
        FROM customer_stalwart_subscriptions s JOIN stalwart_packages p ON p.tenant_id=s.tenant_id AND p.id=s.package_id
        WHERE s.tenant_id=$1 AND s.customer_id=$2 AND s.status='active' AND p.service='E-Mail' AND p.kind='mailbox'
          AND NOT EXISTS (SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=s.tenant_id AND o.subscription_id=s.id AND o.status='payment'))
        + (SELECT COALESCE(sum(o.quota_mb),0) FROM mail_storage_orders o
           WHERE o.tenant_id=$1 AND o.customer_id=$2 AND o.package_kind='storage_addon' AND o.status IN ('active','revoking'))
        - COALESCE(sum(m.quota_mb),0)
FROM customer_stalwart_mailboxes m WHERE m.tenant_id=$1 AND m.customer_id=$2 AND NOT m.license_suspended`, tenant, customer).Scan(&seats, &used, &available)
	return
}

// CreatePortalMailbox consumes an existing booked seat. The domain and seat
// cannot be chosen outside the authenticated customer's agreement.
func CreatePortalMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in PortalMailboxInput) (MailboxCredential, error) {
	var result MailboxCredential
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return result, database.ErrNoAccess
	}
	in.LocalPart = strings.ToLower(strings.TrimSpace(in.LocalPart))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if utf8.RuneCountInString(in.DisplayName) > 120 {
		return result, customers.ValidationError{"displayName": "Der Anzeigename darf höchstens 120 Zeichen haben."}
	}

	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		// Serialize seat allocation for this customer and keep the selected domain assigned.
		var customer uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE tenant_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE`,
			a.TenantID, a.CustomerID).Scan(&customer); err != nil {
			return err
		}
		var domain string
		err := tx.QueryRow(ctx, `SELECT name FROM stalwart_domains WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active' FOR SHARE`,
			a.TenantID, customer, in.DomainID).Scan(&domain)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ValidationError{"domainId": "Wähle eine aktive, deinem Kundenkonto zugeordnete Domain."}
		}
		if err != nil {
			return err
		}
		result.Email = in.LocalPart + "@" + domain
		parsed, err := mail.ParseAddress(result.Email)
		if err != nil || parsed.Address != result.Email || len(in.LocalPart) > 64 || strings.ContainsAny(in.LocalPart, "@\"") {
			return customers.ValidationError{"localPart": "Gib einen gültigen Namen vor dem @ ein."}
		}
		if in.DisplayName == "" {
			in.DisplayName = result.Email
		}

		var subscription uuid.UUID
		var quota int64
		err = tx.QueryRow(ctx, `SELECT s.id, p.quota_mb / p.mailbox_count `+portalMailboxLicensePlans+`
  AND ($3::uuid IS NULL OR s.id=$3)
ORDER BY s.created_at,s.id LIMIT 1 FOR UPDATE OF p,s`, a.TenantID, customer, in.SubscriptionID).Scan(&subscription, &quota)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ValidationError{"packageId": "Für dieses Kundenkonto ist keine freie Postfachlizenz verfügbar."}
		}
		if err != nil {
			return err
		}
		seats, used, available, err := portalMailboxCapacity(ctx, tx, a.TenantID, customer)
		if err != nil {
			return err
		}
		quota = min(quota, available, math.MaxInt64/(1024*1024))
		if used >= seats || quota <= 0 {
			return customers.ValidationError{"packageId": "Das gebuchte Postfach- oder Speicherkontingent ist ausgeschöpft."}
		}

		client, err := loadClient(ctx, tx, staff, box)
		if err != nil || client == nil {
			return ErrMailboxService
		}
		domainID, err := client.findDomainIDJMAP(ctx, domain)
		if err != nil || domainID == "" {
			return ErrMailboxService
		}
		result.Secret, err = newMailboxPassword()
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
INSERT INTO customer_stalwart_mailboxes (tenant_id, customer_id, principal_name, email, display_name, quota_mb)
VALUES ($1,$2,$3,$3,$4,$5) RETURNING id`,
			a.TenantID, customer, result.Email, in.DisplayName, quota).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "customer_stalwart_mailboxes_email_idx" {
			return customers.ValidationError{"localPart": "Diese E-Mail-Adresse ist bereits vergeben."}
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO stalwart_mailbox_packages (tenant_id,customer_id,mailbox_id,subscription_id,starts_on)
VALUES ($1,$2,$3,$4,(now() AT TIME ZONE 'Europe/Berlin')::date)`, a.TenantID, customer, id, subscription); err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, a, "stalwart.portal_mailbox_created", "stalwart_mailbox", id); err != nil {
			return err
		}
		principal, err := client.createMailboxInDomainJMAP(ctx, domainID, in.LocalPart, in.DisplayName, result.Secret, quota, true)
		if err != nil {
			return ErrMailboxService
		}
		_, err = tx.Exec(ctx, `UPDATE customer_stalwart_mailboxes SET principal_name=$2,last_synced_at=now() WHERE tenant_id=$3 AND id=$1`, id, principal, a.TenantID)
		return err
	})
	return result, err
}

func ResetPortalMailboxPassword(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailbox uuid.UUID) (MailboxCredential, error) {
	var result MailboxCredential
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return result, database.ErrNoAccess
	}
	var m Mailbox
	err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT id,email,principal_name,status FROM customer_stalwart_mailboxes
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 FOR UPDATE`, staff.TenantID, a.CustomerID, mailbox).
			Scan(&m.ID, &m.Email, &m.PrincipalName, &m.Status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return result, customers.ErrNotFound
	}
	if err != nil {
		return result, err
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil || client == nil {
		return result, ErrMailboxService
	}
	account, err := client.mailboxAccount(ctx, m, "credentials")
	if err != nil {
		return result, err
	}
	var key string
	for id, credential := range account.Credentials {
		if credential.Type == "Password" {
			if key != "" {
				return result, ErrMailboxService
			}
			key = id
		}
	}
	if key == "" {
		return result, customers.ValidationError{"password": "Dieses Postfach hat kein in Stalwart verwaltetes Hauptpasswort."}
	}
	result.Email = m.Email
	result.Secret, err = newMailboxPassword()
	if err != nil {
		return result, err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.portal_mailbox_password_reset", "stalwart_mailbox", m.ID); err != nil {
		return result, err
	}
	path := "credentials/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key) + "/secret"
	res, _, err := client.callJMAP(ctx, [][]any{{"x:Account/set", map[string]any{
		"update": map[string]any{account.ID: map[string]any{path: result.Secret}},
	}, "reset"}})
	var updated jmapSetResult
	if err != nil || decodeJMAPResult(res, "reset", "x:Account/set", &updated) != nil {
		return MailboxCredential{}, ErrMailboxService
	}
	if _, ok := updated.Updated[account.ID]; !ok {
		return MailboxCredential{}, ErrMailboxService
	}
	return result, nil
}
