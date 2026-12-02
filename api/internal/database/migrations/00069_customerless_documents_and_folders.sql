-- +goose Up
-- 1) Kundenunabhängige Dokumente (z. B. interne Verträge, Vorlagen) ermöglichen.
ALTER TABLE document_versions
  DROP CONSTRAINT IF EXISTS document_versions_tenant_id_customer_id_document_id_fkey;

ALTER TABLE document_versions
  ALTER COLUMN customer_id DROP NOT NULL;

ALTER TABLE document_versions
  ADD CONSTRAINT document_versions_document_fkey
  FOREIGN KEY (tenant_id, document_id) REFERENCES documents (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE documents
  ALTER COLUMN customer_id DROP NOT NULL,
  ADD CONSTRAINT documents_customerless_internal
  CHECK (customer_id IS NOT NULL OR (project_id IS NULL AND ticket_id IS NULL AND visibility = 'internal'));

GRANT UPDATE (customer_id) ON documents TO manduo_app;

-- 2) Explizite Ordner-Struktur für den Dokumenten-Explorer (auch für leere Ordner & Unterordner).
CREATE TABLE document_folders (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  path text NOT NULL CHECK (length(btrim(path)) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX document_folders_tenant_path
  ON document_folders (tenant_id, lower(path));

ALTER TABLE document_folders ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_folders FORCE ROW LEVEL SECURITY;
CREATE POLICY document_folders_staff ON document_folders
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON document_folders TO manduo_app;

-- +goose Down
DROP TABLE IF EXISTS document_folders;
REVOKE UPDATE (customer_id) ON documents FROM manduo_app;
ALTER TABLE documents DROP CONSTRAINT IF EXISTS documents_customerless_internal;
ALTER TABLE document_versions DROP CONSTRAINT IF EXISTS document_versions_document_fkey;
DELETE FROM documents WHERE customer_id IS NULL;
ALTER TABLE document_versions ALTER COLUMN customer_id SET NOT NULL;
ALTER TABLE documents ALTER COLUMN customer_id SET NOT NULL;
ALTER TABLE document_versions
  ADD CONSTRAINT document_versions_tenant_id_customer_id_document_id_fkey
  FOREIGN KEY (tenant_id, customer_id, document_id) REFERENCES documents (tenant_id, customer_id, id) ON DELETE CASCADE;
