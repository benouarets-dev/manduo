-- +goose Up
ALTER TABLE stalwart_packages ADD COLUMN family_id uuid;
ALTER TABLE stalwart_packages ADD CONSTRAINT stalwart_packages_tenant_id_unique UNIQUE (tenant_id, id);
ALTER TABLE stalwart_packages ADD CONSTRAINT stalwart_packages_family_fk
  FOREIGN KEY (tenant_id, family_id) REFERENCES stalwart_packages (tenant_id, id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE stalwart_packages ADD CONSTRAINT stalwart_packages_family_self_check CHECK (family_id <> id);
CREATE UNIQUE INDEX stalwart_packages_family_tariff ON stalwart_packages (tenant_id, family_id, billing_cycle)
  WHERE family_id IS NOT NULL;

-- +goose Down
DROP INDEX stalwart_packages_family_tariff;
ALTER TABLE stalwart_packages DROP CONSTRAINT stalwart_packages_family_fk;
ALTER TABLE stalwart_packages DROP CONSTRAINT stalwart_packages_family_self_check;
ALTER TABLE stalwart_packages DROP CONSTRAINT stalwart_packages_tenant_id_unique;
ALTER TABLE stalwart_packages DROP COLUMN family_id;
