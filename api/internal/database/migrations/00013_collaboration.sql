-- +goose Up
ALTER TABLE projects ADD COLUMN archived_at timestamptz;
GRANT UPDATE (archived_at) ON projects TO manduo_app;
-- In sevDesk gelöscht: der Kontakt kommt beim Abgleich nicht wieder.
ALTER TABLE external_contacts ADD COLUMN missing_at timestamptz;
GRANT UPDATE (missing_at) ON external_contacts TO manduo_app;

CREATE TABLE tickets (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid,
  number text NOT NULL,
  type text NOT NULL CHECK (type IN ('support', 'bug', 'message')),
  subject text NOT NULL,
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'waiting', 'closed')),
  priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('low', 'medium', 'high')),
  assignee_id uuid,
  author text NOT NULL,
  version integer NOT NULL DEFAULT 1,
  archived_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, assignee_id) REFERENCES memberships (tenant_id, user_id)
);

CREATE TABLE ticket_messages (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  ticket_id uuid NOT NULL,
  side text NOT NULL CHECK (side IN ('staff', 'customer')),
  author text NOT NULL,
  user_id uuid NOT NULL REFERENCES users (id),
  internal boolean NOT NULL DEFAULT false CHECK (NOT internal OR side = 'staff'),
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, ticket_id) REFERENCES tickets (tenant_id, customer_id, id) ON DELETE CASCADE
);
CREATE INDEX ticket_messages_ticket ON ticket_messages (tenant_id, ticket_id, id);

CREATE TABLE documents (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid,
  ticket_id uuid,
  kind text NOT NULL DEFAULT 'document' CHECK (kind IN ('document', 'brand')),
  name text NOT NULL,
  folder text NOT NULL DEFAULT '',
  visibility text NOT NULL CHECK (visibility IN ('internal', 'customer')),
  -- Aufbewahrung in Jahren ab Ende des Kalenderjahres: 0 keine, 6 Geschäftsbriefe, 8 Belege, 10 Bücher.
  retention integer NOT NULL DEFAULT 0 CHECK (retention IN (0, 6, 8, 10)),
  archived_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, ticket_id) REFERENCES tickets (tenant_id, customer_id, id)
);

CREATE TABLE document_versions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  document_id uuid NOT NULL,
  version integer NOT NULL,
  filename text NOT NULL,
  mime text NOT NULL,
  size bigint NOT NULL,
  sha256 bytea NOT NULL,
  content bytea NOT NULL,
  side text NOT NULL CHECK (side IN ('staff', 'customer')),
  author text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, document_id, version),
  FOREIGN KEY (tenant_id, customer_id, document_id) REFERENCES documents (tenant_id, customer_id, id) ON DELETE CASCADE
);

-- Corporate Design eines Kunden.
CREATE TABLE brand_items (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('logo', 'color', 'font', 'image', 'icon', 'template', 'guideline')),
  variant text NOT NULL DEFAULT '',
  name text NOT NULL,
  -- Farbe: hex, cmyk, pantone. Schrift: weights, source. Logo: background.
  data jsonb NOT NULL DEFAULT '{}',
  document_id uuid,
  side text NOT NULL CHECK (side IN ('staff', 'customer')),
  author text NOT NULL,
  position integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, document_id) REFERENCES documents (tenant_id, customer_id, id),
  CHECK (kind IN ('color', 'font') OR document_id IS NOT NULL)
);
CREATE INDEX brand_items_customer ON brand_items (tenant_id, customer_id, kind, position);

-- +goose StatementBegin
CREATE FUNCTION retained(years integer, since timestamptz) RETURNS boolean LANGUAGE sql STABLE
  RETURN years > 0 AND make_date(extract(year FROM since AT TIME ZONE 'Europe/Berlin')::int + years, 12, 31) >= (now() AT TIME ZONE 'Europe/Berlin')::date;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['tickets', 'ticket_messages', 'documents', 'document_versions', 'brand_items'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))', t);
  END LOOP;
END $$;
-- +goose StatementEnd
CREATE POLICY no_internal ON ticket_messages AS RESTRICTIVE USING (app_customer_id() IS NULL OR NOT internal);
CREATE POLICY no_internal ON documents AS RESTRICTIVE USING (app_customer_id() IS NULL OR (visibility = 'customer' AND archived_at IS NULL));
CREATE POLICY no_internal ON document_versions AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR EXISTS (SELECT 1 FROM documents d WHERE d.tenant_id = document_versions.tenant_id AND d.id = document_id)
);
-- Löschen nur archiviert und außerhalb der Aufbewahrungsfrist; Brand-Kit-Dateien ohne Frist sofort.
CREATE POLICY deletable ON documents AS RESTRICTIVE FOR DELETE USING (
  kind = 'brand' OR (app_customer_id() IS NULL AND archived_at IS NOT NULL AND NOT retained(retention, created_at))
);
CREATE POLICY deletable ON tickets AS RESTRICTIVE FOR DELETE USING (
  app_customer_id() IS NULL AND archived_at IS NOT NULL AND status = 'closed'
);
GRANT SELECT, INSERT, DELETE ON tickets, documents, brand_items TO manduo_app;
GRANT UPDATE (project_id, status, priority, assignee_id, version, archived_at, updated_at) ON tickets TO manduo_app;
GRANT UPDATE (project_id, ticket_id, name, folder, visibility, retention, archived_at) ON documents TO manduo_app;
GRANT UPDATE (position) ON brand_items TO manduo_app;

-- Die Aufbewahrung lässt sich nur verlängern.
-- +goose StatementBegin
CREATE FUNCTION keep_retention() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.retention < OLD.retention THEN RAISE EXCEPTION 'retention cannot be shortened'; END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER keep_retention BEFORE UPDATE ON documents FOR EACH ROW EXECUTE FUNCTION keep_retention();
GRANT SELECT, INSERT ON ticket_messages, document_versions TO manduo_app;

-- Bis wann ein Projekt aufzubewahren ist: abgerechnet 8, mit Angebot oder Auftrag 6 Jahre.
-- +goose StatementBegin
CREATE FUNCTION project_retained_until(p uuid) RETURNS date LANGUAGE sql STABLE
  RETURN (SELECT max(d) FROM (
    SELECT make_date(extract(year FROM created_at AT TIME ZONE 'Europe/Berlin')::int + 8, 12, 31) AS d FROM invoice_drafts WHERE tenant_id = app_tenant_id() AND project_id = p AND status IN ('pending', 'created')
    UNION ALL SELECT make_date(extract(year FROM o.accepted_at AT TIME ZONE 'Europe/Berlin')::int + 6, 12, 31) FROM projects x JOIN orders o ON o.tenant_id = x.tenant_id AND o.id = x.order_id WHERE x.tenant_id = app_tenant_id() AND x.id = p
    UNION ALL SELECT make_date(extract(year FROM i.invoice_date)::int + 6, 12, 31) FROM projects x JOIN invoices i ON i.tenant_id = x.tenant_id AND i.id = x.external_quote_id WHERE x.tenant_id = app_tenant_id() AND x.id = p
    UNION ALL SELECT make_date(extract(year FROM created_at AT TIME ZONE 'Europe/Berlin')::int + retention, 12, 31) FROM documents WHERE tenant_id = app_tenant_id() AND project_id = p AND retention > 0
  ) s);
-- +goose StatementEnd

-- Die Anwendung darf Projekte und Kunden nur hierüber löschen.
-- +goose StatementBegin
CREATE FUNCTION delete_project(p uuid) RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  t uuid := app_tenant_id();
BEGIN
  IF t IS NULL OR app_customer_id() IS NOT NULL THEN RAISE EXCEPTION 'not allowed'; END IF;
  PERFORM 1 FROM projects WHERE tenant_id = t AND id = p AND archived_at IS NOT NULL FOR UPDATE;
  IF NOT FOUND THEN RETURN 'not_archived'; END IF;
  IF project_retained_until(p) >= (now() AT TIME ZONE 'Europe/Berlin')::date THEN RETURN 'retained'; END IF;
  UPDATE tickets SET project_id = NULL WHERE tenant_id = t AND project_id = p;
  UPDATE documents SET project_id = NULL WHERE tenant_id = t AND project_id = p;
  DELETE FROM hourly_rates WHERE tenant_id = t AND project_id = p;
  DELETE FROM time_entries WHERE tenant_id = t AND project_id = p;
  DELETE FROM invoice_drafts WHERE tenant_id = t AND project_id = p;
  DELETE FROM project_tasks WHERE tenant_id = t AND project_id = p;
  DELETE FROM projects WHERE tenant_id = t AND id = p;
  RETURN 'deleted';
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION delete_customer(c uuid) RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  t uuid := app_tenant_id();
BEGIN
  IF t IS NULL OR app_customer_id() IS NOT NULL THEN RAISE EXCEPTION 'not allowed'; END IF;
  PERFORM 1 FROM customers WHERE tenant_id = t AND id = c AND archived_at IS NOT NULL FOR UPDATE;
  IF NOT FOUND THEN RETURN 'not_archived'; END IF;
  IF app_managed() AND EXISTS (SELECT 1 FROM external_contacts WHERE tenant_id = t AND customer_id = c AND contact_id IS NULL AND missing_at IS NULL) THEN RETURN 'managed'; END IF;
  -- Belege bleiben, auch nach Ablauf der Frist: sie gehören zur Buchführung.
  IF EXISTS (SELECT 1 FROM invoices WHERE tenant_id = t AND customer_id = c) OR EXISTS (SELECT 1 FROM quotes WHERE tenant_id = t AND customer_id = c AND status <> 'draft')
     OR EXISTS (SELECT 1 FROM documents WHERE tenant_id = t AND customer_id = c AND retained(retention, created_at)) THEN RETURN 'retained'; END IF;
  IF EXISTS (SELECT 1 FROM projects WHERE tenant_id = t AND customer_id = c) OR EXISTS (SELECT 1 FROM tickets WHERE tenant_id = t AND customer_id = c)
     OR EXISTS (SELECT 1 FROM documents WHERE tenant_id = t AND customer_id = c AND kind = 'document') THEN RETURN 'in_use'; END IF;
  DELETE FROM brand_items WHERE tenant_id = t AND customer_id = c;
  DELETE FROM documents WHERE tenant_id = t AND customer_id = c;
  DELETE FROM hourly_rates WHERE tenant_id = t AND customer_id = c;
  DELETE FROM quote_revisions WHERE tenant_id = t AND customer_id = c;
  DELETE FROM quotes WHERE tenant_id = t AND customer_id = c;
  DELETE FROM requests WHERE tenant_id = t AND customer_id = c;
  DELETE FROM approval_rules WHERE tenant_id = t AND customer_id = c;
  DELETE FROM external_contacts WHERE tenant_id = t AND customer_id = c;
  DELETE FROM outbox WHERE tenant_id = t AND customer_id = c;
  DELETE FROM invitations WHERE tenant_id = t AND customer_id = c;
  DELETE FROM contacts WHERE tenant_id = t AND customer_id = c;
  DELETE FROM customers WHERE tenant_id = t AND id = c;
  RETURN 'deleted';
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION delete_project(uuid), delete_customer(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION delete_project(uuid), delete_customer(uuid) TO manduo_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wipe_tenant() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  t uuid := app_tenant_id();
BEGIN
  IF t IS NULL OR app_customer_id() IS NOT NULL OR NOT EXISTS (SELECT 1 FROM integrations WHERE tenant_id = t AND wipe_pending) THEN
    RAISE EXCEPTION 'wipe is not confirmed';
  END IF;
  IF EXISTS (SELECT 1 FROM documents WHERE tenant_id = t AND retained(retention, created_at)) THEN
    RAISE EXCEPTION 'documents must be retained';
  END IF;
  DELETE FROM brand_items WHERE tenant_id = t;
  DELETE FROM documents WHERE tenant_id = t;
  DELETE FROM tickets WHERE tenant_id = t;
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
DROP FUNCTION delete_customer(uuid), delete_project(uuid), project_retained_until(uuid);
DROP TABLE brand_items, document_versions, documents, ticket_messages, tickets;
DROP FUNCTION keep_retention();
DROP FUNCTION retained(integer, timestamptz);
ALTER TABLE external_contacts DROP COLUMN missing_at;
ALTER TABLE projects DROP COLUMN archived_at;
