-- +goose Up
-- Existing revisions do not establish the reason for a zero tax rate.
ALTER TABLE quote_revisions ADD COLUMN tax_regime text NOT NULL DEFAULT ''
  CHECK (tax_regime IN ('', 'standard', 'small_business'));

-- +goose Down
ALTER TABLE quote_revisions DROP COLUMN tax_regime;
