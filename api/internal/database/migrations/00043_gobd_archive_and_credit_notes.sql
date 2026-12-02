-- +goose Up
-- GoBD-Belegarchiv (ZUGFeRD PDF/A-3 & XRechnung XML), Aufbewahrungsfrist je Rechnung
-- sowie Leistungs-/Vereinnahmungsdatum für Stornos und Gutschriften.
ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type,
  ADD CONSTRAINT invoices_service_date_type CHECK (service_date IS NULL OR type IN ('invoice', 'partial', 'cancellation', 'credit_note'));

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_check1,
  ADD CONSTRAINT invoices_advance_date_type CHECK (advance_received_on IS NULL OR type IN ('advance', 'cancellation'));

ALTER TABLE invoices
  ADD COLUMN retention_until date;

UPDATE invoices
SET retention_until = (date_trunc('year', invoice_date) + interval '1 year - 1 day' + interval '8 years')::date
WHERE kind = 'invoice' AND retention_until IS NULL;

ALTER TABLE invoice_documents
  ADD COLUMN format text NOT NULL DEFAULT 'pdf'
    CHECK (format IN ('pdf', 'zugferd_pdf', 'xrechnung_xml', 'facturx_xml'));

CREATE INDEX invoice_documents_lookup
  ON invoice_documents (tenant_id, invoice_id, format, id DESC);

-- +goose Down
DROP INDEX invoice_documents_lookup;
ALTER TABLE invoice_documents DROP COLUMN format;
ALTER TABLE invoices DROP COLUMN retention_until;
ALTER TABLE invoices DROP CONSTRAINT invoices_advance_date_type,
  ADD CONSTRAINT invoices_check1 CHECK (advance_received_on IS NULL OR type = 'advance') NOT VALID;
ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type,
  ADD CONSTRAINT invoices_service_date_type CHECK (service_date IS NULL OR type IN ('invoice', 'partial')) NOT VALID;
