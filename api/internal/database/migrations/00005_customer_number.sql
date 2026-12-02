-- +goose Up
ALTER TABLE customers ADD COLUMN number text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX customers_number ON customers (tenant_id, number) WHERE number <> '';

-- +goose Down
ALTER TABLE customers DROP COLUMN number;
