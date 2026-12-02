-- +goose Up
-- 1) Zahlungskonten um Bankkonto, Mollie & Stripe erweitern.
ALTER TABLE payment_accounts
  DROP CONSTRAINT IF EXISTS payment_accounts_account_type_check;

ALTER TABLE payment_accounts
  ADD CONSTRAINT payment_accounts_account_type_check
  CHECK (account_type IN ('bank', 'online', 'mollie', 'stripe', 'clearing', 'cash'));

-- 2) Stalwart Mail-Server Integration (Mandanten-Konfiguration, Artikel-verknüpfte Pakete, Kunden-Abos & Postfächer).
CREATE TABLE IF NOT EXISTS stalwart_configs (
  tenant_id        uuid PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
  base_url         text NOT NULL CHECK (length(btrim(base_url)) BETWEEN 1 AND 300),
  auth_mode        text NOT NULL DEFAULT 'bearer' CHECK (auth_mode IN ('bearer', 'basic')),
  username         text NOT NULL DEFAULT '',
  secret_encrypted bytea NOT NULL,
  default_domain   text NOT NULL DEFAULT '',
  webmail_url      text NOT NULL DEFAULT '',
  imap_host        text NOT NULL DEFAULT '',
  smtp_host        text NOT NULL DEFAULT '',
  connected        boolean NOT NULL DEFAULT true,
  last_tested_at   timestamptz NULL,
  last_error       text NOT NULL DEFAULT '',
  updated_at       timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE stalwart_configs ENABLE ROW LEVEL SECURITY;
ALTER TABLE stalwart_configs FORCE ROW LEVEL SECURITY;
CREATE POLICY stalwart_configs_tenant ON stalwart_configs
  USING (tenant_id = app_tenant_id())
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON stalwart_configs TO manduo_app;

CREATE TABLE IF NOT EXISTS stalwart_packages (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id     uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  article_id    uuid NULL REFERENCES articles (id) ON DELETE SET NULL,
  name          text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 160),
  kind          text NOT NULL DEFAULT 'mailbox' CHECK (kind IN ('mailbox', 'storage_addon', 'domain_addon')),
  mailbox_count integer NOT NULL DEFAULT 1 CHECK (mailbox_count >= 0),
  quota_mb      bigint NOT NULL DEFAULT 10240 CHECK (quota_mb >= 0),
  billing_cycle text NOT NULL DEFAULT 'monthly' CHECK (billing_cycle IN ('monthly', 'yearly', 'one_time')),
  description   text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS stalwart_packages_tenant_idx
  ON stalwart_packages (tenant_id, name);

ALTER TABLE stalwart_packages ENABLE ROW LEVEL SECURITY;
ALTER TABLE stalwart_packages FORCE ROW LEVEL SECURITY;
CREATE POLICY stalwart_packages_tenant ON stalwart_packages
  USING (tenant_id = app_tenant_id())
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON stalwart_packages TO manduo_app;

CREATE TABLE IF NOT EXISTS customer_stalwart_subscriptions (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id   uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  customer_id uuid NOT NULL,
  package_id  uuid NOT NULL REFERENCES stalwart_packages (id) ON DELETE CASCADE,
  quantity    integer NOT NULL DEFAULT 1 CHECK (quantity > 0),
  status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'cancelled')),
  note        text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS customer_stalwart_subs_customer_idx
  ON customer_stalwart_subscriptions (tenant_id, customer_id);

ALTER TABLE customer_stalwart_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_stalwart_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY customer_stalwart_subs_tenant ON customer_stalwart_subscriptions
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON customer_stalwart_subscriptions TO manduo_app;

CREATE TABLE IF NOT EXISTS customer_stalwart_mailboxes (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id      uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  customer_id    uuid NOT NULL,
  principal_name text NOT NULL CHECK (length(btrim(principal_name)) BETWEEN 1 AND 200),
  email          text NOT NULL CHECK (length(btrim(email)) BETWEEN 3 AND 254),
  display_name   text NOT NULL DEFAULT '',
  aliases        text[] NOT NULL DEFAULT '{}',
  quota_mb       bigint NOT NULL DEFAULT 10240 CHECK (quota_mb >= 0),
  used_mb        bigint NOT NULL DEFAULT 0 CHECK (used_mb >= 0),
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  last_synced_at timestamptz NULL,
  created_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS customer_stalwart_mailboxes_email_idx
  ON customer_stalwart_mailboxes (tenant_id, lower(email));
CREATE INDEX IF NOT EXISTS customer_stalwart_mailboxes_customer_idx
  ON customer_stalwart_mailboxes (tenant_id, customer_id);

ALTER TABLE customer_stalwart_mailboxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_stalwart_mailboxes FORCE ROW LEVEL SECURITY;
CREATE POLICY customer_stalwart_mailboxes_tenant ON customer_stalwart_mailboxes
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON customer_stalwart_mailboxes TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS customer_stalwart_mailboxes;
DROP TABLE IF EXISTS customer_stalwart_subscriptions;
DROP TABLE IF EXISTS stalwart_packages;
DROP TABLE IF EXISTS stalwart_configs;
ALTER TABLE payment_accounts DROP CONSTRAINT IF EXISTS payment_accounts_account_type_check;
UPDATE payment_accounts SET account_type = 'online' WHERE account_type NOT IN ('online', 'clearing', 'cash');
ALTER TABLE payment_accounts
  ADD CONSTRAINT payment_accounts_account_type_check
  CHECK (account_type IN ('online', 'clearing', 'cash'));
