-- +goose Up
CREATE TABLE project_invoice_links (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  invoice_id uuid NOT NULL,
  PRIMARY KEY (tenant_id, project_id, invoice_id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES invoices (tenant_id, customer_id, id) ON DELETE CASCADE
);

CREATE INDEX project_invoice_links_invoice ON project_invoice_links (tenant_id, invoice_id);

CREATE TABLE project_extra_work (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
  description text NOT NULL CHECK (length(description) BETWEEN 1 AND 5000),
  net_cents bigint CHECK (net_cents BETWEEN 1 AND 99999999999),
  created_at timestamptz NOT NULL DEFAULT now(),
  drafted_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, project_id) REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE,
  CHECK ((net_cents IS NULL) = (drafted_at IS NULL))
);

CREATE INDEX project_extra_work_project ON project_extra_work (tenant_id, project_id, id DESC);

ALTER TABLE project_invoice_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_invoice_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON project_invoice_links
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE project_extra_work ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_extra_work FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON project_extra_work
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, DELETE ON project_invoice_links TO manduo_app;
GRANT SELECT, INSERT, UPDATE (net_cents, drafted_at) ON project_extra_work TO manduo_app;

-- +goose Down
DROP TABLE project_extra_work, project_invoice_links;
