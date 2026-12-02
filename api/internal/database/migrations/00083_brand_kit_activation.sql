-- +goose Up
ALTER TABLE customers ADD COLUMN brand_kit_enabled boolean NOT NULL DEFAULT false;

-- Bestehende Kits mit Inhalt bleiben verfügbar. Die Migration läuft als Tabellen-Owner.
ALTER TABLE customers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE brand_items NO FORCE ROW LEVEL SECURITY;
UPDATE customers c
SET brand_kit_enabled = true
WHERE EXISTS (
  SELECT 1 FROM brand_items b
  WHERE b.tenant_id = c.tenant_id AND b.customer_id = c.id
);
ALTER TABLE brand_items FORCE ROW LEVEL SECURITY;
ALTER TABLE customers FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE customers DROP COLUMN brand_kit_enabled;
