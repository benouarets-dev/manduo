-- +goose Up
-- Nur der Webserver nutzt diese verschlüsselten Sitzungsdaten.
CREATE TABLE web_auth (
  key_hash text PRIMARY KEY,
  kind text NOT NULL,
  origin text NOT NULL,
  binding_hash text NOT NULL,
  payload text NOT NULL,
  expires_at timestamptz NOT NULL
);
CREATE INDEX web_auth_expiry ON web_auth (expires_at);
GRANT SELECT, INSERT, UPDATE, DELETE ON web_auth TO manduo_app;

-- +goose Down
DROP TABLE web_auth;
