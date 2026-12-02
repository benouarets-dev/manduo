-- +goose Up
-- M6: sevDesk-Auftragsqueue (Rechnung/Storno ohne Doppelanlage), Auftragsbestätigungen & Lieferscheine,
-- sowie Stichtagswechsel in beide Richtungen mit eigenem Nummernkreis-Präfix.

CREATE TABLE sevdesk_commands (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  invoice_id uuid,
  kind text NOT NULL CHECK (kind IN ('create_invoice', 'cancel_invoice')),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'synced', 'conflict', 'rejected')),
  payload jsonb NOT NULL DEFAULT '{}',
  preview_gross_cents bigint NOT NULL DEFAULT 0,
  external_id text,
  error text,
  attempts integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  transferred_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE SET NULL
);
CREATE INDEX sevdesk_commands_due
  ON sevdesk_commands (tenant_id, next_attempt_at) WHERE status = 'pending';

CREATE TABLE external_documents (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  provider text NOT NULL DEFAULT 'sevdesk' CHECK (provider IN ('sevdesk')),
  doc_type text NOT NULL CHECK (doc_type IN ('order_confirmation', 'delivery_note')),
  external_id text NOT NULL,
  number text NOT NULL,
  status text NOT NULL,
  title text NOT NULL,
  doc_date date NOT NULL,
  currency text NOT NULL DEFAULT 'EUR',
  net_cents bigint NOT NULL DEFAULT 0,
  tax_cents bigint NOT NULL DEFAULT 0,
  gross_cents bigint NOT NULL DEFAULT 0,
  items jsonb NOT NULL DEFAULT '[]',
  content_hash bytea NOT NULL,
  pdf_sha256 bytea,
  pdf_content bytea,
  removed_at timestamptz,
  synced_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, provider, doc_type, external_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX external_documents_list
  ON external_documents (tenant_id, doc_type, doc_date DESC, id DESC);

CREATE TABLE billing_cutovers (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  from_master text NOT NULL CHECK (from_master IN ('manduo', 'sevdesk')),
  to_master text NOT NULL CHECK (to_master IN ('manduo', 'sevdesk')),
  cutover_date date NOT NULL,
  number_prefix text NOT NULL DEFAULT 'RE',
  executed_by uuid NOT NULL REFERENCES users (id),
  executed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  CHECK (from_master <> to_master)
);

ALTER TABLE tenants
  ADD COLUMN invoice_prefix text NOT NULL DEFAULT 'RE'
    CHECK (invoice_prefix ~ '^[A-Z0-9]{1,8}$');
GRANT UPDATE (invoice_prefix) ON tenants TO manduo_app;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['sevdesk_commands', 'external_documents', 'billing_cutovers'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
  END LOOP;
END $$;
-- +goose StatementEnd

CREATE POLICY tenant ON sevdesk_commands
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY worker ON sevdesk_commands FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY worker ON online_payments FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY worker ON payment_providers FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY worker_invoices_lookup ON invoices FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY tenant ON billing_cutovers
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY tenant ON external_documents
  USING (
    tenant_id = app_tenant_id()
    AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND status <> 'draft' AND removed_at IS NULL))
  );

GRANT SELECT, INSERT, UPDATE ON sevdesk_commands, external_documents TO manduo_app;
GRANT SELECT, INSERT ON billing_cutovers TO manduo_app;

-- +goose Down
DROP POLICY IF EXISTS worker_invoices_lookup ON invoices;
DROP POLICY IF EXISTS worker ON payment_providers;
DROP POLICY IF EXISTS worker ON online_payments;
DROP TABLE billing_cutovers, external_documents, sevdesk_commands;
REVOKE UPDATE (invoice_prefix) ON tenants FROM manduo_app;
ALTER TABLE tenants DROP COLUMN invoice_prefix;
