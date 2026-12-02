-- +goose Up
ALTER TABLE payment_providers ADD COLUMN revision uuid NOT NULL DEFAULT uuidv7();

CREATE TABLE customer_payment_cards (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  id uuid NOT NULL,
  provider text NOT NULL CHECK (provider IN ('stripe', 'mollie')),
  provider_revision uuid NOT NULL,
  provider_customer text NOT NULL,
  provider_setup text NOT NULL,
  provider_method text NOT NULL DEFAULT '',
  brand text NOT NULL DEFAULT '',
  last_four text NOT NULL DEFAULT '' CHECK (last_four = '' OR last_four ~ '^[0-9]{4}$'),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'retired')),
  consented_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX customer_payment_card_active
  ON customer_payment_cards (tenant_id, customer_id) WHERE status = 'active';

ALTER TABLE customer_payment_cards ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_payment_cards FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON customer_payment_cards
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));
GRANT SELECT, INSERT, UPDATE ON customer_payment_cards TO manduo_app;

CREATE TABLE subscription_card_charges (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  card_id uuid NOT NULL,
  state text NOT NULL DEFAULT 'queued'
    CHECK (state IN ('queued', 'submitting', 'pending', 'paid', 'failed', 'skipped', 'review')),
  amount_cents bigint,
  currency text NOT NULL,
  external_id text NOT NULL DEFAULT '',
  started_at timestamptz,
  next_check_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, invoice_id),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, card_id) REFERENCES customer_payment_cards (tenant_id, customer_id, id)
);
CREATE INDEX subscription_card_charges_due ON subscription_card_charges (next_check_at)
  WHERE state IN ('queued', 'submitting', 'pending');
ALTER TABLE subscription_card_charges ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription_card_charges FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON subscription_card_charges
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY portal_read ON subscription_card_charges FOR SELECT
  USING (tenant_id = app_tenant_id() AND customer_id = app_customer_id());
CREATE POLICY worker ON subscription_card_charges FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON subscription_card_charges TO manduo_app;

-- +goose Down
DROP TABLE subscription_card_charges;
DROP TABLE customer_payment_cards;
ALTER TABLE payment_providers DROP COLUMN revision;
