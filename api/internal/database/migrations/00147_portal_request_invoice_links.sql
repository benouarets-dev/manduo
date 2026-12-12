-- +goose Up
CREATE POLICY portal_request_invoices ON project_invoice_links FOR SELECT USING (
  tenant_id = app_tenant_id() AND customer_id = app_customer_id()
  AND EXISTS (
    SELECT 1 FROM invoices i
    WHERE i.tenant_id = project_invoice_links.tenant_id AND i.id = project_invoice_links.invoice_id
  )
);

-- +goose Down
DROP POLICY portal_request_invoices ON project_invoice_links;
