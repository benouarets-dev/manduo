-- +goose Up
-- Liefert verifizierte Mandanten-Mitarbeiter und aktive Portalkontakte für den opngw-Verzeichnissync.
-- Strikt begrenzt auf den aktuellen Mandanten im Worker-/Verwaltungskontext (nie im Portal).
-- +goose StatementBegin
CREATE FUNCTION opngw_tenant_people(t uuid, want_issuer text)
RETURNS TABLE (
  user_id uuid,
  subject text,
  staff_role text,
  customer_id uuid,
  customer_name text,
  contact_role text,
  approver boolean
) LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF t IS DISTINCT FROM app_tenant_id() OR app_customer_id() IS NOT NULL THEN
    RETURN;
  END IF;
  RETURN QUERY
  SELECT
    u.id,
    i.subject,
    m.role,
    c.customer_id,
    cu.display_name,
    c.role,
    coalesce(c.approver, false)
  FROM identities i
  JOIN users u ON u.id = i.user_id
  LEFT JOIN memberships m ON m.tenant_id = t AND m.user_id = u.id
  LEFT JOIN LATERAL (
    SELECT ct.customer_id, ct.role, ct.approver
    FROM contacts ct
    WHERE ct.tenant_id = t AND ct.user_id = u.id AND ct.status = 'active'
    ORDER BY ct.id
    LIMIT 1
  ) c ON true
  LEFT JOIN customers cu ON cu.tenant_id = t AND cu.id = c.customer_id
  WHERE i.issuer = want_issuer
    AND (m.user_id IS NOT NULL OR c.customer_id IS NOT NULL)
  ORDER BY u.id;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION opngw_tenant_people(uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION opngw_tenant_people(uuid, text) TO manduo_app;

-- +goose Down
REVOKE ALL ON FUNCTION opngw_tenant_people(uuid, text) FROM manduo_app;
DROP FUNCTION opngw_tenant_people(uuid, text);
