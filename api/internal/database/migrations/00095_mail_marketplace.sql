-- +goose Up
ALTER TABLE mail_storage_orders ALTER COLUMN mailbox_id DROP NOT NULL;
ALTER TABLE mail_storage_orders ADD COLUMN marketplace boolean NOT NULL DEFAULT false;
ALTER TABLE mail_storage_orders ADD COLUMN package_kind text NOT NULL DEFAULT 'storage_addon'
  CHECK (package_kind IN ('storage_addon','mailbox'));
ALTER TABLE mail_storage_orders DROP CONSTRAINT mail_storage_orders_status_check;
ALTER TABLE mail_storage_orders ADD CONSTRAINT mail_storage_orders_status_check
  CHECK (status IN ('requested','payment','available','assigned','applying','active','rejected','revoking','ended'));
DROP INDEX mail_storage_open_order;
CREATE UNIQUE INDEX mail_storage_open_order ON mail_storage_orders (tenant_id, mailbox_id)
  WHERE status IN ('requested','payment','assigned','applying');
ALTER TABLE mail_storage_orders ADD CONSTRAINT mail_marketplace_assignment_check
  CHECK ((mailbox_id IS NULL) = (mailbox_email = '') AND (package_kind <> 'mailbox' OR mailbox_id IS NULL));

-- +goose Down
-- Existing marketplace orders must be retained, so downgrade requires explicit data migration.
ALTER TABLE mail_storage_orders DROP CONSTRAINT mail_marketplace_assignment_check;
ALTER TABLE mail_storage_orders ALTER COLUMN mailbox_id SET NOT NULL;
DROP INDEX mail_storage_open_order;
CREATE UNIQUE INDEX mail_storage_open_order ON mail_storage_orders (tenant_id, mailbox_id)
  WHERE status IN ('requested','payment','applying');
ALTER TABLE mail_storage_orders DROP CONSTRAINT mail_storage_orders_status_check;
ALTER TABLE mail_storage_orders ADD CONSTRAINT mail_storage_orders_status_check
  CHECK (status IN ('requested','payment','applying','active','rejected','revoking','ended'));
ALTER TABLE mail_storage_orders DROP COLUMN package_kind;
ALTER TABLE mail_storage_orders DROP COLUMN marketplace;
