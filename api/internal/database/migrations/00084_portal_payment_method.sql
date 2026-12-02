-- +goose Up
CREATE POLICY portal_assigned_payment_method ON payment_methods FOR SELECT
USING (
  tenant_id = app_tenant_id()
  AND app_customer_id() IS NOT NULL
  AND EXISTS (
    SELECT 1 FROM customers c
    WHERE c.tenant_id = payment_methods.tenant_id
      AND c.id = app_customer_id()
      AND c.payment_method_id = payment_methods.id
  )
);

-- +goose Down
DROP POLICY portal_assigned_payment_method ON payment_methods;
