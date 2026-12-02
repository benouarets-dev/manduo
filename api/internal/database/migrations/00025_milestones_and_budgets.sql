-- +goose Up
ALTER TABLE projects
  ADD COLUMN budget_minutes integer CHECK (budget_minutes IS NULL OR budget_minutes > 0),
  ADD COLUMN budget_cents bigint CHECK (budget_cents IS NULL OR budget_cents > 0);

GRANT UPDATE (budget_minutes, budget_cents) ON projects TO manduo_app;

CREATE TABLE project_milestones (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  title text NOT NULL CHECK (btrim(title) <> ''),
  due_date date,
  completed_at timestamptz,
  amount_cents bigint CHECK (amount_cents IS NULL OR amount_cents >= 0),
  position integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE
);

CREATE INDEX project_milestones_project ON project_milestones (tenant_id, project_id, position, id);

ALTER TABLE project_milestones ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_milestones FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON project_milestones
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON project_milestones TO manduo_app;

-- +goose Down
DROP TABLE project_milestones;
ALTER TABLE projects DROP COLUMN budget_cents, DROP COLUMN budget_minutes;
