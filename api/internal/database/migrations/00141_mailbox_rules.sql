-- +goose Up
-- Abwesenheitsnotiz und Weiterleitung je Postfach. Manduo schreibt sie als Sieve-Skript nach
-- Stalwart; hier steht der zuletzt gespeicherte Stand für die Anzeige.
ALTER TABLE customer_stalwart_mailboxes ADD COLUMN mail_rules jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE customer_stalwart_mailboxes DROP COLUMN mail_rules;
