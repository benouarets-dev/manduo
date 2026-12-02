-- +goose Up
-- Merker, damit die Verwaltung je Ausfall bzw. je leerem Verbrauchsmaterial nur einmal
-- benachrichtigt wird.
ALTER TABLE print_gateways ADD COLUMN offline_notified_at timestamptz;
ALTER TABLE print_printers ADD COLUMN low_supply_notified boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE print_printers DROP COLUMN low_supply_notified;
ALTER TABLE print_gateways DROP COLUMN offline_notified_at;
