-- +goose Up
-- App-Registrierung in Entra ID je Mandant; Zugriff per Client-Credentials (Anwendungsberechtigung).
CREATE TABLE outlook_app_registrations (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  ms_tenant_id text NOT NULL CHECK (btrim(ms_tenant_id) <> ''),
  client_id text NOT NULL CHECK (btrim(client_id) <> ''),
  client_secret_encrypted bytea NOT NULL,
  last_tested_at timestamptz,
  last_test_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- Angebundene Kalender: Gruppenkalender (Shared Mailbox) vom Admin, persönliche je Mitarbeiter.
CREATE TABLE outlook_calendars (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES outlook_app_registrations (tenant_id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('shared', 'personal')),
  mailbox text NOT NULL CHECK (btrim(mailbox) <> ''),
  display_name text NOT NULL CHECK (btrim(display_name) <> ''),
  user_id uuid REFERENCES users (id),
  last_checked_at timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  CHECK ((kind = 'personal') = (user_id IS NOT NULL))
);

CREATE UNIQUE INDEX outlook_calendars_mailbox ON outlook_calendars (tenant_id, lower(mailbox));
CREATE UNIQUE INDEX outlook_calendars_personal ON outlook_calendars (tenant_id, user_id) WHERE kind = 'personal';

ALTER TABLE booking_event_types
  ADD COLUMN outlook_calendar_id uuid,
  ADD COLUMN teams_meeting boolean NOT NULL DEFAULT true,
  ADD CONSTRAINT booking_event_types_outlook_calendar_fk
    FOREIGN KEY (tenant_id, outlook_calendar_id) REFERENCES outlook_calendars (tenant_id, id)
    ON DELETE SET NULL (outlook_calendar_id);

-- Der Kalender wird beim ersten Abgleich übernommen, damit spätere Änderungen der Terminart
-- Absagen und Verschiebungen nicht in einen anderen Kalender lenken.
ALTER TABLE bookings
  ADD COLUMN outlook_calendar_id uuid,
  ADD COLUMN outlook_event_id text NOT NULL DEFAULT '',
  ADD COLUMN teams_join_url text NOT NULL DEFAULT '',
  ADD COLUMN outlook_sync_status text NOT NULL DEFAULT 'none'
    CHECK (outlook_sync_status IN ('none', 'synced', 'failed')),
  ADD COLUMN outlook_sync_error text NOT NULL DEFAULT '',
  ADD CONSTRAINT bookings_outlook_calendar_fk
    FOREIGN KEY (tenant_id, outlook_calendar_id) REFERENCES outlook_calendars (tenant_id, id)
    ON DELETE SET NULL (outlook_calendar_id);

ALTER TABLE outlook_app_registrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_app_registrations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_app_registrations
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE outlook_calendars ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_calendars FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_calendars
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON outlook_app_registrations TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON outlook_calendars TO manduo_app;

-- +goose Down
ALTER TABLE bookings
  DROP CONSTRAINT bookings_outlook_calendar_fk,
  DROP COLUMN outlook_sync_error,
  DROP COLUMN outlook_sync_status,
  DROP COLUMN teams_join_url,
  DROP COLUMN outlook_event_id,
  DROP COLUMN outlook_calendar_id;
ALTER TABLE booking_event_types
  DROP CONSTRAINT booking_event_types_outlook_calendar_fk,
  DROP COLUMN teams_meeting,
  DROP COLUMN outlook_calendar_id;
DROP TABLE outlook_calendars;
DROP TABLE outlook_app_registrations;
