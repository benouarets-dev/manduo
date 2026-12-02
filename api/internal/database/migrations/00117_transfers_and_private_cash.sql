-- +goose Up
-- Umbuchungen zwischen eigenen Konten (auch Bargeld-Abhebung und -Einzahlung), Privatentnahmen
-- und Privateinlagen brauchen keinen Beleg und gelten als verbucht. Eine Umbuchung besteht aus
-- zwei Buchungen (Abgang und Zugang) mit gemeinsamer transfer_id.
ALTER TABLE bank_transactions
  ADD COLUMN kind text NOT NULL DEFAULT 'regular'
    CHECK (kind IN ('regular', 'transfer', 'private_withdrawal', 'private_deposit')),
  ADD COLUMN transfer_id uuid,
  ADD CONSTRAINT bank_transactions_transfer_leg CHECK ((kind = 'transfer') = (transfer_id IS NOT NULL)),
  ADD CONSTRAINT bank_transactions_private_sign CHECK (
    (kind <> 'private_withdrawal' OR amount_cents < 0) AND (kind <> 'private_deposit' OR amount_cents > 0)
  );
CREATE INDEX bank_transactions_transfer_idx ON bank_transactions (tenant_id, transfer_id) WHERE transfer_id IS NOT NULL;

-- Ausgabe aus privatem Geld bezahlt (Privateinlage): ohne betriebliches Zahlungskonto.
ALTER TABLE expenses
  ADD COLUMN paid_privately boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT expenses_paid_privately CHECK (NOT paid_privately OR payment_account_id IS NULL);

-- +goose Down
ALTER TABLE expenses DROP CONSTRAINT expenses_paid_privately, DROP COLUMN paid_privately;
DROP INDEX bank_transactions_transfer_idx;
DELETE FROM bank_transactions WHERE kind <> 'regular';
ALTER TABLE bank_transactions
  DROP CONSTRAINT bank_transactions_private_sign,
  DROP CONSTRAINT bank_transactions_transfer_leg,
  DROP COLUMN transfer_id,
  DROP COLUMN kind;
