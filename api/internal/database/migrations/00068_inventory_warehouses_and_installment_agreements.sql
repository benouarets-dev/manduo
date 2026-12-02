-- +goose Up
-- 1) Unterschriebene Ratenvereinbarung auf Rechnungen (Pflicht für type = 'installment')
ALTER TABLE invoices
  ADD COLUMN installment_agreement_id uuid,
  ADD COLUMN installment_agreement_title text NOT NULL DEFAULT '';

-- 2) Inventar: Lager / Standorte, Bestände je Lager & Warenein-/Warenausgang
CREATE TABLE inventory_warehouses (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
  code text NOT NULL DEFAULT '' CHECK (length(code) <= 40),
  location text NOT NULL DEFAULT '' CHECK (length(location) <= 240),
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  is_default boolean NOT NULL DEFAULT false,
  archived_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX inventory_warehouses_tenant_name
  ON inventory_warehouses (tenant_id, lower(name));
CREATE UNIQUE INDEX inventory_warehouses_one_default
  ON inventory_warehouses (tenant_id) WHERE is_default AND archived_at IS NULL;

CREATE TABLE inventory_stock (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  article_id uuid NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  warehouse_id uuid NOT NULL REFERENCES inventory_warehouses (id) ON DELETE CASCADE,
  quantity_milli bigint NOT NULL DEFAULT 0 CHECK (quantity_milli >= 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, article_id, warehouse_id)
);

CREATE INDEX inventory_stock_warehouse
  ON inventory_stock (tenant_id, warehouse_id);

CREATE TABLE inventory_movements (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  article_id uuid NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  warehouse_id uuid NOT NULL REFERENCES inventory_warehouses (id) ON DELETE RESTRICT,
  target_warehouse_id uuid REFERENCES inventory_warehouses (id) ON DELETE RESTRICT,
  kind text NOT NULL CHECK (kind IN ('in', 'out', 'transfer', 'adjustment')),
  quantity_milli bigint NOT NULL CHECK (quantity_milli <> 0),
  reference text NOT NULL DEFAULT '' CHECK (length(reference) <= 120),
  note text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
  created_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (kind <> 'transfer' OR (target_warehouse_id IS NOT NULL AND target_warehouse_id <> warehouse_id)),
  CHECK (kind = 'transfer' OR target_warehouse_id IS NULL),
  CHECK (kind = 'adjustment' OR quantity_milli > 0)
);

CREATE INDEX inventory_movements_tenant_created
  ON inventory_movements (tenant_id, created_at DESC, id DESC);
CREATE INDEX inventory_movements_article
  ON inventory_movements (tenant_id, article_id, created_at DESC);

ALTER TABLE inventory_warehouses ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventory_warehouses FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_warehouses_staff ON inventory_warehouses
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE inventory_stock ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventory_stock FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_stock_staff ON inventory_stock
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE inventory_movements ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventory_movements FORCE ROW LEVEL SECURITY;
CREATE POLICY inventory_movements_staff ON inventory_movements
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON inventory_warehouses TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON inventory_stock TO manduo_app;
GRANT SELECT, INSERT ON inventory_movements TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS inventory_movements, inventory_stock, inventory_warehouses;
ALTER TABLE invoices
  DROP COLUMN IF EXISTS installment_agreement_title,
  DROP COLUMN IF EXISTS installment_agreement_id;
