-- +goose Up
ALTER TABLE customer_stalwart_mailboxes ADD COLUMN license_suspended boolean NOT NULL DEFAULT false;
ALTER TABLE stalwart_domains ADD COLUMN member_tenant_id text;

ALTER TABLE stalwart_configs ADD COLUMN auto_quota_tenant_ids text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE stalwart_configs DROP COLUMN auto_quota_tenant_ids;
ALTER TABLE stalwart_domains DROP COLUMN member_tenant_id;
ALTER TABLE customer_stalwart_mailboxes DROP COLUMN license_suspended;
