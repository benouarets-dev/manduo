-- +goose Up
CREATE TABLE project_board_columns (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  project_id uuid NOT NULL,
  status text NOT NULL CHECK (status IN ('todo', 'doing', 'review', 'done')),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 80),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, project_id, status, id),
  FOREIGN KEY (tenant_id, customer_id, project_id)
    REFERENCES projects (tenant_id, customer_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX project_board_columns_name ON project_board_columns (tenant_id, project_id, lower(name));

ALTER TABLE project_tasks ADD COLUMN board_column_id uuid,
  ADD FOREIGN KEY (tenant_id, project_id, status, board_column_id)
    REFERENCES project_board_columns (tenant_id, project_id, status, id) ON DELETE SET NULL (board_column_id);

ALTER TABLE project_board_columns ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_board_columns FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON project_board_columns
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE (name), DELETE ON project_board_columns TO manduo_app;

-- +goose Down
ALTER TABLE project_tasks DROP COLUMN board_column_id;
DROP TABLE project_board_columns;
