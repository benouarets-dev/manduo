-- +goose Up
-- Gespeicherte Ansichten: Suche und Filter einer Liste unter einem Namen, je Mitarbeiter.
CREATE TABLE saved_views (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  list text NOT NULL CHECK (length(list) BETWEEN 1 AND 40),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
  query text NOT NULL CHECK (length(query) <= 2000),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, user_id, list, name)
);
ALTER TABLE saved_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE saved_views FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON saved_views
  USING (tenant_id = app_tenant_id() AND user_id = app_user_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, DELETE ON saved_views TO manduo_app;

-- +goose Down
DROP TABLE saved_views;
