-- +goose Up
-- M13: Enterprise (Individuelle Rollen, SSO/SAML/OIDC- & SCIM-Mandantenkonfiguration, Gruppen-Mapping).

CREATE TABLE custom_roles (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (btrim(name) <> ''),
  description text NOT NULL DEFAULT '',
  base_role text NOT NULL CHECK (base_role IN ('admin', 'accounting', 'sales', 'support', 'readonly')),
  permissions jsonb NOT NULL DEFAULT '[]',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, name)
);

ALTER TABLE custom_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE custom_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON custom_roles
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON custom_roles TO manduo_app;

CREATE TABLE member_custom_roles (
  tenant_id uuid NOT NULL,
  user_id uuid NOT NULL,
  custom_role_id uuid NOT NULL,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id),
  FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, custom_role_id) REFERENCES custom_roles (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE member_custom_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE member_custom_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON member_custom_roles
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON member_custom_roles TO manduo_app;

-- Mandantenspezifische SSO-/SCIM-Konfiguration (für SAML/OIDC über opngw M17/M20).
CREATE TABLE tenant_sso_configs (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  protocol text NOT NULL DEFAULT 'none' CHECK (protocol IN ('none', 'oidc', 'saml')),
  enforced boolean NOT NULL DEFAULT false,
  idp_name text NOT NULL DEFAULT '',
  issuer_url text NOT NULL DEFAULT '',
  metadata_url text NOT NULL DEFAULT '',
  client_id text NOT NULL DEFAULT '',
  client_secret_enc bytea,
  allowed_domains text[] NOT NULL DEFAULT '{}',
  scim_enabled boolean NOT NULL DEFAULT false,
  scim_token_hash bytea,
  scim_token_prefix text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE tenant_sso_configs ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_sso_configs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tenant_sso_configs
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON tenant_sso_configs TO manduo_app;

-- Gruppen-Mapping IdP/SCIM -> Manduo-Basisrolle & optionale individuelle Rolle.
CREATE TABLE sso_group_mappings (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  idp_group text NOT NULL CHECK (btrim(idp_group) <> ''),
  target_role text NOT NULL CHECK (target_role IN ('admin', 'accounting', 'sales', 'support', 'readonly')),
  custom_role_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, idp_group),
  FOREIGN KEY (tenant_id, custom_role_id) REFERENCES custom_roles (tenant_id, id) ON DELETE SET NULL
);

ALTER TABLE sso_group_mappings ENABLE ROW LEVEL SECURITY;
ALTER TABLE sso_group_mappings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON sso_group_mappings
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON sso_group_mappings TO manduo_app;

-- +goose Down
DROP TABLE sso_group_mappings;
DROP TABLE tenant_sso_configs;
DROP TABLE member_custom_roles;
DROP TABLE custom_roles;
