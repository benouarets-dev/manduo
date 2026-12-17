-- +goose Up
-- Ansichten wie in Notion: gespeicherte Tabellen, Boards und Kalender je Objekt und Mandant.

CREATE TABLE object_views (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  object text NOT NULL CHECK (object ~ '^[a-z][a-z0-9_]{0,47}$'),
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 80),
  layout text NOT NULL CHECK (layout IN ('table', 'board', 'calendar')),
  config jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(config) = 'object' AND length(config::text) <= 16000),
  position int NOT NULL DEFAULT 0,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX object_views_object_idx ON object_views (tenant_id, object, position);

ALTER TABLE object_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE object_views FORCE ROW LEVEL SECURITY;
CREATE POLICY object_views_staff ON object_views
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON object_views TO manduo_app;

-- +goose Down
DROP TABLE object_views;
