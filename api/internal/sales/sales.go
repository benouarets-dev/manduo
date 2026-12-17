// Package sales verwaltet Anfragen, Angebote, Freigaben und Aufträge.
package sales

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

var (
	ErrStatus           = errors.New("not possible in this status")
	ErrExpired          = errors.New("quote has expired")
	ErrRevision         = errors.New("quote has changed")
	ErrApprovalRequired = errors.New("approval required")
	ErrSelfApproval     = errors.New("own request cannot be approved")
	ErrNotRequired      = errors.New("no approval required")
)

type RequestInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Request struct {
	ID         uuid.UUID `json:"id"`
	CustomerID uuid.UUID `json:"customerId"`
	Customer   string    `json:"customer"`
	Contact    string    `json:"contact"`
	RequestInput
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type QuoteInput struct {
	CustomerID uuid.UUID  `json:"customerId"`
	RequestID  *uuid.UUID `json:"requestId"`
	Title      string     `json:"title"`
	Intro      string     `json:"intro"`
	Footer     string     `json:"footer,omitempty"`
	Date       string     `json:"date,omitempty"`
	ValidUntil string     `json:"validUntil"`
	// Billing: fixed (Festpreis) oder hourly (Stundenabrechnung).
	Billing        string  `json:"billing"`
	Items          []Item  `json:"items"`
	DiscountCents  int64   `json:"discountCents,omitempty"`
	NumberOverride *string `json:"numberOverride,omitempty"`
}

type Quote struct {
	ID uuid.UUID `json:"id"`
	QuoteInput
	TaxRegime    string         `json:"taxRegime"`
	Customer     string         `json:"customer"`
	CustomerKind customers.Kind `json:"customerKind"`
	Number       *string        `json:"number"`
	Status       string         `json:"status"`
	Revision     int            `json:"revision"`
	Version      int            `json:"version"`
	Expired      bool           `json:"expired"`
	Totals       Totals         `json:"totals"`
	CreatedAt    time.Time      `json:"createdAt"`
	AcceptedOn   *string        `json:"acceptedOn,omitempty"`
	SentAt       *time.Time     `json:"sentAt"`
}

type Order struct {
	ID                    uuid.UUID      `json:"id"`
	QuoteID               uuid.UUID      `json:"quoteId"`
	CustomerID            uuid.UUID      `json:"customerId"`
	Customer              string         `json:"customer"`
	CustomerKind          customers.Kind `json:"customerKind"`
	Number                string         `json:"number"`
	Quote                 string         `json:"quote"`
	Title                 string         `json:"title"`
	Status                string         `json:"status"`
	ProjectID             *uuid.UUID     `json:"projectId,omitempty"`
	Totals                Totals         `json:"totals"`
	AcceptedBy            string         `json:"acceptedBy"`
	ApprovedBy            *string        `json:"approvedBy"`
	RecordedManually      bool           `json:"recordedManually,omitempty"`
	AcceptedAt            time.Time      `json:"acceptedAt"`
	Withdrawable          bool           `json:"withdrawable"`
	WithdrawalDeadline    *time.Time     `json:"withdrawalDeadline,omitempty"`
	WithdrawnAt           *time.Time     `json:"withdrawnAt,omitempty"`
	WithdrawalReceiptCode *string        `json:"withdrawalReceiptCode,omitempty"`
}

func fieldErrors(v customers.ValidationError) error {
	if len(v) > 0 {
		return v
	}
	return nil
}

func checkTitle(v customers.ValidationError, title *string) {
	*title = strings.TrimSpace(*title)
	if *title == "" {
		v["title"] = "Pflichtfeld."
	} else if !validText(*title, 200) {
		v["title"] = "Höchstens 200 Zeichen."
	}
}

const selectRequest = `
SELECT r.id, r.customer_id, c.display_name, k.first_name || ' ' || k.last_name, r.title, r.description, r.status, r.created_at
FROM requests r
JOIN customers c ON c.tenant_id = r.tenant_id AND c.id = r.customer_id
JOIN contacts k ON k.tenant_id = r.tenant_id AND k.id = r.contact_id
WHERE r.tenant_id = $1 AND (c.source = 'sevdesk' OR NOT app_managed()) `

func scanRequest(row pgx.CollectableRow) (r Request, err error) {
	err = row.Scan(&r.ID, &r.CustomerID, &r.Customer, &r.Contact, &r.Title, &r.Description, &r.Status, &r.CreatedAt)
	return r, err
}

func one[T any](rows pgx.Rows, err error, fn pgx.RowToFunc[T]) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, fn)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return out, err
}

func many[T any](rows pgx.Rows, err error, fn pgx.RowToFunc[T]) ([]T, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, fn)
}

func ListRequests(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Request], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectRequest, After: "r.id < $%d", Order: "r.id DESC",
		Search: []string{"r.title", "r.description", "c.display_name"}, Filters: map[string]string{"status": "r.status", "customer": "r.customer_id::text"}},
		[]any{a.TenantID}, scanRequest, func(x Request) uuid.UUID { return x.ID })
}

func GetRequest(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Request, error) {
	rows, err := tx.Query(ctx, selectRequest+`AND r.id = $2`, a.TenantID, id)
	return one(rows, err, scanRequest)
}

// CreateRequest legt eine Anfrage des angemeldeten Ansprechpartners an.
func CreateRequest(ctx context.Context, tx pgx.Tx, a database.Actor, in RequestInput) (Request, error) {
	v := customers.ValidationError{}
	checkTitle(v, &in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if !validText(in.Description, 5000) {
		v["description"] = "Höchstens 5000 Zeichen."
	}
	if err := fieldErrors(v); err != nil {
		return Request{}, err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO requests (tenant_id, customer_id, contact_id, title, description) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		a.TenantID, a.CustomerID, a.ContactID, in.Title, in.Description).Scan(&id)
	if err != nil {
		return Request{}, err
	}
	if err := database.Audit(ctx, tx, a, "request.created", "request", id); err != nil {
		return Request{}, err
	}
	return GetRequest(ctx, tx, a, id)
}

func CloseRequest(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Request, error) {
	tag, err := tx.Exec(ctx, `UPDATE requests SET status = 'closed' WHERE tenant_id = $1 AND id = $2 AND status = 'open'`, a.TenantID, id)
	if err != nil {
		return Request{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := GetRequest(ctx, tx, a, id); err != nil {
			return Request{}, err
		}
		return Request{}, ErrStatus
	}
	if err := database.Audit(ctx, tx, a, "request.closed", "request", id); err != nil {
		return Request{}, err
	}
	return GetRequest(ctx, tx, a, id)
}

func (in *QuoteInput) validate() error {
	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	if !validText(in.Title, 200) {
		v["title"] = "Höchstens 200 Zeichen."
	}
	// Einleitung und Fußtext kommen aus dem Rich-Text-Editor und werden im Browser als HTML gezeigt.
	in.Intro = pdfstyle.SanitizeRichHTML(in.Intro)
	if !validText(in.Intro, 5000) {
		v["intro"] = "Höchstens 5000 Zeichen."
	}
	in.Footer = pdfstyle.SanitizeRichHTML(in.Footer)
	if !validText(in.Footer, 5000) {
		v["footer"] = "Höchstens 5000 Zeichen."
	}
	in.Date = strings.TrimSpace(in.Date)
	if in.Date != "" {
		if d, err := time.Parse(time.DateOnly, in.Date); err != nil || d.Year() < 2000 || d.Year() > 2200 {
			v["date"] = "Bitte ein gültiges Angebotsdatum angeben."
		}
	}
	if d, err := time.Parse(time.DateOnly, in.ValidUntil); err != nil || d.Year() < 2000 || d.Year() > 2200 {
		v["validUntil"] = "Bitte ein Datum angeben."
	}
	if in.Billing == "" {
		in.Billing = "fixed"
	}
	if in.Billing != "fixed" && in.Billing != "hourly" {
		v["billing"] = "Erlaubt sind fixed und hourly."
	}
	if in.NumberOverride != nil {
		trimmed := strings.TrimSpace(*in.NumberOverride)
		in.NumberOverride = &trimmed
		if !database.ValidDocumentNumber(trimmed) {
			v["numberOverride"] = "Die Nummer darf höchstens 120 Zeichen lang sein und keine Steuerzeichen enthalten."
		}
	}
	checkItems(v, in.Items)
	if len(v) == 0 && (in.DiscountCents < 0 || in.DiscountCents > Sum(in.Items, nil, 0).NetCents) {
		v["discountCents"] = "Der Angebotsrabatt darf die Netto-Zwischensumme der Pflichtpositionen nicht übersteigen."
	}
	return fieldErrors(v)
}

// Führt sevDesk die Angebote, gibt es keine eigenen.
const selectQuote = `
SELECT q.id, q.customer_id, q.request_id, v.title, v.intro, v.footer, to_char(v.valid_until, 'YYYY-MM-DD'), v.billing, v.items, c.display_name, q.customer_kind,
       q.number, q.status, q.revision, q.version, v.valid_until < (now() AT TIME ZONE 'Europe/Berlin')::date, q.created_at, v.sent_at, v.tax_regime, v.discount_cents,
       to_char(COALESCE(v.document_date, (COALESCE(v.sent_at, q.created_at) AT TIME ZONE 'Europe/Berlin')::date), 'YYYY-MM-DD'), NULLIF(q.number_override, ''),
       (SELECT to_char(o.accepted_at AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD')
        FROM orders o WHERE o.tenant_id = q.tenant_id AND o.quote_id = q.id)
FROM quotes q
JOIN quote_revisions v ON v.tenant_id = q.tenant_id AND v.quote_id = q.id AND v.revision = q.revision
JOIN customers c ON c.tenant_id = q.tenant_id AND c.id = q.customer_id
WHERE q.tenant_id = $1 AND NOT app_managed() `

func scanQuote(row pgx.CollectableRow) (q Quote, err error) {
	err = row.Scan(&q.ID, &q.CustomerID, &q.RequestID, &q.Title, &q.Intro, &q.Footer, &q.ValidUntil, &q.Billing, &q.Items, &q.Customer, &q.CustomerKind,
		&q.Number, &q.Status, &q.Revision, &q.Version, &q.Expired, &q.CreatedAt, &q.SentAt, &q.TaxRegime, &q.DiscountCents, &q.Date, &q.NumberOverride, &q.AcceptedOn)
	q.Totals = Sum(q.Items, nil, q.DiscountCents)
	return q, err
}

func ListQuotes(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Quote], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectQuote, After: "q.id < $%d", Order: "q.id DESC",
		Search: []string{"coalesce(q.number, '')", "v.title", "c.display_name", "v.intro", "v.items::text"}, Filters: map[string]string{"status": "q.status", "billing": "v.billing", "customer": "q.customer_id::text", "id": "q.id::text", "request": "q.request_id::text"}},
		[]any{a.TenantID}, scanQuote, func(x Quote) uuid.UUID { return x.ID })
}

func GetQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	rows, err := tx.Query(ctx, selectQuote+`AND q.id = $2`, a.TenantID, id)
	return one(rows, err, scanQuote)
}

// lockQuote sperrt erst den Kunden, dann das Angebot. Damit laufen Annahmen, Freigaben
// und Regeländerungen eines Kunden nacheinander.
func lockQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	q, err := GetQuote(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	if _, err := customers.Lock(ctx, tx, a, q.CustomerID); err != nil {
		return q, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM quotes WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return q, err
	}
	return GetQuote(ctx, tx, a, id)
}

func applyCentralTaxToQuoteItems(ctx context.Context, tx pgx.Tx, a database.Actor, items []Item) (string, error) {
	settings, err := billing.GetTaxSettings(ctx, tx, a)
	if err != nil {
		return "", err
	}
	if settings.Locked && settings.TaxRegime == billing.TaxSmallBusiness {
		for i := range items {
			items[i].TaxRate = 0
		}
	}
	return settings.TaxRegime, nil
}

func validateQuoteInventoryArticles(ctx context.Context, tx pgx.Tx, a database.Actor, items []Item) error {
	for _, it := range items {
		if it.ArticleID == nil || *it.ArticleID == uuid.Nil {
			continue
		}
		ok, err := quoteArticleAvailable(ctx, tx, a, *it.ArticleID)
		if err != nil {
			return err
		}
		if !ok {
			return customers.ValidationError{"items": "Mindestens ein ausgewählter Artikel ist im Inventar nicht verfügbar oder archiviert."}
		}
	}
	return nil
}

func quoteArticleAvailable(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (available bool, err error) {
	err = tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM articles WHERE tenant_id = $1 AND id = $2 AND archived_at IS NULL
)`, a.TenantID, id).Scan(&available)
	return available, err
}

func CreateQuote(ctx context.Context, tx pgx.Tx, a database.Actor, in QuoteInput) (Quote, error) {
	if err := in.validate(); err != nil {
		return Quote{}, err
	}
	if err := validateQuoteInventoryArticles(ctx, tx, a, in.Items); err != nil {
		return Quote{}, err
	}
	if managed, err := database.Managed(ctx, tx, a); err != nil {
		return Quote{}, err
	} else if managed {
		return Quote{}, customers.ErrManaged
	}
	taxRegime, err := applyCentralTaxToQuoteItems(ctx, tx, a, in.Items)
	if err != nil {
		return Quote{}, err
	}
	kind, err := customers.Lock(ctx, tx, a, in.CustomerID)
	if errors.Is(err, customers.ErrNotFound) {
		return Quote{}, customers.ValidationError{"customerId": "Unbekannter Kunde."}
	} else if err != nil {
		return Quote{}, err
	}
	if in.RequestID != nil {
		tag, err := tx.Exec(ctx, `UPDATE requests SET status = 'quoted' WHERE tenant_id = $1 AND id = $2 AND customer_id = $3 AND status = 'open'`, a.TenantID, in.RequestID, in.CustomerID)
		if err != nil {
			return Quote{}, err
		}
		if tag.RowsAffected() == 0 {
			return Quote{}, customers.ValidationError{"requestId": "Die Anfrage gehört nicht zum Kunden oder ist nicht mehr offen."}
		}
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO quotes (tenant_id, customer_id, customer_kind, request_id, number_override) VALUES ($1, $2, $3, $4, COALESCE($5, '')) RETURNING id`,
		a.TenantID, in.CustomerID, kind, in.RequestID, in.NumberOverride).Scan(&id)
	if err != nil {
		return Quote{}, err
	}
	if err := insertRevision(ctx, tx, a, in.CustomerID, id, 1, in, taxRegime); err != nil {
		return Quote{}, err
	}
	if err := database.Audit(ctx, tx, a, "quote.created", "quote", id); err != nil {
		return Quote{}, err
	}
	return GetQuote(ctx, tx, a, id)
}

func insertRevision(ctx context.Context, tx pgx.Tx, a database.Actor, customer, quote uuid.UUID, revision int, in QuoteInput, taxRegime string) error {
	_, err := tx.Exec(ctx, `
INSERT INTO quote_revisions (tenant_id, customer_id, quote_id, revision, title, intro, footer, valid_until, items, billing, tax_regime, discount_cents, document_date)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::text::date, $9, $10, $11, $12,
        COALESCE(NULLIF($13, '')::date, (now() AT TIME ZONE 'Europe/Berlin')::date))`, a.TenantID, customer, quote, revision, in.Title, in.Intro, in.Footer, in.ValidUntil, in.Items, in.Billing, taxRegime, in.DiscountCents, in.Date)
	return err
}

// UpdateQuote ändert einen Entwurf. Kunde und Anfrage bleiben unverändert.
func UpdateQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int, in QuoteInput) (Quote, error) {
	if err := in.validate(); err != nil {
		return Quote{}, err
	}
	if err := validateQuoteInventoryArticles(ctx, tx, a, in.Items); err != nil {
		return Quote{}, err
	}
	taxRegime, err := applyCentralTaxToQuoteItems(ctx, tx, a, in.Items)
	if err != nil {
		return Quote{}, err
	}
	q, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	switch {
	case q.Status != "draft":
		return q, ErrStatus
	case q.Version != version:
		return q, customers.ErrStale
	}
	if in.NumberOverride != nil && *in.NumberOverride != "" && q.Number != nil {
		return q, customers.ValidationError{"numberOverride": "Die vergebene Angebotsnummer ist festgeschrieben."}
	}
	if in.NumberOverride != nil && q.Number == nil {
		if _, err := tx.Exec(ctx, `UPDATE quotes SET number_override = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, *in.NumberOverride); err != nil {
			return q, err
		}
	}
	if in.Date == "" {
		in.Date = q.Date
	}
	_, err = tx.Exec(ctx, `UPDATE quote_revisions SET title = $4, intro = $5, footer = $6, valid_until = $7::text::date, items = $8, billing = $9, tax_regime = $10, discount_cents = $11, document_date = $12::text::date WHERE tenant_id = $1 AND quote_id = $2 AND revision = $3`,
		a.TenantID, id, q.Revision, in.Title, in.Intro, in.Footer, in.ValidUntil, in.Items, in.Billing, taxRegime, in.DiscountCents, in.Date)
	if err != nil {
		return q, err
	}
	return finish(ctx, tx, a, id, "draft", "quote.updated")
}

func finish(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status, action string) (Quote, error) {
	if _, err := tx.Exec(ctx, `UPDATE quotes SET status = $3, version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status); err != nil {
		return Quote{}, err
	}
	if err := database.Audit(ctx, tx, a, action, "quote", id); err != nil {
		return Quote{}, err
	}
	return GetQuote(ctx, tx, a, id)
}

// SendQuote macht die Revision unveränderlich und im Portal sichtbar.
func SendQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	q, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	if q.Status != "draft" {
		return q, ErrStatus
	}
	if q.Number == nil {
		override := ""
		if q.NumberOverride != nil {
			override = *q.NumberOverride
		}
		n, err := database.IssueDocumentNumber(ctx, tx, a, true, "AN", override)
		if errors.Is(err, database.ErrDocumentNumberTaken) {
			return q, customers.ValidationError{"numberOverride": "Diese Angebotsnummer ist bereits vergeben."}
		}
		if err != nil {
			return q, err
		}
		if _, err := tx.Exec(ctx, `UPDATE quotes SET number = $3, number_override = '' WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, n); err != nil {
			return q, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE quote_revisions SET sent_at = now() WHERE tenant_id = $1 AND quote_id = $2 AND revision = $3`, a.TenantID, id, q.Revision); err != nil {
		return q, err
	}
	sent, err := finish(ctx, tx, a, id, "sent", "quote.sent")
	if err != nil {
		return sent, err
	}
	label := quoteLabel(sent.Number, sent.Title)
	if err := notifyCustomerContacts(ctx, tx, a, sent.CustomerID, "quote.sent",
		"Neues Angebot verfügbar",
		label+" liegt im Portal zur Prüfung bereit.",
		"/quotes"); err != nil {
		return sent, err
	}
	return sent, nil
}

// ReviseQuote nimmt ein Angebot zurück und beginnt einen Entwurf mit neuer Revision.
// Freigaben der alten Revision gelten nicht weiter.
func ReviseQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	q, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	if q.Status == "draft" || q.Status == "accepted" {
		return q, ErrStatus
	}
	if err := insertRevision(ctx, tx, a, q.CustomerID, id, q.Revision+1, q.QuoteInput, q.TaxRegime); err != nil {
		return q, err
	}
	if _, err := tx.Exec(ctx, `UPDATE quotes SET revision = revision + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return q, err
	}
	return finish(ctx, tx, a, id, "draft", "quote.revised")
}

func WithdrawQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	q, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return q, err
	}
	if q.Status != "sent" {
		return q, ErrStatus
	}
	return finish(ctx, tx, a, id, "withdrawn", "quote.withdrawn")
}

const selectOrder = `
SELECT o.id, o.quote_id, o.customer_id, c.display_name, c.kind, o.number, q.number, v.title, o.net_cents, o.tax_cents, o.gross_cents,
       CASE WHEN o.recorded_by IS NULL THEN k.first_name || ' ' || k.last_name
            WHEN app_customer_id() IS NULL THEN 'Erfasst von ' || coalesce(u.display_name, 'Vertrieb')
            ELSE 'Außerhalb des Portals' END,
       p.first_name || ' ' || p.last_name, o.accepted_at, o.recorded_by IS NOT NULL,
       (c.kind = 'person' AND o.withdrawn_at IS NULL AND now() <= o.accepted_at + interval '14 days'),
       CASE WHEN c.kind = 'person' THEN o.accepted_at + interval '14 days' END,
       o.withdrawn_at, w.receipt_code, CASE WHEN o.withdrawn_at IS NOT NULL THEN 'withdrawn' ELSE o.status END, pr.id
FROM orders o
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN quotes q ON q.tenant_id = o.tenant_id AND q.id = o.quote_id
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision
LEFT JOIN contacts k ON k.tenant_id = o.tenant_id AND k.id = o.accepted_by
LEFT JOIN users u ON u.id = o.recorded_by
LEFT JOIN approvals f ON f.tenant_id = o.tenant_id AND f.id = o.approval_id
LEFT JOIN contacts p ON p.tenant_id = f.tenant_id AND p.id = f.decided_by
LEFT JOIN order_withdrawals w ON w.tenant_id = o.tenant_id AND w.order_id = o.id AND w.status = 'confirmed'
LEFT JOIN projects pr ON pr.tenant_id = o.tenant_id AND pr.order_id = o.id AND app_customer_id() IS NULL
WHERE o.tenant_id = $1 AND NOT app_managed()`

func scanOrder(row pgx.CollectableRow) (o Order, err error) {
	err = row.Scan(&o.ID, &o.QuoteID, &o.CustomerID, &o.Customer, &o.CustomerKind, &o.Number, &o.Quote, &o.Title,
		&o.Totals.NetCents, &o.Totals.TaxCents, &o.Totals.GrossCents,
		&o.AcceptedBy, &o.ApprovedBy, &o.AcceptedAt, &o.RecordedManually,
		&o.Withdrawable, &o.WithdrawalDeadline, &o.WithdrawnAt, &o.WithdrawalReceiptCode, &o.Status, &o.ProjectID)
	return o, err
}

func ListOrders(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Order], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectOrder, After: "o.id < $%d", Order: "o.id DESC",
		Search: []string{"o.number", "v.title", "c.display_name", "q.number"}, Filters: map[string]string{"customer": "o.customer_id::text", "id": "o.id::text", "request": "q.request_id::text"}},
		[]any{a.TenantID}, scanOrder, func(x Order) uuid.UUID { return x.ID })
}

// CanOrder: wer anfragen, Freigaben anfordern und Angebote annehmen darf.
func CanOrder(r identity.ContactRole) bool {
	return r == identity.ContactAdmin || r == identity.ContactEmployee
}

func mayOrder(a database.Actor) bool { return CanOrder(a.ContactRole) }

func canApprove(a database.Actor) bool {
	return a.ContactRole == identity.ContactAdmin || a.Approver
}
