-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION app_managed() RETURNS boolean LANGUAGE sql STABLE
  RETURN coalesce((SELECT master = 'sevdesk' FROM tenants WHERE id = app_tenant_id()), false);
-- +goose StatementEnd
ALTER TABLE invoices ADD UNIQUE (tenant_id, customer_id, id);
-- Angebot aus sevDesk, aus dem das Projekt entstand.
ALTER TABLE projects ADD COLUMN external_quote_id uuid,
  ADD FOREIGN KEY (tenant_id, customer_id, external_quote_id) REFERENCES invoices (tenant_id, customer_id, id),
  ADD UNIQUE (tenant_id, external_quote_id);
GRANT UPDATE (external_quote_id) ON projects TO manduo_app;

-- +goose Down
ALTER TABLE projects DROP COLUMN external_quote_id;
ALTER TABLE invoices DROP CONSTRAINT invoices_tenant_id_customer_id_id_key;
DROP FUNCTION app_managed();
