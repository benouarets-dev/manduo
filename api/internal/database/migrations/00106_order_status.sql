-- +goose Up
ALTER TABLE orders ADD COLUMN status text NOT NULL DEFAULT 'active'
  CHECK (status IN ('active', 'completed', 'cancelled'));
GRANT UPDATE (status) ON orders TO manduo_app;

-- +goose Down
ALTER TABLE orders DROP COLUMN status;
