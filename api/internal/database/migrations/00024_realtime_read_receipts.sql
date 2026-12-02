-- +goose Up
CREATE TABLE conversation_reads (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  scope_type text NOT NULL CHECK (scope_type IN ('ticket', 'project')),
  scope_id uuid NOT NULL,
  user_id uuid NOT NULL REFERENCES users (id),
  side text NOT NULL CHECK (side IN ('staff', 'customer')),
  last_read_message_id uuid,
  read_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, scope_type, scope_id, user_id)
);

CREATE INDEX conversation_reads_scope ON conversation_reads (tenant_id, scope_type, scope_id);

ALTER TABLE conversation_reads ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_reads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON conversation_reads
  USING (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE ON conversation_reads TO manduo_app;

-- +goose Down
DROP TABLE conversation_reads;
