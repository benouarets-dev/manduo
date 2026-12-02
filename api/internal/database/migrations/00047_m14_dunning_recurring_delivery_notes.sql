-- +goose Up
-- M14: Mahnwesen (3 Stufen), wiederkehrende Rechnungen, native Lieferscheine & SEPA-Mandate.

CREATE TABLE invoice_reminders (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  invoice_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  level smallint NOT NULL CHECK (level BETWEEN 1 AND 3),
  number text NOT NULL,
  reminder_date date NOT NULL,
  due_date date NOT NULL,
  open_cents bigint NOT NULL CHECK (open_cents > 0),
  fee_cents bigint NOT NULL DEFAULT 0 CHECK (fee_cents >= 0),
  interest_cents bigint NOT NULL DEFAULT 0 CHECK (interest_cents >= 0),
  note text NOT NULL DEFAULT '',
  pdf_content bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, invoice_id, level),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CHECK (due_date >= reminder_date)
);
CREATE INDEX invoice_reminders_invoice ON invoice_reminders (tenant_id, invoice_id, level);

CREATE TABLE recurring_invoices (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  title text NOT NULL,
  interval text NOT NULL CHECK (interval IN ('monthly', 'quarterly', 'semiannual', 'yearly')),
  due_days integer NOT NULL DEFAULT 14 CHECK (due_days BETWEEN 0 AND 180),
  next_run_date date NOT NULL,
  end_date date,
  last_run_date date,
  last_invoice_id uuid,
  active boolean NOT NULL DEFAULT true,
  items jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, last_invoice_id) REFERENCES invoices (tenant_id, id)
);
CREATE INDEX recurring_invoices_due ON recurring_invoices (next_run_date) WHERE active;

CREATE TABLE delivery_notes (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  invoice_id uuid,
  number text NOT NULL,
  title text NOT NULL,
  delivery_date date NOT NULL,
  note text NOT NULL DEFAULT '',
  items jsonb NOT NULL,
  pdf_content bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id)
);
CREATE INDEX delivery_notes_tenant_date ON delivery_notes (tenant_id, delivery_date DESC, id DESC);

ALTER TABLE customers
  ADD COLUMN sepa_iban text NOT NULL DEFAULT '',
  ADD COLUMN sepa_bic text NOT NULL DEFAULT '',
  ADD COLUMN sepa_mandate_ref text NOT NULL DEFAULT '',
  ADD COLUMN sepa_mandate_date date;

ALTER TABLE invoice_reminders ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_reminders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON invoice_reminders
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY portal ON invoice_reminders FOR SELECT
  USING (tenant_id = app_tenant_id() AND customer_id = app_customer_id());
GRANT SELECT, INSERT ON invoice_reminders TO manduo_app;

ALTER TABLE recurring_invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE recurring_invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON recurring_invoices
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY worker ON recurring_invoices FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON recurring_invoices TO manduo_app;

ALTER TABLE delivery_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE delivery_notes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON delivery_notes
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY portal ON delivery_notes FOR SELECT
  USING (tenant_id = app_tenant_id() AND customer_id = app_customer_id());
GRANT SELECT, INSERT ON delivery_notes TO manduo_app;

-- +goose Down
DROP TABLE delivery_notes;
DROP TABLE recurring_invoices;
DROP TABLE invoice_reminders;
ALTER TABLE customers
  DROP COLUMN sepa_mandate_date,
  DROP COLUMN sepa_mandate_ref,
  DROP COLUMN sepa_bic,
  DROP COLUMN sepa_iban;
