-- +goose Up
-- Im Portal ist nur der nächste Zahlungstermin der eigenen Abonnements sichtbar.
-- +goose StatementBegin
CREATE FUNCTION subscription_next_payment(p_subscription_id uuid)
RETURNS TABLE (due_on date)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT CASE WHEN r.active AND s.status = 'active' THEN r.next_run_date + r.due_days END
  FROM recurring_invoices r
  JOIN customer_stalwart_subscriptions s
    ON s.tenant_id = r.tenant_id AND s.customer_id = r.customer_id AND s.id = r.subscription_id
  WHERE r.tenant_id = app_tenant_id() AND r.subscription_id = p_subscription_id
    AND (app_customer_id() IS NULL OR r.customer_id = app_customer_id())
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION subscription_next_payment(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION subscription_next_payment(uuid) TO manduo_app;

-- +goose Down
DROP FUNCTION subscription_next_payment(uuid);
