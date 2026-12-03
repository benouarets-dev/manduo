-- +goose Up
-- Kontoauszüge (CAMT) lassen sich importieren; die Bankreferenz verhindert doppelte Umsätze,
-- wenn sich Auszüge überlappen.
ALTER TABLE bank_transactions ADD COLUMN import_ref text;
CREATE UNIQUE INDEX bank_transactions_import_ref ON bank_transactions (tenant_id, payment_account_id, import_ref) WHERE import_ref IS NOT NULL;

-- +goose Down
DROP INDEX bank_transactions_import_ref;
ALTER TABLE bank_transactions DROP COLUMN import_ref;
