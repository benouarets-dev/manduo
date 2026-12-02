-- +goose Up
-- M2: Beidseitig bestätigte Endkunde↔Mandant-Verknüpfung (ohne Datenzugriff) und Onboarding-Assistent.
CREATE TABLE customer_tenant_links (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  linked_tenant_id uuid NOT NULL REFERENCES tenants (id),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'rejected', 'revoked')),
  requested_at timestamptz NOT NULL DEFAULT now(),
  confirmed_at timestamptz,
  closed_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  CHECK (linked_tenant_id <> tenant_id)
);

-- Höchstens eine offene oder bestätigte Verknüpfung je Endkunde.
CREATE UNIQUE INDEX customer_tenant_links_active
  ON customer_tenant_links (tenant_id, customer_id)
  WHERE status IN ('pending', 'confirmed');

CREATE INDEX customer_tenant_links_incoming
  ON customer_tenant_links (linked_tenant_id, requested_at DESC);

ALTER TABLE customer_tenant_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE customer_tenant_links FORCE ROW LEVEL SECURITY;

-- Beide beteiligten Mandanten sehen nur den Verknüpfungsdatensatz selbst, niemals Fachdaten des anderen Mandanten.
CREATE POLICY provider_manage ON customer_tenant_links
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

CREATE POLICY target_review ON customer_tenant_links FOR SELECT
  USING (linked_tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

CREATE POLICY target_decide ON customer_tenant_links FOR UPDATE
  USING (linked_tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (linked_tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON customer_tenant_links TO manduo_app;

-- Öffentliche Metadaten (ID, Slug, Name) eines Mandanten für Verknüpfungsanfragen, ohne Fachdaten preiszugeben.
-- +goose StatementBegin
CREATE FUNCTION lookup_tenant_public(want_slug text)
RETURNS TABLE (id uuid, slug text, name text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT t.id, t.slug, t.name
  FROM tenants t
  WHERE t.slug = lower(btrim(want_slug))
  LIMIT 1;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION lookup_tenant_public(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION lookup_tenant_public(text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION lookup_tenant_public_by_id(want_id uuid)
RETURNS TABLE (id uuid, slug text, name text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT t.id, t.slug, t.name
  FROM tenants t
  WHERE t.id = want_id
  LIMIT 1;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION lookup_tenant_public_by_id(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION lookup_tenant_public_by_id(uuid) TO manduo_app;

ALTER TABLE tenants ADD COLUMN onboarding_dismissed_at timestamptz;
GRANT UPDATE (onboarding_dismissed_at) ON tenants TO manduo_app;

-- +goose Down
REVOKE UPDATE (onboarding_dismissed_at) ON tenants FROM manduo_app;
ALTER TABLE tenants DROP COLUMN onboarding_dismissed_at;
REVOKE ALL ON FUNCTION lookup_tenant_public_by_id(uuid) FROM manduo_app;
DROP FUNCTION lookup_tenant_public_by_id(uuid);
REVOKE ALL ON FUNCTION lookup_tenant_public(text) FROM manduo_app;
DROP FUNCTION lookup_tenant_public(text);
DROP TABLE customer_tenant_links;
