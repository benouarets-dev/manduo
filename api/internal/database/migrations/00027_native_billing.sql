-- +goose Up
ALTER TABLE invoices DROP CONSTRAINT invoices_issuer_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_issuer_check CHECK (issuer IN ('manduo', 'sevdesk')),
  ADD COLUMN tax_regime text NOT NULL DEFAULT 'standard' CHECK (tax_regime IN ('standard', 'small_business', 'reverse_charge', 'eu_b2b')),
  ADD COLUMN cancelled_invoice_id uuid,
  ADD FOREIGN KEY (tenant_id, cancelled_invoice_id) REFERENCES invoices (tenant_id, id);

-- +goose Down
ALTER TABLE invoices
  DROP COLUMN cancelled_invoice_id,
  DROP COLUMN tax_regime;
ALTER TABLE invoices DROP CONSTRAINT invoices_issuer_check;
ALTER TABLE invoices ADD CONSTRAINT invoices_issuer_check CHECK (issuer IN ('sevdesk'));
