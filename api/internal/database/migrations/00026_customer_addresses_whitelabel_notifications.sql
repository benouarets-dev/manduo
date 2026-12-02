-- +goose Up
CREATE TABLE customer_addresses (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  label text NOT NULL CHECK (btrim(label) <> ''),
  kind text NOT NULL DEFAULT 'other' CHECK (kind IN ('billing', 'shipping', 'site', 'other')),
  street text NOT NULL DEFAULT '',
  postal_code text NOT NULL DEFAULT '',
  city text NOT NULL DEFAULT '',
  country text NOT NULL DEFAULT 'DE' CHECK (country ~ '^[A-Z]{2}$'),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX customer_addresses_customer ON customer_addresses (tenant_id, customer_id, created_at);

ALTER TABLE customer_addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_addresses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON customer_addresses
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON customer_addresses TO manduo_app;

ALTER TABLE tenants
  ADD COLUMN brand_accent text NOT NULL DEFAULT '' CHECK (brand_accent = '' OR brand_accent ~ '^#[0-9A-Fa-f]{6}$'),
  ADD COLUMN brand_logo_url text NOT NULL DEFAULT '';

GRANT UPDATE (brand_accent, brand_logo_url) ON tenants TO manduo_app;

CREATE TABLE notifications (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  user_id uuid NOT NULL REFERENCES users (id),
  kind text NOT NULL,
  title text NOT NULL CHECK (btrim(title) <> ''),
  body text NOT NULL DEFAULT '',
  href text NOT NULL DEFAULT '',
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX notifications_user ON notifications (tenant_id, user_id, created_at DESC);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON notifications
  USING (tenant_id = app_tenant_id() AND user_id = app_user_id());
CREATE POLICY insert_tenant ON notifications FOR INSERT
  WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE (read_at) ON notifications TO manduo_app;

-- +goose Down
DROP TABLE notifications;
ALTER TABLE tenants DROP COLUMN brand_logo_url, DROP COLUMN brand_accent;
DROP TABLE customer_addresses;
