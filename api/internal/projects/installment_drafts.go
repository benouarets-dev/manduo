package projects

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type InstallmentDraftInput struct {
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	NetCents    int64   `json:"netCents"`
	ServiceDate *string `json:"serviceDate"`
}

type InstallmentDraft struct {
	ID uuid.UUID `json:"id"`
	InstallmentDraftInput
	CreatedAt time.Time  `json:"createdAt"`
	InvoiceID *uuid.UUID `json:"invoiceId"`
}

type InstallmentForBilling struct {
	InstallmentDraft
	ProjectID     uuid.UUID `json:"projectId"`
	ProjectTitle  string    `json:"projectTitle"`
	Customer      string    `json:"customer"`
	InvoiceNumber *string   `json:"invoiceNumber"`
	Archived      bool      `json:"archived"`
}

type IssueInstallmentInput struct {
	Date              string  `json:"date"`
	DueDate           *string `json:"dueDate"`
	TaxRegime         string  `json:"taxRegime"`
	TaxRate           *int64  `json:"taxRate"`
	AdvanceReceivedOn *string `json:"advanceReceivedOn"`
}

type MatchInstallmentInput struct {
	Number string `json:"number"`
}

var ErrInstallmentProcessed = errors.New("installment draft already processed")

const installmentColumns = `d.id, d.kind, d.title, d.description, d.net_cents, to_char(d.service_date, 'YYYY-MM-DD'), d.created_at, d.invoice_id`

func (d *InstallmentDraft) destinations() []any {
	return []any{&d.ID, &d.Kind, &d.Title, &d.Description, &d.NetCents, &d.ServiceDate, &d.CreatedAt, &d.InvoiceID}
}

func scanInstallmentDraft(row pgx.CollectableRow) (d InstallmentDraft, err error) {
	err = row.Scan(d.destinations()...)
	return d, err
}

func installmentDrafts(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) ([]InstallmentDraft, error) {
	rows, err := tx.Query(ctx, `SELECT `+installmentColumns+` FROM project_installment_drafts d
WHERE d.tenant_id = $1 AND d.project_id = $2 ORDER BY d.id DESC`, a.TenantID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanInstallmentDraft)
}

func CreateInstallmentDraft(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in InstallmentDraftInput) (InstallmentDraft, error) {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	problems := customers.ValidationError{}
	switch in.Kind {
	case "advance":
		if in.ServiceDate != nil {
			problems["serviceDate"] = "Beim Abschlag bleibt das Leistungsdatum leer."
		}
	case "partial":
		if in.ServiceDate == nil {
			problems["serviceDate"] = "Gib das Datum der erbrachten Teilleistung an."
		} else if day, err := time.Parse(time.DateOnly, *in.ServiceDate); err != nil || day.Year() == 0 {
			problems["serviceDate"] = "Gib ein gültiges Leistungsdatum an."
		}
	default:
		problems["kind"] = "Wähle Abschlag oder Teilleistung."
	}
	if !validBillingText(in.Title, 200) {
		problems["title"] = "Gib einen Titel mit höchstens 200 Zeichen an."
	}
	if !validBillingText(in.Description, 5000) {
		problems["description"] = "Beschreibe die Leistung in höchstens 5000 Zeichen."
	}
	if in.NetCents < 1 || in.NetCents > 99999999999 {
		problems["netEuros"] = "Gib einen positiven Nettobetrag bis 999.999.999,99 € an."
	}
	if len(problems) > 0 {
		return InstallmentDraft{}, problems
	}
	p, err := lockBillingProject(ctx, tx, a, id)
	if err != nil {
		return InstallmentDraft{}, err
	}
	rows, err := tx.Query(ctx, `
INSERT INTO project_installment_drafts AS d (tenant_id, customer_id, project_id, kind, title, description, net_cents, service_date)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::text::date) RETURNING `+installmentColumns,
		a.TenantID, p.CustomerID, id, in.Kind, in.Title, in.Description, in.NetCents, in.ServiceDate)
	if err != nil {
		return InstallmentDraft{}, err
	}
	draft, err := pgx.CollectExactlyOneRow(rows, scanInstallmentDraft)
	if err != nil {
		return InstallmentDraft{}, err
	}
	return draft, database.Audit(ctx, tx, a, "project.installment_draft_created", "project_installment_draft", draft.ID)
}

func DeleteInstallmentDraft(ctx context.Context, tx pgx.Tx, a database.Actor, id, draft uuid.UUID) error {
	if _, err := lockBillingProject(ctx, tx, a, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM project_installment_drafts WHERE tenant_id = $1 AND project_id = $2 AND id = $3 AND invoice_id IS NULL`, a.TenantID, id, draft)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "project.installment_draft_deleted", "project_installment_draft", draft)
}

const selectInstallmentForBilling = `
SELECT ` + installmentColumns + `, p.id, p.title, c.display_name, i.number, p.archived_at IS NOT NULL
FROM project_installment_drafts d
JOIN projects p ON p.tenant_id = d.tenant_id AND p.id = d.project_id
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
LEFT JOIN invoices i ON i.tenant_id = d.tenant_id AND i.id = d.invoice_id
WHERE d.tenant_id = $1 AND (c.source = 'sevdesk' OR NOT app_managed())`

func scanInstallmentForBilling(row pgx.CollectableRow) (d InstallmentForBilling, err error) {
	err = row.Scan(append(d.destinations(), &d.ProjectID, &d.ProjectTitle, &d.Customer, &d.InvoiceNumber, &d.Archived)...)
	return d, err
}

func ListOpenInstallments(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[InstallmentForBilling], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: selectInstallmentForBilling + " AND d.invoice_id IS NULL AND p.archived_at IS NULL",
		Order:  "d.id DESC", After: "d.id < $%d",
	}, []any{a.TenantID}, scanInstallmentForBilling, func(d InstallmentForBilling) uuid.UUID { return d.ID })
}

func GetInstallment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (InstallmentForBilling, error) {
	rows, err := tx.Query(ctx, selectInstallmentForBilling+" AND d.id = $2", a.TenantID, id)
	return one(rows, err, scanInstallmentForBilling)
}

// Sperrreihenfolge wie beim Anlegen und Löschen im Projekt.
func lockPendingInstallment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, InstallmentDraft, error) {
	var project uuid.UUID
	err := tx.QueryRow(ctx, `SELECT project_id FROM project_installment_drafts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&project)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	if err != nil {
		return Project{}, InstallmentDraft{}, err
	}
	p, err := lockBillingProject(ctx, tx, a, project)
	if err != nil {
		return Project{}, InstallmentDraft{}, err
	}
	rows, err := tx.Query(ctx, `SELECT `+installmentColumns+` FROM project_installment_drafts d WHERE d.tenant_id = $1 AND d.id = $2`, a.TenantID, id)
	d, err := one(rows, err, scanInstallmentDraft)
	if err == nil && d.InvoiceID != nil {
		err = ErrInstallmentProcessed
	}
	return p, d, err
}

func assignInstallmentInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, draft, invoice uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE project_installment_drafts SET invoice_id = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, draft, invoice)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "installment_draft_invoice_unique" {
		return customers.ValidationError{"number": "Die Rechnung ist bereits einem Entwurf zugeordnet."}
	}
	if err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "project.installment_invoice_assigned", "project_installment_draft", draft)
}

func IssueInstallment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in IssueInstallmentInput) (billing.Invoice, error) {
	p, draft, err := lockPendingInstallment(ctx, tx, a, id)
	if err != nil {
		return billing.Invoice{}, err
	}
	settings, err := billing.GetTaxSettings(ctx, tx, a)
	if err != nil {
		return billing.Invoice{}, err
	}
	effectiveRegime := in.TaxRegime
	if effectiveRegime == "" && settings.Locked {
		effectiveRegime = settings.TaxRegime
	}
	rate := int64(0)
	if effectiveRegime == "" || effectiveRegime == billing.TaxStandard {
		if in.TaxRate != nil {
			if *in.TaxRate != 0 && *in.TaxRate != 700 && *in.TaxRate != 1900 {
				return billing.Invoice{}, customers.ValidationError{"taxRate": "Wähle 0 %, 7 % oder 19 % Umsatzsteuer."}
			}
			rate = *in.TaxRate
		} else if settings.Locked {
			rate = settings.DefaultVATRate
		} else {
			return billing.Invoice{}, customers.ValidationError{"taxRate": "Wähle 0 %, 7 % oder 19 % Umsatzsteuer."}
		}
	}
	invoice, err := billing.CreateInstallmentInvoice(ctx, tx, a, billing.NativeInvoiceInput{
		CustomerID: p.CustomerID, Title: draft.Title, Date: in.Date, DueDate: in.DueDate, TaxRegime: in.TaxRegime,
		Items: []billing.NativeInvoiceItemInput{{
			Name: draft.Title, Text: draft.Description, Unit: "Psch", QuantityMilli: 1000, PriceCents: draft.NetCents, TaxRate: rate,
		}},
	}, billing.InstallmentInvoice{Type: draft.Kind, ServiceDate: draft.ServiceDate, AdvanceReceivedOn: in.AdvanceReceivedOn})
	if err != nil {
		return billing.Invoice{}, err
	}
	return invoice, assignInstallmentInvoice(ctx, tx, a, draft.ID, invoice.ID)
}

func MatchInstallment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in MatchInstallmentInput) (InstallmentForBilling, error) {
	in.Number = strings.TrimSpace(in.Number)
	if !validBillingText(in.Number, 200) {
		return InstallmentForBilling{}, customers.ValidationError{"number": "Gib eine gültige Rechnungsnummer an."}
	}
	p, draft, err := lockPendingInstallment(ctx, tx, a, id)
	if err != nil {
		return InstallmentForBilling{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM invoices
WHERE tenant_id = $1 AND customer_id = $2 AND lower(number) = lower($3)
  AND issuer = 'sevdesk' AND type = $4 AND kind = 'invoice' AND net_cents = $5 AND currency = 'EUR'
  AND status IN ('open', 'partially_paid', 'paid') AND removed_at IS NULL
LIMIT 2 FOR SHARE`, a.TenantID, p.CustomerID, in.Number, draft.Kind, draft.NetCents)
	if err != nil {
		return InstallmentForBilling{}, err
	}
	matches, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return InstallmentForBilling{}, err
	}
	if len(matches) != 1 {
		return InstallmentForBilling{}, customers.ValidationError{"number": "Für diesen Kunden wurde keine eindeutige ausgestellte sevDesk-Rechnung mit derselben Art und demselben Nettobetrag gefunden."}
	}
	if err := assignInstallmentInvoice(ctx, tx, a, draft.ID, matches[0]); err != nil {
		return InstallmentForBilling{}, err
	}
	return GetInstallment(ctx, tx, a, id)
}
