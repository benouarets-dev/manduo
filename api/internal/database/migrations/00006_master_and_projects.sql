-- +goose Up
-- Führendes System für Stammdaten.
ALTER TABLE tenants ADD COLUMN master text NOT NULL DEFAULT 'manduo' CHECK (master IN ('manduo', 'sevdesk'));
GRANT UPDATE (master) ON tenants TO manduo_app;
ALTER TABLE customers ADD COLUMN source text NOT NULL DEFAULT 'manduo' CHECK (source IN ('manduo', 'sevdesk'));
ALTER TABLE contacts ADD COLUMN source text NOT NULL DEFAULT 'manduo' CHECK (source IN ('manduo', 'sevdesk'));
ALTER TABLE external_contacts ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
UPDATE tenants t SET master = 'sevdesk' FROM integrations i WHERE i.tenant_id = t.id AND i.secret IS NOT NULL;
UPDATE customers c SET source = 'sevdesk' FROM external_contacts e WHERE e.tenant_id = c.tenant_id AND e.customer_id = c.id;
UPDATE contacts k SET source = 'sevdesk' FROM external_contacts e WHERE e.tenant_id = k.tenant_id AND e.contact_id = k.id;
UPDATE contacts k SET source = 'sevdesk' FROM customers c WHERE c.tenant_id = k.tenant_id AND c.id = k.customer_id AND k.customer_kind = 'person' AND c.source = 'sevdesk';

-- Bestätigt beim Einrichten; der erste erfolgreiche Sync löscht die bisherigen Daten.
ALTER TABLE integrations ADD COLUMN wipe_pending boolean NOT NULL DEFAULT false;

-- In Manduo angelegte Firmen und Ansprechpartner auf dem Weg nach sevDesk.
CREATE TABLE outbox (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  contact_id uuid,
  attempts integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  error text,
  done_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id)
);
CREATE INDEX outbox_pending ON outbox (tenant_id, next_attempt_at) WHERE done_at IS NULL;

ALTER TABLE quote_revisions ADD COLUMN billing text NOT NULL DEFAULT 'fixed' CHECK (billing IN ('fixed', 'hourly'));
ALTER TABLE orders ADD UNIQUE (tenant_id, customer_id, id);

CREATE TABLE projects (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  order_id uuid,
  number text NOT NULL,
  title text NOT NULL,
  billing text NOT NULL CHECK (billing IN ('fixed', 'hourly')),
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_id, id),
  UNIQUE (tenant_id, number),
  UNIQUE (tenant_id, order_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, order_id) REFERENCES orders (tenant_id, customer_id, id)
);

CREATE TABLE project_tasks (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  title text NOT NULL,
  status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'doing', 'done')),
  due_date date,
  -- Für den Kunden im Portal sichtbar.
  public boolean NOT NULL DEFAULT false,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, project_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id)
);

CREATE TABLE time_entries (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  task_id uuid,
  user_id uuid NOT NULL REFERENCES users (id),
  started_at timestamptz NOT NULL,
  ended_at timestamptz,
  description text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  deleted_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, project_id, task_id) REFERENCES project_tasks (tenant_id, project_id, id),
  CHECK (ended_at > started_at)
);
-- Je Person läuft höchstens eine Zeit.
CREATE UNIQUE INDEX time_entries_running ON time_entries (tenant_id, user_id) WHERE ended_at IS NULL AND deleted_at IS NULL;
CREATE INDEX time_entries_project ON time_entries (tenant_id, project_id, started_at DESC);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['outbox', 'projects', 'project_tasks', 'time_entries'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))', t);
  END LOOP;
END $$;
-- +goose StatementEnd
CREATE POLICY worker ON outbox FOR SELECT USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY public_only ON project_tasks AS RESTRICTIVE USING (app_customer_id() IS NULL OR public);
-- Zeiten bei Festpreis bleiben beim Auftragnehmer, laufende und gelöschte immer.
CREATE POLICY hourly_only ON time_entries AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (ended_at IS NOT NULL AND deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM projects p WHERE p.tenant_id = time_entries.tenant_id AND p.id = project_id AND p.billing = 'hourly'))
);
-- Mitarbeiter sehen die Namen ihrer Kollegen.
CREATE POLICY colleagues ON memberships FOR SELECT USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY colleagues ON users FOR SELECT USING (
  app_tenant_id() IS NOT NULL AND app_customer_id() IS NULL AND EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = users.id AND m.tenant_id = app_tenant_id())
);

GRANT SELECT, INSERT, UPDATE ON outbox, project_tasks, time_entries TO manduo_app;
GRANT SELECT, INSERT, UPDATE (status, title) ON projects TO manduo_app;

-- Löscht alle Geschäftsdaten eines Mandanten. Nur nach bestätigter Einrichtung; Protokoll, Nummernkreise
-- und Mitarbeiter bleiben. Die Anwendung selbst darf nicht löschen.
-- +goose StatementBegin
CREATE FUNCTION wipe_tenant() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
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
REVOKE ALL ON FUNCTION wipe_tenant() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION wipe_tenant() TO manduo_app;

-- +goose Down
DROP FUNCTION wipe_tenant();
DROP POLICY colleagues ON users;
DROP POLICY colleagues ON memberships;
DROP TABLE time_entries, project_tasks, projects, outbox;
ALTER TABLE orders DROP CONSTRAINT orders_tenant_id_customer_id_id_key;
ALTER TABLE quote_revisions DROP COLUMN billing;
ALTER TABLE integrations DROP COLUMN wipe_pending;
ALTER TABLE external_contacts DROP COLUMN created_at;
ALTER TABLE contacts DROP COLUMN source;
ALTER TABLE customers DROP COLUMN source;
ALTER TABLE tenants DROP COLUMN master;
