-- +goose Up
-- Allgemeine PostgreSQL-Outbox und Job-Queue mit Mandantentrennung (M1).
CREATE TABLE outbox_jobs (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  kind text NOT NULL CHECK (btrim(kind) <> ''),
  dedupe_key text,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'failed')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  max_attempts integer NOT NULL DEFAULT 5 CHECK (max_attempts BETWEEN 1 AND 20),
  lease_id uuid,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  last_error text,
  completed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX outbox_jobs_due ON outbox_jobs (next_attempt_at, id)
  WHERE status = 'pending';

CREATE UNIQUE INDEX outbox_jobs_dedupe ON outbox_jobs (tenant_id, kind, dedupe_key)
  WHERE dedupe_key IS NOT NULL AND status = 'pending';

ALTER TABLE outbox_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox_jobs FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant ON outbox_jobs
  USING (tenant_id = app_tenant_id());

CREATE POLICY job_worker_read ON outbox_jobs FOR SELECT
  USING (current_setting('app.job_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status = 'pending');

CREATE POLICY job_worker_claim ON outbox_jobs FOR UPDATE
  USING (current_setting('app.job_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status = 'pending');

GRANT SELECT, INSERT, UPDATE ON outbox_jobs TO manduo_app;

-- +goose Down
DROP TABLE outbox_jobs;
