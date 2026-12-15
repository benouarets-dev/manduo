-- +goose Up
ALTER TABLE customer_notes
  ADD COLUMN kind text NOT NULL DEFAULT 'note' CHECK (kind IN ('note', 'call', 'email', 'meeting')),
  ADD COLUMN subject text NOT NULL DEFAULT '' CHECK (length(subject) <= 200),
  ADD COLUMN occurred_at timestamptz,
  ADD COLUMN contact_id uuid,
  ADD COLUMN contact_name text NOT NULL DEFAULT '',
  ADD CONSTRAINT customer_notes_contact_fk FOREIGN KEY (tenant_id, contact_id)
    REFERENCES contacts (tenant_id, id) ON DELETE SET NULL (contact_id),
  ADD CONSTRAINT customer_notes_activity_fields CHECK (
    kind = 'note' OR (occurred_at IS NOT NULL AND btrim(subject) <> '')
  );

GRANT UPDATE (kind, subject, body, occurred_at, contact_id, contact_name) ON customer_notes TO manduo_app;
CREATE INDEX customer_notes_timeline_idx
  ON customer_notes (tenant_id, customer_id, (coalesce(occurred_at, created_at)) DESC, id DESC);

-- +goose Down
DROP INDEX customer_notes_timeline_idx;
REVOKE UPDATE (kind, subject, body, occurred_at, contact_id, contact_name) ON customer_notes FROM manduo_app;
ALTER TABLE customer_notes
  DROP CONSTRAINT customer_notes_activity_fields,
  DROP CONSTRAINT customer_notes_contact_fk,
  DROP COLUMN contact_name,
  DROP COLUMN contact_id,
  DROP COLUMN occurred_at,
  DROP COLUMN subject,
  DROP COLUMN kind;
