-- +goose Up
-- Uhrzeit der Buchung, soweit der Kontoauszug sie nennt: für die richtige Reihenfolge am Tag.
ALTER TABLE bank_transactions ADD COLUMN booked_at timestamptz;

-- +goose Down
ALTER TABLE bank_transactions DROP COLUMN booked_at;
