-- +goose Up
-- Speichert frei wählbare Zahlungsbedingungen (z. B. „Zahlung innerhalb von 14 Tagen …“) direkt auf der Rechnung.
ALTER TABLE invoices
  ADD COLUMN payment_terms text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE invoices
  DROP COLUMN payment_terms;
