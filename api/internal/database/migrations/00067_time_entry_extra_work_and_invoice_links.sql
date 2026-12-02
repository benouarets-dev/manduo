-- +goose Up
ALTER TABLE time_entries
  ADD COLUMN extra_work boolean NOT NULL DEFAULT false,
  ADD COLUMN invoice_id uuid,
  ADD CONSTRAINT time_entries_extra_billable CHECK (NOT extra_work OR billable),
  ADD CONSTRAINT time_entries_invoice_fkey FOREIGN KEY (tenant_id, customer_id, invoice_id)
    REFERENCES invoices (tenant_id, customer_id, id) ON DELETE SET NULL;

CREATE INDEX time_entries_project_extra_open
  ON time_entries (tenant_id, project_id, started_at)
  WHERE extra_work AND billable AND ended_at IS NOT NULL AND deleted_at IS NULL AND invoice_id IS NULL AND draft_id IS NULL;

ALTER TABLE project_extra_work
  ADD COLUMN invoice_id uuid,
  ADD CONSTRAINT project_extra_work_invoice_fkey FOREIGN KEY (tenant_id, customer_id, invoice_id)
    REFERENCES invoices (tenant_id, customer_id, id) ON DELETE SET NULL;

GRANT UPDATE (invoice_id) ON project_extra_work TO manduo_app;

-- +goose Down
REVOKE UPDATE (invoice_id) ON project_extra_work FROM manduo_app;
ALTER TABLE project_extra_work
  DROP CONSTRAINT IF EXISTS project_extra_work_invoice_fkey,
  DROP COLUMN IF EXISTS invoice_id;

DROP INDEX IF EXISTS time_entries_project_extra_open;
ALTER TABLE time_entries
  DROP CONSTRAINT IF EXISTS time_entries_invoice_fkey,
  DROP CONSTRAINT IF EXISTS time_entries_extra_billable,
  DROP COLUMN IF EXISTS invoice_id,
  DROP COLUMN IF EXISTS extra_work;
