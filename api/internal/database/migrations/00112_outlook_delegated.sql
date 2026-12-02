-- +goose Up
-- Outlook arbeitet mit delegierten Berechtigungen: Ein Microsoft-Konto meldet sich an, Manduo
-- hält dessen Tokens verschlüsselt. Den Gruppenkalender verbindet ein Dienstkonto je Mandant,
-- persönliche Kalender jeder Mitarbeiter selbst. Bisherige Verbindungen ohne Tokens entfallen.
DELETE FROM outlook_calendars;
DELETE FROM outlook_app_registrations;

ALTER TABLE outlook_calendars DROP CONSTRAINT outlook_calendars_app_fkey;
ALTER TABLE outlook_calendars
  -- Graph-Objekt-ID des Postfachs; stabiler als die Adresse.
  ADD COLUMN graph_user_id text NOT NULL DEFAULT '',
  -- Nur persönliche Kalender tragen eigene Tokens; Gruppenkalender nutzen das Dienstkonto.
  ADD COLUMN ms_tenant_id text,
  ADD COLUMN refresh_token_encrypted bytea,
  ADD COLUMN access_token_encrypted bytea,
  ADD COLUMN access_expires_at timestamptz,
  ADD CONSTRAINT outlook_calendars_tokens CHECK ((kind = 'personal') = (refresh_token_encrypted IS NOT NULL));

DROP INDEX outlook_app_registrations_consent_state;
ALTER TABLE outlook_app_registrations
  DROP COLUMN consent_state,
  DROP COLUMN consent_expires_at,
  DROP CONSTRAINT outlook_app_registrations_app_check,
  ADD CONSTRAINT outlook_app_registrations_app_check CHECK (app = 'shared'),
  ALTER COLUMN ms_tenant_id SET NOT NULL,
  ADD COLUMN account_email text NOT NULL,
  ADD COLUMN account_name text NOT NULL DEFAULT '',
  ADD COLUMN refresh_token_encrypted bytea NOT NULL,
  ADD COLUMN access_token_encrypted bytea,
  ADD COLUMN access_expires_at timestamptz;
ALTER TABLE outlook_app_registrations RENAME COLUMN consented_at TO connected_at;
ALTER TABLE outlook_app_registrations RENAME COLUMN consented_by TO connected_by;
-- Gruppenkalender hängen am Dienstkonto und fallen mit ihm weg; persönliche bleiben unberührt.
ALTER TABLE outlook_calendars
  ADD COLUMN shared_app text GENERATED ALWAYS AS (CASE WHEN kind = 'shared' THEN 'shared' END) STORED,
  ADD CONSTRAINT outlook_calendars_shared_fkey
    FOREIGN KEY (tenant_id, shared_app) REFERENCES outlook_app_registrations (tenant_id, app) ON DELETE CASCADE;

-- Begonnene Anmeldungen: Zufallswert und PKCE-Prüfwert, nur kurz gültig.
CREATE TABLE outlook_auth_states (
  state text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  app text NOT NULL CHECK (app IN ('shared', 'personal')),
  code_verifier text NOT NULL,
  redirect_uri text NOT NULL,
  expires_at timestamptz NOT NULL
);
ALTER TABLE outlook_auth_states ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_auth_states FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_auth_states
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON outlook_auth_states TO manduo_app;

-- +goose Down
DROP TABLE outlook_auth_states;
DELETE FROM outlook_calendars;
DELETE FROM outlook_app_registrations;
ALTER TABLE outlook_calendars DROP CONSTRAINT outlook_calendars_shared_fkey, DROP COLUMN shared_app;
ALTER TABLE outlook_app_registrations RENAME COLUMN connected_at TO consented_at;
ALTER TABLE outlook_app_registrations RENAME COLUMN connected_by TO consented_by;
ALTER TABLE outlook_app_registrations
  DROP COLUMN access_expires_at,
  DROP COLUMN access_token_encrypted,
  DROP COLUMN refresh_token_encrypted,
  DROP COLUMN account_name,
  DROP COLUMN account_email,
  ALTER COLUMN ms_tenant_id DROP NOT NULL,
  DROP CONSTRAINT outlook_app_registrations_app_check,
  ADD CONSTRAINT outlook_app_registrations_app_check CHECK (app IN ('shared', 'personal')),
  ADD COLUMN consent_state text,
  ADD COLUMN consent_expires_at timestamptz;
CREATE UNIQUE INDEX outlook_app_registrations_consent_state ON outlook_app_registrations (consent_state)
  WHERE consent_state IS NOT NULL;
ALTER TABLE outlook_calendars
  DROP CONSTRAINT outlook_calendars_tokens,
  DROP COLUMN access_expires_at,
  DROP COLUMN access_token_encrypted,
  DROP COLUMN refresh_token_encrypted,
  DROP COLUMN ms_tenant_id,
  DROP COLUMN graph_user_id,
  ADD CONSTRAINT outlook_calendars_app_fkey
    FOREIGN KEY (tenant_id, kind) REFERENCES outlook_app_registrations (tenant_id, app) ON DELETE CASCADE;
