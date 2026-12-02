-- +goose Up
ALTER TABLE time_entries
  ADD COLUMN billable boolean NOT NULL DEFAULT true;

-- Nicht abrechenbare Zeiten bleiben intern und erscheinen nicht im Portal.
DROP POLICY hourly_only ON time_entries;
CREATE POLICY hourly_only ON time_entries AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (ended_at IS NOT NULL AND deleted_at IS NULL AND billable AND EXISTS (
    SELECT 1 FROM projects p WHERE p.tenant_id = time_entries.tenant_id AND p.id = project_id AND p.billing = 'hourly'))
);

-- +goose Down
DROP POLICY hourly_only ON time_entries;
CREATE POLICY hourly_only ON time_entries AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (ended_at IS NOT NULL AND deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM projects p WHERE p.tenant_id = time_entries.tenant_id AND p.id = project_id AND p.billing = 'hourly'))
);
ALTER TABLE time_entries DROP COLUMN billable;
