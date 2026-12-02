-- +goose Up
ALTER TABLE customers ADD COLUMN subscription_sepa_allowed boolean NOT NULL DEFAULT false;
ALTER TABLE stalwart_packages ADD COLUMN service text NOT NULL DEFAULT 'E-Mail'
  CHECK (char_length(btrim(service)) BETWEEN 1 AND 80);
ALTER TABLE customer_stalwart_subscriptions ADD COLUMN cancelled_at timestamptz;
ALTER TABLE recurring_invoices ADD COLUMN subscription_id uuid,
  ADD CONSTRAINT recurring_customer_subscription_fk FOREIGN KEY (tenant_id, customer_id, subscription_id)
    REFERENCES customer_stalwart_subscriptions (tenant_id, customer_id, id) ON DELETE CASCADE;
CREATE UNIQUE INDEX recurring_customer_subscription ON recurring_invoices (tenant_id, subscription_id)
  WHERE subscription_id IS NOT NULL;
ALTER TABLE invoices ADD COLUMN subscription_invoice boolean NOT NULL DEFAULT false;

DROP POLICY customer_stalwart_subs_tenant ON customer_stalwart_subscriptions;
CREATE POLICY customer_stalwart_subs_tenant ON customer_stalwart_subscriptions
USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY portal_read_subscription ON customer_stalwart_subscriptions FOR SELECT
USING (tenant_id = app_tenant_id() AND customer_id = app_customer_id());
CREATE POLICY portal_cancel_subscription ON customer_stalwart_subscriptions FOR UPDATE
USING (
 tenant_id = app_tenant_id() AND customer_id = app_customer_id()
 AND EXISTS (
   SELECT 1 FROM contacts c WHERE c.tenant_id = app_tenant_id()
     AND c.customer_id = app_customer_id() AND c.user_id = app_user_id()
     AND c.role = 'admin' AND c.status = 'active'
 )
)
WITH CHECK (tenant_id = app_tenant_id() AND customer_id = app_customer_id()
 AND status = 'cancelled' AND cancelled_at IS NOT NULL);
CREATE POLICY worker_read_subscription ON customer_stalwart_subscriptions FOR SELECT
USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

-- +goose Down
DROP POLICY worker_read_subscription ON customer_stalwart_subscriptions;
DROP POLICY portal_cancel_subscription ON customer_stalwart_subscriptions;
DROP POLICY portal_read_subscription ON customer_stalwart_subscriptions;
DROP POLICY customer_stalwart_subs_tenant ON customer_stalwart_subscriptions;
CREATE POLICY customer_stalwart_subs_tenant ON customer_stalwart_subscriptions
USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
ALTER TABLE invoices DROP COLUMN subscription_invoice;
ALTER TABLE recurring_invoices DROP COLUMN subscription_id;
ALTER TABLE customer_stalwart_subscriptions DROP COLUMN cancelled_at;
ALTER TABLE stalwart_packages DROP COLUMN service;
ALTER TABLE customers DROP COLUMN subscription_sepa_allowed;
