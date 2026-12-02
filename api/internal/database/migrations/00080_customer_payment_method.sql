-- +goose Up
ALTER TABLE customers
  ADD COLUMN payment_method_id uuid,
  ADD CONSTRAINT customers_payment_method_fk
    FOREIGN KEY (tenant_id, payment_method_id)
    REFERENCES payment_methods (tenant_id, id) ON DELETE SET NULL (payment_method_id);
CREATE INDEX customers_payment_method_idx ON customers (tenant_id, payment_method_id)
  WHERE payment_method_id IS NOT NULL;

-- +goose Down
DROP INDEX customers_payment_method_idx;
ALTER TABLE customers DROP COLUMN payment_method_id;
