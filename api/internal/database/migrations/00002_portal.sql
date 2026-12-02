-- +goose Up
ALTER TABLE customers ADD COLUMN archived_at timestamptz;

ALTER TABLE contacts
  ADD COLUMN role text NOT NULL DEFAULT 'employee' CHECK (role IN ('admin', 'employee', 'approver', 'accounting', 'readonly')),
  ADD COLUMN status text NOT NULL DEFAULT 'none' CHECK (status IN ('none', 'invited', 'active', 'disabled')),
  ADD COLUMN user_id uuid REFERENCES users (id),
  ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD CHECK (status <> 'active' OR user_id IS NOT NULL);
UPDATE contacts SET role = 'admin' WHERE customer_kind = 'person';
CREATE UNIQUE INDEX contacts_user ON contacts (tenant_id, customer_id, user_id);
ALTER TABLE contacts ADD UNIQUE (tenant_id, customer_id, id);

-- Das Token selbst wird nie gespeichert.
CREATE TABLE invitations (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  token_hash bytea NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  closed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id)
);
-- Höchstens eine offene Einladung je Kontakt.
CREATE UNIQUE INDEX invitations_open ON invitations (tenant_id, contact_id) WHERE closed_at IS NULL;

-- +goose StatementBegin
CREATE FUNCTION app_customer_id() RETURNS uuid LANGUAGE sql STABLE
  RETURN NULLIF(current_setting('app.customer_id', true), '')::uuid;
-- +goose StatementEnd

-- Ohne app.customer_id handelt ein Mitarbeiter des Mandanten, sonst ein Endkunde.
DROP POLICY tenant ON customers;
CREATE POLICY tenant ON customers USING (
  tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR id = app_customer_id())
);
DROP POLICY tenant ON contacts;
CREATE POLICY tenant ON contacts USING (
  tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id())
);
-- Findet den eigenen Kontakt, bevor der Kontext feststeht.
CREATE POLICY own ON contacts FOR SELECT USING (app_tenant_id() IS NULL AND user_id = app_user_id());

DROP POLICY tenant ON audit_events;
CREATE POLICY tenant ON audit_events USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id());

ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON invitations USING (
  tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id())
);
CREATE POLICY token ON invitations FOR SELECT USING (
  token_hash = decode(NULLIF(current_setting('app.invitation', true), ''), 'hex')
);

CREATE POLICY slug ON tenants FOR SELECT USING (slug = current_setting('app.slug', true));
GRANT SELECT, INSERT, UPDATE ON invitations TO manduo_app;
-- Beim Annehmen einer Einladung entsteht ein Nutzer für die eigene Identität.
GRANT INSERT ON users, identities TO manduo_app;
-- Die Policy "own" auf identities erlaubt nur die eigene Identität, die Zuordnung prüft diese:
CREATE POLICY own_user ON identities AS RESTRICTIVE FOR INSERT WITH CHECK (user_id = app_user_id());

-- +goose Down
DROP POLICY own_user ON identities;
REVOKE INSERT ON users, identities FROM manduo_app;
DROP POLICY slug ON tenants;
DROP TABLE invitations;
DROP POLICY own ON contacts;
DROP POLICY tenant ON audit_events;
CREATE POLICY tenant ON audit_events USING (tenant_id = app_tenant_id());
DROP POLICY tenant ON contacts;
CREATE POLICY tenant ON contacts USING (tenant_id = app_tenant_id());
DROP POLICY tenant ON customers;
CREATE POLICY tenant ON customers USING (tenant_id = app_tenant_id());
DROP FUNCTION app_customer_id();
ALTER TABLE contacts DROP CONSTRAINT contacts_tenant_id_customer_id_id_key;
DROP INDEX contacts_user;
ALTER TABLE contacts DROP COLUMN role, DROP COLUMN status, DROP COLUMN user_id, DROP COLUMN version;
ALTER TABLE customers DROP COLUMN archived_at;
