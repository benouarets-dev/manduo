-- +goose Up
CREATE TABLE docuseal_integrations (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  provider text NOT NULL DEFAULT 'docuseal' CHECK (provider IN ('docuseal')),
  base_url text NOT NULL CHECK (btrim(base_url) <> ''),
  api_key_encrypted bytea NOT NULL,
  webhook_secret_encrypted bytea NOT NULL,
  signature_level text NOT NULL DEFAULT 'ses' CHECK (signature_level IN ('ses', 'aes', 'qes')),
  active boolean NOT NULL DEFAULT true,
  last_tested_at timestamptz,
  last_test_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE docuseal_submissions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  document_id uuid NOT NULL,
  document_version integer NOT NULL CHECK (document_version > 0),
  document_sha256 bytea NOT NULL,
  provider text NOT NULL DEFAULT 'manduo' CHECK (provider IN ('manduo', 'docuseal')),
  signature_level text NOT NULL DEFAULT 'ses' CHECK (signature_level IN ('ses', 'aes', 'qes')),
  external_submission_id text NOT NULL CHECK (btrim(external_submission_id) <> ''),
  title text NOT NULL CHECK (btrim(title) <> ''),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'partially_signed', 'completed', 'declined', 'expired')),
  signers jsonb NOT NULL DEFAULT '[]',
  signed_document_version integer CHECK (signed_document_version IS NULL OR signed_document_version > 0),
  audit_log_filename text NOT NULL DEFAULT '',
  audit_log_pdf bytea,
  audit_log_sha256 bytea,
  requested_by uuid REFERENCES users (id),
  completed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, provider, external_submission_id),
  FOREIGN KEY (tenant_id, customer_id, document_id) REFERENCES documents (tenant_id, customer_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, document_id, document_version) REFERENCES document_versions (tenant_id, document_id, version) ON DELETE RESTRICT
);

CREATE INDEX docuseal_submissions_document ON docuseal_submissions (tenant_id, document_id, created_at DESC);
CREATE INDEX docuseal_submissions_customer ON docuseal_submissions (tenant_id, customer_id, created_at DESC);

CREATE TABLE docuseal_webhook_events (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  event_key text NOT NULL CHECK (btrim(event_key) <> ''),
  event_type text NOT NULL,
  external_submission_id text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, event_key)
);

ALTER TABLE docuseal_integrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE docuseal_integrations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON docuseal_integrations
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE docuseal_submissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE docuseal_submissions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON docuseal_submissions
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND provider = 'manduo')));

ALTER TABLE docuseal_webhook_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE docuseal_webhook_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON docuseal_webhook_events
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON docuseal_integrations TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON docuseal_submissions TO manduo_app;
GRANT SELECT, INSERT ON docuseal_webhook_events TO manduo_app;

-- +goose Down
DROP TABLE docuseal_webhook_events, docuseal_submissions, docuseal_integrations;
