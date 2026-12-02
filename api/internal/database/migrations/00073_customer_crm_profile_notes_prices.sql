-- +goose Up
-- Erweiterte Kunden-Stammdaten (Anrede, Zusatzadressen, Kontakte, Konditionen, Zahlungsinfos, eigene Felder, Tags),
-- Kunden-Verlaufsnotizen sowie kundenspezifische Artikelpreise.

ALTER TABLE customers
  ADD COLUMN IF NOT EXISTS crm_profile jsonb NOT NULL DEFAULT '{}'::jsonb;

GRANT UPDATE (crm_profile) ON customers TO manduo_app;

CREATE TABLE IF NOT EXISTS customer_notes (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id      uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  customer_id    uuid NOT NULL,
  author_user_id uuid NULL REFERENCES users (id) ON DELETE SET NULL,
  author_name    text NOT NULL DEFAULT '',
  body           text NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 5000),
  created_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS customer_notes_customer_idx
  ON customer_notes (tenant_id, customer_id, created_at DESC);

ALTER TABLE customer_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_notes FORCE ROW LEVEL SECURITY;
CREATE POLICY customer_notes_tenant ON customer_notes
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, DELETE ON customer_notes TO manduo_app;

CREATE TABLE IF NOT EXISTS customer_prices (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id          uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  customer_id        uuid NOT NULL,
  article_id         uuid NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  custom_price_cents bigint NOT NULL CHECK (custom_price_cents >= 0),
  note               text NOT NULL DEFAULT '',
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, customer_id, article_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS customer_prices_customer_idx
  ON customer_prices (tenant_id, customer_id);

ALTER TABLE customer_prices ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_prices FORCE ROW LEVEL SECURITY;
CREATE POLICY customer_prices_tenant ON customer_prices
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON customer_prices TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS customer_prices;
DROP TABLE IF EXISTS customer_notes;
REVOKE UPDATE (crm_profile) ON customers FROM manduo_app;
ALTER TABLE customers DROP COLUMN IF EXISTS crm_profile;
