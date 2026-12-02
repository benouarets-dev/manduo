-- +goose Up
-- Stundensätze: zentral (ohne Kunde), je Kunde oder je Projekt. NULL erbt von der nächsten Ebene.
CREATE TABLE hourly_rates (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid,
  project_id uuid,
  cents bigint CHECK (cents BETWEEN 0 AND 100000000),
  PRIMARY KEY (tenant_id, id),
  UNIQUE NULLS NOT DISTINCT (tenant_id, customer_id, project_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id),
  CHECK (project_id IS NULL OR customer_id IS NOT NULL)
);

-- Rechnungsentwürfe auf dem Weg nach sevDesk.
CREATE TABLE invoice_drafts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('fixed', 'hourly')),
  -- created: in sevDesk vorhanden, rejected: dort abgelehnt, deleted: dort gelöscht.
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'created', 'rejected', 'deleted')),
  title text NOT NULL,
  minutes bigint NOT NULL,
  rate_cents bigint NOT NULL,
  net_cents bigint NOT NULL,
  statement text NOT NULL,
  service_from date,
  service_until date,
  external_id text,
  created_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  transferred_at timestamptz,
  attempts integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  error text,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, project_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id)
);
CREATE UNIQUE INDEX invoice_drafts_fixed ON invoice_drafts (tenant_id, project_id) WHERE kind = 'fixed' AND status IN ('pending', 'created');
CREATE UNIQUE INDEX invoice_drafts_pending ON invoice_drafts (tenant_id, project_id) WHERE status = 'pending';

-- Abgerechnete Zeiten sind gesperrt.
ALTER TABLE time_entries ADD COLUMN draft_id uuid,
  ADD FOREIGN KEY (tenant_id, project_id, draft_id) REFERENCES invoice_drafts (tenant_id, project_id, id);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['hourly_rates', 'invoice_drafts'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)', t);
  END LOOP;
END $$;
-- +goose StatementEnd
CREATE POLICY worker ON invoice_drafts FOR SELECT USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
GRANT SELECT, INSERT, UPDATE (cents) ON hourly_rates TO manduo_app;
GRANT SELECT, INSERT, UPDATE (status, external_id, transferred_at, attempts, next_attempt_at, error) ON invoice_drafts TO manduo_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wipe_tenant() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  t uuid := app_tenant_id();
BEGIN
  IF t IS NULL OR app_customer_id() IS NOT NULL OR NOT EXISTS (SELECT 1 FROM integrations WHERE tenant_id = t AND wipe_pending) THEN
    RAISE EXCEPTION 'wipe is not confirmed';
  END IF;
  DELETE FROM hourly_rates WHERE tenant_id = t AND customer_id IS NOT NULL;
  DELETE FROM time_entries WHERE tenant_id = t;
  DELETE FROM invoice_drafts WHERE tenant_id = t;
  DELETE FROM project_tasks WHERE tenant_id = t;
  DELETE FROM projects WHERE tenant_id = t;
  DELETE FROM orders WHERE tenant_id = t;
  DELETE FROM approvals WHERE tenant_id = t;
  DELETE FROM approval_rules WHERE tenant_id = t;
  DELETE FROM quote_revisions WHERE tenant_id = t;
  DELETE FROM quotes WHERE tenant_id = t;
  DELETE FROM requests WHERE tenant_id = t;
  DELETE FROM external_decisions WHERE tenant_id = t;
  DELETE FROM external_approvals WHERE tenant_id = t;
  DELETE FROM invoice_documents WHERE tenant_id = t;
  DELETE FROM invoices WHERE tenant_id = t;
  DELETE FROM external_contacts WHERE tenant_id = t;
  DELETE FROM outbox WHERE tenant_id = t;
  DELETE FROM invitations WHERE tenant_id = t;
  DELETE FROM contacts WHERE tenant_id = t;
  DELETE FROM customers WHERE tenant_id = t;
  DELETE FROM idempotency_keys WHERE tenant_id = t;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wipe_tenant() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  t uuid := app_tenant_id();
BEGIN
  IF t IS NULL OR app_customer_id() IS NOT NULL OR NOT EXISTS (SELECT 1 FROM integrations WHERE tenant_id = t AND wipe_pending) THEN
    RAISE EXCEPTION 'wipe is not confirmed';
  END IF;
  DELETE FROM time_entries WHERE tenant_id = t;
  DELETE FROM project_tasks WHERE tenant_id = t;
  DELETE FROM projects WHERE tenant_id = t;
  DELETE FROM orders WHERE tenant_id = t;
  DELETE FROM approvals WHERE tenant_id = t;
  DELETE FROM approval_rules WHERE tenant_id = t;
  DELETE FROM quote_revisions WHERE tenant_id = t;
  DELETE FROM quotes WHERE tenant_id = t;
  DELETE FROM requests WHERE tenant_id = t;
  DELETE FROM external_decisions WHERE tenant_id = t;
  DELETE FROM external_approvals WHERE tenant_id = t;
  DELETE FROM invoice_documents WHERE tenant_id = t;
  DELETE FROM invoices WHERE tenant_id = t;
  DELETE FROM external_contacts WHERE tenant_id = t;
  DELETE FROM outbox WHERE tenant_id = t;
  DELETE FROM invitations WHERE tenant_id = t;
  DELETE FROM contacts WHERE tenant_id = t;
  DELETE FROM customers WHERE tenant_id = t;
  DELETE FROM idempotency_keys WHERE tenant_id = t;
END $$;
-- +goose StatementEnd
ALTER TABLE time_entries DROP COLUMN draft_id;
DROP TABLE invoice_drafts, hourly_rates;
