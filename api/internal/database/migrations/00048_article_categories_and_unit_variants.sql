-- +goose Up
-- Artikel-Kategorien und weitere Einheiten (Multiplikator auf Standardpreis) ohne sevDesk-Abhängigkeit.

CREATE TABLE article_categories (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);
CREATE UNIQUE INDEX article_categories_tenant_name ON article_categories (tenant_id, lower(name));

ALTER TABLE articles
  ADD COLUMN category_id uuid,
  ADD COLUMN unit_variants jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(unit_variants) = 'array'),
  ADD CONSTRAINT articles_category_fk FOREIGN KEY (tenant_id, category_id)
    REFERENCES article_categories (tenant_id, id) ON DELETE SET NULL (category_id);

CREATE INDEX articles_tenant_category ON articles (tenant_id, category_id);

ALTER TABLE article_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE article_categories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON article_categories
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON article_categories TO manduo_app;

-- +goose Down
DROP INDEX articles_tenant_category;
ALTER TABLE articles
  DROP CONSTRAINT articles_category_fk,
  DROP COLUMN unit_variants,
  DROP COLUMN category_id;
DROP TABLE article_categories;
