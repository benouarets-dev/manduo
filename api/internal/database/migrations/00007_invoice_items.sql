-- +goose Up
ALTER TABLE invoices ADD COLUMN items jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE invoices DROP COLUMN items;
