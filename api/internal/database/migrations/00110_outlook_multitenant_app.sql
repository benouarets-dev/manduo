-- +goose Up
-- Manduo nutzt eine zentrale, mandantenfähige App in Entra ID. Je Mandant bleibt nur das
-- Microsoft-365-Verzeichnis, dessen Administrator der App zugestimmt hat.
ALTER TABLE outlook_app_registrations
  DROP COLUMN client_id,
  DROP COLUMN client_secret_encrypted,
  DROP CONSTRAINT outlook_app_registrations_ms_tenant_id_check,
  ALTER COLUMN ms_tenant_id DROP NOT NULL,
  ADD CONSTRAINT outlook_app_registrations_ms_tenant_id_check CHECK (ms_tenant_id IS NULL OR btrim(ms_tenant_id) <> ''),
  ADD COLUMN consented_at timestamptz,
  ADD COLUMN consented_by uuid REFERENCES users (id) ON DELETE SET NULL,
  -- Offene Zustimmung: Zufallswert gegen untergeschobene Rückleitungen, nur kurz gültig.
  ADD COLUMN consent_state text,
  ADD COLUMN consent_expires_at timestamptz,
  ADD COLUMN consent_personal boolean NOT NULL DEFAULT false;

-- +goose Down
DELETE FROM outlook_app_registrations;
ALTER TABLE outlook_app_registrations
  DROP COLUMN consent_personal,
  DROP COLUMN consent_expires_at,
  DROP COLUMN consent_state,
  DROP COLUMN consented_by,
  DROP COLUMN consented_at,
  DROP CONSTRAINT outlook_app_registrations_ms_tenant_id_check,
  ALTER COLUMN ms_tenant_id SET NOT NULL,
  ADD CONSTRAINT outlook_app_registrations_ms_tenant_id_check CHECK (btrim(ms_tenant_id) <> ''),
  ADD COLUMN client_id text NOT NULL CHECK (btrim(client_id) <> ''),
  ADD COLUMN client_secret_encrypted bytea NOT NULL;
