package printing

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

var (
	// ErrCreditCheckoutChanged: Preis, Steuer oder Zahlungsweg haben sich seit der Vorschau geändert.
	ErrCreditCheckoutChanged = errors.New("print credit checkout changed")
	// ErrInsufficientCredit: Das Guthaben reicht für den Auftrag nicht.
	ErrInsufficientCredit = errors.New("insufficient print credit")
)

// CreditPack ist ein Guthabenpaket auf dem Marktplatz; der Preis kommt aus dem Artikel.
type CreditPack struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	ArticleID   uuid.UUID `json:"articleId"`
	ArticleName string    `json:"articleName"`
	PriceCents  int64     `json:"priceCents"`
	CreditCents int64     `json:"creditCents"`
	Active      bool      `json:"active"`
}

// CreditPackInput legt ein Guthabenpaket an oder ändert es.
type CreditPackInput struct {
	Name        string    `json:"name"`
	ArticleID   uuid.UUID `json:"articleId"`
	CreditCents int64     `json:"creditCents"`
	Active      bool      `json:"active"`
}

// CreditOffer ist die Kaufvorschau eines Pakets mit Steuer und Zahlungsweg.
type CreditOffer struct {
	PackID       uuid.UUID `json:"packId"`
	Name         string    `json:"name"`
	CreditCents  int64     `json:"creditCents"`
	PriceCents   int64     `json:"priceCents"`
	GrossCents   int64     `json:"grossCents"`
	TaxCents     int64     `json:"taxCents"`
	TaxRegime    string    `json:"taxRegime"`
	Payment      string    `json:"payment"` // card, sepa, missing
	CardLastFour string    `json:"cardLastFour"`
	CardID       string    `json:"cardId"`
	Date         string    `json:"date"`
}

// CreditOrder ist ein Guthabenkauf; gutgeschrieben wird nach Zahlung der Rechnung.
type CreditOrder struct {
	ID            uuid.UUID  `json:"id"`
	PackID        uuid.UUID  `json:"packId"`
	Name          string     `json:"name"`
	CreditCents   int64      `json:"creditCents"`
	Status        string     `json:"status"`
	InvoiceID     *uuid.UUID `json:"invoiceId"`
	InvoiceNumber string     `json:"invoiceNumber"`
	CreatedAt     time.Time  `json:"createdAt"`
	CreditedAt    *time.Time `json:"creditedAt"`
}

// LedgerEntry ist eine Kontobewegung des Guthabens.
type LedgerEntry struct {
	ID                uuid.UUID  `json:"id"`
	AmountCents       int64      `json:"amountCents"`
	BalanceAfterCents int64      `json:"balanceAfterCents"`
	Kind              string     `json:"kind"`
	Reference         string     `json:"reference"`
	Note              string     `json:"note"`
	JobID             *uuid.UUID `json:"jobId"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// CreditAccount ist Kontostand, Käufe und Bewegungen eines Endkunden.
type CreditAccount struct {
	BalanceCents int64         `json:"balanceCents"`
	Orders       []CreditOrder `json:"orders"`
	Ledger       []LedgerEntry `json:"ledger"`
}

// withStaffScope führt fn im Verwaltungskontext aus (Schreiben ins Guthaben, Rechnungen),
// auch wenn ein Portalkontakt handelt.
func withStaffScope(ctx context.Context, tx pgx.Tx, a database.Actor, fn func(database.Actor) error) error {
	if !a.IsPortal() {
		return fn(a)
	}
	staff := a
	staff.CustomerID = uuid.Nil
	if err := database.Enter(ctx, tx, staff); err != nil {
		return err
	}
	// Den Kundenkontext immer wiederherstellen, auch wenn fn scheitert: Sonst liefe der Rest der
	// Transaktion ohne Kundenbindung weiter.
	err := fn(staff)
	if restoreErr := database.Enter(ctx, tx, a); err == nil {
		err = restoreErr
	}
	return err
}

const packSelect = `
SELECT p.id, p.name, p.article_id, ar.name, ar.price_cents, p.credit_cents, p.active
FROM print_credit_packs p JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE p.tenant_id = $1`

func scanPack(row pgx.CollectableRow) (p CreditPack, err error) {
	err = row.Scan(&p.ID, &p.Name, &p.ArticleID, &p.ArticleName, &p.PriceCents, &p.CreditCents, &p.Active)
	return p, err
}

// ListCreditPacks liefert alle Guthabenpakete (Verwaltung).
func ListCreditPacks(ctx context.Context, tx pgx.Tx, a database.Actor) ([]CreditPack, error) {
	rows, err := tx.Query(ctx, packSelect+` ORDER BY p.position, p.credit_cents, p.id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPack)
}

func (in *CreditPackInput) validate(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	in.Name = strings.TrimSpace(in.Name)
	v := customers.ValidationError{}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		v["name"] = "Name mit höchstens 100 Zeichen angeben."
	}
	if in.CreditCents <= 0 || in.CreditCents > 10000000 {
		v["creditCents"] = "Guthaben zwischen 0,01 € und 100.000 €."
	}
	if err := validateArticles(ctx, tx, a, v, map[string]*uuid.UUID{"articleId": &in.ArticleID}); err != nil {
		return err
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

// CreateCreditPack legt ein Guthabenpaket an.
func CreateCreditPack(ctx context.Context, tx pgx.Tx, a database.Actor, in CreditPackInput) (CreditPack, error) {
	if err := in.validate(ctx, tx, a); err != nil {
		return CreditPack{}, err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO print_credit_packs (tenant_id, name, article_id, credit_cents, active, position)
VALUES ($1, $2, $3, $4, $5, (SELECT coalesce(max(position), 0) + 1 FROM print_credit_packs WHERE tenant_id = $1))
RETURNING id`, a.TenantID, in.Name, in.ArticleID, in.CreditCents, in.Active).Scan(&id); err != nil {
		return CreditPack{}, err
	}
	if err := database.Audit(ctx, tx, a, "print.credit_pack_created", "print_credit_pack", id); err != nil {
		return CreditPack{}, err
	}
	return getPack(ctx, tx, a, id)
}

// UpdateCreditPack ändert ein Guthabenpaket; bereits gekaufte Guthaben bleiben unverändert.
func UpdateCreditPack(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in CreditPackInput) (CreditPack, error) {
	if err := in.validate(ctx, tx, a); err != nil {
		return CreditPack{}, err
	}
	tag, err := tx.Exec(ctx, `
UPDATE print_credit_packs SET name = $3, article_id = $4, credit_cents = $5, active = $6
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Name, in.ArticleID, in.CreditCents, in.Active)
	if err != nil {
		return CreditPack{}, err
	}
	if tag.RowsAffected() == 0 {
		return CreditPack{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "print.credit_pack_updated", "print_credit_pack", id); err != nil {
		return CreditPack{}, err
	}
	return getPack(ctx, tx, a, id)
}

func getPack(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (CreditPack, error) {
	rows, err := tx.Query(ctx, packSelect+` AND p.id = $2`, a.TenantID, id)
	if err != nil {
		return CreditPack{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanPack)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return p, err
}

// quoteCreditPack berechnet Rechnungsbetrag, Steuer und Zahlungsweg (im Verwaltungskontext).
func quoteCreditPack(ctx context.Context, tx pgx.Tx, staff database.Actor, customer, packID uuid.UUID) (CreditOffer, billing.NativeInvoiceItemInput, error) {
	var (
		o    CreditOffer
		item billing.NativeInvoiceItemInput
		art  uuid.UUID
	)
	err := tx.QueryRow(ctx, `
SELECT p.id, p.name, p.credit_cents, ar.id, ar.price_cents, ar.unit, ar.tax_rate,
       to_char(now() AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD')
FROM print_credit_packs p JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE p.tenant_id = $1 AND p.id = $2 AND p.active AND ar.archived_at IS NULL AND NOT app_managed()
FOR SHARE OF p, ar`, staff.TenantID, packID).Scan(
		&o.PackID, &o.Name, &o.CreditCents, &art, &o.PriceCents, &item.Unit, &item.TaxRate, &o.Date)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, item, ErrCreditCheckoutChanged
	}
	if err != nil {
		return o, item, err
	}
	item.ArticleID = &art
	item.Name = o.Name
	item.Text = "Guthaben für den Druckservice (Pay-as-you-go)"
	item.PriceCents = o.PriceCents
	item.QuantityMilli = 1000
	start, err := time.Parse(time.DateOnly, o.Date)
	if err != nil {
		return o, item, err
	}
	charge, err := billing.PreviewSubscriptionCharge(ctx, tx, staff, start, "one_time", []billing.NativeInvoiceItemInput{item})
	if err != nil {
		return o, item, err
	}
	o.GrossCents, o.TaxCents, o.TaxRegime = charge.GrossCents, charge.TaxCents, charge.TaxRegime
	err = tx.QueryRow(ctx, `
SELECT coalesce(card.last_four, ''), coalesce(card.id::text, ''), CASE WHEN card.id IS NOT NULL THEN 'card'
  WHEN c.subscription_sepa_allowed THEN 'sepa' ELSE 'missing' END
FROM customers c
LEFT JOIN LATERAL (
  SELECT pc.id, pc.last_four FROM customer_payment_cards pc
  JOIN payment_providers pp ON pp.tenant_id = pc.tenant_id AND pp.provider = pc.provider AND pp.revision = pc.provider_revision AND pp.active
  WHERE pc.tenant_id = c.tenant_id AND pc.customer_id = c.id AND pc.status = 'active' LIMIT 1
) card ON true
WHERE c.tenant_id = $1 AND c.id = $2`, staff.TenantID, customer).Scan(&o.CardLastFour, &o.CardID, &o.Payment)
	return o, item, err
}

func requireCustomerAdmin(a database.Actor) error {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return database.ErrNoAccess
	}
	return nil
}

// ListCreditOffers liefert die aktiven Pakete mit Preisvorschau für den Marktplatz.
func ListCreditOffers(ctx context.Context, tx pgx.Tx, a database.Actor) ([]CreditOffer, error) {
	if err := requireCustomerAdmin(a); err != nil {
		return nil, err
	}
	offers := []CreditOffer{}
	err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		rows, err := tx.Query(ctx, `SELECT id FROM print_credit_packs WHERE tenant_id = $1 AND active ORDER BY position, credit_cents, id`, staff.TenantID)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, id := range ids {
			o, _, err := quoteCreditPack(ctx, tx, staff, a.CustomerID, id)
			if errors.Is(err, ErrCreditCheckoutChanged) {
				continue
			}
			if err != nil {
				return err
			}
			offers = append(offers, o)
		}
		return nil
	})
	return offers, err
}

// PreviewCreditPack zeigt Rechnungsbetrag und Zahlungsweg vor dem Kauf.
func PreviewCreditPack(ctx context.Context, tx pgx.Tx, a database.Actor, packID uuid.UUID) (CreditOffer, error) {
	if err := requireCustomerAdmin(a); err != nil {
		return CreditOffer{}, err
	}
	var o CreditOffer
	err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var err error
		o, _, err = quoteCreditPack(ctx, tx, staff, a.CustomerID, packID)
		return err
	})
	return o, err
}

// PurchaseCreditPack kauft ein Paket zu den bestätigten Bedingungen: Rechnung sofort, Gutschrift
// nach Zahlung (Karte wird direkt belastet, SEPA mit 7 Tagen Zahlungsziel).
func PurchaseCreditPack(ctx context.Context, tx pgx.Tx, a database.Actor, accepted CreditOffer) (CreditOrder, error) {
	if err := requireCustomerAdmin(a); err != nil {
		return CreditOrder{}, err
	}
	var id uuid.UUID
	err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		o, item, err := quoteCreditPack(ctx, tx, staff, a.CustomerID, accepted.PackID)
		if err != nil {
			return err
		}
		if o != accepted {
			return ErrCreditCheckoutChanged
		}
		if o.Payment == "missing" && o.GrossCents > 0 {
			return customers.ValidationError{"payment": "Bitte zuerst eine Zahlungskarte hinterlegen."}
		}
		dueDays := 0
		if o.Payment == "sepa" {
			dueDays = 7
		}
		invoice, err := billing.IssueOneTimeSubscriptionCharge(ctx, tx, staff, a.CustomerID, o.Name, o.Date, dueDays, item)
		if err != nil {
			return err
		}
		if invoice.GrossCents != o.GrossCents || invoice.TaxCents != o.TaxCents || invoice.TaxRegime != o.TaxRegime {
			return ErrCreditCheckoutChanged
		}
		if invoice.GrossCents > 0 && o.Payment == "card" {
			// Die Bestätigung im Marktplatz erlaubt den Einzug dieser Rechnung von der Karte.
			tag, err := tx.Exec(ctx, `UPDATE subscription_card_charges SET checkout_started_at = now(), next_check_at = now()
WHERE tenant_id = $1 AND invoice_id = $2 AND card_id::text = $3 AND state = 'queued'`, staff.TenantID, invoice.ID, o.CardID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrCreditCheckoutChanged
			}
		}
		if err := tx.QueryRow(ctx, `
INSERT INTO print_credit_orders (tenant_id, customer_id, pack_id, name, credit_cents, invoice_id, requested_by)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			staff.TenantID, a.CustomerID, o.PackID, o.Name, o.CreditCents, invoice.ID, a.UserID).Scan(&id); err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, staff, "print.credit_ordered", "print_credit_order", id); err != nil {
			return err
		}
		return settlePaidOrders(ctx, tx, staff, a.CustomerID)
	})
	if err != nil {
		return CreditOrder{}, err
	}
	account, err := GetCreditAccount(ctx, tx, a, a.CustomerID)
	if err != nil {
		return CreditOrder{}, err
	}
	for _, o := range account.Orders {
		if o.ID == id {
			return o, nil
		}
	}
	return CreditOrder{}, customers.ErrNotFound
}

// settlePaidOrders schreibt bezahlte (oder kostenlose) Käufe gut; mehrfach aufrufbar.
func settlePaidOrders(ctx context.Context, tx pgx.Tx, staff database.Actor, customer uuid.UUID) error {
	rows, err := tx.Query(ctx, `
SELECT o.id, o.credit_cents, coalesce(i.number, '')
FROM print_credit_orders o JOIN invoices i ON i.tenant_id = o.tenant_id AND i.id = o.invoice_id
WHERE o.tenant_id = $1 AND ($2 = '00000000-0000-0000-0000-000000000000'::uuid OR o.customer_id = $2)
  AND o.status = 'payment' AND (i.status = 'paid' OR i.gross_cents = 0)
FOR UPDATE OF o`, staff.TenantID, customer)
	if err != nil {
		return err
	}
	type paid struct {
		id      uuid.UUID
		credit  int64
		invoice string
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p paid, err error) {
		err = row.Scan(&p.id, &p.credit, &p.invoice)
		return p, err
	})
	if err != nil {
		return err
	}
	for _, o := range orders {
		var orderCustomer uuid.UUID
		if err := tx.QueryRow(ctx, `UPDATE print_credit_orders SET status = 'credited', credited_at = now()
WHERE tenant_id = $1 AND id = $2 RETURNING customer_id`, staff.TenantID, o.id).Scan(&orderCustomer); err != nil {
			return err
		}
		reference := "Kauf"
		if o.invoice != "" {
			reference = "Rechnung " + o.invoice
		}
		if _, err := applyLedger(ctx, tx, staff, orderCustomer, o.credit, "purchase", &o.id, nil, reference, ""); err != nil {
			return err
		}
	}
	return nil
}

// applyLedger bucht eine Bewegung und liefert den neuen Kontostand; ein negativer Stand wird
// von der Datenbank abgewiesen (ErrInsufficientCredit).
func applyLedger(ctx context.Context, tx pgx.Tx, staff database.Actor, customer uuid.UUID, amount int64, kind string, order, job *uuid.UUID, reference, note string) (int64, error) {
	if _, err := tx.Exec(ctx, `
INSERT INTO print_credit_balances (tenant_id, customer_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		staff.TenantID, customer); err != nil {
		return 0, err
	}
	var balance int64
	err := tx.QueryRow(ctx, `
UPDATE print_credit_balances SET balance_cents = balance_cents + $3, updated_at = now()
WHERE tenant_id = $1 AND customer_id = $2 RETURNING balance_cents`, staff.TenantID, customer, amount).Scan(&balance)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" {
		return 0, ErrInsufficientCredit
	}
	if err != nil {
		return 0, err
	}
	var createdBy *uuid.UUID
	if staff.UserID != uuid.Nil {
		createdBy = &staff.UserID
	}
	_, err = tx.Exec(ctx, `
INSERT INTO print_credit_ledger (tenant_id, customer_id, amount_cents, balance_after_cents, kind, order_id, job_id, reference, note, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		staff.TenantID, customer, amount, balance, kind, order, job, reference, note, createdBy)
	return balance, err
}

// ChargeCredit belastet das Guthaben für einen Druckauftrag (Betrag in Cent, positiv).
func ChargeCredit(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, cents int64, job *uuid.UUID, reference string) (int64, error) {
	if cents <= 0 {
		return 0, customers.ValidationError{"amount": "Betrag muss positiv sein."}
	}
	var balance int64
	err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		if err := settlePaidOrders(ctx, tx, staff, customer); err != nil {
			return err
		}
		var err error
		balance, err = applyLedger(ctx, tx, staff, customer, -cents, "job", nil, job, reference, "")
		return err
	})
	return balance, err
}

// CreditAdjustmentInput korrigiert das Guthaben manuell (Verwaltung), positiv oder negativ.
type CreditAdjustmentInput struct {
	AmountCents int64  `json:"amountCents"`
	Note        string `json:"note"`
}

// AdjustCredit bucht eine manuelle Korrektur mit Begründung.
func AdjustCredit(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, in CreditAdjustmentInput) (CreditAccount, error) {
	in.Note = strings.TrimSpace(in.Note)
	v := customers.ValidationError{}
	if in.AmountCents == 0 || in.AmountCents > 10000000 || in.AmountCents < -10000000 {
		v["amountCents"] = "Betrag ungleich 0 und höchstens 100.000 €."
	}
	if in.Note == "" || utf8.RuneCountInString(in.Note) > 500 {
		v["note"] = "Bitte eine Begründung mit höchstens 500 Zeichen angeben."
	}
	if len(v) > 0 {
		return CreditAccount{}, v
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE tenant_id = $1 AND id = $2)`, a.TenantID, customer).Scan(&exists); err != nil {
		return CreditAccount{}, err
	}
	if !exists {
		return CreditAccount{}, customers.ErrNotFound
	}
	if _, err := applyLedger(ctx, tx, a, customer, in.AmountCents, "adjustment", nil, nil, "Korrektur", in.Note); err != nil {
		if errors.Is(err, ErrInsufficientCredit) {
			return CreditAccount{}, customers.ValidationError{"amountCents": "Das Guthaben würde negativ."}
		}
		return CreditAccount{}, err
	}
	if err := database.Audit(ctx, tx, a, "print.credit_adjusted", "customer", customer); err != nil {
		return CreditAccount{}, err
	}
	return GetCreditAccount(ctx, tx, a, customer)
}

// GetCreditAccount liefert Kontostand, Käufe und die letzten Bewegungen; bezahlte Käufe werden
// dabei gutgeschrieben.
func GetCreditAccount(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (CreditAccount, error) {
	if a.IsPortal() {
		customer = a.CustomerID
	} else {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE tenant_id = $1 AND id = $2)`, a.TenantID, customer).Scan(&exists); err != nil {
			return CreditAccount{}, err
		}
		if !exists {
			return CreditAccount{}, customers.ErrNotFound
		}
	}
	if err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		return settlePaidOrders(ctx, tx, staff, customer)
	}); err != nil {
		return CreditAccount{}, err
	}
	out := CreditAccount{Orders: []CreditOrder{}, Ledger: []LedgerEntry{}}
	err := tx.QueryRow(ctx, `SELECT coalesce((SELECT balance_cents FROM print_credit_balances WHERE tenant_id = $1 AND customer_id = $2), 0)`,
		a.TenantID, customer).Scan(&out.BalanceCents)
	if err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, `
SELECT o.id, o.pack_id, o.name, o.credit_cents, o.status, o.invoice_id, coalesce(i.number, ''), o.created_at, o.credited_at
FROM print_credit_orders o LEFT JOIN invoices i ON i.tenant_id = o.tenant_id AND i.id = o.invoice_id
WHERE o.tenant_id = $1 AND o.customer_id = $2 ORDER BY o.created_at DESC, o.id DESC LIMIT 50`, a.TenantID, customer)
	if err != nil {
		return out, err
	}
	out.Orders, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (o CreditOrder, err error) {
		err = row.Scan(&o.ID, &o.PackID, &o.Name, &o.CreditCents, &o.Status, &o.InvoiceID, &o.InvoiceNumber, &o.CreatedAt, &o.CreditedAt)
		return o, err
	})
	if err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, `
SELECT id, amount_cents, balance_after_cents, kind, reference, note, job_id, created_at
FROM print_credit_ledger WHERE tenant_id = $1 AND customer_id = $2
ORDER BY created_at DESC, id DESC LIMIT 100`, a.TenantID, customer)
	if err != nil {
		return out, err
	}
	out.Ledger, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (e LedgerEntry, err error) {
		err = row.Scan(&e.ID, &e.AmountCents, &e.BalanceAfterCents, &e.Kind, &e.Reference, &e.Note, &e.JobID, &e.CreatedAt)
		return e, err
	})
	return out, err
}
