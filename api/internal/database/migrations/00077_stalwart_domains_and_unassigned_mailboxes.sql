-- +goose Up
-- 1) Postfächer dürfen auch ohne vorherige Kundenzuordnung existieren (z. B. nach Server-Sync aus Stalwart).
ALTER TABLE customer_stalwart_mailboxes
  ALTER COLUMN customer_id DROP NOT NULL;

ALTER TABLE customer_stalwart_mailboxes
  DROP CONSTRAINT IF EXISTS customer_stalwart_mailboxes_tenant_id_customer_id_fkey;

ALTER TABLE customer_stalwart_mailboxes
  ADD CONSTRAINT customer_stalwart_mailboxes_tenant_id_customer_id_fkey
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE SET NULL;

-- 2) Zentrale Stalwart-Domains je Mandant mit optionaler Kundenzuordnung.
CREATE TABLE IF NOT EXISTS stalwart_domains (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id      uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  customer_id    uuid NULL,
  name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 3 AND 253),
  description    text NOT NULL DEFAULT '',
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  last_synced_at timestamptz NULL,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS stalwart_domains_tenant_name_idx
  ON stalwart_domains (tenant_id, lower(name));
CREATE INDEX IF NOT EXISTS stalwart_domains_customer_idx
  ON stalwart_domains (tenant_id, customer_id);

ALTER TABLE stalwart_domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE stalwart_domains FORCE ROW LEVEL SECURITY;
CREATE POLICY stalwart_domains_tenant ON stalwart_domains
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON stalwart_domains TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS stalwart_domains;
DELETE FROM customer_stalwart_mailboxes WHERE customer_id IS NULL;
ALTER TABLE customer_stalwart_mailboxes
  DROP CONSTRAINT IF EXISTS customer_stalwart_mailboxes_tenant_id_customer_id_fkey;
ALTER TABLE customer_stalwart_mailboxes
  ALTER COLUMN customer_id SET NOT NULL;
ALTER TABLE customer_stalwart_mailboxes
  ADD CONSTRAINT customer_stalwart_mailboxes_tenant_id_customer_id_fkey
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE;
