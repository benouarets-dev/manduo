-- +goose Up
-- Ratenrechnung ('installment') als vollwertige Rechnungsart + optionale Angebotsreferenz (quote_id / quote_number) auf Rechnungen.

ALTER TABLE invoices
  ADD COLUMN quote_id uuid,
  ADD COLUMN quote_number text NOT NULL DEFAULT '';

ALTER TABLE invoices
  ADD CONSTRAINT invoices_quote_fk
  FOREIGN KEY (tenant_id, quote_id) REFERENCES quotes (tenant_id, id) ON DELETE SET NULL;

ALTER TABLE invoices DROP CONSTRAINT invoices_type_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check
  CHECK (type IN ('invoice', 'advance', 'partial', 'installment', 'final', 'cancellation', 'credit_note', 'quote') AND (type = 'quote') = (kind = 'quote'));

ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_service_date_type
  CHECK (service_date IS NULL OR type IN ('invoice', 'advance', 'partial', 'installment', 'final', 'cancellation', 'credit_note'));

CREATE INDEX invoices_quote_idx ON invoices (tenant_id, quote_id) WHERE quote_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS invoices_quote_idx;

ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_service_date_type
  CHECK (service_date IS NULL OR type IN ('invoice', 'partial', 'final', 'cancellation', 'credit_note')) NOT VALID;

ALTER TABLE invoices DROP CONSTRAINT invoices_type_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check
  CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation', 'credit_note', 'quote') AND (type = 'quote') = (kind = 'quote')) NOT VALID;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_quote_fk;
ALTER TABLE invoices
  DROP COLUMN quote_number,
  DROP COLUMN quote_id;
