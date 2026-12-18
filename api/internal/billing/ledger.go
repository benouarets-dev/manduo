package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// InvoicePayment ist ein Eintrag im Zahlungsbuch einer Rechnung (Grundlage der EÜR nach dem
// Zuflussprinzip). Erstattungen haben einen negativen Betrag.
type InvoicePayment struct {
	ID          uuid.UUID `json:"id"`
	AmountCents int64     `json:"amountCents"`
	PaidOn      string    `json:"paidOn"`
	// Source: manual, bank, online, card, refund, adjustment (Ausgleich, etwa aus sevDesk) oder backfill (Altbestand).
	Source string `json:"source"`
	// Estimated: Datum nachträglich geschätzt; sollte geprüft werden.
	Estimated bool      `json:"estimated"`
	CreatedAt time.Time `json:"createdAt"`
}

// parsePaidOn prüft ein optionales Zahlungsdatum (YYYY-MM-DD); leer heißt „heute“.
func parsePaidOn(raw string, field string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	day, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, customers.ValidationError{field: "Bitte ein gültiges Datum angeben."}
	}
	if day.After(time.Now().In(berlin()).AddDate(0, 0, 1)) {
		return nil, customers.ValidationError{field: "Das Datum darf nicht in der Zukunft liegen."}
	}
	return &raw, nil
}

func berlin() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}

// bookInvoicePayment schreibt einen Zahlungseingang (negativ: Erstattung) ins Zahlungsbuch.
// Aufrufer buchen vor dem Ändern von invoices.paid_cents; sonst gleicht der Datenbank-Trigger
// mit einem geschätzten Eintrag aus. paidOn leer heißt heute (Berlin).
func bookInvoicePayment(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID, amount int64,
	paidOn *string, source string, bankTransaction, onlinePayment *uuid.UUID) error {
	if amount == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, bank_transaction_id, online_payment_id)
VALUES ($1, $2, $3, coalesce($4::text::date, (now() AT TIME ZONE 'Europe/Berlin')::date), $5, $6, $7)`,
		a.TenantID, invoice, amount, paidOn, source, bankTransaction, onlinePayment)
	return err
}

// ListInvoicePayments liefert das Zahlungsbuch einer Rechnung, älteste Zahlung zuerst.
func ListInvoicePayments(ctx context.Context, tx pgx.Tx, a database.Actor, invoice uuid.UUID) ([]InvoicePayment, error) {
	rows, err := tx.Query(ctx, `
SELECT id, amount_cents, to_char(paid_on, 'YYYY-MM-DD'), source, estimated, created_at
FROM invoice_payments
WHERE tenant_id = $1 AND invoice_id = $2
ORDER BY paid_on, created_at`, a.TenantID, invoice)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p InvoicePayment, err error) {
		err = row.Scan(&p.ID, &p.AmountCents, &p.PaidOn, &p.Source, &p.Estimated, &p.CreatedAt)
		return p, err
	})
	if out == nil {
		out = []InvoicePayment{}
	}
	return out, err
}

// SetInvoicePaymentDate korrigiert das Datum eines Zahlungseingangs (etwa einen geschätzten
// Altbestand); danach gilt es nicht mehr als geschätzt.
func SetInvoicePaymentDate(ctx context.Context, tx pgx.Tx, a database.Actor, invoice, payment uuid.UUID, paidOn string) (InvoicePayment, error) {
	day, err := parsePaidOn(paidOn, "paidOn")
	if err != nil {
		return InvoicePayment{}, err
	}
	if day == nil {
		return InvoicePayment{}, customers.ValidationError{"paidOn": "Bitte ein Datum angeben."}
	}
	var p InvoicePayment
	err = tx.QueryRow(ctx, `
UPDATE invoice_payments SET paid_on = $4::date, estimated = false
WHERE tenant_id = $1 AND invoice_id = $2 AND id = $3
RETURNING id, amount_cents, to_char(paid_on, 'YYYY-MM-DD'), source, estimated, created_at`,
		a.TenantID, invoice, payment, *day).Scan(&p.ID, &p.AmountCents, &p.PaidOn, &p.Source, &p.Estimated, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return InvoicePayment{}, customers.ErrNotFound
	}
	if err != nil {
		return InvoicePayment{}, err
	}
	_ = database.Audit(ctx, tx, a, "invoice.payment_dated", "invoice", invoice)
	return p, nil
}
