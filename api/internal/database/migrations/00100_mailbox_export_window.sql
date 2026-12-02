-- +goose Up
ALTER TABLE customer_stalwart_mailboxes
  ADD COLUMN license_export_until timestamptz,
  ADD COLUMN license_export_customer_id uuid,
  ADD COLUMN license_export_principal text,
  ADD COLUMN license_resume_permissions jsonb;

-- +goose Down
ALTER TABLE customer_stalwart_mailboxes
  DROP COLUMN license_export_until,
  DROP COLUMN license_export_customer_id,
  DROP COLUMN license_export_principal,
  DROP COLUMN license_resume_permissions;
