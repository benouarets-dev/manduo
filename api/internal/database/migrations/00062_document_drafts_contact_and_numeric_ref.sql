-- +goose Up
-- Entwurfs-/Versandstatus & Empfänger-Ansprechpartner für Geschäftsbriefe sowie rein numerische Referenz.

ALTER TABLE business_letters
  ADD COLUMN status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent')),
  ADD COLUMN sent_at timestamptz,
  ADD COLUMN recipient_contact text NOT NULL DEFAULT '',
  ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

-- Standard-Nummernkreis für Geschäftsbriefe auf rein numerische Referenz umstellen, falls noch Standardwert.
UPDATE number_ranges
SET pattern = '{JAHR}{NR:4}',
    updated_at = now()
WHERE kind = 'letter' AND pattern = 'BR-{JAHR}-{NR:4}';

GRANT UPDATE ON business_letters TO manduo_app;

-- +goose Down
UPDATE number_ranges
SET pattern = 'BR-{JAHR}-{NR:4}',
    updated_at = now()
WHERE kind = 'letter' AND pattern = '{JAHR}{NR:4}';

ALTER TABLE business_letters
  DROP COLUMN updated_at,
  DROP COLUMN recipient_contact,
  DROP COLUMN sent_at,
  DROP COLUMN status;
