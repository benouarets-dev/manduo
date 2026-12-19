package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ExpenseItem beschreibt eine einzelne Buchungsposition eines Belegs.
type ExpenseItem struct {
	Category    string `json:"category"`
	AccountCode string `json:"accountCode,omitempty"`
	Description string `json:"description"`
	NetCents    int64  `json:"netCents"`
	TaxRate     int64  `json:"taxRate"`
	TaxCents    int64  `json:"taxCents"`
	GrossCents  int64  `json:"grossCents"`
}

// Expense repräsentiert eine erfasste Betriebsausgabe oder sonstige Einnahme (Beleg).
type Expense struct {
	ID               uuid.UUID  `json:"id"`
	VoucherType      string     `json:"voucherType"` // expense | income
	Title            string     `json:"title"`
	Vendor           string     `json:"vendor"`
	Category         string     `json:"category"`
	ExpenseDate      string     `json:"expenseDate"`
	DeliveryDate     *string    `json:"deliveryDate"`
	DueDate          *string    `json:"dueDate"`
	CostCenterID     *uuid.UUID `json:"costCenterId"`
	CostCenterName   string     `json:"costCenterName,omitempty"`
	PaymentAccountID *uuid.UUID `json:"paymentAccountId"`
	// PaidPrivately: aus privatem Geld bezahlt (Privateinlage), ohne betriebliches Konto.
	PaidPrivately bool          `json:"paidPrivately"`
	Tags          []string      `json:"tags"`
	Items         []ExpenseItem `json:"items"`
	NetCents      int64         `json:"netCents"`
	TaxRate       int64         `json:"taxRate"`
	TaxCents      int64         `json:"taxCents"`
	GrossCents    int64         `json:"grossCents"`
	Status        string        `json:"status"` // draft | open | paid
	// PaidOn: Tag der Bezahlung (Abfluss bzw. Zufluss für die EÜR), nur bei Status paid.
	PaidOn *string `json:"paidOn"`
	// PaidOnEstimated: Datum nachträglich geschätzt (Altbestand); sollte geprüft werden.
	PaidOnEstimated bool `json:"paidOnEstimated"`
	// DiscountRate: Skontosatz in Basispunkten (200 = 2 %), gültig bis DiscountUntil.
	DiscountRate  int64   `json:"discountRate"`
	DiscountUntil *string `json:"discountUntil"`
	// DunningLevel: höchste eingegangene Mahnstufe (0 = keine Mahnung).
	DunningLevel    int       `json:"dunningLevel"`
	Reference       string    `json:"reference"`
	Note            string    `json:"note"`
	HasReceipt      bool      `json:"hasReceipt"`
	ReceiptFilename string    `json:"receiptFilename,omitempty"`
	ReceiptMime     string    `json:"receiptMime,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

// ExpenseInput legt einen neuen Beleg an oder aktualisiert ihn.
type ExpenseInput struct {
	VoucherType      string        `json:"voucherType"`
	Title            string        `json:"title"`
	Vendor           string        `json:"vendor"`
	Category         string        `json:"category"`
	ExpenseDate      string        `json:"expenseDate"`
	DeliveryDate     *string       `json:"deliveryDate"`
	DueDate          *string       `json:"dueDate"`
	CostCenterID     *uuid.UUID    `json:"costCenterId"`
	PaymentAccountID *uuid.UUID    `json:"paymentAccountId"`
	PaidPrivately    bool          `json:"paidPrivately"`
	Tags             []string      `json:"tags"`
	Items            []ExpenseItem `json:"items"`
	NetCents         int64         `json:"netCents"`
	TaxRate          int64         `json:"taxRate"`
	Status           string        `json:"status"`
	// PaidOn: Tag der Bezahlung (YYYY-MM-DD); leer heißt Belegdatum bzw. bisheriges Datum.
	PaidOn string `json:"paidOn,omitempty"`
	// DiscountRate: Skontosatz in Basispunkten (200 = 2 %); DiscountUntil: letzter Tag dafür.
	DiscountRate  int64   `json:"discountRate"`
	DiscountUntil *string `json:"discountUntil"`
	Reference     string  `json:"reference"`
	Note          string  `json:"note"`
}

const selectExpense = `
SELECT e.id, e.voucher_type, e.title, e.vendor, e.category,
       to_char(e.expense_date, 'YYYY-MM-DD'),
       to_char(e.delivery_date, 'YYYY-MM-DD'),
       to_char(e.due_date, 'YYYY-MM-DD'),
       e.cost_center_id, coalesce(cc.name, ''), e.payment_account_id, e.paid_privately,
       e.tags, e.items, e.net_cents, e.tax_rate, e.tax_cents, e.gross_cents,
       e.status, to_char(e.paid_on, 'YYYY-MM-DD'), e.paid_on_estimated,
       e.discount_rate, to_char(e.discount_until, 'YYYY-MM-DD'),
       coalesce((SELECT max(d.level) FROM expense_dunnings d WHERE d.tenant_id = e.tenant_id AND d.expense_id = e.id), 0)::int,
       e.reference, e.note,
       (e.receipt_key IS NOT NULL OR (e.receipt_data IS NOT NULL AND octet_length(e.receipt_data) > 0)),
       e.receipt_filename, e.receipt_mime, e.created_at
FROM expenses e
LEFT JOIN cost_centers cc ON cc.tenant_id = e.tenant_id AND cc.id = e.cost_center_id
WHERE e.tenant_id = $1`

func scanExpense(row pgx.CollectableRow) (e Expense, err error) {
	var itemsRaw []byte
	err = row.Scan(
		&e.ID, &e.VoucherType, &e.Title, &e.Vendor, &e.Category,
		&e.ExpenseDate, &e.DeliveryDate, &e.DueDate,
		&e.CostCenterID, &e.CostCenterName, &e.PaymentAccountID, &e.PaidPrivately,
		&e.Tags, &itemsRaw, &e.NetCents, &e.TaxRate, &e.TaxCents, &e.GrossCents,
		&e.Status, &e.PaidOn, &e.PaidOnEstimated,
		&e.DiscountRate, &e.DiscountUntil, &e.DunningLevel,
		&e.Reference, &e.Note,
		&e.HasReceipt, &e.ReceiptFilename, &e.ReceiptMime, &e.CreatedAt,
	)
	if err != nil {
		return e, err
	}
	if e.Tags == nil {
		e.Tags = []string{}
	}
	if len(itemsRaw) > 0 {
		_ = json.Unmarshal(itemsRaw, &e.Items)
	}
	if e.Items == nil {
		e.Items = []ExpenseItem{}
	}
	return e, nil
}

// ListExpenses liefert erfasste Belege (optional nach Jahr gefiltert).
func ListExpenses(ctx context.Context, tx pgx.Tx, a database.Actor, year int, limit int) ([]Expense, error) {
	return ListExpensesFiltered(ctx, tx, a, year, "", limit)
}

// ListExpensesFiltered liefert Belege nach Jahr und Status; offene Belege (status "open") sind
// nach Fälligkeit sortiert, damit die dringendsten Zahlungen oben stehen.
func ListExpensesFiltered(ctx context.Context, tx pgx.Tx, a database.Actor, year int, status string, limit int) ([]Expense, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := selectExpense
	args := []any{a.TenantID}
	if year > 0 {
		args = append(args, year)
		query += ` AND EXTRACT(YEAR FROM e.expense_date)::int = $` + strconv.Itoa(len(args))
	}
	order := ` ORDER BY e.expense_date DESC, e.id DESC`
	if status != "" {
		args = append(args, status)
		query += ` AND e.status = $` + strconv.Itoa(len(args))
		if status == "open" {
			order = ` ORDER BY e.due_date NULLS LAST, e.expense_date DESC, e.id DESC`
		}
	}
	args = append(args, limit)
	query += order + ` LIMIT $` + strconv.Itoa(len(args))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanExpense)
	if items == nil {
		items = []Expense{}
	}
	return items, err
}

func normalizeExpenseInput(in *ExpenseInput) ([]ExpenseItem, int64, int64, int64, error) {
	v := customers.ValidationError{}
	in.VoucherType = strings.TrimSpace(in.VoucherType)
	if in.VoucherType == "" {
		in.VoucherType = "expense"
	}
	if in.VoucherType != "expense" && in.VoucherType != "income" {
		v["voucherType"] = "Erlaubt sind expense oder income."
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Vendor = strings.TrimSpace(in.Vendor)
	in.Reference = strings.TrimSpace(in.Reference)
	if in.Title == "" {
		if in.Vendor != "" && in.Reference != "" {
			in.Title = in.Vendor + " · " + in.Reference
		} else if in.Vendor != "" {
			in.Title = in.Vendor
		} else if in.Reference != "" {
			in.Title = "Beleg " + in.Reference
		}
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 160 {
		v["title"] = "Bezeichnung erforderlich (max. 160 Zeichen)."
	}
	if utf8.RuneCountInString(in.Vendor) > 160 {
		v["vendor"] = "Lieferant darf höchstens 160 Zeichen lang sein."
	}
	in.Category = strings.TrimSpace(in.Category)
	if in.Category == "" {
		in.Category = "Sonstiges"
	} else if utf8.RuneCountInString(in.Category) > 80 {
		v["category"] = "Kategorie darf höchstens 80 Zeichen lang sein."
	}
	if in.ExpenseDate == "" {
		in.ExpenseDate = time.Now().In(berlinTZ).Format(time.DateOnly)
	} else if d, err := time.Parse(time.DateOnly, in.ExpenseDate); err != nil || d.Year() < 2000 || d.Year() > 2200 {
		v["expenseDate"] = "Bitte ein gültiges Belegdatum angeben."
	}
	if in.DeliveryDate != nil && strings.TrimSpace(*in.DeliveryDate) != "" {
		s := strings.TrimSpace(*in.DeliveryDate)
		if d, err := time.Parse(time.DateOnly, s); err != nil || d.Year() < 2000 || d.Year() > 2200 {
			v["deliveryDate"] = "Ungültiges Lieferdatum."
		} else {
			in.DeliveryDate = &s
		}
	} else {
		in.DeliveryDate = nil
	}
	if in.DueDate != nil && strings.TrimSpace(*in.DueDate) != "" {
		s := strings.TrimSpace(*in.DueDate)
		if d, err := time.Parse(time.DateOnly, s); err != nil || d.Year() < 2000 || d.Year() > 2200 {
			v["dueDate"] = "Ungültiges Fälligkeitsdatum."
		} else {
			in.DueDate = &s
		}
	} else {
		in.DueDate = nil
	}
	if in.DiscountRate < 0 || in.DiscountRate > 2000 {
		v["discountRate"] = "Skonto zwischen 0 und 20 %."
	}
	if in.DiscountUntil != nil && strings.TrimSpace(*in.DiscountUntil) != "" {
		s := strings.TrimSpace(*in.DiscountUntil)
		if d, err := time.Parse(time.DateOnly, s); err != nil || d.Year() < 2000 || d.Year() > 2200 {
			v["discountUntil"] = "Ungültiges Skontodatum."
		} else {
			in.DiscountUntil = &s
		}
	} else {
		in.DiscountUntil = nil
	}
	if in.DiscountRate == 0 {
		in.DiscountUntil = nil
	}
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "paid"
	}
	if in.Status != "draft" && in.Status != "open" && in.Status != "paid" {
		v["status"] = "Erlaubt sind draft, open oder paid."
	}
	// Privat bezahlt heißt: bereits beglichen, ohne betriebliches Zahlungskonto.
	if in.PaidPrivately {
		in.PaymentAccountID = nil
		if in.Status == "open" {
			in.Status = "paid"
		}
	}
	if utf8.RuneCountInString(in.Reference) > 120 {
		v["reference"] = "Belegnummer darf höchstens 120 Zeichen lang sein."
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		v["note"] = "Notiz darf höchstens 500 Zeichen lang sein."
	}

	var cleanTags []string
	seenTag := map[string]bool{}
	for _, rawTag := range in.Tags {
		t := strings.TrimSpace(rawTag)
		if t == "" || seenTag[strings.ToLower(t)] {
			continue
		}
		seenTag[strings.ToLower(t)] = true
		if utf8.RuneCountInString(t) <= 40 {
			cleanTags = append(cleanTags, t)
		}
	}
	if cleanTags == nil {
		cleanTags = []string{}
	}
	in.Tags = cleanTags

	var (
		items      []ExpenseItem
		netSum     int64
		taxSum     int64
		grossSum   int64
		primaryTax = in.TaxRate
	)
	if len(in.Items) > 0 {
		for _, raw := range in.Items {
			cat := strings.TrimSpace(raw.Category)
			if cat == "" {
				cat = in.Category
			}
			if raw.NetCents < 0 {
				v["netCents"] = "Betrag darf nicht negativ sein."
				continue
			}
			rate := raw.TaxRate
			if rate != 0 && rate != 700 && rate != 1900 {
				v["taxRate"] = "Erlaubt sind 0 %, 7 % oder 19 %."
				continue
			}
			tc := taxOn(raw.NetCents, rate)
			gc := raw.NetCents + tc
			items = append(items, ExpenseItem{
				Category:    cat,
				Description: strings.TrimSpace(raw.Description),
				NetCents:    raw.NetCents,
				TaxRate:     rate,
				TaxCents:    tc,
				GrossCents:  gc,
			})
			netSum += raw.NetCents
			taxSum += tc
			grossSum += gc
		}
		if len(items) > 0 {
			in.Category = items[0].Category
			primaryTax = items[0].TaxRate
		}
	} else {
		if in.NetCents < 0 {
			v["netCents"] = "Betrag darf nicht negativ sein."
		}
		if in.TaxRate != 0 && in.TaxRate != 700 && in.TaxRate != 1900 {
			v["taxRate"] = "Erlaubt sind 0 %, 7 % oder 19 %."
		}
		netSum = in.NetCents
		taxSum = taxOn(in.NetCents, in.TaxRate)
		grossSum = netSum + taxSum
		items = []ExpenseItem{{
			Category:    in.Category,
			Description: in.Note,
			NetCents:    netSum,
			TaxRate:     in.TaxRate,
			TaxCents:    taxSum,
			GrossCents:  grossSum,
		}}
	}
	in.TaxRate = primaryTax

	if len(v) > 0 {
		return nil, 0, 0, 0, v
	}
	return items, netSum, taxSum, grossSum, nil
}

// CreateExpense erfasst einen neuen Beleg (Ausgabe oder Einnahme, auch als Entwurf).
func CreateExpense(ctx context.Context, tx pgx.Tx, a database.Actor, in ExpenseInput) (Expense, error) {
	items, netCents, taxCents, grossCents, err := normalizeExpenseInput(&in)
	if err != nil {
		return Expense{}, err
	}
	paidOn, err := parsePaidOn(in.PaidOn, "paidOn")
	if err != nil {
		return Expense{}, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Expense{}, err
	}
	var createdBy *uuid.UUID
	if a.UserID != uuid.Nil {
		id := a.UserID
		createdBy = &id
	}

	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO expenses (
  tenant_id, voucher_type, title, vendor, category, expense_date, delivery_date, due_date,
  cost_center_id, payment_account_id, tags, items,
  net_cents, tax_rate, tax_cents, gross_cents, status, reference, note, created_by, paid_privately, paid_on,
  discount_rate, discount_until
) VALUES (
  $1, $2, $3, $4, $5, $6::date, $7::text::date, $8::text::date,
  $9, $10, $11, $12,
  $13, $14, $15, $16, $17, $18, $19, $20, $21,
  CASE WHEN $17 = 'paid' THEN coalesce($22::text::date, $6::date) END,
  $23, $24::text::date
) RETURNING id`,
		a.TenantID, in.VoucherType, in.Title, in.Vendor, in.Category, in.ExpenseDate, in.DeliveryDate, in.DueDate,
		in.CostCenterID, in.PaymentAccountID, in.Tags, itemsJSON,
		netCents, in.TaxRate, taxCents, grossCents, in.Status, in.Reference, in.Note, createdBy, in.PaidPrivately, paidOn,
		in.DiscountRate, in.DiscountUntil,
	).Scan(&id)
	if err != nil {
		return Expense{}, err
	}
	if err := database.Audit(ctx, tx, a, "expense.created", "expense", id); err != nil {
		return Expense{}, err
	}
	return GetExpense(ctx, tx, a, id)
}

func GetExpense(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Expense, error) {
	rows, err := tx.Query(ctx, selectExpense+` AND e.id = $2`, a.TenantID, id)
	if err != nil {
		return Expense{}, err
	}
	exp, err := pgx.CollectExactlyOneRow(rows, scanExpense)
	if errors.Is(err, pgx.ErrNoRows) {
		return Expense{}, customers.ErrNotFound
	}
	return exp, err
}

// UpdateExpense aktualisiert einen Beleg (z. B. Entwurf fertigstellen oder Status ändern).
func UpdateExpense(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ExpenseInput) (Expense, error) {
	items, netCents, taxCents, grossCents, err := normalizeExpenseInput(&in)
	if err != nil {
		return Expense{}, err
	}
	paidOn, err := parsePaidOn(in.PaidOn, "paidOn")
	if err != nil {
		return Expense{}, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Expense{}, err
	}
	tag, err := tx.Exec(ctx, `
UPDATE expenses
SET voucher_type = $3, title = $4, vendor = $5, category = $6,
    expense_date = $7::date, delivery_date = $8::text::date, due_date = $9::text::date,
    cost_center_id = $10, payment_account_id = $11, tags = $12, items = $13,
    net_cents = $14, tax_rate = $15, tax_cents = $16, gross_cents = $17,
    status = $18, reference = $19, note = $20, paid_privately = $21,
    paid_on = CASE WHEN $18 = 'paid' THEN coalesce($22::text::date, paid_on, $7::date) END,
    paid_on_estimated = $18 = 'paid' AND $22::text IS NULL AND paid_on_estimated,
    discount_rate = $23, discount_until = $24::text::date
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.VoucherType, in.Title, in.Vendor, in.Category,
		in.ExpenseDate, in.DeliveryDate, in.DueDate,
		in.CostCenterID, in.PaymentAccountID, in.Tags, itemsJSON,
		netCents, in.TaxRate, taxCents, grossCents, in.Status, in.Reference, in.Note, in.PaidPrivately, paidOn,
		in.DiscountRate, in.DiscountUntil)
	if err != nil {
		return Expense{}, err
	}
	if tag.RowsAffected() == 0 {
		return Expense{}, customers.ErrNotFound
	}
	_ = database.Audit(ctx, tx, a, "expense.updated", "expense", id)
	return GetExpense(ctx, tx, a, id)
}

// UploadExpenseReceipt speichert die gescannte/hochgeladene Belegdatei (PDF, Bild, XML) am Beleg.
func UploadExpenseReceipt(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, filename, mimeType string, data []byte) (Expense, error) {
	if len(data) == 0 || len(data) > 10<<20 {
		return Expense{}, customers.ValidationError{"file": "Datei muss zwischen 1 Byte und 10 MB groß sein."}
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = "beleg.pdf"
	}
	mimeType = strings.TrimSpace(mimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	data, key := blobs.Offload(ctx, a.TenantID, "receipts", data, mimeType)
	tag, err := tx.Exec(ctx, `
UPDATE expenses
SET receipt_filename = $3, receipt_mime = $4, receipt_data = $5, receipt_key = $6
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, filename, mimeType, data, key)
	if err != nil {
		return Expense{}, err
	}
	if tag.RowsAffected() == 0 {
		return Expense{}, customers.ErrNotFound
	}
	return GetExpense(ctx, tx, a, id)
}

// GetExpenseReceipt liefert die gespeicherte Belegdatei zum Anzeigen/Herunterladen.
func GetExpenseReceipt(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (filename, mimeType string, data []byte, err error) {
	var key *string
	err = tx.QueryRow(ctx, `
SELECT receipt_filename, receipt_mime, receipt_data, receipt_key
FROM expenses
WHERE tenant_id = $1 AND id = $2 AND (receipt_data IS NOT NULL OR receipt_key IS NOT NULL)`, a.TenantID, id).Scan(&filename, &mimeType, &data, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, customers.ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	data, err = blobs.Resolve(ctx, data, key)
	return filename, mimeType, data, err
}

// DeleteExpense entfernt eine Betriebsausgabe.
func DeleteExpense(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM expenses WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "expense.deleted", "expense", id)
}
