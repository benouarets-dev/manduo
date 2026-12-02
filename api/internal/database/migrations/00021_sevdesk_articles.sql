-- +goose Up
ALTER TABLE articles ADD COLUMN sevdesk_id text;
ALTER TABLE articles ADD UNIQUE (tenant_id, sevdesk_id);
GRANT DELETE ON articles TO manduo_app;
CREATE POLICY articles_sync_reset ON articles AS RESTRICTIVE FOR DELETE USING (
  sevdesk_id IS NOT NULL AND EXISTS (
    SELECT 1 FROM integrations WHERE tenant_id = articles.tenant_id
      AND provider = 'sevdesk' AND wipe_pending
  )
);

-- +goose Down
DROP POLICY articles_sync_reset ON articles;
REVOKE DELETE ON articles FROM manduo_app;
ALTER TABLE articles DROP COLUMN sevdesk_id;
