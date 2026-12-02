-- +goose Up
-- 1. Zahlungskonten (Online-Bank, Verrechnung, Kasse)
CREATE TABLE payment_accounts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  name text NOT NULL,
  account_type text NOT NULL DEFAULT 'online' CHECK (account_type IN ('online', 'clearing', 'cash')),
  iban text NOT NULL DEFAULT '',
  bic text NOT NULL DEFAULT '',
  bank_name text NOT NULL DEFAULT '',
  opening_balance_cents bigint NOT NULL DEFAULT 0,
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX payment_accounts_tenant_idx ON payment_accounts (tenant_id, is_default DESC, name ASC);

-- 2. Zahlungsmethoden (SEPA Überweisung, Lastschrift, Bargeld, PayPal, …)
CREATE TABLE payment_methods (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  name text NOT NULL,
  is_default boolean NOT NULL DEFAULT false,
  is_system boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX payment_methods_tenant_idx ON payment_methods (tenant_id, is_default DESC, name ASC);

-- 3. Kostenstellen
CREATE TABLE cost_centers (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  name text NOT NULL,
  number text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX cost_centers_tenant_idx ON cost_centers (tenant_id, number ASC, name ASC);

-- 4. Debitoren- & Kreditorennummern auf Kunden/Lieferanten
ALTER TABLE customers
  ADD COLUMN debtor_number text NOT NULL DEFAULT '',
  ADD COLUMN creditor_number text NOT NULL DEFAULT '',
  ADD COLUMN is_vendor boolean NOT NULL DEFAULT false;

-- 5. Ausgaben/Belege um Entwurf, Einnahme/Ausgabe, Liefer-/Fälligkeitsdatum, Kostenstelle, Tags, Positionen & Belegdatei erweitern
ALTER TABLE expenses
  DROP CONSTRAINT IF EXISTS expenses_status_check;

ALTER TABLE expenses
  ADD COLUMN voucher_type text NOT NULL DEFAULT 'expense' CHECK (voucher_type IN ('expense', 'income')),
  ADD COLUMN delivery_date date,
  ADD COLUMN due_date date,
  ADD COLUMN cost_center_id uuid,
  ADD COLUMN payment_account_id uuid,
  ADD COLUMN tags text[] NOT NULL DEFAULT '{}',
  ADD COLUMN items jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN receipt_filename text NOT NULL DEFAULT '',
  ADD COLUMN receipt_mime text NOT NULL DEFAULT '',
  ADD COLUMN receipt_data bytea,
  ADD CONSTRAINT expenses_status_check CHECK (status IN ('draft', 'open', 'paid')),
  ADD CONSTRAINT expenses_cost_center_fk FOREIGN KEY (tenant_id, cost_center_id) REFERENCES cost_centers (tenant_id, id) ON DELETE SET NULL,
  ADD CONSTRAINT expenses_payment_account_fk FOREIGN KEY (tenant_id, payment_account_id) REFERENCES payment_accounts (tenant_id, id) ON DELETE SET NULL;

-- 6. Bank- & Zahlungsumsätze (für Bank-Widget, Zahlungszuordnung & Buchhaltungsscore)
CREATE TABLE bank_transactions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  payment_account_id uuid NOT NULL,
  booking_date date NOT NULL,
  counterparty text NOT NULL,
  purpose text NOT NULL DEFAULT '',
  amount_cents bigint NOT NULL,
  matched_invoice_id uuid,
  matched_expense_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, payment_account_id) REFERENCES payment_accounts (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, matched_invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE SET NULL,
  FOREIGN KEY (tenant_id, matched_expense_id) REFERENCES expenses (tenant_id, id) ON DELETE SET NULL
);

CREATE INDEX bank_transactions_tenant_date_idx ON bank_transactions (tenant_id, booking_date DESC, id DESC);

-- RLS & Rechte für manduo_app
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['payment_accounts', 'payment_methods', 'cost_centers', 'bank_transactions'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format($p$
      CREATE POLICY tenant_isolation ON %I
        USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
        WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
    $p$, t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO manduo_app', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS bank_transactions;

ALTER TABLE expenses
  DROP CONSTRAINT IF EXISTS expenses_payment_account_fk,
  DROP CONSTRAINT IF EXISTS expenses_cost_center_fk,
  DROP CONSTRAINT IF EXISTS expenses_status_check,
  DROP COLUMN IF EXISTS receipt_data,
  DROP COLUMN IF EXISTS receipt_mime,
  DROP COLUMN IF EXISTS receipt_filename,
  DROP COLUMN IF EXISTS items,
  DROP COLUMN IF EXISTS tags,
  DROP COLUMN IF EXISTS payment_account_id,
  DROP COLUMN IF EXISTS cost_center_id,
  DROP COLUMN IF EXISTS due_date,
  DROP COLUMN IF EXISTS delivery_date,
  DROP COLUMN IF EXISTS voucher_type;

ALTER TABLE expenses
  ADD CONSTRAINT expenses_status_check CHECK (status IN ('open', 'paid'));

ALTER TABLE customers
  DROP COLUMN IF EXISTS is_vendor,
  DROP COLUMN IF EXISTS creditor_number,
  DROP COLUMN IF EXISTS debtor_number;

DROP TABLE IF EXISTS cost_centers;
DROP TABLE IF EXISTS payment_methods;
DROP TABLE IF EXISTS payment_accounts;
