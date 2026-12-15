package crm

import (
	"context"
	"errors"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type documentTarget struct {
	selection string
	column    string
}

var documentTargets = map[string]documentTarget{
	quoteTable: {
		selection: `SELECT q.id, concat_ws(' · ', nullif(q.number, ''), v.title), q.number, c.display_name
FROM quotes q
JOIN quote_revisions v ON (v.tenant_id, v.quote_id, v.revision) = (q.tenant_id, q.id, q.revision)
JOIN customers c ON (c.tenant_id, c.id) = (q.tenant_id, q.customer_id)
WHERE q.tenant_id = $1 AND NOT app_managed()
UNION ALL
SELECT i.id, concat_ws(' · ', nullif(i.number, ''), i.title), i.number, c.display_name
FROM invoices i JOIN customers c ON (c.tenant_id, c.id) = (i.tenant_id, i.customer_id)
WHERE i.tenant_id = $1 AND i.kind = 'quote' AND i.removed_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed())`,
		column: "quote_id",
	},
	orderTable: {
		selection: `SELECT o.id, concat_ws(' · ', o.number, v.title), o.number, c.display_name
FROM orders o
JOIN quote_revisions v ON (v.tenant_id, v.quote_id, v.revision) = (o.tenant_id, o.quote_id, o.revision)
JOIN customers c ON (c.tenant_id, c.id) = (o.tenant_id, o.customer_id)
WHERE o.tenant_id = $1 AND NOT app_managed()`,
		column: "order_id",
	},
	invoiceTable: {
		selection: `SELECT i.id, concat_ws(' · ', nullif(i.number, ''), i.title), i.number, c.display_name
FROM invoices i JOIN customers c ON (c.tenant_id, c.id) = (i.tenant_id, i.customer_id)
WHERE i.tenant_id = $1 AND i.kind = 'invoice' AND i.removed_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed())`,
		column: "invoice_id",
	},
}

func canSeeInvoices(a database.Actor) bool {
	return a.Role.CanSeeInvoices() || a.BillingRead
}

func documentChoices(ctx context.Context, tx pgx.Tx, a database.Actor, key string, p database.Paging) ([]Choice, error) {
	if key == invoiceTable && !canSeeInvoices(a) {
		return []Choice{}, nil
	}
	target := documentTargets[key]
	rows, err := tx.Query(ctx, `
SELECT id, label FROM (`+target.selection+`) AS d(id, label, number, customer)
WHERE strpos(lower(concat_ws(' ', label, customer)), lower($2)) > 0
ORDER BY id DESC LIMIT $3`, a.TenantID, p.Search, p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (out Choice, err error) {
		err = row.Scan(&out.ID, &out.Name)
		return out, err
	})
}

func writeDocumentRelation(ctx context.Context, tx pgx.Tx, a database.Actor, table string, record uuid.UUID, field Field, id uuid.UUID) error {
	if field.Target == invoiceTable && !canSeeInvoices(a) {
		return invalid("Keine Berechtigung für das Rechnungsfeld %q.", field.Name)
	}
	target := documentTargets[field.Target]
	column := target.column
	// Imported quotes are represented by invoices with kind=quote.
	if field.Target == quoteTable {
		var external bool
		err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM invoices WHERE tenant_id = $1 AND id = $2 AND kind = 'quote')`, a.TenantID, id).Scan(&external)
		if err != nil {
			return err
		}
		if external {
			column = "invoice_id"
		}
	}
	var found uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT id FROM (`+target.selection+`) AS d(id, label, number, customer)
WHERE id = $2`, a.TenantID, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid("Das Ziel für %q ist nicht vorhanden.", field.Name)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO crm_record_relations (tenant_id, table_key, record_id, field_key, `+column+`)
VALUES ($1, $2, $3, $4, $5)`, a.TenantID, table, record, field.Key, id)
	return err
}
