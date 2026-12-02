-- +goose Up
ALTER TABLE orders
  ALTER COLUMN accepted_by DROP NOT NULL,
  ADD COLUMN recorded_by uuid REFERENCES users (id),
  ADD CONSTRAINT orders_acceptance_source CHECK ((accepted_by IS NULL) <> (recorded_by IS NULL));

-- +goose Down
ALTER TABLE orders
  DROP CONSTRAINT orders_acceptance_source,
  ALTER COLUMN accepted_by SET NOT NULL,
  DROP COLUMN recorded_by;
