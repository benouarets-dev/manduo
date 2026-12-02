package stalwart

import (
	"context"
	"errors"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrStorageCheckoutChanged = errors.New("storage checkout changed")
	ErrStorageOrderOpen       = errors.New("open storage order exists")
)

type StorageRequest struct {
	MailboxID uuid.UUID `json:"mailboxId"`
	PackageID uuid.UUID `json:"packageId"`
}

type StorageOrder struct {
	MailboxID      *uuid.UUID `json:"mailboxId"`
	PackageID      uuid.UUID  `json:"packageId"`
	PackageKind    string     `json:"packageKind"`
	SubscriptionID *uuid.UUID `json:"subscriptionId"`
	ID             uuid.UUID  `json:"id"`
	MailboxEmail   string     `json:"mailboxEmail"`
	Status         string     `json:"status"`
	InvoiceID      *uuid.UUID `json:"invoiceId"`
	PackageName    string     `json:"packageName"`
}

type StorageOffer struct {
	FamilyID     string    `json:"familyId,omitempty"`
	Unit         string    `json:"unit,omitempty"`
	Kind         string    `json:"kind"`
	MailboxCount int       `json:"mailboxCount"`
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	QuotaMB      int64     `json:"quotaMb"`
	PriceCents   int64     `json:"priceCents"`
	DisplayCents int64     `json:"displayCents"`
	TaxCents     int64     `json:"taxCents"`
	TaxRegime    string    `json:"taxRegime"`
	BillingCycle string    `json:"billingCycle"`
}

type StoragePortal struct {
	Offers       []StorageOffer `json:"offers"`
	Orders       []StorageOrder `json:"orders"`
	CanApprove   bool           `json:"canApprove"`
	Availability string         `json:"availability"`
}

type StorageQuote struct {
	StorageOffer
	MailboxID      string `json:"mailboxId,omitempty"`
	StartOn        string `json:"startOn"`
	RenewsOn       string `json:"renewsOn,omitempty"`
	FirstGross     int64  `json:"firstGrossCents"`
	FirstTaxCents  int64  `json:"firstTaxCents"`
	FirstTaxRegime string `json:"firstTaxRegime"`
	FullGross      int64  `json:"fullGrossCents"`
	Payment        string `json:"payment"`
	CardLastFour   string `json:"cardLastFour"`
	CardID         string `json:"cardId"`
}

func canApproveStorage(a database.Actor) bool {
	return a.ContactRole == identity.ContactAdmin || a.Approver
}

const storageCatalog = `
FROM stalwart_packages p
JOIN articles ar ON ar.tenant_id=p.tenant_id AND ar.id=p.article_id
WHERE p.tenant_id=$1 AND p.service='E-Mail' AND p.quota_mb>0
 AND (p.kind='storage_addon' OR (p.kind='mailbox' AND p.mailbox_count>0 AND p.quota_mb>=p.mailbox_count))
 AND ar.archived_at IS NULL AND ar.price_cents>0`

const storageSelect = `
SELECT o.id,o.mailbox_id,o.package_id,o.mailbox_email,o.status,o.invoice_id,coalesce(p.name,''),o.package_kind,o.subscription_id
FROM mail_storage_orders o LEFT JOIN stalwart_packages p ON p.tenant_id=o.tenant_id AND p.id=o.package_id
WHERE o.tenant_id=$1 AND o.customer_id=$2`

func scanStorage(row pgx.CollectableRow) (o StorageOrder, err error) {
	err = row.Scan(&o.ID, &o.MailboxID, &o.PackageID, &o.MailboxEmail, &o.Status, &o.InvoiceID, &o.PackageName, &o.PackageKind, &o.SubscriptionID)
	return
}

func storageOrder(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (StorageOrder, error) {
	rows, err := tx.Query(ctx, storageSelect+" AND o.id=$3", a.TenantID, a.CustomerID, id)
	if err != nil {
		return StorageOrder{}, err
	}
	item, err := pgx.CollectExactlyOneRow(rows, scanStorage)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return item, err
}

func PortalStorage(ctx context.Context, tx pgx.Tx, a database.Actor) (StoragePortal, error) {
	out := StoragePortal{CanApprove: canApproveStorage(a)}
	rows, err := tx.Query(ctx, storageSelect+" AND NOT o.marketplace AND o.package_kind='storage_addon' AND o.mailbox_id IS NOT NULL AND ($3 OR o.requested_by=$4) ORDER BY o.created_at DESC,o.id DESC",
		a.TenantID, a.CustomerID, out.CanApprove, a.UserID)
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
	err = listPortalMailCatalog(ctx, tx, a, &out, false)
	return out, err
}

func listPortalMailCatalog(ctx context.Context, tx pgx.Tx, a database.Actor, out *StoragePortal, marketplace bool) error {
	var managed, connected bool
	if err := tx.QueryRow(ctx, `SELECT app_managed(), EXISTS (
SELECT 1 FROM stalwart_configs WHERE tenant_id=$1 AND connected)`, a.TenantID).Scan(&managed, &connected); err != nil {
		return err
	}
	switch {
	case !connected:
		out.Availability = "disconnected"
	case managed:
		out.Availability = "externally_billed"
	default:
		out.Availability = "no_offers"
		err := withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
			rows, err := tx.Query(ctx, "SELECT p.id,p.name,p.quota_mb,ar.price_cents,p.billing_cycle,p.kind,p.mailbox_count,ar.tax_rate,CASE WHEN $2 THEN ar.description ELSE '' END,coalesce(p.family_id::text,''),ar.unit "+storageCatalog+
				" AND ($2 OR p.kind='storage_addon') ORDER BY p.kind,p.quota_mb,p.name", staff.TenantID, marketplace)
			if err != nil {
				return err
			}
			type pricedOffer struct {
				StorageOffer
				taxRate int64
			}
			prices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (price pricedOffer, err error) {
				o := &price.StorageOffer
				err = row.Scan(&o.ID, &o.Name, &o.QuotaMB, &o.PriceCents, &o.BillingCycle, &o.Kind, &o.MailboxCount, &price.taxRate, &o.Description, &o.FamilyID, &o.Unit)
				return
			})
			if err != nil {
				return err
			}
			start, err := berlinBillingDay(ctx, tx)
			if err != nil {
				return err
			}
			for _, price := range prices {
				o := price.StorageOffer
				charge, err := billing.PreviewSubscriptionCharge(ctx, tx, staff, start, "one_time",
					[]billing.NativeInvoiceItemInput{{Name: o.Name, PriceCents: o.PriceCents, TaxRate: price.taxRate, QuantityMilli: 1000}})
				if err != nil {
					return err
				}
				o.DisplayCents, o.TaxCents, o.TaxRegime = charge.GrossCents, charge.TaxCents, charge.TaxRegime
				out.Offers = append(out.Offers, o)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(out.Offers) > 0 {
			out.Availability = "available"
		}
	}
	if out.Offers == nil {
		out.Offers = []StorageOffer{}
	}
	return nil
}

func berlinBillingDay(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var start time.Time
	err := tx.QueryRow(ctx, `SELECT (now() AT TIME ZONE 'Europe/Berlin')::date`).Scan(&start)
	return start, err
}

func RequestStorage(ctx context.Context, tx pgx.Tx, a database.Actor, address string, in StorageRequest) (StorageOrder, error) {
	m, err := portalMailbox(ctx, tx, a, in.MailboxID, address)
	if err != nil {
		return StorageOrder{}, err
	}
	if m.QuotaMB <= 0 {
		return StorageOrder{}, customers.ValidationError{"mailboxId": "Für das Postfach ist noch kein begrenztes Speicherkontingent hinterlegt."}
	}
	var id uuid.UUID
	err = withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT status='active' FROM customer_stalwart_mailboxes
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 FOR UPDATE`, a.TenantID, a.CustomerID, m.ID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return ErrStorageCheckoutChanged
		}
		return tx.QueryRow(ctx, `
INSERT INTO mail_storage_orders (tenant_id,customer_id,mailbox_id,mailbox_email,requested_by,package_id)
SELECT $1,$2,$3,$4,$5,p.id `+storageCatalog+` AND p.id=$6 AND p.kind='storage_addon' AND NOT app_managed()
  AND EXISTS (SELECT 1 FROM stalwart_configs WHERE tenant_id=$1 AND connected)
RETURNING id`, staff.TenantID, a.CustomerID, m.ID, m.Email, a.UserID, in.PackageID).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return StorageOrder{}, customers.ValidationError{"packageId": "Dieses Speicherpaket ist nicht buchbar."}
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "mail_storage_open_order" {
		return StorageOrder{}, ErrStorageOrderOpen
	}
	if err != nil {
		return StorageOrder{}, err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.storage_requested", "mail_storage_order", id); err != nil {
		return StorageOrder{}, err
	}
	if a.ContactRole != identity.ContactAdmin {
		if err := database.NotifyCustomerApprovers(ctx, tx, a, a.CustomerID, "mail.storage_requested",
			"Speicheranfrage", "Zusätzlicher Speicher angefragt für "+m.Email, "/email/mailboxes"); err != nil {
			return StorageOrder{}, err
		}
	}
	return storageOrder(ctx, tx, a, id)
}

func RejectStorage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	if !canApproveStorage(a) {
		return database.ErrNoAccess
	}
	tag, err := tx.Exec(ctx, `UPDATE mail_storage_orders SET status='rejected'
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='requested'`, a.TenantID, a.CustomerID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStorageCheckoutChanged
	}
	return database.Audit(ctx, tx, a, "stalwart.storage_rejected", "mail_storage_order", id)
}

func quoteStorage(ctx context.Context, tx pgx.Tx, a database.Actor, customer, packageID uuid.UUID, marketplace bool) (StorageQuote, billing.NativeInvoiceItemInput, error) {
	return quoteStorageProjected(ctx, tx, a, customer, packageID, marketplace, nil)
}

func quoteStorageProjected(ctx context.Context, tx pgx.Tx, a database.Actor, customer, packageID uuid.UUID, marketplace bool, earlier *billing.SubscriptionChargeProjection) (StorageQuote, billing.NativeInvoiceItemInput, error) {
	var q StorageQuote
	var item billing.NativeInvoiceItemInput
	err := tx.QueryRow(ctx, `
SELECT p.id,p.name,p.quota_mb,ar.price_cents,p.billing_cycle,ar.id,ar.unit,ar.tax_rate,p.kind,p.mailbox_count,
       to_char(now() AT TIME ZONE 'Europe/Berlin','YYYY-MM-DD'), coalesce(p.family_id::text,'') `+storageCatalog+
		` AND p.id=$2 AND ($3 OR p.kind='storage_addon') AND NOT app_managed()
 AND EXISTS (SELECT 1 FROM stalwart_configs WHERE tenant_id=$1 AND connected)
FOR SHARE OF p, ar`, a.TenantID, packageID, marketplace).
		Scan(&q.ID, &q.Name, &q.QuotaMB, &q.PriceCents, &q.BillingCycle, &item.ArticleID, &item.Unit, &item.TaxRate, &q.Kind, &q.MailboxCount, &q.StartOn, &q.FamilyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, item, ErrStorageCheckoutChanged
	}
	if err != nil {
		return q, item, err
	}
	q.Unit = item.Unit
	item.Name, item.PriceCents, item.QuantityMilli = q.Name, q.PriceCents, 1000
	start, err := time.Parse(time.DateOnly, q.StartOn)
	if err != nil {
		return q, item, err
	}
	var projection billing.SubscriptionChargeProjection
	if earlier != nil {
		projection = *earlier
	}
	charge, err := billing.PreviewProjectedSubscriptionCharge(ctx, tx, a, start, q.BillingCycle, []billing.NativeInvoiceItemInput{item}, projection)
	if err != nil {
		return q, item, err
	}
	q.FirstGross, q.FirstTaxCents, q.FirstTaxRegime, q.RenewsOn = charge.GrossCents, charge.TaxCents, charge.TaxRegime, charge.NextDate
	first := charge
	if q.RenewsOn != "" {
		next, err := time.Parse(time.DateOnly, q.RenewsOn)
		if err != nil {
			return q, item, err
		}
		charge, err = billing.PreviewProjectedSubscriptionCharge(ctx, tx, a, next, q.BillingCycle, []billing.NativeInvoiceItemInput{item}, projection)
		if err != nil {
			return q, item, err
		}
	}
	q.FullGross, q.DisplayCents, q.TaxCents, q.TaxRegime = charge.GrossCents, charge.GrossCents, charge.TaxCents, charge.TaxRegime
	err = tx.QueryRow(ctx, `
SELECT coalesce(card.last_four,''),coalesce(card.id::text,''), CASE WHEN card.id IS NOT NULL THEN 'card'
 WHEN c.subscription_sepa_allowed THEN 'sepa' ELSE 'missing' END
FROM customers c
LEFT JOIN LATERAL (
 SELECT pc.id,pc.last_four FROM customer_payment_cards pc
 JOIN payment_providers p ON p.tenant_id=pc.tenant_id AND p.provider=pc.provider AND p.revision=pc.provider_revision AND p.active
 WHERE pc.tenant_id=c.tenant_id AND pc.customer_id=c.id AND pc.status='active' LIMIT 1
) card ON true
WHERE c.tenant_id=$1 AND c.id=$2`, a.TenantID, customer).Scan(&q.CardLastFour, &q.CardID, &q.Payment)
	if err == nil && earlier != nil {
		earlier.InvoiceYear = start.Year()
		earlier.NetCents += first.NetCents
		earlier.SwitchedToStandard = earlier.SwitchedToStandard || first.SwitchedToStandard
	}
	return q, item, err
}

func StorageCheckoutPreview(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (StorageQuote, error) {
	var q StorageQuote
	if !canApproveStorage(a) {
		return q, database.ErrNoAccess
	}
	o, err := storageOrder(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	if o.Status != "requested" {
		return q, ErrStorageCheckoutChanged
	}
	err = withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		q, _, err = quoteStorage(ctx, tx, staff, a.CustomerID, o.PackageID, o.MailboxID == nil)
		return err
	})
	return q, err
}

// PreviewDirectStorage prices a selected cart without creating a request or an invoice.
func PreviewDirectStorage(ctx context.Context, tx pgx.Tx, a database.Actor, selection StorageRequest) (StorageQuote, error) {
	var quote StorageQuote
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return quote, database.ErrNoAccess
	}
	m, err := portalMailbox(ctx, tx, a, selection.MailboxID, "")
	if err != nil {
		return quote, err
	}
	if m.QuotaMB <= 0 {
		return quote, customers.ValidationError{"mailboxId": "Für das Postfach ist noch kein begrenztes Speicherkontingent hinterlegt."}
	}
	var pending bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mail_storage_orders
WHERE tenant_id=$1 AND customer_id=$2 AND mailbox_id=$3 AND status IN ('requested','payment','assigned','applying'))`,
		a.TenantID, a.CustomerID, m.ID).Scan(&pending)
	if err != nil {
		return quote, err
	}
	if pending {
		return quote, ErrStorageOrderOpen
	}
	err = withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		quote, _, err = quoteStorage(ctx, tx, staff, a.CustomerID, selection.PackageID, false)
		quote.MailboxID = m.ID.String()
		return err
	})
	return quote, err
}

func ConfirmDirectStorage(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, selection StorageRequest, accepted StorageQuote) (StorageOrder, error) {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return StorageOrder{}, database.ErrNoAccess
	}
	if accepted.ID != selection.PackageID || accepted.MailboxID != selection.MailboxID.String() {
		return StorageOrder{}, ErrStorageCheckoutChanged
	}
	accepted.MailboxID = ""
	order, err := RequestStorage(ctx, tx, a, "", selection)
	if err != nil {
		return order, err
	}
	// In this transaction, a failed confirmation rolls back the request as well.
	return ConfirmStorage(ctx, tx, a, box, order.ID, accepted)
}

func ConfirmStorage(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id uuid.UUID, accepted StorageQuote) (StorageOrder, error) {
	if !canApproveStorage(a) {
		return StorageOrder{}, database.ErrNoAccess
	}
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM mail_storage_orders
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 FOR UPDATE`, a.TenantID, a.CustomerID, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return StorageOrder{}, customers.ErrNotFound
	}
	if err != nil {
		return StorageOrder{}, err
	}
	if status == "payment" || status == "available" || status == "assigned" || status == "applying" || status == "active" {
		return storageOrder(ctx, tx, a, id)
	}
	if status != "requested" {
		return StorageOrder{}, ErrStorageCheckoutChanged
	}
	o, err := storageOrder(ctx, tx, a, id)
	if err != nil {
		return o, err
	}
	err = withPortalMailStaffScope(ctx, tx, a, func(staff database.Actor) error {
		q, item, err := quoteStorage(ctx, tx, staff, a.CustomerID, o.PackageID, o.MailboxID == nil)
		if err != nil {
			return err
		}
		if q != accepted || q.Kind != o.PackageKind || q.Payment == "missing" {
			return ErrStorageCheckoutChanged
		}
		if o.MailboxID != nil {
			var m Mailbox
			err = tx.QueryRow(ctx, `SELECT email,principal_name,quota_mb FROM customer_stalwart_mailboxes
	WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active' AND email=$4`,
				a.TenantID, a.CustomerID, o.MailboxID, o.MailboxEmail).Scan(&m.Email, &m.PrincipalName, &m.QuotaMB)
			if errors.Is(err, pgx.ErrNoRows) {
				return customers.ErrNotFound
			}
			if err != nil {
				return err
			}
			cli, err := loadClient(ctx, tx, staff, box)
			if err != nil || cli == nil || m.QuotaMB <= 0 {
				return ErrMailboxService
			}
			account, err := cli.mailboxAccount(ctx, m)
			if err != nil || account.quotaBytes() <= 0 {
				return ErrMailboxService
			}
		}
		var sub uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO customer_stalwart_subscriptions
 (tenant_id,customer_id,package_id) VALUES ($1,$2,$3) RETURNING id`, a.TenantID, a.CustomerID, o.PackageID).Scan(&sub)
		if err != nil {
			return err
		}
		var invoice billing.Invoice
		dueDays := 0
		if q.Payment == "sepa" {
			dueDays = 7
		}
		if q.BillingCycle == "one_time" {
			invoice, err = billing.IssueOneTimeSubscriptionCharge(ctx, tx, staff, a.CustomerID, q.Name, q.StartOn, dueDays, item)
		} else {
			var schedule billing.RecurringInvoice
			schedule, err = billing.CreateRecurringInvoice(ctx, tx, staff, billing.RecurringInvoiceInput{
				CustomerID: a.CustomerID, SubscriptionID: &sub, Title: q.Name, Interval: q.BillingCycle,
				NextRunDate: q.StartOn, Items: []billing.NativeInvoiceItemInput{item},
			})
			if err != nil {
				return err
			}
			invoice, err = billing.RunSubscriptionCheckoutInvoice(ctx, tx, staff, schedule.ID, dueDays)
			if err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if q.FirstGross != invoice.GrossCents || q.FirstTaxCents != invoice.TaxCents || q.FirstTaxRegime != invoice.TaxRegime {
			return ErrStorageCheckoutChanged
		}
		if invoice.GrossCents > 0 {
			var queuedCard string
			if err := tx.QueryRow(ctx, `
SELECT coalesce((SELECT card_id::text FROM subscription_card_charges WHERE tenant_id=$1 AND invoice_id=$2),'')`,
				a.TenantID, invoice.ID).Scan(&queuedCard); err != nil {
				return err
			}
			if queuedCard != q.CardID {
				return ErrStorageCheckoutChanged
			}
			if q.Payment == "card" {
				// The checkout confirmation authorizes collection of this first invoice.
				// The worker can see it only after all order positions commit.
				tag, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET checkout_started_at=now(), next_check_at=now()
WHERE tenant_id=$1 AND invoice_id=$2 AND card_id::text=$3 AND state='queued'`, a.TenantID, invoice.ID, q.CardID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return ErrStorageCheckoutChanged
				}
			}
		}
		_, err = tx.Exec(ctx, `UPDATE mail_storage_orders SET status='payment',invoice_id=$2,subscription_id=$3,quota_mb=$4
WHERE id=$1`, id, invoice.ID, sub, q.QuotaMB)
		return err
	})
	if err != nil {
		return o, err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.storage_ordered", "mail_storage_order", id); err != nil {
		return o, err
	}
	return storageOrder(ctx, tx, a, id)
}
