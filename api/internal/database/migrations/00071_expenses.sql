-- +goose Up
-- Betriebsausgaben / Eingangsbelege für das Finanz-Dashboard (Einnahmen, Ausgaben & Gewinn / EÜR).
CREATE TABLE expenses (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  title text NOT NULL,
  vendor text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT 'Sonstiges',
  expense_date date NOT NULL,
  net_cents bigint NOT NULL CHECK (net_cents >= 0),
  tax_rate bigint NOT NULL DEFAULT 1900 CHECK (tax_rate IN (0, 700, 1900)),
  tax_cents bigint NOT NULL CHECK (tax_cents >= 0),
  gross_cents bigint NOT NULL CHECK (gross_cents >= 0),
  status text NOT NULL DEFAULT 'paid' CHECK (status IN ('open', 'paid')),
  reference text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX expenses_tenant_date_idx ON expenses (tenant_id, expense_date DESC, id DESC);

ALTER TABLE expenses ENABLE ROW LEVEL SECURITY;
ALTER TABLE expenses FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON expenses
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON expenses TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS expenses;
