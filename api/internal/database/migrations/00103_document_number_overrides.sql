-- +goose Up
ALTER TABLE quotes ADD COLUMN number_override text NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN number_override text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE invoices DROP COLUMN number_override;
ALTER TABLE quotes DROP COLUMN number_override;
