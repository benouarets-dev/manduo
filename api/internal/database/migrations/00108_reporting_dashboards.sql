-- +goose Up
-- Reporting: eigene Dashboards mit frei angeordneten Karten je Mandant.
-- Karten liegen als JSON am Dashboard; Kennzahlen kommen ausschließlich aus der festen Liste im Go-Paket reporting.

CREATE TABLE reporting_dashboards (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  title text NOT NULL CHECK (btrim(title) <> '' AND length(title) <= 120),
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  time_range text NOT NULL DEFAULT '90d',
  panels jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(panels) = 'array'),
  position integer NOT NULL DEFAULT 0,
  version integer NOT NULL DEFAULT 1,
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX reporting_dashboards_tenant_position_idx ON reporting_dashboards (tenant_id, position, created_at);

ALTER TABLE reporting_dashboards ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting_dashboards FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON reporting_dashboards
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON reporting_dashboards TO manduo_app;

-- +goose Down
DROP TABLE reporting_dashboards;
