-- +goose Up
-- Kennung des Inhalts: Freigabe und Annahme gelten nur für genau diesen Stand.
-- +goose StatementBegin
CREATE FUNCTION quote_revision(content_hash bytea, items jsonb) RETURNS text LANGUAGE sql IMMUTABLE
  RETURN encode(sha256(content_hash || convert_to(items::text, 'UTF8')), 'hex');
-- +goose StatementEnd

CREATE TABLE external_approvals (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  revision text NOT NULL,
  amount_cents bigint NOT NULL,
  basis text NOT NULL,
  requested_by uuid NOT NULL,
  decided_by uuid,
  decision text CHECK (decision IN ('approved', 'rejected')),
  comment text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, invoice_id, revision, id),
  FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES invoices (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, requested_by) REFERENCES contacts (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, decided_by) REFERENCES contacts (tenant_id, customer_id, id),
  CHECK ((decision IS NULL) = (decided_by IS NULL) AND (decision IS NULL) = (decided_at IS NULL))
);
CREATE UNIQUE INDEX external_approvals_live ON external_approvals (tenant_id, invoice_id, revision) WHERE decision IS DISTINCT FROM 'rejected';

-- Annahme oder Ablehnung durch den Kunden und ihr Weg nach sevDesk.
CREATE TABLE external_decisions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  revision text NOT NULL,
  accepted boolean NOT NULL,
  net_cents bigint NOT NULL,
  gross_cents bigint NOT NULL,
  approval_id uuid,
  decided_by uuid NOT NULL,
  decided_at timestamptz NOT NULL DEFAULT now(),
  attempts integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  -- transferred: in sevDesk übernommen, rejected: dort nicht mehr möglich.
  transfer text NOT NULL DEFAULT 'pending' CHECK (transfer IN ('pending', 'transferred', 'rejected')),
  error text,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES invoices (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, invoice_id, revision, approval_id) REFERENCES external_approvals (tenant_id, invoice_id, revision, id),
  FOREIGN KEY (tenant_id, customer_id, decided_by) REFERENCES contacts (tenant_id, customer_id, id)
);
CREATE UNIQUE INDEX external_decisions_live ON external_decisions (tenant_id, invoice_id, revision) WHERE transfer <> 'rejected';

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['external_approvals', 'external_decisions'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))', t);
  END LOOP;
END $$;
-- +goose StatementEnd
CREATE POLICY frozen ON external_approvals AS RESTRICTIVE FOR UPDATE USING (decision IS NULL) WITH CHECK (decision IS NOT NULL);
-- Nur der Abgleich ändert den Stand der Übertragung, nie der Kunde.
CREATE POLICY transfer_only ON external_decisions AS RESTRICTIVE FOR UPDATE USING (app_customer_id() IS NULL AND transfer = 'pending') WITH CHECK (true);
CREATE POLICY worker ON external_decisions FOR SELECT USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

GRANT SELECT, INSERT ON external_approvals, external_decisions TO manduo_app;
GRANT UPDATE (decision, decided_by, decided_at, comment) ON external_approvals TO manduo_app;
GRANT UPDATE (attempts, next_attempt_at, transfer, error) ON external_decisions TO manduo_app;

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
DROP TABLE external_decisions, external_approvals;
DROP FUNCTION quote_revision(bytea, jsonb);
