-- +goose Up
-- Testbereich: ein Schatten-Mandant je Mandant, getrennt durch dieselbe Row-Level Security.
ALTER TABLE tenants ADD COLUMN sandbox_of uuid UNIQUE REFERENCES tenants (id);
ALTER TABLE tenants ADD CONSTRAINT tenants_sandbox_not_self CHECK (sandbox_of <> id);

-- Legt den Testbereich beim ersten Wechsel an und übernimmt die Rolle aus dem echten Mandanten.
-- +goose StatementBegin
CREATE FUNCTION app_enter_sandbox() RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_parent uuid := app_tenant_id();
  v_user uuid := app_user_id();
  v_role text;
  v_id uuid;
  p tenants%ROWTYPE;
BEGIN
  IF v_parent IS NULL OR v_user IS NULL OR app_customer_id() IS NOT NULL THEN
    RAISE EXCEPTION 'sandbox_forbidden' USING ERRCODE = '42501';
  END IF;
  SELECT role INTO v_role FROM memberships WHERE tenant_id = v_parent AND user_id = v_user;
  SELECT * INTO p FROM tenants WHERE id = v_parent;
  IF v_role IS NULL OR p.sandbox_of IS NOT NULL THEN
    RAISE EXCEPTION 'sandbox_forbidden' USING ERRCODE = '42501';
  END IF;

  SELECT id INTO v_id FROM tenants WHERE sandbox_of = v_parent;
  IF v_id IS NULL THEN
    INSERT INTO tenants (
      slug, name, sandbox_of, invoice_prefix, billing_profile,
      brand_accent, brand_secondary, brand_logo_url, brand_logo_data, brand_logo_mime,
      brand_website, brand_bank_name, brand_bic, brand_legal_form, brand_owner_label,
      brand_owner_name, brand_commercial_register, brand_register_court, brand_sender_line,
      brand_show_fold_marks
    ) VALUES (
      left(p.slug, 58) || '-test', p.name || ' (Test)', v_parent, p.invoice_prefix, p.billing_profile,
      p.brand_accent, p.brand_secondary, p.brand_logo_url, p.brand_logo_data, p.brand_logo_mime,
      p.brand_website, p.brand_bank_name, p.brand_bic, p.brand_legal_form, p.brand_owner_label,
      p.brand_owner_name, p.brand_commercial_register, p.brand_register_court, p.brand_sender_line,
      p.brand_show_fold_marks
    )
    ON CONFLICT (sandbox_of) DO NOTHING
    RETURNING id INTO v_id;
    IF v_id IS NULL THEN
      SELECT id INTO v_id FROM tenants WHERE sandbox_of = v_parent;
    ELSE
      INSERT INTO memberships (tenant_id, user_id, role)
      SELECT v_id, user_id, role FROM memberships WHERE tenant_id = v_parent
      ON CONFLICT DO NOTHING;
    END IF;
  END IF;

  INSERT INTO memberships (tenant_id, user_id, role) VALUES (v_id, v_user, v_role)
  ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role
  WHERE memberships.role <> EXCLUDED.role;
  RETURN v_id;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app_enter_sandbox() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_enter_sandbox() TO manduo_app;

-- Nur beim Leeren eines Testbereichs dürfen dessen Audit-Einträge weg.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_events_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' AND current_setting('app.sandbox_reset', true) = OLD.tenant_id::text
     AND EXISTS (SELECT 1 FROM tenants WHERE id = OLD.tenant_id AND sandbox_of IS NOT NULL) THEN
    RETURN OLD;
  END IF;
  RAISE EXCEPTION 'audit_events is append-only';
END $$;
-- +goose StatementEnd

-- Löscht alle Daten des aktuellen Testbereichs außer Mitgliedschaften. Die Reihenfolge
-- ergibt sich aus den Fremdschlüsseln: blockierte Tabellen kommen in die nächste Runde.
-- +goose StatementBegin
CREATE FUNCTION app_reset_sandbox() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_tenant uuid := app_tenant_id();
  v_tables text[];
  v_left text[];
  v_table text;
  v_count bigint;
  v_deleted bigint := 0;
BEGIN
  IF v_tenant IS NULL OR app_customer_id() IS NOT NULL
     OR NOT EXISTS (SELECT 1 FROM tenants WHERE id = v_tenant AND sandbox_of IS NOT NULL)
     OR NOT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = v_tenant AND user_id = app_user_id() AND role IN ('owner', 'admin')) THEN
    RAISE EXCEPTION 'sandbox_forbidden' USING ERRCODE = '42501';
  END IF;
  PERFORM set_config('app.sandbox_reset', v_tenant::text, true);

  SELECT array_agg(c.relname::text ORDER BY c.relname) INTO v_tables
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
    AND c.relname <> 'memberships';

  LOOP
    v_left := '{}';
    FOREACH v_table IN ARRAY v_tables LOOP
      BEGIN
        EXECUTE format('DELETE FROM public.%I WHERE tenant_id = $1', v_table) USING v_tenant;
        GET DIAGNOSTICS v_count = ROW_COUNT;
        v_deleted := v_deleted + v_count;
      EXCEPTION WHEN foreign_key_violation THEN
        v_left := v_left || v_table;
      END;
    END LOOP;
    EXIT WHEN cardinality(v_left) = 0;
    IF cardinality(v_left) = cardinality(v_tables) THEN
      RAISE EXCEPTION 'sandbox reset blocked by %', v_left;
    END IF;
    v_tables := v_left;
  END LOOP;

  PERFORM set_config('app.sandbox_reset', '', true);
  RETURN v_deleted;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app_reset_sandbox() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_reset_sandbox() TO manduo_app;

-- Testbereiche tauchen in der Betreiberübersicht nicht als eigene Mandanten auf.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operator_list_tenants(p_operator_user_id uuid)
RETURNS TABLE(tenant_id uuid, slug text, name text, master text, plan_code text, billing_cycle text, status text, trial_ends_at timestamp with time zone, cancel_at_period_end boolean, customer_count bigint, member_count bigint, active_grant_id uuid, active_grant_scope text, active_grant_expires_at timestamp with time zone, created_at timestamp with time zone)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_operator_user_id AND is_operator = true) THEN
    RAISE EXCEPTION 'operator_forbidden';
  END IF;

  RETURN QUERY
  SELECT
    t.id,
    t.slug,
    t.name,
    t.master,
    COALESCE(s.plan_code, 'pro'),
    COALESCE(s.billing_cycle, 'monthly'),
    COALESCE(s.status, 'active'),
    s.trial_ends_at,
    COALESCE(s.cancel_at_period_end, false),
    (SELECT count(*) FROM customers c WHERE c.tenant_id = t.id AND c.archived_at IS NULL),
    (SELECT count(*) FROM memberships m WHERE m.tenant_id = t.id),
    g.id,
    g.scope,
    g.expires_at,
    t.created_at
  FROM tenants t
  LEFT JOIN tenant_subscriptions s ON s.tenant_id = t.id
  LEFT JOIN LATERAL (
    SELECT sg.id, sg.scope, sg.expires_at
    FROM support_access_grants sg
    WHERE sg.tenant_id = t.id
      AND sg.revoked_at IS NULL
      AND sg.expires_at > now()
    ORDER BY sg.expires_at DESC
    LIMIT 1
  ) g ON true
  WHERE t.sandbox_of IS NULL
  ORDER BY t.created_at DESC;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION app_reset_sandbox();
DROP FUNCTION app_enter_sandbox();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_events_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_events is append-only';
END $$;
-- +goose StatementEnd
ALTER TABLE tenants DROP COLUMN sandbox_of;
