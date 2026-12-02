package httpapi

import (
	"context"
	"strings"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/sales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type portalRecord struct {
	ID      uuid.UUID        `json:"id"`
	Kind    string           `json:"kind"`
	Date    string           `json:"date"`
	Quote   *sales.Quote     `json:"quote,omitempty"`
	Order   *sales.Order     `json:"order,omitempty"`
	Billing *billing.Invoice `json:"billing,omitempty"`
}

func listPortalRecords(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[portalRecord], error) {
	page, err := database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `
WITH records AS (
  SELECT q.id, 'quote' AS kind, q.created_at AT TIME ZONE 'Europe/Berlin' AS record_date, v.title, coalesce(q.number,'') AS number, 'single' AS origin
  FROM quotes q JOIN quote_revisions v ON (v.tenant_id, v.quote_id, v.revision) = (q.tenant_id, q.id, q.revision)
  WHERE q.tenant_id = $1 AND q.customer_id = $2 AND NOT app_managed()
  UNION ALL
  SELECT o.id, 'order', o.accepted_at AT TIME ZONE 'Europe/Berlin', v.title, o.number, 'single'
  FROM orders o JOIN quote_revisions v ON (v.tenant_id, v.quote_id, v.revision) = (o.tenant_id, o.quote_id, o.revision)
  WHERE o.tenant_id = $1 AND o.customer_id = $2 AND NOT app_managed()
  UNION ALL
  SELECT i.id, i.kind, i.invoice_date::timestamp, i.title, i.number,
         CASE WHEN i.subscription_invoice THEN 'subscription' ELSE 'single' END
  FROM invoices i JOIN customers c ON (c.tenant_id, c.id) = (i.tenant_id, i.customer_id)
  WHERE i.tenant_id = $1 AND i.customer_id = $2 AND i.removed_at IS NULL
    AND (c.source = 'sevdesk' OR NOT app_managed())
    AND ((i.kind = 'invoice' AND $3) OR (i.kind = 'quote' AND app_managed()))
)
SELECT r.id, r.kind, to_char(r.record_date, 'YYYY-MM-DD') FROM records r WHERE true`,
		After:   "(r.record_date, r.id) < (SELECT record_date, id FROM records WHERE id = $%d)",
		Order:   "r.record_date DESC, r.id DESC",
		Search:  []string{"r.title", "r.number"},
		Filters: map[string]string{"kind": "r.kind", "origin": "r.origin"},
	}, []any{a.TenantID, a.CustomerID, billing.CanSee(a.ContactRole)}, func(row pgx.CollectableRow) (r portalRecord, err error) {
		err = row.Scan(&r.ID, &r.Kind, &r.Date)
		return r, err
	}, func(r portalRecord) uuid.UUID { return r.ID })
	if err != nil {
		return page, err
	}
	if err = loadRecordDetails(ctx, tx, a, page.Items, "quote", sales.ListQuotes, func(r *portalRecord, q sales.Quote) bool {
		if q.ID != r.ID {
			return false
		}
		r.Quote = &q
		return true
	}); err != nil {
		return page, err
	}
	if err = loadRecordDetails(ctx, tx, a, page.Items, "order", sales.ListOrders, func(r *portalRecord, o sales.Order) bool {
		if o.ID != r.ID {
			return false
		}
		r.Order = &o
		return true
	}); err != nil {
		return page, err
	}
	for _, source := range []struct {
		kind string
		load func(context.Context, pgx.Tx, database.Actor, database.Paging) (database.List[billing.Invoice], error)
	}{{"quote", billing.ListQuotes}, {"invoice", billing.ListInvoices}} {
		if err = loadRecordDetails(ctx, tx, a, page.Items, source.kind, source.load, func(r *portalRecord, i billing.Invoice) bool {
			if i.ID != r.ID {
				return false
			}
			r.Billing = &i
			return true
		}); err != nil {
			return page, err
		}
	}
	return page, nil
}

func loadRecordDetails[T any](ctx context.Context, tx pgx.Tx, a database.Actor, records []portalRecord, kind string,
	load func(context.Context, pgx.Tx, database.Actor, database.Paging) (database.List[T], error), set func(*portalRecord, T) bool,
) error {
	var ids []string
	for _, r := range records {
		if r.Kind == kind && r.Quote == nil {
			ids = append(ids, r.ID.String())
		}
	}
	if len(ids) == 0 {
		return nil
	}
	page, err := load(ctx, tx, a, database.Paging{Limit: len(ids), Filter: map[string]string{"id": strings.Join(ids, ",")}})
	if err != nil {
		return err
	}
	for index := range records {
		for _, item := range page.Items {
			if set(&records[index], item) {
				break
			}
		}
	}
	return nil
}
