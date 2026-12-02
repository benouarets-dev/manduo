-- +goose Up
CREATE TABLE portal_legal_texts (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('terms', 'privacy', 'imprint')),
  content text NOT NULL CHECK (char_length(content) <= 20000),
  PRIMARY KEY (tenant_id, kind)
);
ALTER TABLE portal_legal_texts ENABLE ROW LEVEL SECURITY;
ALTER TABLE portal_legal_texts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_read ON portal_legal_texts FOR SELECT
  USING (tenant_id = app_tenant_id());
CREATE POLICY staff ON portal_legal_texts
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON portal_legal_texts TO manduo_app;

-- +goose Down
DROP TABLE portal_legal_texts;
