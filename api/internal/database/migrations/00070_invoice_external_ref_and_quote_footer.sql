-- +goose Up
-- Externe Kunden-/Bestellreferenz auf Rechnungen (neben der Angebotsnummer)
-- sowie optionaler Fuß-/Schlusstext auf Angebotsrevisionen (für Textvorlagen).
ALTER TABLE invoices
  ADD COLUMN external_reference text NOT NULL DEFAULT '';

ALTER TABLE quote_revisions
  ADD COLUMN footer text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE quote_revisions
  DROP COLUMN footer;

ALTER TABLE invoices
  DROP COLUMN external_reference;
