package sales

import (
	"context"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CopyQuote übernimmt die Positionen der aktuellen Fassung in einen neuen, unnummerierten Entwurf.
func CopyQuote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Quote, error) {
	source, err := GetQuote(ctx, tx, a, id)
	if err != nil {
		return Quote{}, err
	}
	in := source.QuoteInput
	in.RequestID = nil
	in.Date = ""
	in.NumberOverride = nil
	in.ValidUntil = time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly)
	for index := range in.Items {
		item := &in.Items[index]
		if item.ArticleID != nil {
			available, err := quoteArticleAvailable(ctx, tx, a, *item.ArticleID)
			if err != nil {
				return Quote{}, err
			}
			if !available {
				item.ArticleID = nil
			}
		}
	}
	return CreateQuote(ctx, tx, a, in)
}

func DeleteQuoteDraft(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int) error {
	quote, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if quote.Status != "draft" || quote.Number != nil || quote.Revision != 1 {
		return ErrStatus
	}
	if quote.Version != version {
		return customers.ErrStale
	}
	var linkedInvoice bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM invoices WHERE tenant_id = $1 AND quote_id = $2
)`, a.TenantID, id).Scan(&linkedInvoice); err != nil {
		return err
	}
	if linkedInvoice {
		return customers.ValidationError{"quote": "Der Entwurf ist mit einer Rechnung verknüpft."}
	}

	tag, err := tx.Exec(ctx, `DELETE FROM quote_revisions WHERE tenant_id = $1 AND quote_id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrStatus
	}
	tag, err = tx.Exec(ctx, `DELETE FROM quotes WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrStatus
	}
	if quote.RequestID != nil {
		if _, err := tx.Exec(ctx, `
UPDATE requests SET status = 'open'
WHERE tenant_id = $1 AND id = $2 AND status = 'quoted'
AND NOT EXISTS (SELECT 1 FROM quotes WHERE tenant_id = $1 AND request_id = $2)`, a.TenantID, *quote.RequestID); err != nil {
			return err
		}
	}
	return database.Audit(ctx, tx, a, "quote.draft_deleted", "quote", id)
}
