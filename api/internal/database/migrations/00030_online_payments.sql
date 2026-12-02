-- +goose Up
CREATE TABLE payment_providers (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  provider text NOT NULL CHECK (provider IN ('stripe', 'mollie')),
  account_id text NOT NULL DEFAULT '',
  api_key_encrypted bytea NOT NULL,
  webhook_secret_encrypted bytea NOT NULL,
  clearing_account text NOT NULL DEFAULT '',
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, provider)
);

CREATE TABLE online_payments (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  provider text NOT NULL CHECK (provider IN ('stripe', 'mollie')),
  external_id text NOT NULL CHECK (btrim(external_id) <> ''),
  status text NOT NULL CHECK (status IN ('pending', 'paid', 'partially_refunded', 'refunded', 'failed', 'disputed')),
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  fee_cents bigint NOT NULL DEFAULT 0 CHECK (fee_cents >= 0),
  refunded_cents bigint NOT NULL DEFAULT 0 CHECK (refunded_cents >= 0 AND refunded_cents <= amount_cents),
  currency text NOT NULL DEFAULT 'EUR',
  checkout_url text NOT NULL DEFAULT '',
  sevdesk_synced boolean NOT NULL DEFAULT false,
  paid_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, provider, external_id),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id)
);

CREATE INDEX online_payments_invoice ON online_payments (tenant_id, invoice_id, created_at DESC);

ALTER TABLE payment_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_providers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payment_providers
  USING (tenant_id = app_tenant_id())
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE online_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE online_payments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON online_payments
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON payment_providers TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON online_payments TO manduo_app;

-- +goose Down
DROP TABLE online_payments, payment_providers;
