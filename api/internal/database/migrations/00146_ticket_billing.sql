-- +goose Up
ALTER TABLE tickets DROP CONSTRAINT tickets_type_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_type_check
  CHECK (type IN ('support', 'bug', 'message', 'billing'));

CREATE INDEX ticket_messages_first_staff_reply_idx
  ON ticket_messages (tenant_id, ticket_id)
  WHERE side = 'staff' AND NOT internal;

-- +goose Down
DROP INDEX ticket_messages_first_staff_reply_idx;
ALTER TABLE tickets DROP CONSTRAINT tickets_type_check;
UPDATE tickets SET type = 'message' WHERE type = 'billing';
ALTER TABLE tickets ADD CONSTRAINT tickets_type_check
  CHECK (type IN ('support', 'bug', 'message'));
