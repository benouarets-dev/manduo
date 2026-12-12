package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type Draft struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	Minutes   int64     `json:"minutes"`
	RateCents int64     `json:"rateCents"`
	NetCents  int64     `json:"netCents"`
	// Number ist die Rechnungsnummer aus sevDesk, sobald es sie gibt.
	Number    *string   `json:"number"`
	Error     *string   `json:"error"`
	CreatedAt time.Time `json:"createdAt"`
}

type BillingWork struct {
	ID              uuid.UUID `json:"id"`
	Title           string    `json:"title"`
	Customer        string    `json:"customer"`
	UnbilledMinutes int64     `json:"unbilledMinutes"`
	PendingDrafts   int       `json:"pendingDrafts"`
	FailedDrafts    int       `json:"failedDrafts"`
}

func ListBillingWork(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[BillingWork], error) {
	const query = `
SELECT p.id, p.title, c.display_name, hours.minutes, drafts.pending, drafts.failed
FROM projects p JOIN customers c ON c.tenant_id = p.tenant_id AND c.id = p.customer_id
CROSS JOIN LATERAL (
  SELECT coalesce(sum(` + billable + `), 0)::bigint AS minutes
  FROM time_entries e
  WHERE e.tenant_id = p.tenant_id AND e.project_id = p.id AND e.ended_at IS NOT NULL AND e.deleted_at IS NULL
    AND e.billable AND e.draft_id IS NULL AND e.invoice_id IS NULL AND (p.billing = 'hourly' OR e.extra_work)
) hours
CROSS JOIN LATERAL (
  SELECT count(*)::int AS pending, count(*) FILTER (WHERE d.error IS NOT NULL)::int AS failed
  FROM invoice_drafts d WHERE d.tenant_id = p.tenant_id AND d.project_id = p.id AND d.status = 'pending'
) drafts
WHERE p.tenant_id = $1 AND p.archived_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed())
  AND (hours.minutes > 0 OR drafts.pending > 0) `
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: query, Order: "p.id DESC", After: "p.id < $%d",
	}, []any{a.TenantID}, pgx.RowToStructByPos[BillingWork], func(item BillingWork) uuid.UUID { return item.ID })
}

// ExtraTimeEntry beschreibt eine als Zusatzleistung erfasste, abgeschlossene Zeit.
type ExtraTimeEntry struct {
	ID              uuid.UUID  `json:"id"`
	Date            string     `json:"date"`
	Description     string     `json:"description"`
	Task            *string    `json:"task"`
	User            string     `json:"user"`
	BillableMinutes int64      `json:"billableMinutes"`
	InvoiceID       *uuid.UUID `json:"invoiceId"`
	Invoiced        bool       `json:"invoiced"`
}

// Billing zeigt, was abgerechnet werden kann. Reason nennt, warum es nicht geht:
// managed, rate, times, quote, quote_status, pending oder done.
type Billing struct {
	Rate              Rate               `json:"rate"`
	Minutes           int64              `json:"minutes"`
	NetCents          int64              `json:"netCents"`
	Reason            string             `json:"reason"`
	Drafts            []Draft            `json:"drafts"`
	Invoices          []LinkedInvoice    `json:"invoices"`
	ExtraWork         []ExtraWork        `json:"extraWork"`
	ExtraTimeEntries  []ExtraTimeEntry   `json:"extraTimeEntries"`
	OpenExtraMinutes  int64              `json:"openExtraMinutes"`
	OpenExtraNetCents int64              `json:"openExtraNetCents"`
	OpenExtraCount    int                `json:"openExtraCount"`
	InstallmentDrafts []InstallmentDraft `json:"installmentDrafts"`
}

// DraftInput wiederholt, was angezeigt wurde. Weicht es inzwischen ab, entsteht kein Entwurf.
type DraftInput struct {
	Minutes  int64 `json:"minutes"`
	NetCents int64 `json:"netCents"`
}

type billedEntry struct {
	id      uuid.UUID
	day     string
	text    string
	minutes int64
}

func openEntries(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID) ([]billedEntry, error) {
	rows, err := tx.Query(ctx, `
SELECT e.id, to_char(e.started_at AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD'), e.description, `+billable+`
FROM time_entries e WHERE e.tenant_id = $1 AND e.project_id = $2 AND e.ended_at IS NOT NULL AND e.deleted_at IS NULL AND e.draft_id IS NULL AND e.invoice_id IS NULL AND e.billable
ORDER BY e.started_at, e.id`, a.TenantID, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e billedEntry, err error) {
		err = row.Scan(&e.id, &e.day, &e.text, &e.minutes)
		return e, err
	})
}

func extraTimeEntries(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID) ([]ExtraTimeEntry, error) {
	rows, err := tx.Query(ctx, `
SELECT e.id, to_char(e.started_at AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD'), e.description, k.title, u.display_name, `+billable+`, e.invoice_id, (e.draft_id IS NOT NULL OR e.invoice_id IS NOT NULL)
FROM time_entries e
JOIN users u ON u.id = e.user_id
LEFT JOIN project_tasks k ON k.tenant_id = e.tenant_id AND k.id = e.task_id
WHERE e.tenant_id = $1 AND e.project_id = $2 AND e.ended_at IS NOT NULL AND e.deleted_at IS NULL AND e.extra_work AND e.billable
ORDER BY e.started_at ASC, e.id ASC`, a.TenantID, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExtraTimeEntry])
}

// netto rechnet Minuten zum Stundensatz, kaufmännisch gerundet wie eine Position in sevDesk.
func netto(minutes, rate int64) int64 { return (minutes*rate + 30) / 60 }

func GetBilling(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Billing, error) {
	b, p, _, err := billingState(ctx, tx, a, id)
	if err != nil {
		return b, err
	}
	if b.Invoices, err = linkedInvoices(ctx, tx, a, p); err != nil {
		return b, err
	}
	if b.ExtraWork, err = extraWork(ctx, tx, a, id); err != nil {
		return b, err
	}
	if b.ExtraTimeEntries, err = extraTimeEntries(ctx, tx, a, id); err != nil {
		return b, err
	}
	for _, et := range b.ExtraTimeEntries {
		if !et.Invoiced {
			b.OpenExtraMinutes += et.BillableMinutes
			b.OpenExtraCount++
		}
	}
	if b.Rate.Effective != nil && b.OpenExtraMinutes > 0 {
		b.OpenExtraNetCents += netto(b.OpenExtraMinutes, *b.Rate.Effective)
	}
	for _, ew := range b.ExtraWork {
		if ew.InvoiceID == nil {
			b.OpenExtraCount++
			if ew.NetCents != nil {
				b.OpenExtraNetCents += *ew.NetCents
			}
		}
	}
	b.InstallmentDrafts, err = installmentDrafts(ctx, tx, a, id)
	return b, err
}

func billingState(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Billing, Project, []billedEntry, error) {
	var b Billing
	p, err := Get(ctx, tx, a, id)
	if err != nil {
		return b, p, nil, err
	}
	if b.Rate, err = GetRate(ctx, tx, a, &p.CustomerID, &id); err != nil {
		return b, p, nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT d.id, d.kind, d.status, d.minutes, d.rate_cents, d.net_cents, i.number, d.error, d.created_at
FROM invoice_drafts d LEFT JOIN invoices i ON i.tenant_id = d.tenant_id AND i.kind = 'invoice' AND i.external_id = d.external_id AND i.issuer = 'sevdesk'
WHERE d.tenant_id = $1 AND d.project_id = $2 ORDER BY d.id DESC LIMIT 50`, a.TenantID, id)
	if err != nil {
		return b, p, nil, err
	}
	if b.Drafts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Draft]); err != nil {
		return b, p, nil, err
	}
	pending, created := false, false
	for _, d := range b.Drafts {
		pending = pending || d.Status == "pending"
		created = created || d.Status == "created"
	}
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return b, p, nil, err
	}
	if p.Billing == "hourly" {
		entries, err := openEntries(ctx, tx, a, id)
		if err != nil {
			return b, p, nil, err
		}
		for _, e := range entries {
			b.Minutes += e.minutes
		}
		if b.Rate.Effective != nil {
			b.NetCents = netto(b.Minutes, *b.Rate.Effective)
		}
		switch {
		case !managed:
			b.Reason = "managed"
		case pending:
			b.Reason = "pending"
		case b.Rate.Effective == nil:
			b.Reason = "rate"
		case b.Minutes == 0:
			b.Reason = "times"
		}
		return b, p, entries, nil
	}
	// Auch bei Festpreis-Projekten bleibt der effektive Stundensatz für Zusatzleistungen erhalten.
	var status *string
	err = tx.QueryRow(ctx, `SELECT status, net_cents FROM invoices WHERE tenant_id = $1 AND id = $2 AND kind = 'quote' AND removed_at IS NULL`, a.TenantID, p.ExternalQuoteID).Scan(&status, &b.NetCents)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return b, p, nil, err
	}
	switch {
	case !managed:
		b.Reason = "managed"
	case pending:
		b.Reason = "pending"
	case created:
		b.Reason = "done"
	case status == nil:
		b.Reason = "quote"
	case *status != "accepted":
		// Offen oder in sevDesk schon (teilweise) berechnet.
		b.Reason = "quote_status"
	}
	return b, p, nil, nil
}

// CreateDraft hält die Abrechnung fest und sperrt die Zeiten; der Worker legt den Entwurf in sevDesk an.
func CreateDraft(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in DraftInput) (Billing, error) {
	p, err := lock(ctx, tx, a, id)
	if err != nil {
		return Billing{}, err
	}
	if _, err := customers.Lock(ctx, tx, a, p.CustomerID); err != nil {
		return Billing{}, err
	}
	if p.ArchivedAt != nil {
		return Billing{}, ErrArchived
	}
	b, p, entries, err := billingState(ctx, tx, a, id)
	if err != nil {
		return b, err
	}
	if b.Reason != "" {
		return b, ErrBilling
	}
	if b.Minutes != in.Minutes || b.NetCents != in.NetCents {
		return b, ErrChanged
	}
	var rate int64
	if b.Rate.Effective != nil {
		rate = *b.Rate.Effective
	}
	var from, until *string
	lines := make([]string, 0, len(entries))
	ids := make([]uuid.UUID, 0, len(entries))
	for _, e := range entries {
		day, _ := time.Parse(time.DateOnly, e.day)
		text := e.text
		if text == "" {
			text = "Leistung"
		}
		lines = append(lines, fmt.Sprintf("%s %s: %d:%02d Std.", day.Format("02.01.2006"), text, e.minutes/60, e.minutes%60))
		ids = append(ids, e.id)
		if from == nil {
			from = &e.day
		}
		until = &e.day
	}
	var draft uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO invoice_drafts (tenant_id, customer_id, project_id, kind, title, minutes, rate_cents, net_cents, statement, service_from, service_until, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::date, $11::text::date, $12) RETURNING id`,
		a.TenantID, p.CustomerID, id, p.Billing, p.Title, b.Minutes, rate, b.NetCents, strings.Join(lines, "\n"), from, until, a.UserID).Scan(&draft)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return b, ErrBilling
	} else if err != nil {
		return b, err
	}
	if _, err := tx.Exec(ctx, `UPDATE time_entries SET draft_id = $3, version = version + 1 WHERE tenant_id = $1 AND id = ANY($2)`, a.TenantID, ids, draft); err != nil {
		return b, err
	}
	if err := database.Audit(ctx, tx, a, "invoice_draft.created", "invoice_draft", draft); err != nil {
		return b, err
	}
	return GetBilling(ctx, tx, a, id)
}
