-- +goose Up
CREATE TABLE mcp_oauth_grants (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  principal jsonb NOT NULL,
  client_hash text NOT NULL,
  provider text NOT NULL,
  redirect_uri text NOT NULL,
  challenge text NOT NULL,
  resource text NOT NULL,
  scopes text[] NOT NULL,
  version bigint NOT NULL DEFAULT 0,
  code_expires_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz
);
ALTER TABLE mcp_oauth_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_oauth_grants FORCE ROW LEVEL SECURITY;
CREATE POLICY mcp_grant_owner ON mcp_oauth_grants USING (
  tenant_id = app_tenant_id() AND user_id = app_user_id() AND app_customer_id() IS NULL
);
CREATE POLICY mcp_grant_token ON mcp_oauth_grants FOR SELECT USING (
  id::text = current_setting('app.mcp_oauth_grant', true)
);
CREATE POLICY mcp_grant_exchange ON mcp_oauth_grants FOR UPDATE USING (
  id::text = current_setting('app.mcp_oauth_grant', true)
) WITH CHECK (
  id::text = current_setting('app.mcp_oauth_grant', true)
);
CREATE POLICY mcp_grant_cleanup ON mcp_oauth_grants FOR SELECT USING (
  expires_at < now() AND current_setting('app.mcp_oauth_cleanup', true) = 'on'
);
CREATE POLICY mcp_grant_delete ON mcp_oauth_grants FOR DELETE USING (
  expires_at < now() AND current_setting('app.mcp_oauth_cleanup', true) = 'on'
);
CREATE INDEX mcp_oauth_grants_owner ON mcp_oauth_grants (tenant_id, user_id, created_at DESC);
CREATE INDEX mcp_oauth_grants_expiry ON mcp_oauth_grants (expires_at);
GRANT SELECT, INSERT, UPDATE (version, scopes, revoked_at), DELETE ON mcp_oauth_grants TO manduo_app;

-- +goose Down
DROP TABLE mcp_oauth_grants;
