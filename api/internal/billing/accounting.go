package billing

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// PaymentAccount repräsentiert ein Zahlungskonto (Online-Bank, Verrechnung, Kasse).
type PaymentAccount struct {
	ID                  uuid.UUID `json:"id"`
	Name                string    `json:"name"`
	AccountType         string    `json:"accountType"` // online | clearing | cash
	IBAN                string    `json:"iban"`
	BIC                 string    `json:"bic"`
	BankName            string    `json:"bankName"`
	OpeningBalanceCents int64     `json:"openingBalanceCents"`
	BalanceCents        int64     `json:"balanceCents"`
	IsDefault           bool      `json:"isDefault"`
	CreatedAt           time.Time `json:"createdAt"`
}

type PaymentAccountInput struct {
	Name                string `json:"name"`
	AccountType         string `json:"accountType"`
	IBAN                string `json:"iban"`
	BIC                 string `json:"bic"`
	BankName            string `json:"bankName"`
	OpeningBalanceCents int64  `json:"openingBalanceCents"`
	IsDefault           bool   `json:"isDefault"`
}

type PaymentMethod struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"isDefault"`
	IsSystem  bool      `json:"isSystem"`
	CreatedAt time.Time `json:"createdAt"`
}

type PaymentMethodInput struct {
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

type CostCenter struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Number    string    `json:"number"`
	CreatedAt time.Time `json:"createdAt"`
}

type CostCenterInput struct {
	Name   string `json:"name"`
	Number string `json:"number"`
}

type AccountingParty struct {
	ID             uuid.UUID `json:"id"`
	Kind           string    `json:"kind"`
	Number         string    `json:"number"`
	Name           string    `json:"name"`
	DebtorNumber   string    `json:"debtorNumber"`
	CreditorNumber string    `json:"creditorNumber"`
	IsVendor       bool      `json:"isVendor"`
}

type AccountingPartyInput struct {
	DebtorNumber   string `json:"debtorNumber"`
	CreditorNumber string `json:"creditorNumber"`
	IsVendor       bool   `json:"isVendor"`
}

type BankTransaction struct {
	ID                 uuid.UUID  `json:"id"`
	PaymentAccountID   uuid.UUID  `json:"paymentAccountId"`
	PaymentAccountName string     `json:"paymentAccountName"`
	BookingDate        string     `json:"bookingDate"`
	Counterparty       string     `json:"counterparty"`
	Purpose            string     `json:"purpose"`
	AmountCents        int64      `json:"amountCents"`
	MatchedInvoiceID   *uuid.UUID `json:"matchedInvoiceId"`
	MatchedInvoiceNum  string     `json:"matchedInvoiceNumber,omitempty"`
	MatchedExpenseID   *uuid.UUID `json:"matchedExpenseId"`
	MatchedExpenseName string     `json:"matchedExpenseTitle,omitempty"`
	Matched            bool       `json:"matched"`
	// Kind: regular, transfer (Umbuchung, auch Abhebung/Einzahlung), private_withdrawal
	// (Privatentnahme) oder private_deposit (Privateinlage). Nur reguläre Buchungen brauchen einen Beleg.
	Kind string `json:"kind"`
	// TransferID verbindet Abgang und Zugang einer Umbuchung; TransferAccountName ist das Gegenkonto.
	TransferID          *uuid.UUID `json:"transferId,omitempty"`
	TransferAccountName string     `json:"transferAccountName,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	// BookedAt ist der Buchungszeitpunkt mit Uhrzeit, wenn der Kontoauszug ihn nennt.
	BookedAt *time.Time `json:"bookedAt"`
}

type BankTransactionInput struct {
	PaymentAccountID uuid.UUID `json:"paymentAccountId"`
	BookingDate      string    `json:"bookingDate"`
	Counterparty     string    `json:"counterparty"`
	Purpose          string    `json:"purpose"`
	AmountCents      int64     `json:"amountCents"`
	// Kind: regular (Standard), private_withdrawal oder private_deposit. Umbuchungen über TransferInput.
	Kind string `json:"kind"`
}

// TransferInput bucht Geld zwischen zwei eigenen Konten um, etwa eine Bargeldabhebung vom
// Geschäftskonto in die Kasse.
type TransferInput struct {
	FromAccountID uuid.UUID `json:"fromAccountId"`
	ToAccountID   uuid.UUID `json:"toAccountId"`
	BookingDate   string    `json:"bookingDate"`
	AmountCents   int64     `json:"amountCents"`
	Purpose       string    `json:"purpose"`
}

type BankTransactionMatchInput struct {
	InvoiceID *uuid.UUID `json:"invoiceId"`
	ExpenseID *uuid.UUID `json:"expenseId"`
}

var defaultPaymentAccounts = []PaymentAccountInput{
	{Name: "Geschäftskonto", AccountType: "bank", IsDefault: true},
	{Name: "Mollie", AccountType: "mollie"},
	{Name: "Stripe", AccountType: "stripe"},
	{Name: "Verrechnungskonto", AccountType: "clearing"},
	{Name: "Kasse", AccountType: "cash"},
}

var defaultPaymentMethods = []struct {
	Name      string
	IsDefault bool
}{
	{"SEPA Überweisung", true},
	{"SEPA Lastschrift", false},
	{"Stripe", false},
	{"Mollie", false},
	{"Bargeld", false},
	{"Schuldenausgleich zwischen beiden Parteien", false},
	{"Scheck", false},
	{"Online-Zahlung (z. B. PayPal)", false},
}

func seedPaymentAccountsIfEmpty(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM payment_accounts WHERE tenant_id = $1`, a.TenantID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		for _, acc := range defaultPaymentAccounts {
			if _, err := tx.Exec(ctx, `
INSERT INTO payment_accounts (tenant_id, name, account_type, is_default)
VALUES ($1, $2, $3, $4)`, a.TenantID, acc.Name, acc.AccountType, acc.IsDefault); err != nil {
				return err
			}
		}
		return nil
	}
	// Sicherstellen, dass Mollie & Stripe als Zahlungskonten verfügbar sind, sofern noch nicht angelegt.
	for _, provider := range []struct {
		name string
		typ  string
	}{
		{"Mollie", "mollie"},
		{"Stripe", "stripe"},
	} {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_accounts WHERE tenant_id = $1 AND (account_type = $2 OR lower(name) = lower($3)))`,
			a.TenantID, provider.typ, provider.name).Scan(&exists); err == nil && !exists {
			_, _ = tx.Exec(ctx, `INSERT INTO payment_accounts (tenant_id, name, account_type, is_default) VALUES ($1, $2, $3, false)`,
				a.TenantID, provider.name, provider.typ)
		}
	}
	return nil
}

func seedPaymentMethodsIfEmpty(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM payment_methods WHERE tenant_id = $1`, a.TenantID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		for _, m := range defaultPaymentMethods {
			if _, err := tx.Exec(ctx, `
INSERT INTO payment_methods (tenant_id, name, is_default, is_system)
VALUES ($1, $2, $3, true)`, a.TenantID, m.Name, m.IsDefault); err != nil {
				return err
			}
		}
		return nil
	}
	// Bestehende Mandanten um Stripe & Mollie ergänzen, falls noch nicht vorhanden.
	for _, name := range []string{"Stripe", "Mollie"} {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_methods WHERE tenant_id = $1 AND lower(name) = lower($2))`,
			a.TenantID, name).Scan(&exists); err == nil && !exists {
			_, _ = tx.Exec(ctx, `INSERT INTO payment_methods (tenant_id, name, is_default, is_system) VALUES ($1, $2, false, true)`,
				a.TenantID, name)
		}
	}
	return nil
}

func ListPaymentAccounts(ctx context.Context, tx pgx.Tx, a database.Actor) ([]PaymentAccount, error) {
	if err := seedPaymentAccountsIfEmpty(ctx, tx, a); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT pa.id, pa.name, pa.account_type, pa.iban, pa.bic, pa.bank_name,
       pa.opening_balance_cents,
       pa.opening_balance_cents + COALESCE((SELECT SUM(bt.amount_cents) FROM bank_transactions bt WHERE bt.tenant_id = pa.tenant_id AND bt.payment_account_id = pa.id), 0)::bigint,
       pa.is_default, pa.created_at
FROM payment_accounts pa
WHERE pa.tenant_id = $1
ORDER BY pa.is_default DESC, pa.created_at ASC, pa.name ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pa PaymentAccount, err error) {
		err = row.Scan(&pa.ID, &pa.Name, &pa.AccountType, &pa.IBAN, &pa.BIC, &pa.BankName,
			&pa.OpeningBalanceCents, &pa.BalanceCents, &pa.IsDefault, &pa.CreatedAt)
		return pa, err
	})
	if items == nil {
		items = []PaymentAccount{}
	}
	return items, err
}

func validatePaymentAccount(in *PaymentAccountInput) error {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Kontoname erforderlich (max. 120 Zeichen)."
	}
	in.AccountType = strings.TrimSpace(in.AccountType)
	if in.AccountType == "" {
		in.AccountType = "bank"
	}
	switch in.AccountType {
	case "bank", "online", "mollie", "stripe", "clearing", "cash":
	default:
		v["accountType"] = "Erlaubt sind bank, online, mollie, stripe, clearing oder cash."
	}
	in.IBAN = strings.TrimSpace(in.IBAN)
	in.BIC = strings.TrimSpace(in.BIC)
	in.BankName = strings.TrimSpace(in.BankName)
	if len(v) > 0 {
		return v
	}
	return nil
}

func CreatePaymentAccount(ctx context.Context, tx pgx.Tx, a database.Actor, in PaymentAccountInput) (PaymentAccount, error) {
	if err := validatePaymentAccount(&in); err != nil {
		return PaymentAccount{}, err
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE payment_accounts SET is_default = false WHERE tenant_id = $1`, a.TenantID); err != nil {
			return PaymentAccount{}, err
		}
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO payment_accounts (tenant_id, name, account_type, iban, bic, bank_name, opening_balance_cents, is_default)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		a.TenantID, in.Name, in.AccountType, in.IBAN, in.BIC, in.BankName, in.OpeningBalanceCents, in.IsDefault).Scan(&id)
	if err != nil {
		return PaymentAccount{}, err
	}
	_ = database.Audit(ctx, tx, a, "payment_account.created", "payment_account", id)
	return getPaymentAccount(ctx, tx, a, id)
}

func UpdatePaymentAccount(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in PaymentAccountInput) (PaymentAccount, error) {
	if err := validatePaymentAccount(&in); err != nil {
		return PaymentAccount{}, err
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE payment_accounts SET is_default = false WHERE tenant_id = $1 AND id <> $2`, a.TenantID, id); err != nil {
			return PaymentAccount{}, err
		}
	}
	tag, err := tx.Exec(ctx, `
UPDATE payment_accounts
SET name = $3, account_type = $4, iban = $5, bic = $6, bank_name = $7, opening_balance_cents = $8, is_default = $9
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Name, in.AccountType, in.IBAN, in.BIC, in.BankName, in.OpeningBalanceCents, in.IsDefault)
	if err != nil {
		return PaymentAccount{}, err
	}
	if tag.RowsAffected() == 0 {
		return PaymentAccount{}, customers.ErrNotFound
	}
	_ = database.Audit(ctx, tx, a, "payment_account.updated", "payment_account", id)
	return getPaymentAccount(ctx, tx, a, id)
}

func SetDefaultPaymentAccount(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (PaymentAccount, error) {
	if _, err := tx.Exec(ctx, `UPDATE payment_accounts SET is_default = false WHERE tenant_id = $1`, a.TenantID); err != nil {
		return PaymentAccount{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE payment_accounts SET is_default = true WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return PaymentAccount{}, err
	}
	if tag.RowsAffected() == 0 {
		return PaymentAccount{}, customers.ErrNotFound
	}
	return getPaymentAccount(ctx, tx, a, id)
}

func DeletePaymentAccount(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM payment_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "payment_account.deleted", "payment_account", id)
}

func getPaymentAccount(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (PaymentAccount, error) {
	var pa PaymentAccount
	err := tx.QueryRow(ctx, `
SELECT pa.id, pa.name, pa.account_type, pa.iban, pa.bic, pa.bank_name,
       pa.opening_balance_cents,
       pa.opening_balance_cents + COALESCE((SELECT SUM(bt.amount_cents) FROM bank_transactions bt WHERE bt.tenant_id = pa.tenant_id AND bt.payment_account_id = pa.id), 0)::bigint,
       pa.is_default, pa.created_at
FROM payment_accounts pa
WHERE pa.tenant_id = $1 AND pa.id = $2`, a.TenantID, id).Scan(
		&pa.ID, &pa.Name, &pa.AccountType, &pa.IBAN, &pa.BIC, &pa.BankName,
		&pa.OpeningBalanceCents, &pa.BalanceCents, &pa.IsDefault, &pa.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentAccount{}, customers.ErrNotFound
	}
	return pa, err
}

func ListPaymentMethods(ctx context.Context, tx pgx.Tx, a database.Actor) ([]PaymentMethod, error) {
	if err := seedPaymentMethodsIfEmpty(ctx, tx, a); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT id, name, is_default, is_system, created_at
FROM payment_methods
WHERE tenant_id = $1
ORDER BY is_default DESC, is_system DESC, created_at ASC, name ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m PaymentMethod, err error) {
		err = row.Scan(&m.ID, &m.Name, &m.IsDefault, &m.IsSystem, &m.CreatedAt)
		return m, err
	})
	if items == nil {
		items = []PaymentMethod{}
	}
	return items, err
}

func CreatePaymentMethod(ctx context.Context, tx pgx.Tx, a database.Actor, in PaymentMethodInput) (PaymentMethod, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		return PaymentMethod{}, customers.ValidationError{"name": "Bezeichnung erforderlich (max. 120 Zeichen)."}
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE payment_methods SET is_default = false WHERE tenant_id = $1`, a.TenantID); err != nil {
			return PaymentMethod{}, err
		}
	}
	var m PaymentMethod
	err := tx.QueryRow(ctx, `
INSERT INTO payment_methods (tenant_id, name, is_default, is_system)
VALUES ($1, $2, $3, false)
RETURNING id, name, is_default, is_system, created_at`, a.TenantID, in.Name, in.IsDefault).Scan(
		&m.ID, &m.Name, &m.IsDefault, &m.IsSystem, &m.CreatedAt)
	if err != nil {
		return PaymentMethod{}, err
	}
	_ = database.Audit(ctx, tx, a, "payment_method.created", "payment_method", m.ID)
	return m, nil
}

func SetDefaultPaymentMethod(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (PaymentMethod, error) {
	if _, err := tx.Exec(ctx, `UPDATE payment_methods SET is_default = false WHERE tenant_id = $1`, a.TenantID); err != nil {
		return PaymentMethod{}, err
	}
	var m PaymentMethod
	err := tx.QueryRow(ctx, `
UPDATE payment_methods SET is_default = true
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, is_default, is_system, created_at`, a.TenantID, id).Scan(
		&m.ID, &m.Name, &m.IsDefault, &m.IsSystem, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentMethod{}, customers.ErrNotFound
	}
	return m, err
}

func DeletePaymentMethod(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var isSystem bool
	err := tx.QueryRow(ctx, `SELECT is_system FROM payment_methods WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if isSystem {
		return customers.ValidationError{"id": "Standard-Zahlungsmethoden können nicht gelöscht werden."}
	}
	_, err = tx.Exec(ctx, `DELETE FROM payment_methods WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	return err
}

func ListCostCenters(ctx context.Context, tx pgx.Tx, a database.Actor) ([]CostCenter, error) {
	rows, err := tx.Query(ctx, `
SELECT id, name, number, created_at
FROM cost_centers
WHERE tenant_id = $1
ORDER BY number ASC, name ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (cc CostCenter, err error) {
		err = row.Scan(&cc.ID, &cc.Name, &cc.Number, &cc.CreatedAt)
		return cc, err
	})
	if items == nil {
		items = []CostCenter{}
	}
	return items, err
}

func CreateCostCenter(ctx context.Context, tx pgx.Tx, a database.Actor, in CostCenterInput) (CostCenter, error) {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	in.Number = strings.TrimSpace(in.Number)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Name erforderlich (max. 120 Zeichen)."
	}
	if utf8.RuneCountInString(in.Number) > 40 {
		v["number"] = "Nummer darf höchstens 40 Zeichen lang sein."
	}
	if len(v) > 0 {
		return CostCenter{}, v
	}
	var cc CostCenter
	err := tx.QueryRow(ctx, `
INSERT INTO cost_centers (tenant_id, name, number)
VALUES ($1, $2, $3)
RETURNING id, name, number, created_at`, a.TenantID, in.Name, in.Number).Scan(&cc.ID, &cc.Name, &cc.Number, &cc.CreatedAt)
	if err != nil {
		return CostCenter{}, err
	}
	_ = database.Audit(ctx, tx, a, "cost_center.created", "cost_center", cc.ID)
	return cc, nil
}

func UpdateCostCenter(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in CostCenterInput) (CostCenter, error) {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	in.Number = strings.TrimSpace(in.Number)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Name erforderlich (max. 120 Zeichen)."
	}
	if utf8.RuneCountInString(in.Number) > 40 {
		v["number"] = "Nummer darf höchstens 40 Zeichen lang sein."
	}
	if len(v) > 0 {
		return CostCenter{}, v
	}
	var cc CostCenter
	err := tx.QueryRow(ctx, `
UPDATE cost_centers SET name = $3, number = $4
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, number, created_at`, a.TenantID, id, in.Name, in.Number).Scan(&cc.ID, &cc.Name, &cc.Number, &cc.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CostCenter{}, customers.ErrNotFound
	}
	return cc, err
}

func DeleteCostCenter(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM cost_centers WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

func ListAccountingParties(ctx context.Context, tx pgx.Tx, a database.Actor, search, debtor, creditor string) ([]AccountingParty, error) {
	query := `
SELECT id, kind, number, display_name, debtor_number, creditor_number, is_vendor
FROM customers
WHERE tenant_id = $1 AND archived_at IS NULL
  AND (btrim(debtor_number) <> '' OR btrim(creditor_number) <> '')`
	args := []any{a.TenantID}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		query += ` AND (display_name ILIKE $` + itoa(len(args)) + ` OR number ILIKE $` + itoa(len(args)) + `)`
	}
	if d := strings.TrimSpace(debtor); d != "" {
		args = append(args, "%"+d+"%")
		query += ` AND debtor_number ILIKE $` + itoa(len(args))
	}
	if c := strings.TrimSpace(creditor); c != "" {
		args = append(args, "%"+c+"%")
		query += ` AND creditor_number ILIKE $` + itoa(len(args))
	}
	query += ` ORDER BY display_name ASC LIMIT 200`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p AccountingParty, err error) {
		err = row.Scan(&p.ID, &p.Kind, &p.Number, &p.Name, &p.DebtorNumber, &p.CreditorNumber, &p.IsVendor)
		return p, err
	})
	if items == nil {
		items = []AccountingParty{}
	}
	return items, err
}

func UpdateAccountingParty(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in AccountingPartyInput) (AccountingParty, error) {
	in.DebtorNumber = strings.TrimSpace(in.DebtorNumber)
	in.CreditorNumber = strings.TrimSpace(in.CreditorNumber)
	if utf8.RuneCountInString(in.DebtorNumber) > 40 || utf8.RuneCountInString(in.CreditorNumber) > 40 {
		return AccountingParty{}, customers.ValidationError{"debtorNumber": "Nummern dürfen höchstens 40 Zeichen lang sein."}
	}
	var p AccountingParty
	err := tx.QueryRow(ctx, `
UPDATE customers
SET debtor_number = $3, creditor_number = $4, is_vendor = $5
WHERE tenant_id = $1 AND id = $2
RETURNING id, kind, number, display_name, debtor_number, creditor_number, is_vendor`,
		a.TenantID, id, in.DebtorNumber, in.CreditorNumber, in.IsVendor).Scan(
		&p.ID, &p.Kind, &p.Number, &p.Name, &p.DebtorNumber, &p.CreditorNumber, &p.IsVendor)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountingParty{}, customers.ErrNotFound
	}
	return p, err
}

func ListBankTransactions(ctx context.Context, tx pgx.Tx, a database.Actor, accountID *uuid.UUID, unmatchedOnly bool, limit int) ([]BankTransaction, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := `
SELECT bt.id, bt.payment_account_id, pa.name, to_char(bt.booking_date, 'YYYY-MM-DD'),
       bt.counterparty, bt.purpose, bt.amount_cents,
       bt.matched_invoice_id, coalesce(i.number, ''),
       bt.matched_expense_id, coalesce(e.title, ''),
       (bt.matched_invoice_id IS NOT NULL OR bt.matched_expense_id IS NOT NULL OR bt.kind <> 'regular'),
       bt.kind, bt.transfer_id, coalesce(opa.name, ''),
       bt.created_at, bt.booked_at
FROM bank_transactions bt
JOIN payment_accounts pa ON pa.tenant_id = bt.tenant_id AND pa.id = bt.payment_account_id
LEFT JOIN invoices i ON i.tenant_id = bt.tenant_id AND i.id = bt.matched_invoice_id
LEFT JOIN expenses e ON e.tenant_id = bt.tenant_id AND e.id = bt.matched_expense_id
LEFT JOIN bank_transactions other ON other.tenant_id = bt.tenant_id AND other.transfer_id = bt.transfer_id AND other.id <> bt.id
LEFT JOIN payment_accounts opa ON opa.tenant_id = other.tenant_id AND opa.id = other.payment_account_id
WHERE bt.tenant_id = $1`
	args := []any{a.TenantID}
	if accountID != nil && *accountID != uuid.Nil {
		args = append(args, *accountID)
		query += ` AND bt.payment_account_id = $` + itoa(len(args))
	}
	if unmatchedOnly {
		query += ` AND bt.matched_invoice_id IS NULL AND bt.matched_expense_id IS NULL AND bt.kind = 'regular'`
	}
	args = append(args, limit)
	query += ` ORDER BY bt.booking_date DESC, bt.booked_at DESC NULLS LAST, bt.id DESC LIMIT $` + itoa(len(args))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t BankTransaction, err error) {
		err = row.Scan(
			&t.ID, &t.PaymentAccountID, &t.PaymentAccountName, &t.BookingDate,
			&t.Counterparty, &t.Purpose, &t.AmountCents,
			&t.MatchedInvoiceID, &t.MatchedInvoiceNum,
			&t.MatchedExpenseID, &t.MatchedExpenseName,
			&t.Matched, &t.Kind, &t.TransferID, &t.TransferAccountName, &t.CreatedAt, &t.BookedAt,
		)
		return t, err
	})
	if items == nil {
		items = []BankTransaction{}
	}
	return items, err
}

func CreateBankTransaction(ctx context.Context, tx pgx.Tx, a database.Actor, in BankTransactionInput) (BankTransaction, error) {
	v := customers.ValidationError{}
	in.Counterparty = strings.TrimSpace(in.Counterparty)
	in.Purpose = strings.TrimSpace(in.Purpose)
	if in.Counterparty == "" || utf8.RuneCountInString(in.Counterparty) > 160 {
		v["counterparty"] = "Auftraggeber / Empfänger erforderlich."
	}
	if in.BookingDate == "" {
		in.BookingDate = time.Now().In(berlinTZ).Format(time.DateOnly)
	} else if d, err := time.Parse(time.DateOnly, in.BookingDate); err != nil || d.Year() < 2000 || d.Year() > 2200 {
		v["bookingDate"] = "Ungültiges Buchungsdatum."
	}
	if in.PaymentAccountID == uuid.Nil {
		// Fallback auf Standardkonto.
		if err := seedPaymentAccountsIfEmpty(ctx, tx, a); err != nil {
			return BankTransaction{}, err
		}
		_ = tx.QueryRow(ctx, `SELECT id FROM payment_accounts WHERE tenant_id = $1 ORDER BY is_default DESC, created_at ASC LIMIT 1`, a.TenantID).Scan(&in.PaymentAccountID)
	}
	if in.PaymentAccountID == uuid.Nil {
		v["paymentAccountId"] = "Bitte ein Zahlungskonto auswählen."
	}
	switch in.Kind {
	case "", "regular":
		in.Kind = "regular"
	case "private_withdrawal":
		if in.AmountCents >= 0 {
			v["amountCents"] = "Eine Privatentnahme ist ein Abgang (negativer Betrag)."
		}
	case "private_deposit":
		if in.AmountCents <= 0 {
			v["amountCents"] = "Eine Privateinlage ist ein Zugang (positiver Betrag)."
		}
	default:
		v["kind"] = "Unbekannte Buchungsart. Umbuchungen über /v1/bank-transactions/transfer anlegen."
	}
	if in.AmountCents == 0 {
		v["amountCents"] = "Betrag darf nicht 0 sein."
	}
	if len(v) > 0 {
		return BankTransaction{}, v
	}

	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO bank_transactions (tenant_id, payment_account_id, booking_date, counterparty, purpose, amount_cents, kind)
VALUES ($1, $2, $3::date, $4, $5, $6, $7)
RETURNING id`, a.TenantID, in.PaymentAccountID, in.BookingDate, in.Counterparty, in.Purpose, in.AmountCents, in.Kind).Scan(&id)
	if err != nil {
		return BankTransaction{}, err
	}
	_ = database.Audit(ctx, tx, a, "bank_transaction.created", "bank_transaction", id)
	list, err := ListBankTransactions(ctx, tx, a, nil, false, 1)
	if err != nil {
		return BankTransaction{}, err
	}
	for _, it := range list {
		if it.ID == id {
			return it, nil
		}
	}
	return BankTransaction{ID: id}, nil
}

func MatchBankTransaction(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in BankTransactionMatchInput) (BankTransaction, error) {
	var amt int64
	var kind, booked string
	if err := tx.QueryRow(ctx, `SELECT amount_cents, kind, to_char(booking_date, 'YYYY-MM-DD') FROM bank_transactions WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&amt, &kind, &booked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BankTransaction{}, customers.ErrNotFound
		}
		return BankTransaction{}, err
	}
	if kind != "regular" {
		return BankTransaction{}, customers.ValidationError{"kind": "Umbuchungen, Privatentnahmen und -einlagen brauchen keinen Beleg."}
	}
	var invID, expID *uuid.UUID
	if in.InvoiceID != nil && *in.InvoiceID != uuid.Nil {
		invID = in.InvoiceID
		inv, err := GetInvoice(ctx, tx, a, *invID)
		if err != nil {
			return BankTransaction{}, err
		}
		if inv.SubscriptionInvoice && !inv.SEPATransferAllowed {
			return BankTransaction{}, ErrSubscriptionOnlineOnly
		}
		if amt > 0 && inv.Issuer == "manduo" && (inv.Status == "open" || inv.Status == "partially_paid") && inv.GrossCents > inv.PaidCents {
			if _, err := recordPayment(ctx, tx, a, *invID, PaymentInput{AmountCents: min(amt, inv.GrossCents-inv.PaidCents), PaidOn: booked}, "bank", &id); err != nil {
				return BankTransaction{}, err
			}
		}
	} else if in.ExpenseID != nil && *in.ExpenseID != uuid.Nil {
		expID = in.ExpenseID
		// Bezahlt am Buchungstag (Abfluss für die EÜR); ersetzt auch ein geschätztes Datum.
		_, _ = tx.Exec(ctx, `
UPDATE expenses SET status = 'paid', paid_on = $3::date, paid_on_estimated = false
WHERE tenant_id = $1 AND id = $2 AND (status = 'open' OR paid_on IS NULL OR paid_on_estimated)`, a.TenantID, *expID, booked)
	}
	_, err := tx.Exec(ctx, `
UPDATE bank_transactions
SET matched_invoice_id = $3, matched_expense_id = $4
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, invID, expID)
	if err != nil {
		return BankTransaction{}, err
	}
	_ = database.Audit(ctx, tx, a, "bank_transaction.matched", "bank_transaction", id)
	items, err := ListBankTransactions(ctx, tx, a, nil, false, 200)
	if err != nil {
		return BankTransaction{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return BankTransaction{}, customers.ErrNotFound
}

func DeleteBankTransaction(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	// Eine Umbuchung wird immer mit Abgang und Zugang gelöscht.
	tag, err := tx.Exec(ctx, `
DELETE FROM bank_transactions
WHERE tenant_id = $1 AND (id = $2 OR transfer_id = (SELECT transfer_id FROM bank_transactions WHERE tenant_id = $1 AND id = $2))`,
		a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

// CreateTransfer bucht Geld zwischen zwei eigenen Konten um: ein Abgang auf dem einen, ein
// Zugang auf dem anderen Konto. Beides ist kein Aufwand oder Ertrag und braucht keinen Beleg.
func CreateTransfer(ctx context.Context, tx pgx.Tx, a database.Actor, in TransferInput) ([]BankTransaction, error) {
	v := customers.ValidationError{}
	in.Purpose = strings.TrimSpace(in.Purpose)
	if in.FromAccountID == uuid.Nil {
		v["fromAccountId"] = "Bitte das abgebende Konto wählen."
	}
	if in.ToAccountID == uuid.Nil {
		v["toAccountId"] = "Bitte das empfangende Konto wählen."
	} else if in.ToAccountID == in.FromAccountID {
		v["toAccountId"] = "Abgebendes und empfangendes Konto müssen sich unterscheiden."
	}
	if in.AmountCents <= 0 {
		v["amountCents"] = "Betrag muss größer als 0 sein."
	}
	if utf8.RuneCountInString(in.Purpose) > 300 {
		v["purpose"] = "Höchstens 300 Zeichen."
	}
	if in.BookingDate == "" {
		in.BookingDate = time.Now().In(berlinTZ).Format(time.DateOnly)
	} else if d, err := time.Parse(time.DateOnly, in.BookingDate); err != nil || d.Year() < 2000 || d.Year() > 2200 {
		v["bookingDate"] = "Ungültiges Buchungsdatum."
	}
	if len(v) > 0 {
		return nil, v
	}
	names := map[uuid.UUID]string{}
	rows, err := tx.Query(ctx, `SELECT id, name FROM payment_accounts WHERE tenant_id = $1 AND id = ANY($2)`,
		a.TenantID, []uuid.UUID{in.FromAccountID, in.ToAccountID})
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		names[id] = name
	}
	rows.Close()
	if names[in.FromAccountID] == "" || names[in.ToAccountID] == "" {
		return nil, customers.ValidationError{"toAccountId": "Konto nicht gefunden."}
	}
	purpose := in.Purpose
	if purpose == "" {
		purpose = "Umbuchung"
	}
	transfer := uuid.Must(uuid.NewV7())
	legs := []struct {
		account uuid.UUID
		other   string
		amount  int64
	}{
		{in.FromAccountID, names[in.ToAccountID], -in.AmountCents},
		{in.ToAccountID, names[in.FromAccountID], in.AmountCents},
	}
	ids := map[uuid.UUID]bool{}
	for _, leg := range legs {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
INSERT INTO bank_transactions (tenant_id, payment_account_id, booking_date, counterparty, purpose, amount_cents, kind, transfer_id)
VALUES ($1, $2, $3::date, $4, $5, $6, 'transfer', $7)
RETURNING id`, a.TenantID, leg.account, in.BookingDate, leg.other, purpose, leg.amount, transfer).Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	if err := database.Audit(ctx, tx, a, "bank_transaction.transfer_created", "bank_transaction", transfer); err != nil {
		return nil, err
	}
	all, err := ListBankTransactions(ctx, tx, a, nil, false, 200)
	if err != nil {
		return nil, err
	}
	out := []BankTransaction{}
	for _, t := range all {
		if ids[t.ID] {
			out = append(out, t)
		}
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// BankTransactionKindInput stellt eine Buchung um: regular, private_deposit (Privateinlage) oder
// private_withdrawal (Privatentnahme).
type BankTransactionKindInput struct {
	Kind string `json:"kind"`
}

// SetBankTransactionKind markiert eine Buchung als privat oder wieder als normale Zahlung. Eine
// zugeordnete Buchung muss erst gelöst werden; eine Umbuchung nur, wenn sie keine Gegenbuchung hat.
func SetBankTransactionKind(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in BankTransactionKindInput) (BankTransaction, error) {
	var (
		amount     int64
		kind       string
		transferID *uuid.UUID
		matched    bool
	)
	err := tx.QueryRow(ctx, `
SELECT amount_cents, kind, transfer_id, matched_invoice_id IS NOT NULL OR matched_expense_id IS NOT NULL
FROM bank_transactions WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id).Scan(&amount, &kind, &transferID, &matched)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankTransaction{}, customers.ErrNotFound
	}
	if err != nil {
		return BankTransaction{}, err
	}
	switch {
	case in.Kind != "regular" && in.Kind != "private_deposit" && in.Kind != "private_withdrawal":
		return BankTransaction{}, customers.ValidationError{"kind": "Unbekannte Buchungsart."}
	case in.Kind == "private_deposit" && amount <= 0:
		return BankTransaction{}, customers.ValidationError{"kind": "Eine Privateinlage ist ein Zugang."}
	case in.Kind == "private_withdrawal" && amount >= 0:
		return BankTransaction{}, customers.ValidationError{"kind": "Eine Privatentnahme ist ein Abgang."}
	case matched:
		return BankTransaction{}, customers.ValidationError{"kind": "Bitte zuerst die Zuordnung lösen."}
	}
	if transferID != nil {
		var legs int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM bank_transactions WHERE tenant_id = $1 AND transfer_id = $2`, a.TenantID, *transferID).Scan(&legs); err != nil {
			return BankTransaction{}, err
		}
		if legs > 1 {
			return BankTransaction{}, customers.ValidationError{"kind": "Die Umbuchung hat eine Gegenbuchung auf einem anderen Konto und lässt sich nicht einzeln umstellen."}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET kind = $3, transfer_id = NULL WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Kind); err != nil {
		return BankTransaction{}, err
	}
	_ = database.Audit(ctx, tx, a, "bank_transaction.kind_changed", "bank_transaction", id)
	items, err := ListBankTransactions(ctx, tx, a, nil, false, 200)
	if err != nil {
		return BankTransaction{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return BankTransaction{ID: id, Kind: in.Kind}, nil
}
