package projects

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

type LinkedInvoice struct {
	ID          uuid.UUID `json:"id"`
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	Issuer      string    `json:"issuer"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	Currency    string    `json:"currency"`
	GrossCents  int64     `json:"grossCents"`
	HasDocument bool      `json:"hasDocument"`
	Manual      bool      `json:"manual"`
}

type InvoiceLinkInput struct {
	Number string `json:"number"`
	Issuer string `json:"issuer"`
}

type ExtraWork struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	NetCents    *int64     `json:"netCents"`
	CreatedAt   time.Time  `json:"createdAt"`
	DraftedAt   *time.Time `json:"draftedAt"`
	InvoiceID   *uuid.UUID `json:"invoiceId"`
}

type ExtraWorkInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type ExtraDraftInput struct {
	NetCents int64 `json:"netCents"`
}

func validBillingText(text string, limit int) bool {
	return text != "" && utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, 0)
}

func linkedInvoices(ctx context.Context, tx pgx.Tx, a database.Actor, p Project) ([]LinkedInvoice, error) {
	rows, err := tx.Query(ctx, `
SELECT i.id, i.number, i.title, i.issuer, i.type, i.status, i.currency, i.gross_cents,
       EXISTS (SELECT 1 FROM invoice_documents f WHERE f.tenant_id = i.tenant_id AND f.invoice_id = i.id AND f.format IN ('pdf', 'zugferd_pdf')),
       l.invoice_id IS NOT NULL AND installment.invoice_id IS NULL
FROM invoices i
LEFT JOIN project_invoice_links l ON l.tenant_id = i.tenant_id AND l.invoice_id = i.id AND l.project_id = $2
LEFT JOIN project_installment_drafts installment ON installment.tenant_id = i.tenant_id AND installment.invoice_id = i.id AND installment.project_id = $2
WHERE i.tenant_id = $1 AND i.customer_id = $3 AND i.kind = 'invoice' AND i.removed_at IS NULL
  AND (l.invoice_id IS NOT NULL OR installment.invoice_id IS NOT NULL OR (i.issuer = 'sevdesk' AND EXISTS (
    SELECT 1 FROM invoice_drafts d
    WHERE d.tenant_id = i.tenant_id AND d.project_id = $2 AND d.external_id = i.external_id AND d.status = 'created'
  )))
ORDER BY i.invoice_date DESC, i.id DESC`, a.TenantID, p.ID, p.CustomerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LinkedInvoice])
}

func lockBillingProject(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, error) {
	p, err := lock(ctx, tx, a, id)
	if err == nil && p.ArchivedAt != nil {
		return p, ErrArchived
	}
	return p, err
}

func LinkInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in InvoiceLinkInput) (Billing, error) {
	in.Number = strings.TrimSpace(in.Number)
	if !validBillingText(in.Number, 200) {
		return Billing{}, customers.ValidationError{"number": "Gib eine gültige Rechnungsnummer an."}
	}
	if in.Issuer != "" && in.Issuer != "manduo" && in.Issuer != "sevdesk" {
		return Billing{}, customers.ValidationError{"issuer": "Wähle Manduo oder sevDesk."}
	}
	p, err := lockBillingProject(ctx, tx, a, id)
	if err != nil {
		return Billing{}, err
	}
	rows, err := tx.Query(ctx, `
SELECT id FROM invoices
WHERE tenant_id = $1 AND customer_id = $2 AND lower(number) = lower($3)
  AND ($4 = '' OR issuer = $4) AND kind = 'invoice' AND removed_at IS NULL
LIMIT 2 FOR KEY SHARE`, a.TenantID, p.CustomerID, in.Number, in.Issuer)
	if err != nil {
		return Billing{}, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return Billing{}, err
	}
	switch len(ids) {
	case 0:
		return Billing{}, customers.ValidationError{"number": "Für diesen Kunden wurde keine passende Rechnung gefunden."}
	case 2:
		return Billing{}, customers.ValidationError{"number": "Die Nummer ist mehrdeutig. Wähle das ausstellende System oder prüfe die Nummer."}
	}
	tag, err := tx.Exec(ctx, `
INSERT INTO project_invoice_links (tenant_id, customer_id, project_id, invoice_id)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, a.TenantID, p.CustomerID, id, ids[0])
	if err != nil {
		return Billing{}, err
	}
	if tag.RowsAffected() > 0 {
		if err := database.Audit(ctx, tx, a, "project.invoice_linked", "project", id); err != nil {
			return Billing{}, err
		}
	}
	return GetBilling(ctx, tx, a, id)
}

func UnlinkInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id, invoice uuid.UUID) error {
	if _, err := lockBillingProject(ctx, tx, a, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM project_invoice_links WHERE tenant_id = $1 AND project_id = $2 AND invoice_id = $3`, a.TenantID, id, invoice)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return database.Audit(ctx, tx, a, "project.invoice_unlinked", "project", id)
}

const extraWorkColumns = `id, title, description, net_cents, created_at, drafted_at, invoice_id`

func extraWork(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) ([]ExtraWork, error) {
	rows, err := tx.Query(ctx, `SELECT `+extraWorkColumns+` FROM project_extra_work WHERE tenant_id = $1 AND project_id = $2 ORDER BY id DESC`, a.TenantID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExtraWork])
}

func RecordExtraWork(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ExtraWorkInput) (ExtraWork, error) {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	problems := customers.ValidationError{}
	if !validBillingText(in.Title, 200) {
		problems["title"] = "Gib einen Titel mit höchstens 200 Zeichen an."
	}
	if !validBillingText(in.Description, 5000) {
		problems["description"] = "Beschreibe die Zusatzleistung in höchstens 5000 Zeichen."
	}
	if len(problems) > 0 {
		return ExtraWork{}, problems
	}
	p, err := lockBillingProject(ctx, tx, a, id)
	if err != nil {
		return ExtraWork{}, err
	}
	rows, err := tx.Query(ctx, `
INSERT INTO project_extra_work (tenant_id, customer_id, project_id, title, description)
VALUES ($1, $2, $3, $4, $5) RETURNING `+extraWorkColumns, a.TenantID, p.CustomerID, id, in.Title, in.Description)
	if err != nil {
		return ExtraWork{}, err
	}
	item, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ExtraWork])
	if err != nil {
		return ExtraWork{}, err
	}
	return item, database.Audit(ctx, tx, a, "project.extra_work_recorded", "project_extra_work", item.ID)
}

func DraftExtraWork(ctx context.Context, tx pgx.Tx, a database.Actor, id, item uuid.UUID, in ExtraDraftInput) (ExtraWork, error) {
	if in.NetCents < 1 || in.NetCents > 99999999999 {
		return ExtraWork{}, customers.ValidationError{"netEuros": "Gib einen positiven Nettobetrag bis 999.999.999,99 € an."}
	}
	if _, err := lockBillingProject(ctx, tx, a, id); err != nil {
		return ExtraWork{}, err
	}
	rows, err := tx.Query(ctx, `
UPDATE project_extra_work SET net_cents = $4, drafted_at = now()
WHERE tenant_id = $1 AND project_id = $2 AND id = $3 AND drafted_at IS NULL
RETURNING `+extraWorkColumns, a.TenantID, id, item, in.NetCents)
	if err != nil {
		return ExtraWork{}, err
	}
	draft, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ExtraWork])
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := tx.Query(ctx, `SELECT `+extraWorkColumns+` FROM project_extra_work WHERE tenant_id = $1 AND project_id = $2 AND id = $3`, a.TenantID, id, item)
		if err != nil {
			return ExtraWork{}, err
		}
		draft, err = pgx.CollectExactlyOneRow(existing, pgx.RowToStructByPos[ExtraWork])
		if errors.Is(err, pgx.ErrNoRows) {
			return ExtraWork{}, customers.ErrNotFound
		}
		if err == nil && (draft.NetCents == nil || *draft.NetCents != in.NetCents) {
			return ExtraWork{}, ErrChanged
		}
		return draft, err
	}
	if err != nil {
		return ExtraWork{}, err
	}
	return draft, database.Audit(ctx, tx, a, "project.extra_work_drafted", "project_extra_work", item)
}
