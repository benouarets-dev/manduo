-- +goose Up
-- Rechtliche Fußzeile je Mandant (Inhaber, Impressum, Datenschutz, Vertraulichkeit): steht unter
-- jeder E-Mail an Kunden, getrennt von der Signatur des Postfachs.
CREATE TABLE outlook_mail_settings (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  legal_footer_html text NOT NULL DEFAULT '' CHECK (length(legal_footer_html) <= 100000),
  updated_by uuid REFERENCES users (id),
  updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE outlook_mail_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_mail_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_mail_settings
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON outlook_mail_settings TO manduo_app;

-- +goose Down
DROP TABLE outlook_mail_settings;
