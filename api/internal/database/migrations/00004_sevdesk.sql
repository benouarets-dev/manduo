-- +goose Up
-- Ohne Nutzer: Änderung durch einen Systemprozess.
ALTER TABLE audit_events ALTER COLUMN actor_user_id DROP NOT NULL;

CREATE TABLE integrations (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  provider text NOT NULL CHECK (provider IN ('sevdesk')),
  secret bytea,
  -- Konto beim Anbieter; verhindert, dass fremde IDs zugeordnet werden.
  account_id text,
  error text,
  next_run_at timestamptz,
  lease_id uuid,
  lease_until timestamptz,
  last_success_at timestamptz,
  connected_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, provider)
);

CREATE TABLE sync_runs (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  provider text NOT NULL,
  started_at timestamptz NOT NULL,
  finished_at timestamptz NOT NULL DEFAULT now(),
  error text,
  stats jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, provider) REFERENCES integrations (tenant_id, provider)
);

-- Zuordnung von Kontakten beim Anbieter. contact_id ist bei Ansprechpartnern gesetzt.
CREATE TABLE external_contacts (
  tenant_id uuid NOT NULL,
  provider text NOT NULL,
  external_id text NOT NULL,
  customer_id uuid NOT NULL,
  contact_id uuid,
  PRIMARY KEY (tenant_id, provider, external_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id)
);

CREATE TABLE invoices (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  -- Ausstellendes System, unveränderlich.
  issuer text NOT NULL CHECK (issuer IN ('sevdesk')),
  external_id text NOT NULL,
  number text NOT NULL,
  type text NOT NULL CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation')),
  status text NOT NULL CHECK (status IN ('draft', 'open', 'partially_paid', 'paid', 'cancelled')),
  title text NOT NULL,
  invoice_date date NOT NULL,
  due_date date,
  currency text NOT NULL,
  net_cents bigint NOT NULL,
  tax_cents bigint NOT NULL,
  gross_cents bigint NOT NULL,
  paid_cents bigint NOT NULL,
  content_hash bytea NOT NULL,
  document_hash bytea,
  removed_at timestamptz,
  synced_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, issuer, external_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id)
);
CREATE INDEX invoices_date ON invoices (tenant_id, invoice_date DESC, id DESC);

-- Kopien der PDF-Dateien, nur anfügbar.
CREATE TABLE invoice_documents (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  sha256 bytea NOT NULL,
  content bytea NOT NULL,
  fetched_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, invoice_id, sha256),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id)
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['integrations', 'sync_runs', 'external_contacts', 'invoices', 'invoice_documents'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
  END LOOP;
  FOREACH t IN ARRAY ARRAY['integrations', 'sync_runs', 'external_contacts'] LOOP
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)', t);
  END LOOP;
END $$;
-- +goose StatementEnd
CREATE POLICY tenant ON invoices USING (
  tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND status <> 'draft' AND removed_at IS NULL))
);
-- Die Unterabfrage unterliegt selbst der Policy auf invoices.
CREATE POLICY tenant ON invoice_documents USING (
  tenant_id = app_tenant_id() AND EXISTS (SELECT 1 FROM invoices i WHERE i.tenant_id = invoice_documents.tenant_id AND i.id = invoice_id)
);
-- Der Worker findet fällige Verbindungen aller Mandanten.
CREATE POLICY worker ON integrations USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON integrations, invoices TO manduo_app;
GRANT SELECT, INSERT ON sync_runs, external_contacts, invoice_documents TO manduo_app;

-- +goose Down
DROP TABLE invoice_documents, invoices, external_contacts, sync_runs, integrations;
DELETE FROM audit_events WHERE actor_user_id IS NULL;
ALTER TABLE audit_events ALTER COLUMN actor_user_id SET NOT NULL;
