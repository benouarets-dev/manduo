-- +goose Up
ALTER TABLE customer_stalwart_mailboxes ADD UNIQUE (tenant_id, customer_id, id);
ALTER TABLE customer_stalwart_subscriptions ADD UNIQUE (tenant_id, customer_id, id);

CREATE TABLE stalwart_mailbox_packages (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  mailbox_id uuid NOT NULL,
  subscription_id uuid NOT NULL,
  starts_on date NOT NULL,
  ends_on date CHECK (ends_on >= starts_on),
  next_payment_on date CHECK (next_payment_on >= starts_on),
  PRIMARY KEY (tenant_id, mailbox_id),
  CONSTRAINT stalwart_mailbox_package_customer_fk FOREIGN KEY (tenant_id, customer_id, mailbox_id)
    REFERENCES customer_stalwart_mailboxes (tenant_id, customer_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, subscription_id)
    REFERENCES customer_stalwart_subscriptions (tenant_id, customer_id, id) ON DELETE CASCADE
);
CREATE INDEX stalwart_mailbox_packages_subscription ON stalwart_mailbox_packages (tenant_id, subscription_id);
ALTER TABLE stalwart_mailbox_packages ENABLE ROW LEVEL SECURITY;
ALTER TABLE stalwart_mailbox_packages FORCE ROW LEVEL SECURITY;
CREATE POLICY stalwart_mailbox_packages_tenant ON stalwart_mailbox_packages
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON stalwart_mailbox_packages TO manduo_app;

-- +goose Down
DROP TABLE stalwart_mailbox_packages;
ALTER TABLE customer_stalwart_subscriptions DROP CONSTRAINT customer_stalwart_subscriptions_tenant_id_customer_id_id_key;
ALTER TABLE customer_stalwart_mailboxes DROP CONSTRAINT customer_stalwart_mailboxes_tenant_id_customer_id_id_key;
