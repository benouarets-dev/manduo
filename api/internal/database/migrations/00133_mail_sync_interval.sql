-- +goose Up
-- Eigenes Intervall je Postfach für „Eingang mitlesen“; sync_attempted_at bremst auch bei Fehlern.
ALTER TABLE outlook_mail_senders
  ADD COLUMN sync_interval_minutes integer NOT NULL DEFAULT 5 CHECK (sync_interval_minutes BETWEEN 1 AND 1440),
  ADD COLUMN sync_attempted_at timestamptz;

-- +goose Down
ALTER TABLE outlook_mail_senders DROP COLUMN sync_attempted_at, DROP COLUMN sync_interval_minutes;
