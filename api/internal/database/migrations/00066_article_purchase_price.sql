-- +goose Up
-- Einkaufspreis netto (in Cent) für Produkte/Artikel.
ALTER TABLE articles
  ADD COLUMN purchase_price_cents bigint NOT NULL DEFAULT 0 CHECK (purchase_price_cents >= 0);

-- +goose Down
ALTER TABLE articles
  DROP COLUMN purchase_price_cents;
