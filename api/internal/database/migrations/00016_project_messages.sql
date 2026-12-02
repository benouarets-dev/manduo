-- +goose Up
CREATE TABLE project_messages (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  user_id uuid NOT NULL REFERENCES users (id),
  side text NOT NULL CHECK (side IN ('staff', 'customer')),
  author text NOT NULL,
  internal boolean NOT NULL DEFAULT false,
  body text NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 10000),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE
);
CREATE INDEX project_messages_thread ON project_messages (tenant_id, project_id, id);
ALTER TABLE project_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY visible ON project_messages USING (
  tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND NOT internal))
) WITH CHECK (
  tenant_id = app_tenant_id() AND user_id = app_user_id()
  AND ((app_customer_id() IS NULL AND side = 'staff') OR
       (customer_id = app_customer_id() AND side = 'customer' AND NOT internal))
);
GRANT SELECT, INSERT ON project_messages TO manduo_app;

-- +goose Down
DROP TABLE project_messages;
