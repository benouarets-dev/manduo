-- +goose Up
-- Upgrades werden erst nach Zahlungseingang aktiv: Bis dahin ist der neue Tarif nur vorgemerkt,
-- die SaaS-Rechnung bleibt offen. Der Betreiber bestätigt die Zahlung.
ALTER TABLE tenant_subscriptions
  ADD COLUMN pending_plan_code text REFERENCES saas_plans (code),
  ADD COLUMN pending_billing_cycle text CHECK (pending_billing_cycle IN ('monthly', 'yearly')),
  ADD COLUMN pending_invoice_id uuid;
GRANT UPDATE (status) ON saas_invoices TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION operator_confirm_saas_payment(p_operator_user_id uuid, p_tenant_id uuid, p_invoice_id uuid)
RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  inv saas_invoices%ROWTYPE;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_operator_user_id AND is_operator = true) THEN
    RAISE EXCEPTION 'operator_forbidden';
  END IF;
  SELECT * INTO inv FROM saas_invoices WHERE tenant_id = p_tenant_id AND id = p_invoice_id FOR UPDATE;
  IF NOT FOUND OR inv.status <> 'open' THEN
    RAISE EXCEPTION 'invoice_not_open';
  END IF;
  UPDATE saas_invoices SET status = 'paid' WHERE tenant_id = p_tenant_id AND id = p_invoice_id;
  UPDATE tenant_subscriptions
  SET plan_code = inv.plan_code,
      billing_cycle = inv.billing_cycle,
      status = 'active',
      current_period_start = inv.period_start,
      current_period_end = inv.period_end,
      cancel_at_period_end = false,
      cancelled_at = NULL,
      cancellation_reason = '',
      pending_plan_code = NULL,
      pending_billing_cycle = NULL,
      pending_invoice_id = NULL,
      updated_at = now()
  WHERE tenant_id = p_tenant_id AND pending_invoice_id = p_invoice_id;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION operator_confirm_saas_payment(uuid, uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION operator_confirm_saas_payment(uuid, uuid, uuid) TO manduo_app;

-- +goose Down
DROP FUNCTION operator_confirm_saas_payment(uuid, uuid, uuid);
REVOKE UPDATE (status) ON saas_invoices FROM manduo_app;
ALTER TABLE tenant_subscriptions DROP COLUMN pending_plan_code, DROP COLUMN pending_billing_cycle, DROP COLUMN pending_invoice_id;
