-- +goose Up
CREATE TABLE tenants (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  slug text NOT NULL UNIQUE CHECK (
    slug ~ '^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$'
    AND slug NOT IN ('api', 'id', 'www', 'admin', 'mail', 'status', 'docs', 'cdn', 'app')
  ),
  name text NOT NULL CHECK (btrim(name) <> ''),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  email text NOT NULL,
  display_name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identities (
  issuer text NOT NULL,
  subject text NOT NULL,
  user_id uuid NOT NULL REFERENCES users (id),
  PRIMARY KEY (issuer, subject)
);

CREATE TABLE memberships (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  user_id uuid NOT NULL REFERENCES users (id),
  role text NOT NULL CHECK (role IN ('owner', 'admin', 'accounting', 'sales', 'support', 'readonly')),
  PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE customers (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  kind text NOT NULL CHECK (kind IN ('organization', 'person')),
  display_name text NOT NULL CHECK (btrim(display_name) <> ''),
  email text NOT NULL DEFAULT '',
  phone text NOT NULL DEFAULT '',
  street text NOT NULL DEFAULT '',
  postal_code text NOT NULL DEFAULT '',
  city text NOT NULL DEFAULT '',
  country text NOT NULL DEFAULT 'DE' CHECK (country ~ '^[A-Z]{2}$'),
  vat_id text NOT NULL DEFAULT '',
  leitweg_id text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, id, kind),
  CHECK (kind = 'organization' OR (vat_id = '' AND leitweg_id = ''))
);

-- Fremdschlüssel prüfen ohne RLS, deshalb enthalten sie immer tenant_id.
CREATE TABLE contacts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  customer_kind text NOT NULL,
  first_name text NOT NULL CHECK (btrim(first_name) <> ''),
  last_name text NOT NULL CHECK (btrim(last_name) <> ''),
  email text NOT NULL DEFAULT '',
  phone text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, customer_kind) REFERENCES customers (tenant_id, id, kind)
);
CREATE INDEX contacts_customer ON contacts (tenant_id, customer_id);
-- Ein Privatkunde hat höchstens einen Kontakt: sich selbst.
CREATE UNIQUE INDEX contacts_one_per_person ON contacts (tenant_id, customer_id) WHERE customer_kind = 'person';

CREATE TABLE audit_events (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  actor_user_id uuid NOT NULL REFERENCES users (id),
  action text NOT NULL,
  object_type text NOT NULL,
  object_id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE TABLE idempotency_keys (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  user_id uuid NOT NULL REFERENCES users (id),
  key text NOT NULL,
  request_hash bytea NOT NULL,
  status integer,
  etag text,
  body bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id, key)
);

-- +goose StatementBegin
CREATE FUNCTION app_tenant_id() RETURNS uuid LANGUAGE sql STABLE
  RETURN NULLIF(current_setting('app.tenant_id', true), '')::uuid;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION app_user_id() RETURNS uuid LANGUAGE sql STABLE
  RETURN NULLIF(current_setting('app.user_id', true), '')::uuid;
-- +goose StatementEnd

ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON tenants USING (id = app_tenant_id());

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON users USING (id = app_user_id());

ALTER TABLE identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE identities FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON identities USING (
  issuer = current_setting('app.issuer', true) AND subject = current_setting('app.subject', true)
);

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON memberships USING (user_id = app_user_id());

ALTER TABLE customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON customers USING (tenant_id = app_tenant_id());

ALTER TABLE contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON contacts USING (tenant_id = app_tenant_id());

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON audit_events USING (tenant_id = app_tenant_id());

ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON idempotency_keys USING (tenant_id = app_tenant_id() AND user_id = app_user_id());

GRANT USAGE ON SCHEMA public TO manduo_app;
GRANT SELECT ON tenants, users, identities, memberships TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON customers, contacts, idempotency_keys TO manduo_app;
GRANT SELECT, INSERT ON audit_events TO manduo_app;

-- +goose Down
DROP TABLE idempotency_keys, audit_events, contacts, customers, memberships, identities, users, tenants;
DROP FUNCTION app_tenant_id(), app_user_id();
