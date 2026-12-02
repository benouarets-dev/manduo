-- +goose Up
GRANT DELETE ON quotes, quote_revisions TO manduo_app;

CREATE POLICY never_sent_draft_delete ON quotes AS RESTRICTIVE FOR DELETE
  USING (app_customer_id() IS NULL AND status = 'draft' AND number IS NULL AND revision = 1);

CREATE POLICY never_sent_draft_delete ON quote_revisions AS RESTRICTIVE FOR DELETE
  USING (
    app_customer_id() IS NULL AND sent_at IS NULL AND revision = 1 AND EXISTS (
      SELECT 1 FROM quotes q
      WHERE q.tenant_id = quote_revisions.tenant_id AND q.id = quote_revisions.quote_id
        AND q.status = 'draft' AND q.number IS NULL AND q.revision = 1
    )
  );

-- +goose Down
DROP POLICY never_sent_draft_delete ON quote_revisions;
DROP POLICY never_sent_draft_delete ON quotes;
REVOKE DELETE ON quotes, quote_revisions FROM manduo_app;
