-- +goose Up
ALTER TABLE documents
  ADD COLUMN IF NOT EXISTS source_data jsonb;

GRANT UPDATE (source_data) ON documents TO manduo_app;

ALTER TABLE number_ranges DROP CONSTRAINT IF EXISTS number_ranges_kind_check;
ALTER TABLE number_ranges ADD CONSTRAINT number_ranges_kind_check CHECK (kind IN (
  'customer', 'article', 'contract', 'quote', 'order', 'project', 'invoice', 'credit_note',
  'cancellation', 'delivery_note', 'reminder', 'ticket', 'letter', 'withdrawal'
));

-- +goose Down
DELETE FROM number_ranges WHERE kind = 'contract';
ALTER TABLE number_ranges DROP CONSTRAINT IF EXISTS number_ranges_kind_check;
ALTER TABLE number_ranges ADD CONSTRAINT number_ranges_kind_check CHECK (kind IN (
  'customer', 'article', 'quote', 'order', 'project', 'invoice', 'credit_note',
  'cancellation', 'delivery_note', 'reminder', 'ticket', 'letter', 'withdrawal'
));
ALTER TABLE documents DROP COLUMN IF EXISTS source_data;
