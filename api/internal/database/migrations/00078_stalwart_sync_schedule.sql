-- +goose Up
ALTER TABLE stalwart_configs
  ADD COLUMN last_sync_attempt_at timestamptz,
  ADD COLUMN last_synced_at timestamptz,
  ADD COLUMN last_sync_error text NOT NULL DEFAULT '';

CREATE POLICY stalwart_configs_worker ON stalwart_configs FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

-- +goose Down
DROP POLICY stalwart_configs_worker ON stalwart_configs;
ALTER TABLE stalwart_configs
  DROP COLUMN last_sync_attempt_at,
  DROP COLUMN last_synced_at,
  DROP COLUMN last_sync_error;
