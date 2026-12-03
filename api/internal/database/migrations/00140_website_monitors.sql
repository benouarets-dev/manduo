-- +goose Up
-- Erreichbarkeit und SSL-Zertifikat einer Website überwachen sowie einen wöchentlichen
-- Analytics-Bericht an den Kunden senden. Ohne Eintrag gilt: überwacht, kein Bericht.
CREATE TABLE website_monitors (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  site_id uuid NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  weekly_report boolean NOT NULL DEFAULT false,
  report_recipients text[] NOT NULL DEFAULT '{}' CHECK (cardinality(report_recipients) <= 10),
  status text NOT NULL DEFAULT 'unknown' CHECK (status IN ('unknown', 'up', 'down')),
  failures integer NOT NULL DEFAULT 0,
  http_status integer,
  response_ms integer,
  error text NOT NULL DEFAULT '',
  ssl_expires_at timestamptz,
  checked_at timestamptz,
  changed_at timestamptz,
  PRIMARY KEY (tenant_id, site_id),
  FOREIGN KEY (tenant_id, site_id) REFERENCES analytics_sites (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE website_monitors ENABLE ROW LEVEL SECURITY;
ALTER TABLE website_monitors FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON website_monitors
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON website_monitors TO manduo_app;

-- +goose Down
DROP TABLE website_monitors;
