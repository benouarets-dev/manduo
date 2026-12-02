-- +goose Up
-- Geschäftsbriefe lassen sich ebenfalls per E-Mail, Post oder manuell versenden.
ALTER TABLE document_deliveries DROP CONSTRAINT document_deliveries_document_kind_check,
  ADD CONSTRAINT document_deliveries_document_kind_check CHECK (document_kind IN ('invoice', 'quote', 'letter'));

-- HTML-Signaturen: je Absender-Postfach eines Bereichs und je persönlichem Postfach.
ALTER TABLE outlook_mail_senders
  ADD COLUMN signature_html text NOT NULL DEFAULT '' CHECK (length(signature_html) <= 100000),
  -- Eingang mitlesen: neue E-Mails landen im Protokoll und werden Tickets zugeordnet.
  ADD COLUMN sync_inbox boolean NOT NULL DEFAULT false,
  ADD COLUMN delta_link text NOT NULL DEFAULT '',
  ADD COLUMN synced_at timestamptz,
  ADD COLUMN sync_error text NOT NULL DEFAULT '';
ALTER TABLE outlook_mail_accounts
  ADD COLUMN signature_html text NOT NULL DEFAULT '' CHECK (length(signature_html) <= 100000);
-- Der Worker liest Postfächer mit „Eingang mitlesen“ mandantenübergreifend.
CREATE POLICY worker ON outlook_mail_senders FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

-- Protokoll aller ein- und ausgehenden E-Mails.
CREATE TABLE mail_messages (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  direction text NOT NULL CHECK (direction IN ('outgoing', 'incoming')),
  status text NOT NULL CHECK (status IN ('sent', 'failed', 'received')),
  -- mailbox: das Postfach, über das gesendet bzw. in dem empfangen wurde.
  mailbox text NOT NULL,
  purpose text NOT NULL DEFAULT '',
  user_id uuid REFERENCES users (id),
  from_address text NOT NULL DEFAULT '',
  from_name text NOT NULL DEFAULT '',
  to_addresses text[] NOT NULL DEFAULT '{}',
  cc_addresses text[] NOT NULL DEFAULT '{}',
  bcc_addresses text[] NOT NULL DEFAULT '{}',
  subject text NOT NULL DEFAULT '',
  body_html text NOT NULL DEFAULT '',
  preview text NOT NULL DEFAULT '',
  attachments jsonb NOT NULL DEFAULT '[]',
  graph_message_id text NOT NULL DEFAULT '',
  internet_message_id text NOT NULL DEFAULT '',
  conversation_id text NOT NULL DEFAULT '',
  in_reply_to text NOT NULL DEFAULT '',
  message_references text NOT NULL DEFAULT '',
  error text NOT NULL DEFAULT '',
  ticket_id uuid,
  -- assigned_by: wer die E-Mail einem Ticket zugeordnet hat; leer bei automatischer Zuordnung.
  assigned_by uuid REFERENCES users (id),
  document_kind text NOT NULL DEFAULT '',
  document_id uuid,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, ticket_id) REFERENCES tickets (tenant_id, id) ON DELETE SET NULL (ticket_id)
);
CREATE INDEX mail_messages_recent ON mail_messages (tenant_id, occurred_at DESC);
CREATE INDEX mail_messages_ticket ON mail_messages (tenant_id, ticket_id) WHERE ticket_id IS NOT NULL;
CREATE INDEX mail_messages_internet_id ON mail_messages (tenant_id, internet_message_id) WHERE internet_message_id <> '';
CREATE INDEX mail_messages_conversation ON mail_messages (tenant_id, conversation_id) WHERE conversation_id <> '';
CREATE UNIQUE INDEX mail_messages_incoming ON mail_messages (tenant_id, lower(mailbox), graph_message_id)
  WHERE direction = 'incoming';
ALTER TABLE mail_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON mail_messages
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON mail_messages TO manduo_app;
GRANT UPDATE (ticket_id, assigned_by) ON mail_messages TO manduo_app;

-- Eigenes Profil: Name, E-Mail, Telefon und Position, etwa für Signaturen.
ALTER TABLE users
  ADD COLUMN phone text NOT NULL DEFAULT '' CHECK (length(phone) <= 50),
  ADD COLUMN job_title text NOT NULL DEFAULT '' CHECK (length(job_title) <= 100);
GRANT UPDATE (display_name, email, phone, job_title) ON users TO manduo_app;

-- +goose Down
REVOKE UPDATE (display_name, email, phone, job_title) ON users FROM manduo_app;
ALTER TABLE users DROP COLUMN job_title, DROP COLUMN phone;
DROP TABLE mail_messages;
DROP POLICY worker ON outlook_mail_senders;
ALTER TABLE outlook_mail_accounts DROP COLUMN signature_html;
ALTER TABLE outlook_mail_senders DROP COLUMN sync_error, DROP COLUMN synced_at, DROP COLUMN delta_link,
  DROP COLUMN sync_inbox, DROP COLUMN signature_html;
DELETE FROM document_deliveries WHERE document_kind = 'letter';
ALTER TABLE document_deliveries DROP CONSTRAINT document_deliveries_document_kind_check,
  ADD CONSTRAINT document_deliveries_document_kind_check CHECK (document_kind IN ('invoice', 'quote'));
