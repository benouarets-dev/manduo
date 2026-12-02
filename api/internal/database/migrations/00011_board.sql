-- +goose Up
ALTER TABLE project_tasks DROP CONSTRAINT project_tasks_status_check;
ALTER TABLE project_tasks
  ADD CONSTRAINT project_tasks_status_check CHECK (status IN ('todo', 'doing', 'review', 'done')),
  ADD COLUMN number integer,
  ADD COLUMN position integer NOT NULL DEFAULT 0,
  ADD COLUMN description text NOT NULL DEFAULT '',
  ADD COLUMN priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('low', 'medium', 'high')),
  ADD COLUMN assignee_id uuid,
  ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD FOREIGN KEY (tenant_id, assignee_id) REFERENCES memberships (tenant_id, user_id);
UPDATE project_tasks t SET number = n.number, position = n.number
FROM (SELECT tenant_id, id, row_number() OVER (PARTITION BY tenant_id, project_id ORDER BY id) AS number FROM project_tasks) n
WHERE n.tenant_id = t.tenant_id AND n.id = t.id;
ALTER TABLE project_tasks ALTER COLUMN number SET NOT NULL, ADD UNIQUE (tenant_id, project_id, number);

-- +goose Down
ALTER TABLE project_tasks DROP COLUMN number, DROP COLUMN position, DROP COLUMN description, DROP COLUMN priority, DROP COLUMN assignee_id, DROP COLUMN version;
UPDATE project_tasks SET status = 'doing' WHERE status = 'review';
ALTER TABLE project_tasks DROP CONSTRAINT project_tasks_status_check;
ALTER TABLE project_tasks ADD CONSTRAINT project_tasks_status_check CHECK (status IN ('todo', 'doing', 'done'));
