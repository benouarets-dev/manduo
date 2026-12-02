-- +goose Up
ALTER TABLE subscription_card_charges
  ADD COLUMN checkout_started_at timestamptz,
  ADD COLUMN attempt integer NOT NULL DEFAULT 0 CHECK (attempt >= 0);

CREATE INDEX subscription_card_charges_checkout_retry_due
  ON subscription_card_charges (next_check_at)
  WHERE state='failed' AND checkout_started_at IS NOT NULL AND attempt < 3;

-- +goose Down
DROP INDEX subscription_card_charges_checkout_retry_due;
ALTER TABLE subscription_card_charges DROP COLUMN attempt, DROP COLUMN checkout_started_at;
