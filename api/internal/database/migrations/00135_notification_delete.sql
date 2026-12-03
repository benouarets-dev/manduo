-- +goose Up
-- Benachrichtigungen lassen sich einzeln oder gesammelt löschen; die Policy "own" begrenzt auf eigene Einträge.
GRANT DELETE ON notifications TO manduo_app;

-- +goose Down
REVOKE DELETE ON notifications FROM manduo_app;
