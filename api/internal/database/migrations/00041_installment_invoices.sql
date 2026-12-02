-- +goose Up
ALTER TABLE invoices
  ADD COLUMN service_date date,
  ADD COLUMN advance_received_on date,
  ADD CHECK (service_date IS NULL OR type = 'partial'),
  ADD CHECK (advance_received_on IS NULL OR type = 'advance');

ALTER TABLE project_installment_drafts ADD COLUMN invoice_id uuid,
  ADD CONSTRAINT installment_draft_invoice_unique UNIQUE (tenant_id, invoice_id),
  ADD FOREIGN KEY (tenant_id, customer_id, invoice_id)
    REFERENCES invoices (tenant_id, customer_id, id);
GRANT UPDATE (invoice_id) ON project_installment_drafts TO manduo_app;

-- +goose Down
REVOKE UPDATE (invoice_id) ON project_installment_drafts FROM manduo_app;
ALTER TABLE project_installment_drafts DROP COLUMN invoice_id;
ALTER TABLE invoices DROP COLUMN service_date, DROP COLUMN advance_received_on;
