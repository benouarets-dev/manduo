-- +goose Up
-- Native Gutschriften (M5) und sichere Mitarbeiter-Benachrichtigungen aus Portal-Transaktionen (M4).
ALTER TABLE invoices DROP CONSTRAINT invoices_type_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation', 'credit_note', 'quote') AND (type = 'quote') = (kind = 'quote'));

-- +goose StatementBegin
CREATE FUNCTION notify_tenant_staff(
  t uuid,
  notif_kind text,
  notif_title text,
  notif_body text,
  notif_href text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF t IS DISTINCT FROM app_tenant_id() THEN
    RETURN;
  END IF;
  INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
    SELECT m.tenant_id, m.user_id, notif_kind, notif_title, notif_body, notif_href
    FROM memberships m
    WHERE m.tenant_id = t
      AND m.role IN ('owner', 'admin', 'sales')
      AND m.user_id IS DISTINCT FROM app_user_id();
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION notify_tenant_staff(uuid, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION notify_tenant_staff(uuid, text, text, text, text) TO manduo_app;

-- +goose Down
REVOKE ALL ON FUNCTION notify_tenant_staff(uuid, text, text, text, text) FROM manduo_app;
DROP FUNCTION notify_tenant_staff(uuid, text, text, text, text);
ALTER TABLE invoices DROP CONSTRAINT invoices_type_check;
ALTER TABLE invoices
  ADD CONSTRAINT invoices_type_check CHECK (type IN ('invoice', 'advance', 'partial', 'final', 'cancellation', 'quote') AND (type = 'quote') = (kind = 'quote'));
