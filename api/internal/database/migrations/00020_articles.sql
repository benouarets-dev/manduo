-- +goose Up
CREATE TABLE articles (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  number text NOT NULL CHECK (length(number) BETWEEN 1 AND 80),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
  description text NOT NULL CHECK (length(description) <= 1000),
  unit text NOT NULL CHECK (length(unit) <= 20),
  price_cents bigint NOT NULL CHECK (price_cents BETWEEN 0 AND 1000000000),
  tax_rate bigint NOT NULL CHECK (tax_rate IN (0, 700, 1900)),
  version integer NOT NULL DEFAULT 1,
  archived_at timestamptz
);
CREATE UNIQUE INDEX articles_tenant_number ON articles (tenant_id, lower(number));
CREATE INDEX articles_tenant_name ON articles (tenant_id, lower(name), id);

ALTER TABLE articles ENABLE ROW LEVEL SECURITY;
ALTER TABLE articles FORCE ROW LEVEL SECURITY;
CREATE POLICY articles_staff ON articles USING (
  tenant_id = app_tenant_id() AND app_customer_id() IS NULL
);
GRANT SELECT, INSERT, UPDATE ON articles TO manduo_app;

-- +goose Down
DROP TABLE articles;
