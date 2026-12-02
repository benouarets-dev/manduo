-- +goose Up
ALTER TABLE online_payments ADD COLUMN provider_revision uuid,
  ADD COLUMN next_provider_check_at timestamptz;

CREATE INDEX online_payments_mollie_check_due ON online_payments (next_provider_check_at)
  WHERE provider='mollie' AND status='pending' AND provider_revision IS NOT NULL;

-- Legacy checkout placeholders were generated locally and never sent to Mollie.
UPDATE online_payments
SET status='failed', updated_at=now()
WHERE provider='mollie' AND status='pending'
  AND external_id ~ '^tr_[0-9a-f]{24}$'
  AND checkout_url = 'https://www.mollie.com/checkout/select-method/' || external_id;

-- +goose Down
DROP INDEX online_payments_mollie_check_due;
ALTER TABLE online_payments DROP COLUMN next_provider_check_at, DROP COLUMN provider_revision;
