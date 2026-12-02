-- +goose Up
-- Nachrichten aus E-Mails haben keinen Manduo-Nutzer; der Absender steht in author.
ALTER TABLE ticket_messages ALTER COLUMN user_id DROP NOT NULL;

-- +goose Down
DELETE FROM ticket_messages WHERE user_id IS NULL;
ALTER TABLE ticket_messages ALTER COLUMN user_id SET NOT NULL;
