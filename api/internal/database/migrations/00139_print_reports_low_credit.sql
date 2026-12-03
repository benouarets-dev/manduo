-- +goose Up
-- Warnschwelle für das Druckguthaben: Fällt das Guthaben eines Kunden darunter, bekommt er
-- einmal eine E-Mail und eine Benachrichtigung im Portal (0: aus).
ALTER TABLE print_settings ADD COLUMN low_credit_cents bigint NOT NULL DEFAULT 0 CHECK (low_credit_cents BETWEEN 0 AND 100000000);

-- +goose Down
ALTER TABLE print_settings DROP COLUMN low_credit_cents;
