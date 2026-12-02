-- +goose Up
CREATE TABLE signature_settings (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  default_level text NOT NULL DEFAULT 'ses' CHECK (default_level IN ('ses', 'aes', 'qes')),
  preferred_provider text NOT NULL DEFAULT 'manduo' CHECK (preferred_provider IN ('manduo', 'docuseal')),
  retention_years integer NOT NULL DEFAULT 8 CHECK (retention_years IN (0, 6, 8, 10)),
  default_message text NOT NULL DEFAULT 'Bitte prüfen und elektronisch unterzeichnen.',
  require_identity_check_for_aes boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE signature_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE signature_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON signature_settings
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON signature_settings TO manduo_app;

-- +goose Down
DROP TABLE signature_settings;
