-- +goose Up
CREATE TABLE project_installment_drafts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('advance', 'partial')),
  title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
  description text NOT NULL CHECK (length(description) BETWEEN 1 AND 5000),
  net_cents bigint NOT NULL CHECK (net_cents BETWEEN 1 AND 99999999999),
  service_date date,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE,
  CHECK ((kind = 'partial') = (service_date IS NOT NULL))
);

CREATE INDEX project_installment_drafts_project ON project_installment_drafts (tenant_id, project_id, id DESC);
ALTER TABLE project_installment_drafts ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_installment_drafts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON project_installment_drafts
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, DELETE ON project_installment_drafts TO manduo_app;

-- +goose Down
DROP TABLE project_installment_drafts;
