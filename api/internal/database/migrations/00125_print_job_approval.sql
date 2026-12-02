-- +goose Up
-- Freigabe von Druckaufträgen über der Betragsgrenze des Kunden (Freigaberegel wie bei Angeboten).
ALTER TABLE print_jobs DROP CONSTRAINT print_jobs_status_check;
ALTER TABLE print_jobs ADD CONSTRAINT print_jobs_status_check
  CHECK (status IN ('approval', 'queued', 'printing', 'printed', 'posted', 'cancelled', 'failed'));
ALTER TABLE print_jobs
  ADD COLUMN decided_by uuid REFERENCES users (id),
  ADD COLUMN decided_at timestamptz;

-- +goose Down
ALTER TABLE print_jobs DROP COLUMN decided_by, DROP COLUMN decided_at;
UPDATE print_jobs SET status = 'cancelled' WHERE status = 'approval';
ALTER TABLE print_jobs DROP CONSTRAINT print_jobs_status_check;
ALTER TABLE print_jobs ADD CONSTRAINT print_jobs_status_check
  CHECK (status IN ('queued', 'printing', 'printed', 'posted', 'cancelled', 'failed'));
