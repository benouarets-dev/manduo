-- +goose Up
ALTER TABLE quote_revisions ADD COLUMN discount_cents bigint NOT NULL DEFAULT 0
  CHECK (discount_cents >= 0);

-- +goose Down
ALTER TABLE quote_revisions DROP COLUMN discount_cents;
