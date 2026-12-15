-- +goose Up
CREATE TABLE crm_packages (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  key text NOT NULL,
  manifest jsonb NOT NULL,
  installed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, key)
);

CREATE TABLE crm_tables (
  tenant_id uuid NOT NULL,
  key text NOT NULL,
  package_key text NOT NULL,
  definition jsonb NOT NULL,
  PRIMARY KEY (tenant_id, key),
  FOREIGN KEY (tenant_id, package_key) REFERENCES crm_packages (tenant_id, key) ON DELETE CASCADE
);

CREATE TABLE crm_records (
  tenant_id uuid NOT NULL,
  table_key text NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  values jsonb NOT NULL,
  version int NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, table_key, id),
  FOREIGN KEY (tenant_id, table_key) REFERENCES crm_tables (tenant_id, key) ON DELETE CASCADE
);

CREATE TABLE crm_record_relations (
  tenant_id uuid NOT NULL,
  table_key text NOT NULL,
  record_id uuid NOT NULL,
  field_key text NOT NULL,
  target_table text,
  target_id uuid,
  customer_id uuid,
  quote_id uuid,
  order_id uuid,
  invoice_id uuid,
  PRIMARY KEY (tenant_id, table_key, record_id, field_key),
  CHECK ((target_table IS NULL) = (target_id IS NULL)),
  CHECK (num_nonnulls(target_id, customer_id, quote_id, order_id, invoice_id) = 1),
  FOREIGN KEY (tenant_id, table_key, record_id) REFERENCES crm_records (tenant_id, table_key, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, target_table, target_id) REFERENCES crm_records (tenant_id, table_key, id)
    DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, quote_id) REFERENCES quotes (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX crm_relation_target_idx
  ON crm_record_relations (tenant_id, target_table, target_id);
CREATE INDEX crm_relation_customer_idx
  ON crm_record_relations (tenant_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX crm_relation_quote_idx
  ON crm_record_relations (tenant_id, quote_id) WHERE quote_id IS NOT NULL;
CREATE INDEX crm_relation_order_idx
  ON crm_record_relations (tenant_id, order_id) WHERE order_id IS NOT NULL;
CREATE INDEX crm_relation_invoice_idx
  ON crm_record_relations (tenant_id, invoice_id) WHERE invoice_id IS NOT NULL;

CREATE TABLE crm_plugins (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  key text NOT NULL,
  installed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, key)
);

ALTER TABLE crm_packages ENABLE ROW LEVEL SECURITY;
ALTER TABLE crm_packages FORCE ROW LEVEL SECURITY;
CREATE POLICY crm_packages_staff ON crm_packages
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE crm_tables ENABLE ROW LEVEL SECURITY;
ALTER TABLE crm_tables FORCE ROW LEVEL SECURITY;
CREATE POLICY crm_tables_staff ON crm_tables
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE crm_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE crm_records FORCE ROW LEVEL SECURITY;
CREATE POLICY crm_records_staff ON crm_records
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE crm_record_relations ENABLE ROW LEVEL SECURITY;
ALTER TABLE crm_record_relations FORCE ROW LEVEL SECURITY;
CREATE POLICY crm_record_relations_staff ON crm_record_relations
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE crm_plugins ENABLE ROW LEVEL SECURITY;
ALTER TABLE crm_plugins FORCE ROW LEVEL SECURITY;
CREATE POLICY crm_plugins_staff ON crm_plugins
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON crm_packages, crm_tables TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON crm_records, crm_record_relations TO manduo_app;
GRANT SELECT, INSERT ON crm_plugins TO manduo_app;

-- +goose Down
DROP TABLE crm_plugins;
DROP TABLE crm_record_relations;
DROP TABLE crm_records;
DROP TABLE crm_tables;
DROP TABLE crm_packages;
