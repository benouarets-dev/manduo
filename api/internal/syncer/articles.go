package syncer

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/sales"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

func syncArticles(ctx context.Context, tx pgx.Tx, a database.Actor, parts []sevdesk.Part, stats *Stats) error {
	seen := make([]string, 0, len(parts))
	articles := make([]sales.SevdeskArticle, 0, len(parts))
	for _, part := range parts {
		seen = append(seen, string(part.ID))
		price := part.PriceNet
		if strings.TrimSpace(string(price)) == "" {
			price = part.Price
		}
		if strings.TrimSpace(string(price)) == "" || strings.TrimSpace(string(part.TaxRate)) == "" {
			continue
		}
		net, priceErr := cents(price)
		tax, taxErr := cents(part.TaxRate)
		if priceErr != nil || taxErr != nil {
			continue
		}
		in := sales.ArticleInput{
			Number: string(part.Number), Name: plain(part.Name), Description: clean(sevdesk.Text(plain(part.Text)), 1000),
			PriceCents: net, TaxRate: tax,
		}
		if part.Unity != nil {
			in.Unit = clean(part.Unity.Name, 20)
		}
		articles = append(articles, sales.SevdeskArticle{ArticleInput: in, ExternalID: string(part.ID), Archived: part.Status == "50"})
	}
	changed, skipped, err := sales.SyncArticles(ctx, tx, a, articles, seen)
	if err != nil {
		return err
	}
	stats.Articles += changed
	stats.ArticlesSkipped += skipped + len(parts) - len(articles)
	return nil
}
