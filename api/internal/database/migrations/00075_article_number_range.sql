-- +goose Up
ALTER TABLE number_ranges DROP CONSTRAINT IF EXISTS number_ranges_kind_check;
ALTER TABLE number_ranges ADD CONSTRAINT number_ranges_kind_check CHECK (kind IN (
  'customer', 'article', 'quote', 'order', 'project', 'invoice', 'credit_note',
  'cancellation', 'delivery_note', 'reminder', 'ticket', 'letter', 'withdrawal'
));

-- +goose Down
DELETE FROM number_ranges WHERE kind = 'article';
ALTER TABLE number_ranges DROP CONSTRAINT IF EXISTS number_ranges_kind_check;
ALTER TABLE number_ranges ADD CONSTRAINT number_ranges_kind_check CHECK (kind IN (
  'customer', 'quote', 'order', 'project', 'invoice', 'credit_note',
  'cancellation', 'delivery_note', 'reminder', 'ticket', 'letter', 'withdrawal'
));
