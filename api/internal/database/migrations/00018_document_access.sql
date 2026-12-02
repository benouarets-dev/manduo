-- +goose Up
ALTER TABLE documents DROP CONSTRAINT documents_visibility_check;
ALTER TABLE documents ADD CONSTRAINT documents_visibility_check CHECK (
  visibility IN ('internal', 'customer') OR (visibility = 'contacts' AND kind = 'document')
);
CREATE TABLE document_access (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  document_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  PRIMARY KEY (tenant_id, document_id, contact_id),
  FOREIGN KEY (tenant_id, customer_id, document_id) REFERENCES documents (tenant_id, customer_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id) ON DELETE CASCADE
);
CREATE INDEX document_access_contact ON document_access (tenant_id, customer_id, contact_id);
ALTER TABLE document_access ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_access FORCE ROW LEVEL SECURITY;
CREATE POLICY staff ON document_access TO manduo_app USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY recipient ON document_access FOR SELECT TO manduo_app USING (
  tenant_id = app_tenant_id() AND customer_id = app_customer_id() AND EXISTS (
    SELECT 1 FROM contacts c WHERE c.tenant_id = document_access.tenant_id AND c.customer_id = document_access.customer_id
      AND c.id = document_access.contact_id AND c.user_id = app_user_id() AND c.status = 'active'
  )
);
GRANT SELECT, INSERT, DELETE ON document_access TO manduo_app;
DROP POLICY no_internal ON documents;
CREATE POLICY no_internal ON documents AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (archived_at IS NULL AND (
    visibility = 'customer' OR (visibility = 'contacts' AND EXISTS (
      SELECT 1 FROM document_access a WHERE a.tenant_id = documents.tenant_id AND a.document_id = documents.id
    ))
  ))
);

-- +goose Down
DROP POLICY no_internal ON documents;
CREATE POLICY no_internal ON documents AS RESTRICTIVE USING (app_customer_id() IS NULL OR (visibility = 'customer' AND archived_at IS NULL));
DROP TABLE document_access;
UPDATE documents SET visibility = 'internal' WHERE visibility = 'contacts';
ALTER TABLE documents DROP CONSTRAINT documents_visibility_check;
ALTER TABLE documents ADD CONSTRAINT documents_visibility_check CHECK (visibility IN ('internal', 'customer'));
