-- +goose Up
CREATE TABLE mail_storage_orders (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  mailbox_id uuid NOT NULL,
  mailbox_email text NOT NULL,
  requested_by uuid NOT NULL REFERENCES users (id),
  package_id uuid NOT NULL,
  status text NOT NULL DEFAULT 'requested'
    CHECK (status IN ('requested','payment','applying','active','rejected','revoking','ended')),
  invoice_id uuid,
  subscription_id uuid,
  quota_mb bigint CHECK (quota_mb > 0),
  target_mb bigint CHECK (target_mb > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES invoices (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, subscription_id)
    REFERENCES customer_stalwart_subscriptions (tenant_id, customer_id, id),
  UNIQUE (tenant_id, subscription_id)
);
CREATE UNIQUE INDEX mail_storage_open_order ON mail_storage_orders (tenant_id, mailbox_id)
  WHERE status IN ('requested','payment','applying');
ALTER TABLE mail_storage_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_storage_orders FORCE ROW LEVEL SECURITY;
CREATE POLICY mail_storage_customer ON mail_storage_orders
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));
CREATE POLICY mail_storage_worker ON mail_storage_orders FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON mail_storage_orders TO manduo_app;

-- +goose Down
DROP TABLE mail_storage_orders;
