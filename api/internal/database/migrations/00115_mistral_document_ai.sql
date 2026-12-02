-- +goose Up
-- Mistral Document AI liest Belege (PDF, Fotos) per OCR und strukturierter Extraktion aus.
CREATE TABLE mistral_settings (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
  api_key_encrypted bytea NOT NULL,
  -- Die letzten vier Zeichen des Schlüssels, damit Admins ihn wiedererkennen.
  api_key_hint text NOT NULL DEFAULT '',
  model text NOT NULL DEFAULT 'mistral-ocr-latest' CHECK (btrim(model) <> ''),
  last_tested_at timestamptz,
  last_test_error text NOT NULL DEFAULT '',
  last_used_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE mistral_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE mistral_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON mistral_settings
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON mistral_settings TO manduo_app;

-- +goose Down
DROP TABLE mistral_settings;
