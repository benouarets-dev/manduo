-- +goose Up
-- Offenes Datenmodell: eigene Felder auf Standardobjekten und Apps je Mandant.
-- Plan: docs/architecture/open-data-model.md

CREATE TABLE object_fields (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  object text NOT NULL CHECK (object ~ '^[a-z][a-z0-9_]{0,47}$'),
  key text NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{0,47}$'),
  definition jsonb NOT NULL,
  position int NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, object, key)
);

-- Werte getrennt von den Fachtabellen: Belege und ihr Archiv bleiben unverändert.
CREATE TABLE object_values (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  object text NOT NULL,
  record_id uuid NOT NULL,
  values jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(values) = 'object'),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, object, record_id)
);
CREATE INDEX object_values_values_idx ON object_values USING gin (values jsonb_path_ops);

-- Ohne Eintrag ist eine App eingeschaltet.
CREATE TABLE tenant_apps (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  app text NOT NULL CHECK (app ~ '^[a-z][a-z0-9_]{0,47}$'),
  enabled boolean NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, app)
);

ALTER TABLE object_fields ENABLE ROW LEVEL SECURITY;
ALTER TABLE object_fields FORCE ROW LEVEL SECURITY;
CREATE POLICY object_fields_staff ON object_fields
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE object_values ENABLE ROW LEVEL SECURITY;
ALTER TABLE object_values FORCE ROW LEVEL SECURITY;
CREATE POLICY object_values_staff ON object_values
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE tenant_apps ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_apps FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_apps_staff ON tenant_apps
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON object_fields, object_values, tenant_apps TO manduo_app;

-- +goose Down
DROP TABLE tenant_apps;
DROP TABLE object_values;
DROP TABLE object_fields;
