-- +goose Up
-- Gruppen- und persönliche Kalender nutzen je eine eigene Entra-App und damit je eine eigene
-- Zustimmung. Kalender hängen an der Zustimmung ihrer Art und fallen mit ihr weg.
ALTER TABLE outlook_calendars DROP CONSTRAINT outlook_calendars_tenant_id_fkey;
ALTER TABLE outlook_app_registrations
  ADD COLUMN app text NOT NULL DEFAULT 'shared' CHECK (app IN ('shared', 'personal')),
  DROP CONSTRAINT outlook_app_registrations_pkey,
  ADD PRIMARY KEY (tenant_id, app),
  DROP COLUMN consent_personal;
ALTER TABLE outlook_app_registrations ALTER COLUMN app DROP DEFAULT;
-- Die bisherige gemeinsame Zustimmung gilt nur für die Gruppen-App; persönliche Kalender ohne
-- Zustimmung der persönlichen App entfallen.
DELETE FROM outlook_calendars WHERE kind = 'personal';
CREATE UNIQUE INDEX outlook_app_registrations_consent_state ON outlook_app_registrations (consent_state)
  WHERE consent_state IS NOT NULL;
ALTER TABLE outlook_calendars
  ADD CONSTRAINT outlook_calendars_app_fkey
    FOREIGN KEY (tenant_id, kind) REFERENCES outlook_app_registrations (tenant_id, app) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE outlook_calendars DROP CONSTRAINT outlook_calendars_app_fkey;
DROP INDEX outlook_app_registrations_consent_state;
DELETE FROM outlook_calendars WHERE kind = 'personal';
DELETE FROM outlook_app_registrations WHERE app = 'personal';
ALTER TABLE outlook_app_registrations
  DROP CONSTRAINT outlook_app_registrations_pkey,
  DROP COLUMN app,
  ADD PRIMARY KEY (tenant_id),
  ADD COLUMN consent_personal boolean NOT NULL DEFAULT false;
ALTER TABLE outlook_calendars
  ADD CONSTRAINT outlook_calendars_tenant_id_fkey
    FOREIGN KEY (tenant_id) REFERENCES outlook_app_registrations (tenant_id) ON DELETE CASCADE;
