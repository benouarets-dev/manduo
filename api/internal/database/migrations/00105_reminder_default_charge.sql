-- +goose Up
ALTER TABLE invoice_reminders
  ADD COLUMN default_charge_cents bigint NOT NULL DEFAULT 0
    CHECK (default_charge_cents = 0 OR (level = 2 AND default_charge_cents = 4000));

-- +goose Down
ALTER TABLE invoice_reminders DROP COLUMN default_charge_cents;
