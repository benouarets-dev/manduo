-- +goose Up
ALTER TABLE quote_revisions ADD COLUMN document_date date;

-- +goose Down
ALTER TABLE quote_revisions DROP COLUMN document_date;
