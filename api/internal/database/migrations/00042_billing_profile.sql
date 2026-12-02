-- +goose Up
ALTER TABLE tenants ADD COLUMN billing_profile jsonb;
GRANT UPDATE (billing_profile) ON tenants TO manduo_app;
ALTER TABLE invoices ADD COLUMN electronic_data jsonb;
ALTER TABLE invoices DROP CONSTRAINT invoices_check,
  ADD CONSTRAINT invoices_service_date_type CHECK (service_date IS NULL OR type IN ('invoice', 'partial'));
-- +goose Down
ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type,
  ADD CONSTRAINT invoices_check CHECK (service_date IS NULL OR type = 'partial') NOT VALID;
ALTER TABLE invoices DROP COLUMN electronic_data;
REVOKE UPDATE (billing_profile) ON tenants FROM manduo_app;
ALTER TABLE tenants DROP COLUMN billing_profile;
