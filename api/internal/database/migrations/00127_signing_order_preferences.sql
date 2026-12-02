-- +goose Up
-- Reihenfolge beibehalten: Parteien unterschreiben nacheinander in der angelegten Reihenfolge.
ALTER TABLE docuseal_submissions ADD COLUMN ordered boolean NOT NULL DEFAULT false;
-- Voreinstellungen zum Versand eines Dokuments: Empfänger je Partei, Reihenfolge, Abschluss.
ALTER TABLE documents ADD COLUMN signing_preferences jsonb NOT NULL DEFAULT '{}';
GRANT UPDATE (signing_preferences) ON documents TO manduo_app;

-- +goose Down
ALTER TABLE documents DROP COLUMN signing_preferences;
ALTER TABLE docuseal_submissions DROP COLUMN ordered;
