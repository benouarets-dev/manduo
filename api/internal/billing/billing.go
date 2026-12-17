// Package billing zeigt Rechnungen und verwaltet die Verbindung zum Abrechnungssystem.
package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

// Item ist eine Rechnungsposition. Beträge sind Cent, Mengen Tausendstel, Steuersätze Hundertstel Prozent.
type Item struct {
	ArticleID            *uuid.UUID `json:"articleId,omitempty"`
	Name                 string     `json:"name"`
	Text                 string     `json:"text"`
	Unit                 string     `json:"unit"`
	QuantityMilli        int64      `json:"quantityMilli"`
	PriceCents           int64      `json:"priceCents"`
	DiscountCents        int64      `json:"discountCents,omitempty"`
	DiscountPercent      int64      `json:"discountPercent,omitempty"`
	InvoiceDiscountCents int64      `json:"invoiceDiscountCents,omitempty"`
	TaxRate              int64      `json:"taxRate"`
	NetCents             int64      `json:"netCents"`
	// Optional: nicht in der Summe enthalten.
	Optional bool `json:"optional"`
}

type Invoice struct {
	ID                  uuid.UUID `json:"id"`
	CustomerID          uuid.UUID `json:"customerId"`
	Customer            string    `json:"customer"`
	Issuer              string    `json:"issuer"`
	Number              string    `json:"number"`
	NumberOverride      string    `json:"numberOverride,omitempty"`
	Type                string    `json:"type"`
	Status              string    `json:"status"`
	Overdue             bool      `json:"overdue"`
	Title               string    `json:"title"`
	Date                string    `json:"date"`
	DueDate             *string   `json:"dueDate"`
	ServiceDate         *string   `json:"serviceDate"`
	AdvanceReceivedOn   *string   `json:"advanceReceivedOn"`
	Currency            string    `json:"currency"`
	TaxRegime           string    `json:"taxRegime"`
	NetCents            int64     `json:"netCents"`
	TaxCents            int64     `json:"taxCents"`
	GrossCents          int64     `json:"grossCents"`
	PaidCents           int64     `json:"paidCents"`
	SubscriptionInvoice bool      `json:"subscriptionInvoice"`
	SEPATransferAllowed bool      `json:"sepaTransferAllowed"`
	CardChargeState     string    `json:"cardChargeState,omitempty"`
	HasDocument         bool      `json:"hasDocument"`
	Items               []Item    `json:"items"`
	// ProjectID: aus dem Angebot entstandenes Projekt.
	ProjectID *uuid.UUID `json:"projectId"`
	// QuoteID & QuoteNumber: optionales Bezugsangebot auf der Rechnung.
	QuoteID                   *uuid.UUID `json:"quoteId,omitempty"`
	QuoteNumber               string     `json:"quoteNumber,omitempty"`
	ExternalReference         string     `json:"externalReference,omitempty"`
	PaymentTerms              string     `json:"paymentTerms,omitempty"`
	InstallmentAgreementID    *uuid.UUID `json:"installmentAgreementId,omitempty"`
	InstallmentAgreementTitle string     `json:"installmentAgreementTitle,omitempty"`
	// Transfer: none, pending, transferred oder rejected für die Entscheidung des Kunden.
	Transfer string `json:"transfer"`
	// TransferError ist nur für Mitarbeiter gefüllt.
	TransferError       *string          `json:"transferError"`
	DecidedBy           *string          `json:"decidedBy"`
	ApprovedBy          *string          `json:"approvedBy"`
	FinalSettlement     *FinalSettlement `json:"finalSettlement,omitempty"`
	WithholdingTaxCents int64            `json:"withholdingTaxCents,omitempty"`
}

// CanSee: Rechnungen sind im Portal für alle außer einfachen Mitarbeitern sichtbar.
func CanSee(r identity.ContactRole) bool { return r != identity.ContactEmployee }

func ListInvoices(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Invoice], error) {
	return listDocuments(ctx, tx, a, "invoice", p)
}

// ListQuotes liefert Angebote aus sevDesk; sie werden dort geführt und hier nur angezeigt.
func ListQuotes(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Invoice], error) {
	return listDocuments(ctx, tx, a, "quote", p)
}

const selectDocument = `
SELECT i.id, i.customer_id, c.display_name, i.issuer, i.number, i.type,
       CASE WHEN i.kind = 'quote' AND i.status = 'open' AND d.transfer IN ('pending', 'transferred') THEN CASE WHEN d.accepted THEN 'accepted' ELSE 'declined' END ELSE i.status END,
       coalesce(i.status IN ('open', 'partially_paid') AND i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date, false),
       i.title, to_char(i.invoice_date, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'), i.currency,
       i.net_cents, i.tax_cents, i.gross_cents, i.paid_cents,
       EXISTS (SELECT 1 FROM invoice_documents f WHERE f.tenant_id = i.tenant_id AND f.invoice_id = i.id AND f.format IN ('pdf', 'zugferd_pdf')), i.items, (SELECT p.id FROM projects p WHERE p.tenant_id = i.tenant_id AND p.external_quote_id = i.id),
       coalesce(d.transfer, 'none'), CASE WHEN app_customer_id() IS NULL THEN d.error END, d.decided_by, d.approved_by,
       to_char(i.service_date, 'YYYY-MM-DD'), to_char(i.advance_received_on, 'YYYY-MM-DD'),
       i.final_settlement, i.withholding_tax_cents, i.tax_regime,
       i.quote_id, coalesce(nullif(i.quote_number, ''), q.number, ''), i.external_reference, i.payment_terms,
       i.installment_agreement_id, i.installment_agreement_title,
       i.subscription_invoice, NOT i.subscription_invoice OR c.subscription_sepa_allowed,
       coalesce(ch.state, ''), i.number_override
FROM invoices i JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
LEFT JOIN subscription_card_charges ch ON ch.tenant_id = i.tenant_id AND ch.invoice_id = i.id
LEFT JOIN quotes q ON q.tenant_id = i.tenant_id AND q.id = i.quote_id
LEFT JOIN LATERAL (
  SELECT x.transfer, x.accepted, x.error, k.first_name || ' ' || k.last_name AS decided_by, p.first_name || ' ' || p.last_name AS approved_by
  FROM external_decisions x
  JOIN contacts k ON k.tenant_id = x.tenant_id AND k.id = x.decided_by
  LEFT JOIN external_approvals f ON f.tenant_id = x.tenant_id AND f.id = x.approval_id
  LEFT JOIN contacts p ON p.tenant_id = f.tenant_id AND p.id = f.decided_by
  WHERE x.tenant_id = i.tenant_id AND x.invoice_id = i.id AND i.kind = 'quote' AND (x.revision = quote_revision(i.content_hash, i.items) OR i.status <> 'open') ORDER BY x.id DESC LIMIT 1) d ON true
WHERE i.tenant_id = $1 AND i.kind = $2 AND i.removed_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed())`

func scanDocument(row pgx.CollectableRow) (i Invoice, err error) {
	err = row.Scan(&i.ID, &i.CustomerID, &i.Customer, &i.Issuer, &i.Number, &i.Type, &i.Status, &i.Overdue, &i.Title, &i.Date, &i.DueDate,
		&i.Currency, &i.NetCents, &i.TaxCents, &i.GrossCents, &i.PaidCents, &i.HasDocument, &i.Items, &i.ProjectID, &i.Transfer, &i.TransferError, &i.DecidedBy, &i.ApprovedBy,
		&i.ServiceDate, &i.AdvanceReceivedOn, &i.FinalSettlement, &i.WithholdingTaxCents, &i.TaxRegime, &i.QuoteID, &i.QuoteNumber, &i.ExternalReference, &i.PaymentTerms,
		&i.InstallmentAgreementID, &i.InstallmentAgreementTitle, &i.SubscriptionInvoice, &i.SEPATransferAllowed, &i.CardChargeState, &i.NumberOverride)
	return i, err
}

// GetQuote liefert ein Angebot aus sevDesk.
func GetQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	rows, err := tx.Query(ctx, selectDocument+` AND i.id = $3`, a.TenantID, "quote", id)
	if err != nil {
		return Invoice{}, err
	}
	i, err := pgx.CollectExactlyOneRow(rows, scanDocument)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return i, err
}

// listDocuments sortiert nach Belegdatum.
func listDocuments(ctx context.Context, tx pgx.Tx, a database.Actor, kind string, p database.Paging) (database.List[Invoice], error) {
	query := selectDocument
	args := []any{a.TenantID, kind}
	if request := p.Filter["request"]; request != "" {
		query += ` AND (q.request_id::text = $3 OR EXISTS (
			SELECT 1 FROM project_invoice_links l
			JOIN projects p ON (p.tenant_id, p.id) = (l.tenant_id, l.project_id)
			JOIN orders o ON (o.tenant_id, o.id) = (p.tenant_id, p.order_id)
			JOIN quotes origin ON (origin.tenant_id, origin.id) = (o.tenant_id, o.quote_id)
			WHERE l.tenant_id = i.tenant_id AND l.invoice_id = i.id AND origin.request_id::text = $3
		))`
		args = append(args, request)
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: query,
		After:  "(i.invoice_date, i.id) < (SELECT invoice_date, id FROM invoices WHERE tenant_id = $1 AND id = $%d)",
		Order:  "i.invoice_date DESC, i.id DESC",
		// Volltext: Nummer, Titel, Kunde, Referenz und die Texte der Positionen.
		Search:  []string{"i.number", "i.title", "c.display_name", "coalesce(i.external_reference, '')", "i.items::text"},
		Filters: map[string]string{"id": "i.id::text", "status": "i.status"},
	}, args, scanDocument, func(i Invoice) uuid.UUID { return i.ID })
}

// Document liefert die neueste Kopie der PDF-Datei (ZUGFeRD-PDF/A-3 bei Manduo, Original-PDF bei sevDesk).
func Document(ctx context.Context, tx pgx.Tx, a database.Actor, kind string, id uuid.UUID) (number string, content []byte, err error) {
	err = tx.QueryRow(ctx, `
SELECT i.number, d.content FROM invoice_documents d JOIN invoices i ON i.tenant_id = d.tenant_id AND i.id = d.invoice_id
WHERE d.tenant_id = $1 AND d.invoice_id = $2 AND i.kind = $3 AND d.format IN ('pdf', 'zugferd_pdf')
ORDER BY d.id DESC LIMIT 1`, a.TenantID, id, kind).Scan(&number, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		if kind == "invoice" {
			inv, invErr := GetInvoice(ctx, tx, a, id)
			if invErr == nil && inv.Issuer == "manduo" {
				e, eErr := loadElectronicInvoice(ctx, tx, a, id)
				if eErr != nil {
					return "", nil, eErr
				}
				pdfBytes, _, pErr := renderZUGFeRDPDF(e)
				if pErr != nil {
					return "", nil, pErr
				}
				return inv.Number, pdfBytes, nil
			}
		}
		err = customers.ErrNotFound
	}
	return number, content, err
}

// RenderInvoicePDF rendert eine Rechnung frisch mit dem Export-Renderer, etwa für die Vorschau
// eines Entwurfs; gespeicherte PDF-Fassungen bleiben unberücksichtigt.
func RenderInvoicePDF(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (string, []byte, error) {
	e, err := loadElectronicInvoice(ctx, tx, a, id)
	if err != nil {
		return "", nil, err
	}
	pdf, _, err := renderZUGFeRDPDF(e)
	if err != nil {
		return "", nil, err
	}
	name := "Rechnung.pdf"
	if e.Invoice.Number != "" {
		name = e.Invoice.Number + ".pdf"
	}
	return name, pdf, nil
}

type Run struct {
	ID         uuid.UUID       `json:"id"`
	StartedAt  time.Time       `json:"startedAt"`
	FinishedAt time.Time       `json:"finishedAt"`
	Error      *string         `json:"error"`
	Stats      json.RawMessage `json:"stats"`
}

type Integration struct {
	Connected     bool       `json:"connected"`
	Running       bool       `json:"running"`
	Error         *string    `json:"error"`
	NextRunAt     *time.Time `json:"nextRunAt"`
	LastSuccessAt *time.Time `json:"lastSuccessAt"`
	// WipePending: der erste erfolgreiche Sync löscht die bisherigen Daten.
	WipePending bool `json:"wipePending"`
	Pending     int  `json:"pending"`
	Failed      int  `json:"failed"`
	// PushError ist der letzte Fehler bei der Übertragung nach sevDesk.
	PushError *string `json:"pushError"`
	// Disabled: Die Integration ist auf dieser Installation abgeschaltet (MANDUO_SEVDESK_ENABLED).
	Disabled bool `json:"disabled"`
}

const Provider = "sevdesk"

// SecretContext bindet den Token an Mandant und Anbieter.
func SecretContext(tenant uuid.UUID) string { return tenant.String() + "/" + Provider }

func GetIntegration(ctx context.Context, tx pgx.Tx, a database.Actor) (Integration, error) {
	var i Integration
	err := tx.QueryRow(ctx, `SELECT secret IS NOT NULL, coalesce(lease_until > now(), false), error, next_run_at, last_success_at, wipe_pending,
  (SELECT count(*) FROM outbox o WHERE o.tenant_id = $1 AND o.done_at IS NULL AND o.error IS NULL) + (SELECT count(*) FROM external_decisions e WHERE e.tenant_id = $1 AND e.transfer = 'pending' AND e.error IS NULL) + (SELECT count(*) FROM invoice_drafts e WHERE e.tenant_id = $1 AND e.status = 'pending' AND e.error IS NULL),
  (SELECT count(*) FROM outbox o WHERE o.tenant_id = $1 AND o.done_at IS NULL AND o.error IS NOT NULL) + (SELECT count(*) FROM external_decisions e WHERE e.tenant_id = $1 AND e.transfer = 'pending' AND e.error IS NOT NULL) + (SELECT count(*) FROM invoice_drafts e WHERE e.tenant_id = $1 AND e.status = 'pending' AND e.error IS NOT NULL),
  coalesce((SELECT o.error FROM outbox o WHERE o.tenant_id = $1 AND o.done_at IS NULL AND o.error IS NOT NULL ORDER BY o.id DESC LIMIT 1),
    (SELECT e.error FROM external_decisions e WHERE e.tenant_id = $1 AND e.transfer = 'pending' AND e.error IS NOT NULL ORDER BY e.id DESC LIMIT 1),
    (SELECT e.error FROM invoice_drafts e WHERE e.tenant_id = $1 AND e.status = 'pending' AND e.error IS NOT NULL ORDER BY e.id DESC LIMIT 1))
FROM integrations WHERE tenant_id = $1 AND provider = $2`,
		a.TenantID, Provider).Scan(&i.Connected, &i.Running, &i.Error, &i.NextRunAt, &i.LastSuccessAt, &i.WipePending, &i.Pending, &i.Failed, &i.PushError)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, nil
	} else if err != nil {
		return i, err
	}
	return i, nil
}

func ListRuns(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Run], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select:  `SELECT id, started_at, finished_at, error, stats FROM sync_runs WHERE tenant_id = $1 AND provider = $2`,
		After:   "id < $%d",
		Order:   "id DESC",
		Filters: map[string]string{"result": "CASE WHEN error IS NULL THEN 'success' ELSE 'error' END"},
		Search:  []string{"coalesce(error, '')"},
	}, []any{a.TenantID, Provider}, func(row pgx.CollectableRow) (r Run, err error) {
		err = row.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.Error, &r.Stats)
		return r, err
	}, func(r Run) uuid.UUID { return r.ID })
}

// ErrRetained: das Einrichten würde aufzubewahrende Dokumente löschen.
var ErrRetained = errors.New("documents must be retained")

// Impact zählt, was die Einrichtung löscht.
type Impact struct {
	// Confirm muss zur Bestätigung eingegeben werden.
	Confirm   string `json:"confirm"`
	Customers int    `json:"customers"`
	Contacts  int    `json:"contacts"`
	Access    int    `json:"access"`
	Requests  int    `json:"requests"`
	Quotes    int    `json:"quotes"`
	Orders    int    `json:"orders"`
	Projects  int    `json:"projects"`
	Times     int    `json:"times"`
	Invoices  int    `json:"invoices"`
	Documents int    `json:"documents"`
	Tickets   int    `json:"tickets"`
	Brand     int    `json:"brandItems"`
}

func GetImpact(ctx context.Context, tx pgx.Tx, a database.Actor) (i Impact, err error) {
	err = tx.QueryRow(ctx, `
SELECT (SELECT name FROM tenants WHERE id = $1), (SELECT count(*) FROM customers WHERE tenant_id = $1), (SELECT count(*) FROM contacts WHERE tenant_id = $1),
  (SELECT count(*) FROM contacts WHERE tenant_id = $1 AND user_id IS NOT NULL), (SELECT count(*) FROM requests WHERE tenant_id = $1),
  (SELECT count(*) FROM quotes WHERE tenant_id = $1), (SELECT count(*) FROM orders WHERE tenant_id = $1), (SELECT count(*) FROM projects WHERE tenant_id = $1),
  (SELECT count(*) FROM time_entries WHERE tenant_id = $1), (SELECT count(*) FROM invoices WHERE tenant_id = $1),
  (SELECT count(*) FROM documents WHERE tenant_id = $1 AND kind = 'document'), (SELECT count(*) FROM tickets WHERE tenant_id = $1), (SELECT count(*) FROM brand_items WHERE tenant_id = $1)`, a.TenantID).
		Scan(&i.Confirm, &i.Customers, &i.Contacts, &i.Access, &i.Requests, &i.Quotes, &i.Orders, &i.Projects, &i.Times, &i.Invoices, &i.Documents, &i.Tickets, &i.Brand)
	return i, err
}

// Connect speichert den Token verschlüsselt; der Worker beginnt sofort mit dem Sync. Beim Einrichten
// muss das Löschen der bisherigen Daten bestätigt werden. Gelöscht wird erst, wenn sevDesk alle
// Daten geliefert hat. Ein bloßer Tokenwechsel löscht nichts.
func Connect(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, token, confirm string) (Integration, error) {
	token = strings.TrimSpace(token)
	if !sevdesk.ValidToken(token) {
		return Integration{}, customers.ValidationError{"token": "Kein gültiger API-Token."}
	}
	// Sperrt gegen gleichzeitige Einrichtung.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM integrations WHERE tenant_id = $1 AND provider = $2 FOR UPDATE`, a.TenantID, Provider); err != nil {
		return Integration{}, err
	}
	current, err := GetIntegration(ctx, tx, a)
	if err != nil {
		return Integration{}, err
	}
	if !current.Connected {
		var retained bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE tenant_id = $1 AND retained(retention, created_at))`, a.TenantID).Scan(&retained); err != nil {
			return Integration{}, err
		}
		if retained {
			return Integration{}, ErrRetained
		}
		impact, err := GetImpact(ctx, tx, a)
		if err != nil {
			return Integration{}, err
		}
		if strings.TrimSpace(confirm) != impact.Confirm {
			return Integration{}, customers.ValidationError{"confirm": "Bitte den Namen genau so eingeben, um das Löschen zu bestätigen."}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE tenants SET master = 'sevdesk' WHERE id = $1`, a.TenantID); err != nil {
		return Integration{}, err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO integrations (tenant_id, provider, secret, next_run_at, wipe_pending) VALUES ($1, $2, $3, now(), $4)
ON CONFLICT (tenant_id, provider) DO UPDATE SET secret = $3, next_run_at = now(), error = NULL, lease_id = NULL, lease_until = NULL, connected_at = now(), wipe_pending = integrations.wipe_pending OR $4`,
		a.TenantID, Provider, box.Seal(token, SecretContext(a.TenantID)), !current.Connected)
	if err != nil {
		return Integration{}, err
	}
	if err := database.Audit(ctx, tx, a, "integration.connected", "tenant", a.TenantID); err != nil {
		return Integration{}, err
	}
	return GetIntegration(ctx, tx, a)
}

// Disconnect löscht den Token. Importierte Daten bleiben erhalten und werden wieder in Manduo geführt.
func Disconnect(ctx context.Context, tx pgx.Tx, a database.Actor) (Integration, error) {
	_, err := tx.Exec(ctx, `UPDATE integrations SET secret = NULL, next_run_at = NULL, error = NULL, lease_id = NULL, lease_until = NULL, wipe_pending = false WHERE tenant_id = $1 AND provider = $2`, a.TenantID, Provider)
	if err != nil {
		return Integration{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE tenants SET master = 'manduo' WHERE id = $1`, a.TenantID); err != nil {
		return Integration{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE external_decisions SET transfer = 'rejected', error = 'sevDesk wurde vor der Übertragung getrennt' WHERE tenant_id = $1 AND transfer = 'pending'`, a.TenantID); err != nil {
		return Integration{}, err
	}
	// Unklare Entwürfe verfallen, ihre Zeiten werden frei.
	if _, err := tx.Exec(ctx, `UPDATE time_entries SET draft_id = NULL, version = version + 1 WHERE tenant_id = $1 AND draft_id IN (SELECT id FROM invoice_drafts WHERE tenant_id = $1 AND status = 'pending')`, a.TenantID); err != nil {
		return Integration{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoice_drafts SET status = 'rejected', error = 'sevDesk wurde vor der Übertragung getrennt' WHERE tenant_id = $1 AND status = 'pending'`, a.TenantID); err != nil {
		return Integration{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox SET done_at = now() WHERE tenant_id = $1 AND done_at IS NULL`, a.TenantID); err != nil {
		return Integration{}, err
	}
	if err := database.Audit(ctx, tx, a, "integration.disconnected", "tenant", a.TenantID); err != nil {
		return Integration{}, err
	}
	return GetIntegration(ctx, tx, a)
}

func SyncNow(ctx context.Context, tx pgx.Tx, a database.Actor) (Integration, error) {
	tag, err := tx.Exec(ctx, `UPDATE integrations SET next_run_at = now() WHERE tenant_id = $1 AND provider = $2 AND secret IS NOT NULL`, a.TenantID, Provider)
	if err != nil {
		return Integration{}, err
	}
	if tag.RowsAffected() == 0 {
		return Integration{}, customers.ErrNotFound
	}
	return GetIntegration(ctx, tx, a)
}
