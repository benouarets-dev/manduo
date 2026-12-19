package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// dunningFeeCategory ist die Kategorie für Mahngebühren (Nebenkosten des Geldverkehrs, SKR04 6855).
const dunningFeeCategory = "Kontoführung & Transaktionskosten"

// ExpenseDunning ist eine eingegangene Mahnung zu einer Ausgabe.
type ExpenseDunning struct {
	ID              uuid.UUID  `json:"id"`
	Level           int        `json:"level"`
	DunningDate     string     `json:"dunningDate"`
	DueDate         *string    `json:"dueDate"`
	PreviousDueDate *string    `json:"previousDueDate"`
	FeeCents        int64      `json:"feeCents"`
	FeeExpenseID    *uuid.UUID `json:"feeExpenseId"`
	Reference       string     `json:"reference"`
	FileName        string     `json:"fileName"`
	HasFile         bool       `json:"hasFile"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// DunningInput beschreibt eine eingegangene Mahnung.
type DunningInput struct {
	Level       int    `json:"level"`
	DunningDate string `json:"dunningDate"`
	// DueDate: neue Frist aus der Mahnung; leer lässt die Fälligkeit unverändert.
	DueDate   string `json:"dueDate"`
	FeeCents  int64  `json:"feeCents"`
	Reference string `json:"reference"`
}

// DunningCandidate ist eine Ausgabe, zu der eine hochgeladene Mahnung passen könnte.
type DunningCandidate struct {
	Expense Expense `json:"expense"`
	// Reasons: reference (Rechnungsnummer), vendor (Lieferant), amount (Betrag).
	Reasons []string `json:"reasons"`
}

// FindDunningCandidates sucht Ausgaben, zu denen eine Mahnung gehört: zuerst über die
// Rechnungsnummer, dann über Lieferant und Betrag (Mahnbetrag abzüglich Gebühren).
func FindDunningCandidates(ctx context.Context, tx pgx.Tx, a database.Actor, reference, vendor string, amountCents, feeCents int64) ([]DunningCandidate, error) {
	ref := normalizeRef(reference)
	vendorKey := strings.ToLower(strings.TrimSpace(vendor))
	if first, _, ok := strings.Cut(vendorKey, " "); ok && utf8.RuneCountInString(first) >= 4 {
		vendorKey = first
	}
	if ref == "" && vendorKey == "" {
		return []DunningCandidate{}, nil
	}
	invoiceAmount := amountCents - feeCents
	rows, err := tx.Query(ctx, selectExpense+`
  AND e.voucher_type = 'expense'
  AND e.status IN ('open', 'draft', 'paid')
  -- Gebühren früherer Mahnungen sind keine gemahnten Rechnungen.
  AND NOT EXISTS (SELECT 1 FROM expense_dunnings fd WHERE fd.tenant_id = e.tenant_id AND fd.fee_expense_id = e.id)
  AND (($2 <> '' AND regexp_replace(lower(e.reference), '[^a-z0-9]', '', 'g') = $2)
    OR ($3 <> '' AND lower(e.vendor) LIKE '%' || $3 || '%'))
ORDER BY ($2 <> '' AND regexp_replace(lower(e.reference), '[^a-z0-9]', '', 'g') = $2) DESC,
         (e.status = 'open') DESC,
         ($4 > 0 AND e.gross_cents IN ($4, $5)) DESC,
         e.expense_date DESC
LIMIT 5`, a.TenantID, ref, vendorKey, invoiceAmount, amountCents)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanExpense)
	if err != nil {
		return nil, err
	}
	out := []DunningCandidate{}
	for _, e := range items {
		reasons := []string{}
		if ref != "" && normalizeRef(e.Reference) == ref {
			reasons = append(reasons, "reference")
		}
		if vendorKey != "" && strings.Contains(strings.ToLower(e.Vendor), vendorKey) {
			reasons = append(reasons, "vendor")
		}
		if invoiceAmount > 0 && (e.GrossCents == invoiceAmount || e.GrossCents == amountCents) {
			reasons = append(reasons, "amount")
		}
		// Nur über den Lieferanten gefunden und weder Betrag noch Nummer passen: zu unsicher.
		if len(reasons) == 1 && reasons[0] == "vendor" && amountCents > 0 {
			continue
		}
		out = append(out, DunningCandidate{Expense: e, Reasons: reasons})
	}
	return out, nil
}

func normalizeRef(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// RecordDunning hängt eine eingegangene Mahnung an eine Ausgabe: Die Fälligkeit rückt auf die
// neue Frist, Mahngebühren werden als eigene offene Ausgabe gebucht.
func RecordDunning(ctx context.Context, tx pgx.Tx, a database.Actor, expenseID uuid.UUID, in DunningInput, filename, mimeType string, data []byte) (ExpenseDunning, error) {
	v := customers.ValidationError{}
	if in.Level == 0 {
		in.Level = 1
	}
	if in.Level < 1 || in.Level > 9 {
		v["level"] = "Mahnstufe zwischen 1 und 9."
	}
	today := time.Now().In(berlinTZ).Format(time.DateOnly)
	if in.DunningDate == "" {
		in.DunningDate = today
	} else if _, err := time.Parse(time.DateOnly, in.DunningDate); err != nil {
		v["dunningDate"] = "Bitte ein gültiges Datum angeben."
	}
	var due *string
	if s := strings.TrimSpace(in.DueDate); s != "" {
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			v["dueDate"] = "Bitte ein gültiges Datum angeben."
		} else {
			due = &s
		}
	}
	if in.FeeCents < 0 || in.FeeCents > 100_000_00 {
		v["feeCents"] = "Gebühren dürfen nicht negativ sein."
	}
	in.Reference = strings.TrimSpace(in.Reference)
	if utf8.RuneCountInString(in.Reference) > 120 {
		v["reference"] = "Höchstens 120 Zeichen."
	}
	if len(data) > 10<<20 {
		v["file"] = "Datei darf höchstens 10 MB groß sein."
	}
	if len(v) > 0 {
		return ExpenseDunning{}, v
	}

	var (
		vendor, title, status string
		previousDue           *string
	)
	err := tx.QueryRow(ctx, `
SELECT vendor, title, status, to_char(due_date, 'YYYY-MM-DD')
FROM expenses WHERE tenant_id = $1 AND id = $2 AND voucher_type = 'expense'
FOR UPDATE`, a.TenantID, expenseID).Scan(&vendor, &title, &status, &previousDue)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExpenseDunning{}, customers.ErrNotFound
	}
	if err != nil {
		return ExpenseDunning{}, err
	}

	var feeExpense *uuid.UUID
	if in.FeeCents > 0 {
		feeTitle := fmt.Sprintf("Mahngebühr (%d. Mahnung)", in.Level)
		items, _ := json.Marshal([]ExpenseItem{{
			Category: dunningFeeCategory, Description: "Mahngebühr zu " + title,
			NetCents: in.FeeCents, GrossCents: in.FeeCents,
		}})
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
INSERT INTO expenses (tenant_id, voucher_type, title, vendor, category, expense_date, due_date, items,
  net_cents, tax_rate, tax_cents, gross_cents, status, reference, note, created_by)
VALUES ($1, 'expense', $2, $3, $4, $5::date, $6::text::date, $7, $8, 0, 0, $8, 'open', $9, $10, $11)
RETURNING id`,
			a.TenantID, truncateRunes(feeTitle, 160), vendor, dunningFeeCategory, in.DunningDate, due, items,
			in.FeeCents, in.Reference, truncateRunes("Aus Mahnung zu „"+title+"“", 500), nullUser(a)).Scan(&id); err != nil {
			return ExpenseDunning{}, err
		}
		feeExpense = &id
		_ = database.Audit(ctx, tx, a, "expense.created", "expense", id)
	}

	var fileData []byte
	var fileKey *string
	filename, mimeType = strings.TrimSpace(filename), strings.TrimSpace(mimeType)
	if len(data) > 0 {
		if filename == "" {
			filename = "mahnung.pdf"
		}
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		fileData, fileKey = blobs.Offload(ctx, a.TenantID, "expense-dunnings", data, mimeType)
	} else {
		filename, mimeType = "", ""
	}

	var d ExpenseDunning
	err = tx.QueryRow(ctx, `
INSERT INTO expense_dunnings (tenant_id, expense_id, level, dunning_date, due_date, previous_due_date,
  fee_cents, fee_expense_id, reference, file_name, file_mime, file_data, file_key)
VALUES ($1, $2, $3, $4::date, $5::text::date, $6::text::date, $7, $8, $9, $10, $11, $12, $13)
RETURNING `+dunningColumns,
		a.TenantID, expenseID, in.Level, in.DunningDate, due, previousDue,
		in.FeeCents, feeExpense, in.Reference, filename, mimeType, fileData, fileKey).Scan(dunningDest(&d)...)
	if err != nil {
		return ExpenseDunning{}, err
	}
	// Die neue Frist gilt; ein Entwurf wird mit der Mahnung zur offenen Ausgabe.
	if _, err := tx.Exec(ctx, `
UPDATE expenses SET due_date = coalesce($3::text::date, due_date),
  status = CASE WHEN status = 'draft' THEN 'open' ELSE status END
WHERE tenant_id = $1 AND id = $2`, a.TenantID, expenseID, due); err != nil {
		return ExpenseDunning{}, err
	}
	// Eine neue Frist darf wieder gemeldet werden.
	if due != nil {
		if _, err := database.ClearNotificationMark(ctx, tx, a.TenantID, "expense.due:"+expenseID.String()+":"+*due); err != nil {
			return ExpenseDunning{}, err
		}
	}
	if err := database.Audit(ctx, tx, a, "expense.dunning_recorded", "expense", expenseID); err != nil {
		return ExpenseDunning{}, err
	}
	return d, nil
}

const dunningColumns = `id, level, to_char(dunning_date, 'YYYY-MM-DD'), to_char(due_date, 'YYYY-MM-DD'),
  to_char(previous_due_date, 'YYYY-MM-DD'), fee_cents, fee_expense_id, reference, file_name,
  (file_data IS NOT NULL OR file_key IS NOT NULL), created_at`

func dunningDest(d *ExpenseDunning) []any {
	return []any{&d.ID, &d.Level, &d.DunningDate, &d.DueDate, &d.PreviousDueDate, &d.FeeCents,
		&d.FeeExpenseID, &d.Reference, &d.FileName, &d.HasFile, &d.CreatedAt}
}

// ListDunnings liefert die Mahnungen einer Ausgabe, älteste zuerst.
func ListDunnings(ctx context.Context, tx pgx.Tx, a database.Actor, expenseID uuid.UUID) ([]ExpenseDunning, error) {
	rows, err := tx.Query(ctx, `SELECT `+dunningColumns+` FROM expense_dunnings
WHERE tenant_id = $1 AND expense_id = $2 ORDER BY dunning_date, created_at`, a.TenantID, expenseID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (d ExpenseDunning, err error) {
		err = r.Scan(dunningDest(&d)...)
		return d, err
	})
	if out == nil {
		out = []ExpenseDunning{}
	}
	return out, err
}

// GetDunningFile liefert die Datei einer Mahnung.
func GetDunningFile(ctx context.Context, tx pgx.Tx, a database.Actor, expenseID, dunningID uuid.UUID) (filename, mimeType string, data []byte, err error) {
	var key *string
	err = tx.QueryRow(ctx, `
SELECT file_name, file_mime, file_data, file_key FROM expense_dunnings
WHERE tenant_id = $1 AND expense_id = $2 AND id = $3 AND (file_data IS NOT NULL OR file_key IS NOT NULL)`,
		a.TenantID, expenseID, dunningID).Scan(&filename, &mimeType, &data, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, customers.ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	data, err = blobs.Resolve(ctx, data, key)
	return filename, mimeType, data, err
}

// DeleteDunning entfernt eine irrtümlich zugeordnete Mahnung. Die frühere Fälligkeit kehrt
// zurück, wenn diese Mahnung die letzte war; eine noch offene Gebühren-Ausgabe entfällt mit.
func DeleteDunning(ctx context.Context, tx pgx.Tx, a database.Actor, expenseID, dunningID uuid.UUID) error {
	var (
		previousDue *string
		feeExpense  *uuid.UUID
		latest      bool
	)
	err := tx.QueryRow(ctx, `
DELETE FROM expense_dunnings d WHERE tenant_id = $1 AND expense_id = $2 AND id = $3
RETURNING to_char(previous_due_date, 'YYYY-MM-DD'), fee_expense_id,
  NOT EXISTS (SELECT 1 FROM expense_dunnings o WHERE o.tenant_id = d.tenant_id AND o.expense_id = d.expense_id
              AND o.id <> d.id AND (o.dunning_date, o.created_at) > (d.dunning_date, d.created_at))`,
		a.TenantID, expenseID, dunningID).Scan(&previousDue, &feeExpense, &latest)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if latest && previousDue != nil {
		if _, err := tx.Exec(ctx, `UPDATE expenses SET due_date = $3::date WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, expenseID, *previousDue); err != nil {
			return err
		}
	}
	if feeExpense != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM expenses WHERE tenant_id = $1 AND id = $2 AND status = 'open'`,
			a.TenantID, *feeExpense); err != nil {
			return err
		}
	}
	return database.Audit(ctx, tx, a, "expense.dunning_deleted", "expense", expenseID)
}

// DuePayables meldet offene Ausgaben: drei Tage vor Fälligkeit, bei Überfälligkeit (bis 14 Tage
// danach; ältere Rückstände gelten als bekannt) und zwei Tage vor Ablauf des Skontos. Jede
// Meldung kommt je Frist nur einmal.
func DuePayables(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error {
	today := now.In(berlinTZ).Format(time.DateOnly)
	rows, err := tx.Query(ctx, `
SELECT e.id, e.title, e.vendor, e.gross_cents, e.discount_rate,
       to_char(e.due_date, 'YYYY-MM-DD'), to_char(e.discount_until, 'YYYY-MM-DD'),
       coalesce((SELECT max(d.level) FROM expense_dunnings d WHERE d.tenant_id = e.tenant_id AND d.expense_id = e.id), 0)::int
FROM expenses e
WHERE e.tenant_id = $1 AND e.voucher_type = 'expense' AND e.status = 'open'
  AND ((e.due_date BETWEEN $2::date - 14 AND $2::date + 3)
    OR (e.discount_rate > 0 AND e.discount_until BETWEEN $2::date AND $2::date + 2))`, a.TenantID, today)
	if err != nil {
		return err
	}
	type payable struct {
		id                 uuid.UUID
		title, vendor      string
		gross, rate        int64
		due, discountUntil *string
		dunningLevel       int
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p payable, err error) {
		err = r.Scan(&p.id, &p.title, &p.vendor, &p.gross, &p.rate, &p.due, &p.discountUntil, &p.dunningLevel)
		return p, err
	})
	if err != nil {
		return err
	}
	for _, p := range items {
		href := "/expenses?open=" + p.id.String()
		who := p.title
		if p.vendor != "" && !strings.Contains(p.title, p.vendor) {
			who = p.vendor + " · " + p.title
		}
		if p.discountUntil != nil && *p.discountUntil >= today && p.rate > 0 {
			saving := (p.gross*p.rate + 5000) / 10000
			body := fmt.Sprintf("%s: %s Skonto (%s) bei Zahlung bis %s.", who, percentLabel(p.rate), euroLabel(saving), germanDate(*p.discountUntil))
			if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "expense.discount:"+p.id.String()+":"+*p.discountUntil,
				"expense.discount", "Skonto läuft ab: "+p.title, body, href); err != nil {
				return err
			}
		}
		if p.due == nil {
			continue
		}
		suffix := ""
		if p.dunningLevel > 0 {
			suffix = fmt.Sprintf(" Bereits %d. Mahnung erhalten.", p.dunningLevel)
		}
		switch {
		case *p.due < today:
			body := fmt.Sprintf("%s: %s, fällig seit %s.%s", who, euroLabel(p.gross), germanDate(*p.due), suffix)
			if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "expense.overdue:"+p.id.String()+":"+*p.due,
				"expense.overdue", "Zahlung überfällig: "+p.title, body, href); err != nil {
				return err
			}
		default:
			when := "am " + germanDate(*p.due)
			if *p.due == today {
				when = "heute"
			}
			body := fmt.Sprintf("%s: %s, fällig %s.%s", who, euroLabel(p.gross), when, suffix)
			if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "expense.due:"+p.id.String()+":"+*p.due,
				"expense.due", "Zahlung fällig: "+p.title, body, href); err != nil {
				return err
			}
		}
	}
	return nil
}

func germanDate(iso string) string {
	if t, err := time.Parse(time.DateOnly, iso); err == nil {
		return t.Format("02.01.2006")
	}
	return iso
}

func percentLabel(bp int64) string {
	s := strconv.FormatInt(bp/100, 10)
	if frac := bp % 100; frac != 0 {
		s += "," + strings.TrimRight(fmt.Sprintf("%02d", frac), "0")
	}
	return s + " %"
}

// euroLabel formatiert Cent-Beträge deutsch („1.234,50 €“).
func euroLabel(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	digits := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(d)
	}
	out := fmt.Sprintf("%s,%02d €", b.String(), cents%100)
	if neg {
		return "-" + out
	}
	return out
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func nullUser(a database.Actor) *uuid.UUID {
	if a.UserID == uuid.Nil {
		return nil
	}
	id := a.UserID
	return &id
}

// SetDunningFile speichert die Datei (PDF, Bild) einer Mahnung.
func SetDunningFile(ctx context.Context, tx pgx.Tx, a database.Actor, expenseID, dunningID uuid.UUID, filename, mimeType string, data []byte) (ExpenseDunning, error) {
	if len(data) == 0 || len(data) > 10<<20 {
		return ExpenseDunning{}, customers.ValidationError{"file": "Datei muss zwischen 1 Byte und 10 MB groß sein."}
	}
	filename, mimeType = strings.TrimSpace(filename), strings.TrimSpace(mimeType)
	if filename == "" {
		filename = "mahnung.pdf"
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	fileData, fileKey := blobs.Offload(ctx, a.TenantID, "expense-dunnings", data, mimeType)
	var d ExpenseDunning
	err := tx.QueryRow(ctx, `
UPDATE expense_dunnings SET file_name = $4, file_mime = $5, file_data = $6, file_key = $7
WHERE tenant_id = $1 AND expense_id = $2 AND id = $3
RETURNING `+dunningColumns, a.TenantID, expenseID, dunningID, filename, mimeType, fileData, fileKey).Scan(dunningDest(&d)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExpenseDunning{}, customers.ErrNotFound
	}
	return d, err
}
