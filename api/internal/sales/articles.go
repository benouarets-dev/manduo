package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type ArticleCategoryInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ArticleCategory struct {
	ArticleCategoryInput
	ID           uuid.UUID `json:"id"`
	ArticleCount int       `json:"articleCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

// ArticleUnitVariant beschreibt eine weitere Einheit eines Artikels als Multiplikator auf den Standardpreis
// (z. B. Standard: Std. = 85,00 €, weitere Einheit: 8 x Standard = 680,00 € als Tag oder Psch).
type ArticleUnitVariant struct {
	Unit            string `json:"unit"`
	Label           string `json:"label,omitempty"`
	MultiplierMilli int64  `json:"multiplierMilli"`
	PriceCents      int64  `json:"priceCents"`
}

type ArticleInput struct {
	Number             string               `json:"number"`
	Name               string               `json:"name"`
	Description        string               `json:"description"`
	Unit               string               `json:"unit"`
	PriceCents         int64                `json:"priceCents"`
	PurchasePriceCents int64                `json:"purchasePriceCents"`
	TaxRate            int64                `json:"taxRate"`
	CategoryID         *uuid.UUID           `json:"categoryId"`
	UnitVariants       []ArticleUnitVariant `json:"unitVariants"`
}

type Article struct {
	ArticleInput
	CategoryName    string     `json:"categoryName,omitempty"`
	TotalStockMilli int64      `json:"totalStockMilli"`
	ID              uuid.UUID  `json:"id"`
	Version         int        `json:"version"`
	ArchivedAt      *time.Time `json:"archivedAt"`
}

func (in *ArticleCategoryInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	v := customers.ValidationError{}
	if in.Name == "" || !validText(in.Name, 100) {
		v["name"] = "Ein Kategoriename mit höchstens 100 Zeichen ist nötig."
	}
	if !validText(in.Description, 500) {
		v["description"] = "Die Beschreibung darf höchstens 500 Zeichen haben."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

func ListArticleCategories(ctx context.Context, tx pgx.Tx, a database.Actor) ([]ArticleCategory, error) {
	rows, err := tx.Query(ctx, `
SELECT c.id, c.name, c.description, c.created_at,
       (SELECT COUNT(*)::int FROM articles ar WHERE ar.tenant_id = c.tenant_id AND ar.category_id = c.id AND ar.archived_at IS NULL)
FROM article_categories c
WHERE c.tenant_id = $1
ORDER BY lower(c.name), c.id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c ArticleCategory, err error) {
		err = row.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.ArticleCount)
		return c, err
	})
}

func CreateArticleCategory(ctx context.Context, tx pgx.Tx, a database.Actor, in ArticleCategoryInput) (ArticleCategory, error) {
	if err := in.validate(); err != nil {
		return ArticleCategory{}, err
	}
	var c ArticleCategory
	err := tx.QueryRow(ctx, `
INSERT INTO article_categories (tenant_id, name, description)
VALUES ($1, $2, $3)
RETURNING id, name, description, created_at`,
		a.TenantID, in.Name, in.Description).Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "article_categories_tenant_name" {
			return ArticleCategory{}, customers.ValidationError{"name": "Diese Kategorie existiert bereits."}
		}
		return ArticleCategory{}, err
	}
	return c, database.Audit(ctx, tx, a, "article_category.created", "article_category", c.ID)
}

func UpdateArticleCategory(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ArticleCategoryInput) (ArticleCategory, error) {
	if err := in.validate(); err != nil {
		return ArticleCategory{}, err
	}
	var c ArticleCategory
	err := tx.QueryRow(ctx, `
UPDATE article_categories
SET name = $3, description = $4
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, description, created_at,
  (SELECT COUNT(*)::int FROM articles ar WHERE ar.tenant_id = article_categories.tenant_id AND ar.category_id = article_categories.id AND ar.archived_at IS NULL)`,
		a.TenantID, id, in.Name, in.Description).Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.ArticleCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return ArticleCategory{}, customers.ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "article_categories_tenant_name" {
			return ArticleCategory{}, customers.ValidationError{"name": "Diese Kategorie existiert bereits."}
		}
		return ArticleCategory{}, err
	}
	return c, database.Audit(ctx, tx, a, "article_category.updated", "article_category", c.ID)
}

func DeleteArticleCategory(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, `UPDATE articles SET category_id = NULL WHERE tenant_id = $1 AND category_id = $2`, a.TenantID, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM article_categories WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "article_category.deleted", "article_category", id)
}

func (in *ArticleInput) validate() error {
	in.Number = strings.TrimSpace(in.Number)
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Unit = strings.TrimSpace(in.Unit)
	v := customers.ValidationError{}
	if in.Number == "" || !validText(in.Number, 80) {
		v["number"] = "Eine Artikelnummer mit höchstens 80 Zeichen ist nötig."
	}
	if in.Name == "" || !validText(in.Name, 160) {
		v["name"] = "Ein Name mit höchstens 160 Zeichen ist nötig."
	}
	if !validText(in.Description, 1000) {
		v["description"] = "Die Beschreibung darf höchstens 1000 Zeichen haben."
	}
	if !validText(in.Unit, 20) {
		v["unit"] = "Die Einheit darf höchstens 20 Zeichen haben."
	}
	if in.PriceCents < 0 || in.PriceCents > maxPrice {
		v["priceCents"] = "Der Preis muss zwischen 0 € und 10 Mio. € liegen."
	}
	if in.TaxRate != 0 && in.TaxRate != 700 && in.TaxRate != 1900 {
		v["taxRate"] = "Erlaubt sind 0 %, 7 % und 19 %."
	}
	if len(in.UnitVariants) > 20 {
		v["unitVariants"] = "Höchstens 20 weitere Einheiten je Artikel."
	}
	cleaned := make([]ArticleUnitVariant, 0, len(in.UnitVariants))
	seenUnits := map[string]bool{}
	for idx, uv := range in.UnitVariants {
		unit := strings.TrimSpace(uv.Unit)
		label := strings.TrimSpace(uv.Label)
		if unit == "" || !validText(unit, 20) {
			v[fmt.Sprintf("unitVariants.%d.unit", idx)] = "Einheit erforderlich (max. 20 Zeichen)."
			continue
		}
		if !validText(label, 80) {
			v[fmt.Sprintf("unitVariants.%d.label", idx)] = "Bezeichnung darf höchstens 80 Zeichen haben."
			continue
		}
		key := strings.ToLower(unit + "|" + label)
		if seenUnits[key] {
			v[fmt.Sprintf("unitVariants.%d.unit", idx)] = "Diese Einheit wurde doppelt angelegt."
			continue
		}
		seenUnits[key] = true
		if uv.MultiplierMilli <= 0 || uv.MultiplierMilli > 10_000_000 {
			v[fmt.Sprintf("unitVariants.%d.multiplierMilli", idx)] = "Faktor muss größer als 0 und höchstens 10.000 sein."
			continue
		}
		if in.PriceCents > 0 && uv.MultiplierMilli > (math.MaxInt64-500)/in.PriceCents {
			v[fmt.Sprintf("unitVariants.%d.multiplierMilli", idx)] = "Der berechnete Preis ist zu groß."
			continue
		}
		computed := (in.PriceCents*uv.MultiplierMilli + 500) / 1000
		if computed > maxPrice {
			v[fmt.Sprintf("unitVariants.%d.multiplierMilli", idx)] = "Der berechnete Preis überschreitet 10 Mio. €."
			continue
		}
		cleaned = append(cleaned, ArticleUnitVariant{
			Unit:            unit,
			Label:           label,
			MultiplierMilli: uv.MultiplierMilli,
			PriceCents:      computed,
		})
	}
	in.UnitVariants = cleaned
	if len(v) > 0 {
		return v
	}
	return nil
}

const articleSelect = `
SELECT a.id, a.number, a.name, a.description, a.unit, a.price_cents, a.purchase_price_cents, a.tax_rate,
       a.category_id, COALESCE(c.name, ''), a.unit_variants,
       COALESCE((SELECT SUM(s.quantity_milli)::bigint FROM inventory_stock s WHERE s.tenant_id = a.tenant_id AND s.article_id = a.id), 0),
       a.version, a.archived_at
FROM articles a
LEFT JOIN article_categories c ON c.tenant_id = a.tenant_id AND c.id = a.category_id
WHERE a.tenant_id = $1`

func scanArticle(row pgx.Row) (Article, error) {
	var a Article
	var rawVariants []byte
	err := row.Scan(&a.ID, &a.Number, &a.Name, &a.Description, &a.Unit, &a.PriceCents, &a.PurchasePriceCents, &a.TaxRate,
		&a.CategoryID, &a.CategoryName, &rawVariants, &a.TotalStockMilli, &a.Version, &a.ArchivedAt)
	if err != nil {
		return a, err
	}
	a.UnitVariants = []ArticleUnitVariant{}
	if len(rawVariants) > 0 {
		if err := json.Unmarshal(rawVariants, &a.UnitVariants); err != nil {
			return a, err
		}
		// Immer den aktuell aus Standardpreis × Faktor berechneten Preis ausliefern.
		for i := range a.UnitVariants {
			a.UnitVariants[i].PriceCents = (a.PriceCents*a.UnitVariants[i].MultiplierMilli + 500) / 1000
		}
	}
	return a, nil
}

func getArticleByID(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (Article, error) {
	a, err := scanArticle(tx.QueryRow(ctx, articleSelect+` AND a.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Article{}, customers.ErrNotFound
	}
	return a, err
}

func ListArticles(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Article], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select:   articleSelect,
		Order:    `lower(a.name), a.id`,
		After:    `(lower(a.name), a.id) > (SELECT lower(name), id FROM articles WHERE tenant_id = $1 AND id = $%d)`,
		Search:   []string{"a.number", "a.name", "a.description", "COALESCE(c.name, '')"},
		Filters:  map[string]string{"archived": "(a.archived_at IS NOT NULL)::text", "category": "a.category_id::text"},
		Defaults: map[string]string{"archived": "false"},
	}, []any{a.TenantID}, func(row pgx.CollectableRow) (Article, error) {
		return scanArticle(row)
	}, func(article Article) uuid.UUID { return article.ID })
}

func articleWriteAllowed(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	// Eine laufende Änderung endet vor dem Wechsel zum sevDesk-geführten Bestand.
	var managed bool
	err := tx.QueryRow(ctx, `SELECT master = 'sevdesk' FROM tenants WHERE id = $1 FOR SHARE`, a.TenantID).Scan(&managed)
	if err == nil && managed {
		return customers.ErrManaged
	}
	return err
}

func checkArticleCategory(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, categoryID *uuid.UUID) error {
	if categoryID == nil {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM article_categories WHERE tenant_id = $1 AND id = $2)`,
		tenantID, *categoryID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return customers.ValidationError{"categoryId": "Unbekannte Artikel-Kategorie."}
	}
	return nil
}

func articleSaved(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, action string, err error) (Article, error) {
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "articles_tenant_number" {
			return Article{}, customers.ValidationError{"number": "Diese Artikelnummer ist bereits vergeben."}
		}
		return Article{}, err
	}
	if err := database.Audit(ctx, tx, a, action, "article", id); err != nil {
		return Article{}, err
	}
	return getArticleByID(ctx, tx, a.TenantID, id)
}

func CreateArticle(ctx context.Context, tx pgx.Tx, a database.Actor, in ArticleInput) (Article, error) {
	if err := articleWriteAllowed(ctx, tx, a); err != nil {
		return Article{}, err
	}
	resolvedNumber, err := database.ResolveNumber(ctx, tx, a, "article", in.Number)
	if err != nil {
		return Article{}, err
	}
	in.Number = resolvedNumber
	if err := in.validate(); err != nil {
		return Article{}, err
	}
	if err := checkArticleCategory(ctx, tx, a.TenantID, in.CategoryID); err != nil {
		return Article{}, err
	}
	variantsJSON, err := json.Marshal(in.UnitVariants)
	if err != nil {
		return Article{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO articles (tenant_id, number, name, description, unit, price_cents, purchase_price_cents, tax_rate, category_id, unit_variants)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		a.TenantID, in.Number, in.Name, in.Description, in.Unit, in.PriceCents, max(0, in.PurchasePriceCents), in.TaxRate, in.CategoryID, variantsJSON).Scan(&id)
	return articleSaved(ctx, tx, a, id, "article.created", err)
}

func lockArticle(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int) (Article, error) {
	if err := articleWriteAllowed(ctx, tx, a); err != nil {
		return Article{}, err
	}
	var currentVersion int
	var archivedAt *time.Time
	err := tx.QueryRow(ctx, `SELECT version, archived_at FROM articles WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id).
		Scan(&currentVersion, &archivedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Article{}, customers.ErrNotFound
	}
	if err != nil {
		return Article{}, err
	}
	if currentVersion != version {
		return Article{}, customers.ErrStale
	}
	return getArticleByID(ctx, tx, a.TenantID, id)
}

func UpdateArticle(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int, in ArticleInput) (Article, error) {
	article, err := lockArticle(ctx, tx, a, id, version)
	if err != nil {
		return Article{}, err
	}
	if article.ArchivedAt != nil {
		return Article{}, ErrStatus
	}
	if err := in.validate(); err != nil {
		return Article{}, err
	}
	if err := checkArticleCategory(ctx, tx, a.TenantID, in.CategoryID); err != nil {
		return Article{}, err
	}
	variantsJSON, err := json.Marshal(in.UnitVariants)
	if err != nil {
		return Article{}, err
	}
	_, err = tx.Exec(ctx, `
UPDATE articles
SET number = $3, name = $4, description = $5, unit = $6, price_cents = $7, purchase_price_cents = $8,
    tax_rate = $9, category_id = $10, unit_variants = $11, version = version + 1
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Number, in.Name, in.Description, in.Unit, in.PriceCents, max(0, in.PurchasePriceCents), in.TaxRate, in.CategoryID, variantsJSON)
	return articleSaved(ctx, tx, a, id, "article.updated", err)
}

func SetArticleArchived(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int, archived bool) (Article, error) {
	article, err := lockArticle(ctx, tx, a, id, version)
	if err != nil || (article.ArchivedAt != nil) == archived {
		return article, err
	}
	_, err = tx.Exec(ctx, `
UPDATE articles SET archived_at = CASE WHEN $3 THEN now() END, version = version + 1
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, archived)
	action := "article.restored"
	if archived {
		action = "article.archived"
	}
	return articleSaved(ctx, tx, a, id, action, err)
}
