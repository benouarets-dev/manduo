package sales

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

var (
	ErrWithdrawalNotApplicable = errors.New("withdrawal only applies to consumer orders")
	ErrWithdrawalExpired       = errors.New("withdrawal period has expired")
	ErrAlreadyWithdrawn        = errors.New("order already withdrawn")
	ErrWithdrawalStepRequired  = errors.New("withdrawal step 1 confirmation required")
)

const (
	withdrawalDays         = 14
	withdrawalStepLifetime = 30 * time.Minute
)

type WithdrawalPrepareInput struct {
	Reason string `json:"reason"`
}

type WithdrawalConfirmInput struct {
	WithdrawalID uuid.UUID `json:"withdrawalId"`
}

type Withdrawal struct {
	WithdrawalID       uuid.UUID  `json:"withdrawalId"`
	OrderID            uuid.UUID  `json:"orderId"`
	OrderNumber        string     `json:"orderNumber"`
	OrderTitle         string     `json:"orderTitle"`
	Status             string     `json:"status"`
	CustomerName       string     `json:"customerName"`
	ContactEmail       string     `json:"contactEmail"`
	Reason             string     `json:"reason"`
	AcceptedAt         time.Time  `json:"acceptedAt"`
	WithdrawalDeadline time.Time  `json:"withdrawalDeadline"`
	ExpiresAt          time.Time  `json:"expiresAt"`
	ConfirmedAt        *time.Time `json:"confirmedAt,omitempty"`
	ReceiptCode        *string    `json:"receiptCode,omitempty"`
	ReceiptHash        *string    `json:"receiptHash,omitempty"`
}

// PrepareWithdrawal startet Stufe 1 der zweistufigen elektronischen B2C-Widerrufsfunktion (§ 356a BGB).
func PrepareWithdrawal(ctx context.Context, tx pgx.Tx, a database.Actor, orderID uuid.UUID, in WithdrawalPrepareInput) (Withdrawal, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if !validText(in.Reason, 1000) {
		return Withdrawal{}, customers.ValidationError{"reason": "Höchstens 1000 Zeichen."}
	}
	var (
		customerID   uuid.UUID
		customerKind customers.Kind
		customerName string
		orderNumber  string
		orderTitle   string
		acceptedAt   time.Time
		withdrawnAt  *time.Time
		contactEmail string
	)
	err := tx.QueryRow(ctx, `
SELECT o.customer_id, c.kind, c.display_name, o.number, v.title, o.accepted_at, o.withdrawn_at,
       coalesce(nullif(k.email, ''), c.email)
FROM orders o
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision
JOIN contacts k ON k.tenant_id = o.tenant_id AND k.id = $3
WHERE o.tenant_id = $1 AND o.id = $2 FOR UPDATE OF o`, a.TenantID, orderID, a.ContactID).
		Scan(&customerID, &customerKind, &customerName, &orderNumber, &orderTitle, &acceptedAt, &withdrawnAt, &contactEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return Withdrawal{}, customers.ErrNotFound
	}
	if err != nil {
		return Withdrawal{}, err
	}
	if customerKind != customers.Person {
		return Withdrawal{}, ErrWithdrawalNotApplicable
	}
	if withdrawnAt != nil {
		return Withdrawal{}, ErrAlreadyWithdrawn
	}
	deadline := acceptedAt.AddDate(0, 0, withdrawalDays)
	if time.Now().UTC().After(deadline) {
		return Withdrawal{}, ErrWithdrawalExpired
	}
	expiresAt := time.Now().UTC().Add(withdrawalStepLifetime).Truncate(time.Second)
	var wid uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO order_withdrawals (
  tenant_id, customer_id, order_id, contact_id, status, reason, customer_name, contact_email, expires_at
) VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7, $8) RETURNING id`,
		a.TenantID, customerID, orderID, a.ContactID, in.Reason, customerName, contactEmail, expiresAt).Scan(&wid); err != nil {
		return Withdrawal{}, err
	}
	return Withdrawal{
		WithdrawalID:       wid,
		OrderID:            orderID,
		OrderNumber:        orderNumber,
		OrderTitle:         orderTitle,
		Status:             "pending",
		CustomerName:       customerName,
		ContactEmail:       contactEmail,
		Reason:             in.Reason,
		AcceptedAt:         acceptedAt,
		WithdrawalDeadline: deadline,
		ExpiresAt:          expiresAt,
	}, nil
}

// ConfirmWithdrawal schließt Stufe 2 („Widerruf bestätigen“) verbindlich ab und erzeugt eine Eingangsbestätigung.
func ConfirmWithdrawal(ctx context.Context, tx pgx.Tx, a database.Actor, orderID uuid.UUID, in WithdrawalConfirmInput) (Withdrawal, error) {
	if in.WithdrawalID == uuid.Nil {
		return Withdrawal{}, ErrWithdrawalStepRequired
	}
	var (
		customerID   uuid.UUID
		customerKind customers.Kind
		orderNumber  string
		orderTitle   string
		acceptedAt   time.Time
		withdrawnAt  *time.Time
		status       string
		reason       string
		customerName string
		contactEmail string
		expiresAt    time.Time
	)
	err := tx.QueryRow(ctx, `
SELECT o.customer_id, c.kind, o.number, v.title, o.accepted_at, o.withdrawn_at,
       w.status, w.reason, w.customer_name, w.contact_email, w.expires_at
FROM order_withdrawals w
JOIN orders o ON o.tenant_id = w.tenant_id AND o.id = w.order_id
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision
WHERE w.tenant_id = $1 AND w.id = $2 AND w.order_id = $3 AND w.contact_id = $4
FOR UPDATE OF o, w`, a.TenantID, in.WithdrawalID, orderID, a.ContactID).
		Scan(&customerID, &customerKind, &orderNumber, &orderTitle, &acceptedAt, &withdrawnAt,
			&status, &reason, &customerName, &contactEmail, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Withdrawal{}, ErrWithdrawalStepRequired
	}
	if err != nil {
		return Withdrawal{}, err
	}
	if customerKind != customers.Person {
		return Withdrawal{}, ErrWithdrawalNotApplicable
	}
	if withdrawnAt != nil || status == "confirmed" {
		return Withdrawal{}, ErrAlreadyWithdrawn
	}
	deadline := acceptedAt.AddDate(0, 0, withdrawalDays)
	now := time.Now().UTC().Truncate(time.Microsecond)
	if now.After(deadline) {
		return Withdrawal{}, ErrWithdrawalExpired
	}
	if now.After(expiresAt) {
		return Withdrawal{}, ErrWithdrawalStepRequired
	}

	receiptCode, err := database.Number(ctx, tx, a, "WD")
	if err != nil {
		return Withdrawal{}, err
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%s|%s|%s|%s",
		receiptCode, orderNumber, customerName, contactEmail, now.Format(time.RFC3339Nano), reason))
	receiptHash := hex.EncodeToString(sum[:])

	if _, err := tx.Exec(ctx, `
UPDATE order_withdrawals
SET status = 'confirmed', confirmed_at = $3, receipt_code = $4, receipt_hash = $5
WHERE tenant_id = $1 AND id = $2`, a.TenantID, in.WithdrawalID, now, receiptCode, sum[:]); err != nil {
		return Withdrawal{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET withdrawn_at = $3 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, orderID, now); err != nil {
		return Withdrawal{}, err
	}
	if err := database.Audit(ctx, tx, a, "order.withdrawn", "order", orderID); err != nil {
		return Withdrawal{}, err
	}
	if err := notifyStaff(ctx, tx, a, "order.withdrawn",
		"Widerruf eingegangen",
		fmt.Sprintf("%s hat Auftrag %s elektronisch widerrufen (Eingangsbestätigung %s).", customerName, orderNumber, receiptCode),
		"/orders"); err != nil {
		return Withdrawal{}, err
	}
	return Withdrawal{
		WithdrawalID:       in.WithdrawalID,
		OrderID:            orderID,
		OrderNumber:        orderNumber,
		OrderTitle:         orderTitle,
		Status:             "confirmed",
		CustomerName:       customerName,
		ContactEmail:       contactEmail,
		Reason:             reason,
		AcceptedAt:         acceptedAt,
		WithdrawalDeadline: deadline,
		ExpiresAt:          expiresAt,
		ConfirmedAt:        &now,
		ReceiptCode:        &receiptCode,
		ReceiptHash:        &receiptHash,
	}, nil
}

// WithdrawalReceiptPDF erzeugt die Eingangsbestätigung des elektronischen Widerrufs als PDF (§ 356a Abs. 3 BGB).
func WithdrawalReceiptPDF(ctx context.Context, tx pgx.Tx, a database.Actor, orderID uuid.UUID) (filename string, pdf []byte, err error) {
	var (
		tenantName   string
		orderNumber  string
		orderTitle   string
		customerName string
		contactEmail string
		reason       string
		receiptCode  string
		receiptHash  []byte
		acceptedAt   time.Time
		confirmedAt  time.Time
	)
	err = tx.QueryRow(ctx, `
SELECT t.name, o.number, v.title, w.customer_name, w.contact_email, w.reason,
       w.receipt_code, w.receipt_hash, o.accepted_at, w.confirmed_at
FROM order_withdrawals w
JOIN orders o ON o.tenant_id = w.tenant_id AND o.id = w.order_id
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision
JOIN tenants t ON t.id = w.tenant_id
WHERE w.tenant_id = $1 AND w.order_id = $2 AND w.status = 'confirmed'`, a.TenantID, orderID).
		Scan(&tenantName, &orderNumber, &orderTitle, &customerName, &contactEmail, &reason,
			&receiptCode, &receiptHash, &acceptedAt, &confirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, customers.ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}

	loc, _ := time.LoadLocation("Europe/Berlin")
	if loc == nil {
		loc = time.UTC
	}

	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle("Widerrufsbestätigung "+receiptCode, true)
	p.SetAuthor(tenantName, true)
	p.SetMargins(18, 18, 18)
	pdfstyle.RegisterDocumentFonts(p)
	p.AddPage()

	p.SetFont(pdfstyle.FontFamily, "B", 10)
	p.SetTextColor(33, 83, 140)
	p.CellFormat(174, 6, tenantName, "", 1, "L", false, 0, "")
	p.Ln(3)
	p.SetFont(pdfstyle.FontFamily, "B", 20)
	p.SetTextColor(22, 33, 47)
	p.CellFormat(174, 11, "Eingangsbestätigung Ihres Widerrufs", "", 1, "L", false, 0, "")
	p.SetFont(pdfstyle.FontFamily, "", 10)
	p.SetTextColor(58, 72, 91)
	p.MultiCell(174, 5.5, "Gemäß § 356a Abs. 3 BGB bestätigen wir den elektronischen Eingang Ihrer Widerrufserklärung auf einem dauerhaften Datenträger.", "", "L", false)
	p.Ln(6)

	rows := [][2]string{
		{"Bestätigungsnummer", receiptCode},
		{"Eingangszeitpunkt (CET/CEST)", confirmedAt.In(loc).Format("02.01.2006 15:04:05 MST")},
		{"Eingangszeitpunkt (UTC)", confirmedAt.UTC().Format(time.RFC3339)},
		{"Auftragsnummer", orderNumber},
		{"Auftragsgegenstand", orderTitle},
		{"Auftrag erteilt am", acceptedAt.In(loc).Format("02.01.2006 15:04:05 MST")},
		{"Verbraucher / Kunde", customerName},
		{"E-Mail-Adresse", contactEmail},
		{"Prüfsumme (SHA-256)", hex.EncodeToString(receiptHash)},
	}
	if reason != "" {
		rows = append(rows, [2]string{"Angegebener Hinweis", reason})
	}
	for _, r := range rows {
		p.SetFont(pdfstyle.FontFamily, "B", 9.5)
		p.SetTextColor(58, 72, 91)
		p.CellFormat(58, 7, r[0], "", 0, "L", false, 0, "")
		p.SetFont(pdfstyle.FontFamily, "", 9.5)
		p.SetTextColor(22, 33, 47)
		p.MultiCell(116, 7, r[1], "", "L", false)
		p.SetDrawColor(224, 231, 239)
		p.Line(18, p.GetY(), 192, p.GetY())
	}

	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("Widerrufsbestaetigung-%s.pdf", receiptCode), out.Bytes(), nil
}
