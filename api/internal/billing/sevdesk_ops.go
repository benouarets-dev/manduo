package billing

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

var (
	ErrNotManagedBySevdesk = errors.New("sevdesk is not the active billing master")
	ErrCutoverBlocked      = errors.New("open drafts or pending transfers block cutover")
	validPrefixRe          = regexp.MustCompile(`^[A-Z0-9]{1,8}$`)
)

type SevdeskCommand struct {
	ID                uuid.UUID  `json:"id"`
	CustomerID        uuid.UUID  `json:"customerId"`
	InvoiceID         *uuid.UUID `json:"invoiceId,omitempty"`
	Kind              string     `json:"kind"`
	Status            string     `json:"status"`
	PreviewGrossCents int64      `json:"previewGrossCents"`
	ExternalID        *string    `json:"externalId,omitempty"`
	Error             *string    `json:"error,omitempty"`
	Attempts          int        `json:"attempts"`
	CreatedAt         time.Time  `json:"createdAt"`
	TransferredAt     *time.Time `json:"transferredAt,omitempty"`
	Customer          string     `json:"customer,omitempty"`
}

// QueueSevdeskInvoice beauftragt eine Rechnungserstellung über sevDesk (Outbox + Steuervorschau).
func QueueSevdeskInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in NativeInvoiceInput) (SevdeskCommand, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if !managed {
		return SevdeskCommand{}, ErrNotManagedBySevdesk
	}
	v := customers.ValidationError{}
	if in.InvoiceDiscountCents != 0 {
		v["invoiceDiscountCents"] = "Bitte erfasse den Rechnungsrabatt direkt in sevDesk."
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel erforderlich (max. 200 Zeichen)."
	}
	if in.TaxRegime == "" {
		in.TaxRegime = TaxStandard
	}
	switch in.TaxRegime {
	case TaxStandard, TaxSmallBusiness, TaxReverseCharge, TaxEUB2B:
	default:
		v["taxRegime"] = "Ungültiges Steuerregime."
	}
	if in.Date == "" {
		in.Date = time.Now().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, in.Date); err != nil {
		v["date"] = "Ungültiges Rechnungsdatum."
	}
	if len(v) > 0 {
		return SevdeskCommand{}, v
	}
	cust, err := customers.Get(ctx, tx, a, in.CustomerID)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if cust.ArchivedAt != nil {
		return SevdeskCommand{}, customers.ErrArchived
	}
	_, _, _, grossCents, err := CalculateTotals(in.TaxRegime, in.Items)
	if err != nil {
		return SevdeskCommand{}, err
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return SevdeskCommand{}, err
	}
	var cmd SevdeskCommand
	err = tx.QueryRow(ctx, `
INSERT INTO sevdesk_commands (tenant_id, customer_id, kind, payload, preview_gross_cents, created_by)
VALUES ($1, $2, 'create_invoice', $3, $4, $5)
RETURNING id, customer_id, invoice_id, kind, status, preview_gross_cents, external_id, error, attempts, created_at, transferred_at`,
		a.TenantID, in.CustomerID, payload, grossCents, a.UserID).
		Scan(&cmd.ID, &cmd.CustomerID, &cmd.InvoiceID, &cmd.Kind, &cmd.Status, &cmd.PreviewGrossCents,
			&cmd.ExternalID, &cmd.Error, &cmd.Attempts, &cmd.CreatedAt, &cmd.TransferredAt)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE integrations SET next_run_at = now() WHERE tenant_id = $1 AND provider = $2 AND secret IS NOT NULL`,
		a.TenantID, Provider); err != nil {
		return SevdeskCommand{}, err
	}
	return cmd, database.Audit(ctx, tx, a, "sevdesk.invoice_queued", "sevdesk_command", cmd.ID)
}

// QueueSevdeskCancel beauftragt die Stornierung einer in sevDesk geführten Rechnung über die Outbox.
func QueueSevdeskCancel(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID uuid.UUID) (SevdeskCommand, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if !managed {
		return SevdeskCommand{}, ErrNotManagedBySevdesk
	}
	inv, err := lockInvoiceForEditing(ctx, tx, a, invoiceID)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if inv.Issuer != Provider || inv.Type == "cancellation" || inv.Status == "draft" || inv.Status == "cancelled" || inv.Status == "paid" {
		return SevdeskCommand{}, ErrInvalidInvoiceState
	}
	var alreadyQueued bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM sevdesk_commands
  WHERE tenant_id = $1 AND invoice_id = $2 AND kind = 'cancel_invoice' AND status IN ('pending', 'synced')
)`, a.TenantID, invoiceID).Scan(&alreadyQueued); err != nil {
		return SevdeskCommand{}, err
	}
	if alreadyQueued {
		return SevdeskCommand{}, ErrInvalidInvoiceState
	}
	var externalID string
	if err := tx.QueryRow(ctx, `SELECT external_id FROM invoices WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, invoiceID).Scan(&externalID); err != nil {
		return SevdeskCommand{}, err
	}
	payload, _ := json.Marshal(map[string]string{"externalInvoiceId": externalID, "number": inv.Number})
	var cmd SevdeskCommand
	err = tx.QueryRow(ctx, `
INSERT INTO sevdesk_commands (tenant_id, customer_id, invoice_id, kind, payload, preview_gross_cents, created_by)
VALUES ($1, $2, $3, 'cancel_invoice', $4, $5, $6)
RETURNING id, customer_id, invoice_id, kind, status, preview_gross_cents, external_id, error, attempts, created_at, transferred_at`,
		a.TenantID, inv.CustomerID, invoiceID, payload, -inv.GrossCents, a.UserID).
		Scan(&cmd.ID, &cmd.CustomerID, &cmd.InvoiceID, &cmd.Kind, &cmd.Status, &cmd.PreviewGrossCents,
			&cmd.ExternalID, &cmd.Error, &cmd.Attempts, &cmd.CreatedAt, &cmd.TransferredAt)
	if err != nil {
		return SevdeskCommand{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE integrations SET next_run_at = now() WHERE tenant_id = $1 AND provider = $2 AND secret IS NOT NULL`,
		a.TenantID, Provider); err != nil {
		return SevdeskCommand{}, err
	}
	return cmd, database.Audit(ctx, tx, a, "sevdesk.cancel_queued", "sevdesk_command", cmd.ID)
}

func ListSevdeskCommands(ctx context.Context, tx pgx.Tx, a database.Actor) ([]SevdeskCommand, error) {
	rows, err := tx.Query(ctx, `
SELECT s.id, s.customer_id, s.invoice_id, s.kind, s.status, s.preview_gross_cents, s.external_id, s.error, s.attempts, s.created_at, s.transferred_at, c.display_name
FROM sevdesk_commands s JOIN customers c ON c.tenant_id = s.tenant_id AND c.id = s.customer_id
WHERE s.tenant_id = $1
ORDER BY (s.status <> 'synced') DESC, s.id DESC LIMIT 100`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c SevdeskCommand, err error) {
		err = row.Scan(&c.ID, &c.CustomerID, &c.InvoiceID, &c.Kind, &c.Status, &c.PreviewGrossCents,
			&c.ExternalID, &c.Error, &c.Attempts, &c.CreatedAt, &c.TransferredAt, &c.Customer)
		return c, err
	})
	if items == nil {
		items = []SevdeskCommand{}
	}
	return items, err
}

// ExternalDocument ist eine aus sevDesk übernommene Auftragsbestätigung (AB) oder ein Lieferschein (LI).
type ExternalDocument struct {
	ID          uuid.UUID `json:"id"`
	CustomerID  uuid.UUID `json:"customerId"`
	Customer    string    `json:"customer"`
	Provider    string    `json:"provider"`
	DocType     string    `json:"docType"`
	Number      string    `json:"number"`
	Status      string    `json:"status"`
	Title       string    `json:"title"`
	Date        string    `json:"date"`
	Currency    string    `json:"currency"`
	NetCents    int64     `json:"netCents"`
	TaxCents    int64     `json:"taxCents"`
	GrossCents  int64     `json:"grossCents"`
	HasDocument bool      `json:"hasDocument"`
	Items       []Item    `json:"items"`
}

func ListExternalDocuments(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[ExternalDocument], error) {
	const sel = `
SELECT d.id, d.customer_id, c.display_name, d.provider, d.doc_type, d.number, d.status, d.title,
       to_char(d.doc_date, 'YYYY-MM-DD'), d.currency, d.net_cents, d.tax_cents, d.gross_cents,
       (d.pdf_content IS NOT NULL), d.items
FROM external_documents d
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE d.tenant_id = $1 AND d.removed_at IS NULL`
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select:  sel,
		After:   "(d.doc_date, d.id) < (SELECT doc_date, id FROM external_documents WHERE tenant_id = $1 AND id = $%d)",
		Order:   "d.doc_date DESC, d.id DESC",
		Filters: map[string]string{"type": "d.doc_type", "customer": "d.customer_id::text"},
		Search:  []string{"d.number", "d.title", "c.display_name"},
	}, []any{a.TenantID}, func(row pgx.CollectableRow) (d ExternalDocument, err error) {
		err = row.Scan(&d.ID, &d.CustomerID, &d.Customer, &d.Provider, &d.DocType, &d.Number, &d.Status, &d.Title,
			&d.Date, &d.Currency, &d.NetCents, &d.TaxCents, &d.GrossCents, &d.HasDocument, &d.Items)
		return d, err
	}, func(d ExternalDocument) uuid.UUID { return d.ID })
}

func ExternalDocumentPDF(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (number string, content []byte, err error) {
	err = tx.QueryRow(ctx, `
SELECT number, pdf_content FROM external_documents
WHERE tenant_id = $1 AND id = $2 AND removed_at IS NULL AND pdf_content IS NOT NULL`, a.TenantID, id).
		Scan(&number, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return number, content, err
}

// CutoverBlockers zeigt offene Entwürfe und ausstehende Übertragungen vor einem Stichtagswechsel.
type CutoverBlockers struct {
	PendingInvoiceDrafts     int `json:"pendingInvoiceDrafts"`
	OpenInstallmentDrafts    int `json:"openInstallmentDrafts"`
	PendingSevdeskCommands   int `json:"pendingSevdeskCommands"`
	PendingExternalDecisions int `json:"pendingExternalDecisions"`
	UnsyncedOnlinePayments   int `json:"unsyncedOnlinePayments"`
}

func (b CutoverBlockers) Total() int {
	return b.PendingInvoiceDrafts + b.OpenInstallmentDrafts + b.PendingSevdeskCommands +
		b.PendingExternalDecisions + b.UnsyncedOnlinePayments
}

type CutoverRecord struct {
	ID           uuid.UUID `json:"id"`
	FromMaster   string    `json:"fromMaster"`
	ToMaster     string    `json:"toMaster"`
	CutoverDate  string    `json:"cutoverDate"`
	NumberPrefix string    `json:"numberPrefix"`
	ExecutedAt   time.Time `json:"executedAt"`
}

type CutoverStatus struct {
	CurrentMaster      string          `json:"currentMaster"`
	InvoicePrefix      string          `json:"invoicePrefix"`
	Ready              bool            `json:"ready"`
	Blockers           CutoverBlockers `json:"blockers"`
	OpenOriginInvoices int             `json:"openOriginInvoices"`
	History            []CutoverRecord `json:"history"`
}

type CutoverInput struct {
	TargetMaster string `json:"targetMaster"`
	CutoverDate  string `json:"cutoverDate"`
	NumberPrefix string `json:"numberPrefix"`
	Token        string `json:"token"`
}

func GetCutoverStatus(ctx context.Context, tx pgx.Tx, a database.Actor) (CutoverStatus, error) {
	var out CutoverStatus
	err := tx.QueryRow(ctx, `
SELECT t.master, t.invoice_prefix,
  (SELECT count(*) FROM invoice_drafts WHERE tenant_id = $1 AND status = 'pending'),
  (SELECT count(*) FROM project_installment_drafts WHERE tenant_id = $1 AND invoice_id IS NULL),
  (SELECT count(*) FROM sevdesk_commands WHERE tenant_id = $1 AND status = 'pending'),
  (SELECT count(*) FROM external_decisions WHERE tenant_id = $1 AND transfer = 'pending'),
  (SELECT count(*) FROM online_payments p JOIN invoices i ON i.tenant_id = p.tenant_id AND i.id = p.invoice_id
   WHERE p.tenant_id = $1 AND i.issuer = 'sevdesk' AND p.status IN ('paid', 'partially_refunded', 'refunded') AND NOT p.sevdesk_synced),
  (SELECT count(*) FROM invoices WHERE tenant_id = $1 AND kind = 'invoice' AND issuer = t.master AND status IN ('open', 'partially_paid') AND removed_at IS NULL)
FROM tenants t WHERE t.id = $1`, a.TenantID).
		Scan(&out.CurrentMaster, &out.InvoicePrefix,
			&out.Blockers.PendingInvoiceDrafts,
			&out.Blockers.OpenInstallmentDrafts,
			&out.Blockers.PendingSevdeskCommands,
			&out.Blockers.PendingExternalDecisions,
			&out.Blockers.UnsyncedOnlinePayments,
			&out.OpenOriginInvoices)
	if err != nil {
		return out, err
	}
	out.Ready = out.Blockers.Total() == 0
	rows, err := tx.Query(ctx, `
SELECT id, from_master, to_master, to_char(cutover_date, 'YYYY-MM-DD'), number_prefix, executed_at
FROM billing_cutovers
WHERE tenant_id = $1
ORDER BY id DESC LIMIT 20`, a.TenantID)
	if err != nil {
		return out, err
	}
	out.History, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (r CutoverRecord, err error) {
		err = row.Scan(&r.ID, &r.FromMaster, &r.ToMaster, &r.CutoverDate, &r.NumberPrefix, &r.ExecutedAt)
		return r, err
	})
	if out.History == nil {
		out.History = []CutoverRecord{}
	}
	return out, err
}

// ExecuteCutover vollzieht den Stichtagswechsel zwischen Manduo und sevDesk in beide Richtungen,
// ohne historische Belege zu löschen (Altrechnungen bleiben an ihr Ursprungssystem gebunden).
func ExecuteCutover(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in CutoverInput) (CutoverStatus, error) {
	status, err := GetCutoverStatus(ctx, tx, a)
	if err != nil {
		return CutoverStatus{}, err
	}
	v := customers.ValidationError{}
	in.TargetMaster = strings.TrimSpace(in.TargetMaster)
	if in.TargetMaster != "manduo" && in.TargetMaster != "sevdesk" {
		v["targetMaster"] = "Erlaubt sind manduo und sevdesk."
	} else if in.TargetMaster == status.CurrentMaster {
		v["targetMaster"] = "Dieses Abrechnungssystem führt bereits."
	}
	if in.CutoverDate == "" {
		in.CutoverDate = time.Now().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, in.CutoverDate); err != nil {
		v["cutoverDate"] = "Ungültiges Stichtagsdatum (JJJJ-MM-TT)."
	}
	in.NumberPrefix = strings.ToUpper(strings.TrimSpace(in.NumberPrefix))
	if in.NumberPrefix == "" {
		in.NumberPrefix = status.InvoicePrefix
		if in.NumberPrefix == "" {
			in.NumberPrefix = "RE"
		}
	}
	if !validPrefixRe.MatchString(in.NumberPrefix) {
		v["numberPrefix"] = "Nur 1 bis 8 Großbuchstaben oder Ziffern erlaubt."
	}
	in.Token = strings.TrimSpace(in.Token)
	if in.TargetMaster == "sevdesk" {
		integ, err := GetIntegration(ctx, tx, a)
		if err != nil {
			return CutoverStatus{}, err
		}
		if !integ.Connected && !sevdesk.ValidToken(in.Token) {
			v["token"] = "Für den Wechsel zu sevDesk ist ein gültiger API-Token erforderlich."
		}
	}
	if len(v) > 0 {
		return CutoverStatus{}, v
	}
	if !status.Ready {
		return CutoverStatus{}, ErrCutoverBlocked
	}

	if in.TargetMaster == "sevdesk" {
		if in.Token != "" {
			if _, err := tx.Exec(ctx, `
INSERT INTO integrations (tenant_id, provider, secret, next_run_at, wipe_pending)
VALUES ($1, $2, $3, now(), false)
ON CONFLICT (tenant_id, provider) DO UPDATE
SET secret = $3, next_run_at = now(), error = NULL, lease_id = NULL, lease_until = NULL, connected_at = now(), wipe_pending = false`,
				a.TenantID, Provider, box.Seal(in.Token, SecretContext(a.TenantID))); err != nil {
				return CutoverStatus{}, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE tenants SET master = 'sevdesk' WHERE id = $1`, a.TenantID); err != nil {
			return CutoverStatus{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
UPDATE integrations SET secret = NULL, next_run_at = NULL, error = NULL, lease_id = NULL, lease_until = NULL, wipe_pending = false
WHERE tenant_id = $1 AND provider = $2`, a.TenantID, Provider); err != nil {
			return CutoverStatus{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE tenants SET master = 'manduo', invoice_prefix = $2 WHERE id = $1`,
			a.TenantID, in.NumberPrefix); err != nil {
			return CutoverStatus{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO billing_cutovers (tenant_id, from_master, to_master, cutover_date, number_prefix, executed_by)
VALUES ($1, $2, $3, $4::date, $5, $6)`,
		a.TenantID, status.CurrentMaster, in.TargetMaster, in.CutoverDate, in.NumberPrefix, a.UserID); err != nil {
		return CutoverStatus{}, err
	}
	if err := database.Audit(ctx, tx, a, "billing.cutover_executed", "tenant", a.TenantID); err != nil {
		return CutoverStatus{}, err
	}
	return GetCutoverStatus(ctx, tx, a)
}
