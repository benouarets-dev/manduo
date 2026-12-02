-- +goose Up
-- Die Tabelle spiegelt neben Rechnungen auch Angebote aus sevDesk.
ALTER TABLE invoices ADD COLUMN kind text NOT NULL DEFAULT 'invoice' CHECK (kind IN ('invoice', 'quote'));
ALTER TABLE invoices DROP CONSTRAINT invoices_type_check, DROP CONSTRAINT invoices_status_check, DROP CONSTRAINT invoices_tenant_id_issuer_external_id_key;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation', 'quote') AND (type = 'quote') = (kind = 'quote')),
  ADD CONSTRAINT invoices_status_check CHECK (CASE kind
    WHEN 'invoice' THEN status IN ('draft', 'open', 'partially_paid', 'paid', 'cancelled')
    ELSE status IN ('draft', 'open', 'declined', 'accepted', 'partially_invoiced', 'invoiced') END),
  ADD CONSTRAINT invoices_external UNIQUE (tenant_id, issuer, kind, external_id);

-- +goose Down
DELETE FROM invoice_documents d USING invoices i WHERE i.tenant_id = d.tenant_id AND i.id = d.invoice_id AND i.kind = 'quote';
DELETE FROM invoices WHERE kind = 'quote';
ALTER TABLE invoices DROP CONSTRAINT invoices_external, DROP CONSTRAINT invoices_status_check, DROP CONSTRAINT invoices_type_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation')),
  ADD CONSTRAINT invoices_status_check CHECK (status IN ('draft', 'open', 'partially_paid', 'paid', 'cancelled')),
  ADD CONSTRAINT invoices_tenant_id_issuer_external_id_key UNIQUE (tenant_id, issuer, external_id);
ALTER TABLE invoices DROP COLUMN kind;
