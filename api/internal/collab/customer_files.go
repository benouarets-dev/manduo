package collab

import (
	"context"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CustomerFile struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Reference  string    `json:"reference"`
	Date       string    `json:"date"`
	Status     string    `json:"status"`
	Visibility string    `json:"visibility"`
}

func ListCustomerFiles(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, p database.Paging) (database.List[CustomerFile], error) {
	return listCustomerFiles(ctx, tx, a, customer, p, "")
}

func ListCustomerRecords(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, p database.Paging) (database.List[CustomerFile], error) {
	return listCustomerFiles(ctx, tx, a, customer, p, `
    UNION ALL

    SELECT i.id, i.type, i.title, i.number, i.invoice_date, i.status, ''
    FROM invoices i
    WHERE i.tenant_id = $1 AND i.customer_id = $2 AND i.kind = 'invoice' AND i.removed_at IS NULL

    UNION ALL

    SELECT q.id, 'quote', r.title, coalesce(q.number, ''), (q.created_at AT TIME ZONE 'Europe/Berlin')::date, q.status, ''
    FROM quotes q
    JOIN quote_revisions r ON r.tenant_id = q.tenant_id AND r.quote_id = q.id AND r.revision = q.revision
    WHERE q.tenant_id = $1 AND q.customer_id = $2

    UNION ALL

    SELECT o.id, 'order', r.title, o.number, (o.accepted_at AT TIME ZONE 'Europe/Berlin')::date, '', ''
    FROM orders o
    JOIN quote_revisions r ON r.tenant_id = o.tenant_id AND r.quote_id = o.quote_id AND r.revision = o.revision
    WHERE o.tenant_id = $1 AND o.customer_id = $2

    UNION ALL

    SELECT e.id, 'expense', e.title, e.reference, e.expense_date, e.status, ''
    FROM expenses e
    JOIN customers c ON c.tenant_id = e.tenant_id AND c.id = $2
    WHERE e.tenant_id = $1 AND btrim(c.display_name) <> '' AND lower(e.vendor) = lower(c.display_name)
`)
}

func listCustomerFiles(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, p database.Paging, recordsQuery string) (database.List[CustomerFile], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `
WITH files AS (
    SELECT d.id, 'document' AS kind, d.name AS title, v.filename AS reference,
           (v.created_at AT TIME ZONE 'Europe/Berlin')::date AS file_date,
           ''::text AS status, d.visibility
    FROM documents d
    JOIN LATERAL (
        SELECT filename, created_at FROM document_versions v
        WHERE v.tenant_id = d.tenant_id AND v.document_id = d.id
        ORDER BY version DESC LIMIT 1
    ) v ON true
    WHERE d.tenant_id = $1 AND d.customer_id = $2 AND d.kind = 'document' AND d.archived_at IS NULL

    UNION ALL

    SELECT l.id, 'letter', l.subject, l.number, l.letter_date, l.status, l.visibility
    FROM business_letters l
    WHERE l.tenant_id = $1 AND l.customer_id = $2
` + recordsQuery + `)
SELECT f.id, f.kind, f.title, f.reference, to_char(f.file_date, 'YYYY-MM-DD'), f.status, f.visibility
FROM files f
JOIN customers c ON c.tenant_id = $1 AND c.id = $2
WHERE ` + visible,
		After:   "(f.file_date, f.id) < (SELECT file_date, id FROM files WHERE id = $%d)",
		Order:   "f.file_date DESC, f.id DESC",
		Search:  []string{"f.title", "f.reference"},
		Filters: map[string]string{"kind": "f.kind", "visibility": "f.visibility"},
	}, []any{a.TenantID, customer}, func(row pgx.CollectableRow) (f CustomerFile, err error) {
		err = row.Scan(&f.ID, &f.Kind, &f.Title, &f.Reference, &f.Date, &f.Status, &f.Visibility)
		return f, err
	}, func(f CustomerFile) uuid.UUID { return f.ID })
}
