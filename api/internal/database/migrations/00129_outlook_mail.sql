-- +goose Up
-- Outlook-Mailversand mit delegierten Berechtigungen, getrennt von den Kalendern: ein Dienstkonto
-- je Mandant für Shared Mailboxes (Mail.Send.Shared) und je Mitarbeiter das eigene Postfach (Mail.Send).
ALTER TABLE outlook_auth_states DROP CONSTRAINT outlook_auth_states_app_check,
  ADD CONSTRAINT outlook_auth_states_app_check CHECK (app IN ('shared', 'personal', 'mail_shared', 'mail_personal'));

CREATE TABLE outlook_mail_accounts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  kind text NOT NULL CHECK (kind IN ('shared', 'personal')),
  user_id uuid REFERENCES users (id),
  account_email text NOT NULL,
  account_name text NOT NULL DEFAULT '',
  graph_user_id text NOT NULL DEFAULT '',
  ms_tenant_id text NOT NULL CHECK (btrim(ms_tenant_id) <> ''),
  refresh_token_encrypted bytea NOT NULL,
  access_token_encrypted bytea,
  access_expires_at timestamptz,
  connected_at timestamptz NOT NULL DEFAULT now(),
  connected_by uuid REFERENCES users (id),
  last_tested_at timestamptz,
  last_test_error text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  CHECK ((kind = 'personal') = (user_id IS NOT NULL))
);
CREATE UNIQUE INDEX outlook_mail_accounts_shared ON outlook_mail_accounts (tenant_id) WHERE kind = 'shared';
CREATE UNIQUE INDEX outlook_mail_accounts_personal ON outlook_mail_accounts (tenant_id, user_id) WHERE kind = 'personal';

-- Absender je Bereich: eine Shared Mailbox, über die das Dienstkonto sendet. Ohne Eintrag gilt „default“.
CREATE TABLE outlook_mail_senders (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  purpose text NOT NULL CHECK (purpose IN ('default', 'accounting', 'sales', 'support', 'documents', 'booking')),
  mailbox text NOT NULL CHECK (btrim(mailbox) <> ''),
  display_name text NOT NULL DEFAULT '',
  graph_user_id text NOT NULL DEFAULT '',
  last_tested_at timestamptz,
  last_test_error text NOT NULL DEFAULT '',
  updated_by uuid REFERENCES users (id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, purpose)
);

ALTER TABLE outlook_mail_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_mail_accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_mail_accounts
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
ALTER TABLE outlook_mail_senders ENABLE ROW LEVEL SECURITY;
ALTER TABLE outlook_mail_senders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON outlook_mail_senders
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON outlook_mail_accounts TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON outlook_mail_senders TO manduo_app;

-- +goose Down
DROP TABLE outlook_mail_senders;
DROP TABLE outlook_mail_accounts;
DELETE FROM outlook_auth_states WHERE app LIKE 'mail_%';
ALTER TABLE outlook_auth_states DROP CONSTRAINT outlook_auth_states_app_check,
  ADD CONSTRAINT outlook_auth_states_app_check CHECK (app IN ('shared', 'personal'));
