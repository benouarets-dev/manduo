-- +goose Up
CREATE TABLE signature_requests (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  scope_type text NOT NULL CHECK (scope_type IN ('document', 'project', 'quote')),
  scope_id uuid NOT NULL,
  title text NOT NULL CHECK (btrim(title) <> ''),
  description text NOT NULL DEFAULT '',
  document_hash bytea NOT NULL,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'signed', 'declined')),
  requested_by uuid NOT NULL REFERENCES users (id),
  signed_by uuid REFERENCES users (id),
  signer_name text NOT NULL DEFAULT '',
  signer_email text NOT NULL DEFAULT '',
  signer_ip text NOT NULL DEFAULT '',
  signer_user_agent text NOT NULL DEFAULT '',
  signature_hash bytea,
  signed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id)
);

CREATE INDEX signature_requests_scope ON signature_requests (tenant_id, scope_type, scope_id, created_at DESC);
CREATE INDEX signature_requests_customer ON signature_requests (tenant_id, customer_id, created_at DESC);

ALTER TABLE signature_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE signature_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON signature_requests
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));

GRANT SELECT, INSERT, UPDATE ON signature_requests TO manduo_app;

-- +goose Down
DROP TABLE signature_requests;
