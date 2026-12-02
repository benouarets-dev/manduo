-- +goose Up
-- Abschlusszeitpunkt für die Löschfrist der Druckdateien und Lesezugriff für den Worker.
ALTER TABLE print_jobs ADD COLUMN finished_at timestamptz;
UPDATE print_jobs SET finished_at = coalesce(posted_at, cancelled_at, created_at)
WHERE status IN ('posted', 'cancelled', 'failed');
CREATE INDEX print_jobs_retention ON print_jobs (finished_at) WHERE content IS NOT NULL;
CREATE POLICY print_jobs_worker ON print_jobs FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

-- +goose Down
DROP POLICY print_jobs_worker ON print_jobs;
DROP INDEX print_jobs_retention;
ALTER TABLE print_jobs DROP COLUMN finished_at;
