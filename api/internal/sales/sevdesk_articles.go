package sales

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

type SevdeskArticle struct {
	ArticleInput
	ExternalID string
	Archived   bool
}

// SyncArticles gleicht die vollständige sevDesk-Liste ab. Ungültige Teile bleiben in seen,
// damit ein vorübergehender Datenfehler einen vorhandenen Artikel nicht archiviert.
func SyncArticles(ctx context.Context, tx pgx.Tx, a database.Actor, articles []SevdeskArticle, seen []string) (changed, skipped int, err error) {
	batch := new(pgx.Batch)
	for _, article := range articles {
		if err := article.ArticleInput.validate(); err != nil {
			skipped++
			continue
		}
		batch.Queue(`
WITH available AS (
  SELECT NOT EXISTS (
    SELECT 1 FROM articles WHERE tenant_id = $1 AND lower(number) = lower($3)
      AND sevdesk_id IS DISTINCT FROM $2::text
  ) AS ok
), saved AS (
  INSERT INTO articles AS old (tenant_id, sevdesk_id, number, name, description, unit, price_cents, tax_rate, archived_at)
  SELECT $1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9 THEN now() END FROM available WHERE ok
  ON CONFLICT (tenant_id, sevdesk_id) DO UPDATE SET
    number = excluded.number, name = excluded.name, description = excluded.description,
    unit = excluded.unit, price_cents = excluded.price_cents, tax_rate = excluded.tax_rate,
    archived_at = CASE WHEN $9 THEN coalesce(old.archived_at, now()) END, version = old.version + 1
  WHERE (old.number, old.name, old.description, old.unit, old.price_cents, old.tax_rate, old.archived_at IS NOT NULL)
    IS DISTINCT FROM ($3::text, $4::text, $5::text, $6::text, $7::bigint, $8::bigint, $9::boolean)
  RETURNING 1
)
SELECT ok, (SELECT count(*) FROM saved) FROM available`,
			a.TenantID, article.ExternalID, article.Number, article.Name, article.Description,
			article.Unit, article.PriceCents, article.TaxRate, article.Archived)
	}
	if batch.Len() > 0 {
		results := tx.SendBatch(ctx, batch)
		for range batch.Len() {
			var available bool
			var count int
			if err := results.QueryRow().Scan(&available, &count); err != nil {
				_ = results.Close()
				return 0, 0, err
			}
			changed += count
			if !available {
				skipped++
			}
		}
		if err := results.Close(); err != nil {
			return 0, 0, err
		}
	}
	if seen == nil {
		seen = []string{}
	}
	tag, err := tx.Exec(ctx, `UPDATE articles SET archived_at = now(), version = version + 1
		WHERE tenant_id = $1 AND sevdesk_id IS NOT NULL AND archived_at IS NULL AND sevdesk_id <> ALL($2::text[])`,
		a.TenantID, seen)
	return changed + int(tag.RowsAffected()), skipped, err
}
