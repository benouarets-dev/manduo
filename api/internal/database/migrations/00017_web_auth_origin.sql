-- +goose Up
ALTER TABLE web_auth ENABLE ROW LEVEL SECURITY;
ALTER TABLE web_auth FORCE ROW LEVEL SECURITY;
CREATE POLICY web_auth_origin ON web_auth TO manduo_app
  USING (origin = current_setting('app.web_auth_origin', true));

-- +goose Down
DROP POLICY web_auth_origin ON web_auth;
ALTER TABLE web_auth NO FORCE ROW LEVEL SECURITY;
ALTER TABLE web_auth DISABLE ROW LEVEL SECURITY;
