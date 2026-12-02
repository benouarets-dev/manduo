-- +goose Up
-- M11: SaaS-Betrieb (Registrierung, Testphase, Tarife & Limits, Mandanten-Abrechnung, Betreiberkonsole & protokollierter Supportzugriff).

ALTER TABLE users
  ADD COLUMN is_operator boolean NOT NULL DEFAULT false;

-- Öffentlicher Tarifkatalog (von der Plattform gepflegt).
CREATE TABLE saas_plans (
  code text PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL,
  monthly_price_cents bigint NOT NULL CHECK (monthly_price_cents >= 0),
  yearly_price_cents bigint NOT NULL CHECK (yearly_price_cents >= 0),
  max_customers integer NOT NULL, -- -1 = unbegrenzt
  max_members integer NOT NULL,   -- -1 = unbegrenzt
  max_invoices_per_year integer NOT NULL, -- -1 = unbegrenzt
  max_storage_mb integer NOT NULL,
  custom_domains_allowed boolean NOT NULL DEFAULT false,
  integrations_allowed boolean NOT NULL DEFAULT false,
  sso_allowed boolean NOT NULL DEFAULT false,
  sort_order integer NOT NULL DEFAULT 0
);

INSERT INTO saas_plans (
  code, name, description, monthly_price_cents, yearly_price_cents,
  max_customers, max_members, max_invoices_per_year, max_storage_mb,
  custom_domains_allowed, integrations_allowed, sso_allowed, sort_order
) VALUES
  (
    'starter', 'Starter',
    'Für Selbstständige und kleine Teams mit Kundenportal, Angeboten, Projekten und GoBD-konformer Abrechnung.',
    2900, 29000, 25, 3, 120, 2048, false, false, false, 1
  ),
  (
    'pro', 'Pro',
    'Für wachsende Unternehmen mit eigener Portal-Domain, sevDesk-/Zahlungs-/DocuSeal-Integrationen, Mahnwesen und DATEV.',
    7900, 79000, 250, 15, -1, 25600, true, true, false, 2
  ),
  (
    'enterprise', 'Enterprise',
    'Für Organisationen mit unbegrenzten Kunden und Nutzern, SSO/SCIM, individuellen Rollen und erweitertem Audit-Export.',
    19900, 199000, -1, -1, -1, 256000, true, true, true, 3
  );

ALTER TABLE saas_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE saas_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY public_read ON saas_plans FOR SELECT USING (true);
GRANT SELECT ON saas_plans TO manduo_app;

-- Mandanten-Abonnement (Testphase, Tarif, Abrechnungszyklus, Kündigung).
CREATE TABLE tenant_subscriptions (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  plan_code text NOT NULL REFERENCES saas_plans (code) DEFAULT 'pro',
  billing_cycle text NOT NULL DEFAULT 'monthly' CHECK (billing_cycle IN ('monthly', 'yearly')),
  status text NOT NULL DEFAULT 'trialing' CHECK (status IN ('trialing', 'active', 'past_due', 'cancelled')),
  trial_ends_at timestamptz,
  current_period_start timestamptz NOT NULL DEFAULT now(),
  current_period_end timestamptz NOT NULL DEFAULT now() + interval '14 days',
  cancel_at_period_end boolean NOT NULL DEFAULT false,
  cancelled_at timestamptz,
  cancellation_reason text NOT NULL DEFAULT '',
  billing_email text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- Bestehende Mandanten erhalten ein aktives Pro-Abonnement.
INSERT INTO tenant_subscriptions (tenant_id, plan_code, billing_cycle, status, current_period_start, current_period_end)
SELECT id, 'pro', 'monthly', 'active', created_at, created_at + interval '30 days'
FROM tenants
ON CONFLICT (tenant_id) DO NOTHING;

ALTER TABLE tenant_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tenant_subscriptions
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON tenant_subscriptions TO manduo_app;

-- SaaS-Rechnungen des Betreibers an den Mandanten (getrennt von Endkunden-Rechnungen, PLAN §11).
CREATE TABLE saas_invoices (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  number text NOT NULL,
  plan_code text NOT NULL REFERENCES saas_plans (code),
  billing_cycle text NOT NULL CHECK (billing_cycle IN ('monthly', 'yearly')),
  period_start date NOT NULL,
  period_end date NOT NULL,
  net_cents bigint NOT NULL CHECK (net_cents >= 0),
  tax_cents bigint NOT NULL CHECK (tax_cents >= 0),
  gross_cents bigint NOT NULL CHECK (gross_cents >= 0),
  status text NOT NULL DEFAULT 'paid' CHECK (status IN ('open', 'paid', 'void')),
  issued_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, number)
);

ALTER TABLE saas_invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE saas_invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON saas_invoices
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON saas_invoices TO manduo_app;

-- Zeitlich begrenzter, vom Mandanten freigegebener Supportzugriff des Betreibers (PLAN §6).
CREATE TABLE support_access_grants (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  granted_by_user_id uuid NOT NULL REFERENCES users (id),
  scope text NOT NULL DEFAULT 'diagnostic' CHECK (scope IN ('readonly', 'diagnostic')),
  reason text NOT NULL CHECK (btrim(reason) <> ''),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  revoked_by_user_id uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX support_access_grants_active ON support_access_grants (tenant_id, expires_at DESC) WHERE revoked_at IS NULL;

ALTER TABLE support_access_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_access_grants FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON support_access_grants
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON support_access_grants TO manduo_app;

-- Nur anfügbares Protokoll aller tatsächlichen Betreiberzugriffe auf Basis einer Freigabe.
CREATE TABLE support_access_logs (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  grant_id uuid NOT NULL,
  operator_user_id uuid NOT NULL REFERENCES users (id),
  operator_email text NOT NULL DEFAULT '',
  action text NOT NULL,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, grant_id) REFERENCES support_access_grants (tenant_id, id)
);

ALTER TABLE support_access_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_access_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON support_access_logs
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON support_access_logs TO manduo_app;

-- Self-Service-Registrierung eines neuen Mandanten ohne manuelle Betreiberhilfe.
-- +goose StatementBegin
CREATE FUNCTION signup_tenant(
  p_issuer text,
  p_subject text,
  p_email text,
  p_display_name text,
  p_slug text,
  p_tenant_name text,
  p_plan text
) RETURNS TABLE (tenant_id uuid, user_id uuid, slug text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_user_id uuid;
  v_tenant_id uuid;
  v_slug text := lower(btrim(p_slug));
  v_name text := btrim(p_tenant_name);
  v_plan text := COALESCE(NULLIF(btrim(p_plan), ''), 'pro');
  v_email text := btrim(COALESCE(p_email, ''));
  v_display text := COALESCE(NULLIF(btrim(p_display_name), ''), NULLIF(v_email, ''), 'Inhaber');
BEGIN
  IF v_slug !~ '^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$'
     OR v_slug IN ('api', 'id', 'www', 'admin', 'mail', 'status', 'docs', 'cdn', 'app', 'betreiber', 'hilfe', 'rechtliches', 'registrieren') THEN
    RAISE EXCEPTION 'invalid_slug';
  END IF;
  IF v_name = '' THEN
    RAISE EXCEPTION 'invalid_name';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM saas_plans WHERE code = v_plan) THEN
    RAISE EXCEPTION 'invalid_plan';
  END IF;
  IF EXISTS (SELECT 1 FROM tenants WHERE tenants.slug = v_slug) THEN
    RAISE EXCEPTION 'slug_taken';
  END IF;

  SELECT i.user_id INTO v_user_id
  FROM identities i
  WHERE i.issuer = p_issuer AND i.subject = p_subject;

  IF v_user_id IS NULL THEN
    INSERT INTO users (email, display_name)
    VALUES (COALESCE(NULLIF(v_email, ''), p_subject || '@manduo.local'), v_display)
    RETURNING id INTO v_user_id;

    INSERT INTO identities (issuer, subject, user_id)
    VALUES (p_issuer, p_subject, v_user_id);
  END IF;

  INSERT INTO tenants (slug, name)
  VALUES (v_slug, v_name)
  RETURNING id INTO v_tenant_id;

  INSERT INTO memberships (tenant_id, user_id, role)
  VALUES (v_tenant_id, v_user_id, 'owner');

  INSERT INTO tenant_subscriptions (
    tenant_id, plan_code, billing_cycle, status,
    trial_ends_at, current_period_start, current_period_end, billing_email
  )
  VALUES (
    v_tenant_id, v_plan, 'monthly', 'trialing',
    now() + interval '14 days', now(), now() + interval '14 days', v_email
  );

  INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
  VALUES (v_tenant_id, v_user_id, 'tenant.created', 'tenant', v_tenant_id);

  RETURN QUERY SELECT v_tenant_id, v_user_id, v_slug;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION signup_tenant(text, text, text, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION signup_tenant(text, text, text, text, text, text, text) TO manduo_app;

-- Prüft, ob die verifizierte Identität Betreiberrechte besitzt.
-- +goose StatementBegin
CREATE FUNCTION resolve_operator_user(p_issuer text, p_subject text)
RETURNS TABLE (user_id uuid, email text, display_name text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT u.id, u.email, u.display_name
  FROM identities i
  JOIN users u ON u.id = i.user_id
  WHERE i.issuer = p_issuer
    AND i.subject = p_subject
    AND u.is_operator = true
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION resolve_operator_user(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION resolve_operator_user(text, text) TO manduo_app;

-- Betreiber-Übersicht: liefert ausschließlich aggregierte SaaS-Metadaten, nie Kunden-PII.
-- +goose StatementBegin
CREATE FUNCTION operator_list_tenants(p_operator_user_id uuid)
RETURNS TABLE (
  tenant_id uuid,
  slug text,
  name text,
  master text,
  plan_code text,
  billing_cycle text,
  status text,
  trial_ends_at timestamptz,
  cancel_at_period_end boolean,
  customer_count bigint,
  member_count bigint,
  active_grant_id uuid,
  active_grant_scope text,
  active_grant_expires_at timestamptz,
  created_at timestamptz
)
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
  ORDER BY t.created_at DESC;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION operator_list_tenants(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION operator_list_tenants(uuid) TO manduo_app;

-- Protokollierter Supportzugriff des Betreibers: ausschließlich mit aktiver, nicht widerrufener Freigabe.
-- +goose StatementBegin
CREATE FUNCTION operator_inspect_with_grant(
  p_operator_user_id uuid,
  p_grant_id uuid,
  p_note text
) RETURNS TABLE (
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  grant_scope text,
  grant_expires_at timestamptz,
  customers_total bigint,
  invoices_total bigint,
  open_tickets_total bigint,
  documents_total bigint,
  pending_outbox_jobs bigint,
  failed_webhooks bigint,
  audit_events_total bigint
)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_email text;
  v_tenant_id uuid;
  v_scope text;
  v_expires timestamptz;
BEGIN
  SELECT email INTO v_email FROM users WHERE id = p_operator_user_id AND is_operator = true;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'operator_forbidden';
  END IF;

  SELECT g.tenant_id, g.scope, g.expires_at
  INTO v_tenant_id, v_scope, v_expires
  FROM support_access_grants g
  WHERE g.id = p_grant_id
    AND g.revoked_at IS NULL
    AND g.expires_at > now();

  IF NOT FOUND THEN
    RAISE EXCEPTION 'support_access_not_granted';
  END IF;

  INSERT INTO support_access_logs (tenant_id, grant_id, operator_user_id, operator_email, action, note)
  VALUES (v_tenant_id, p_grant_id, p_operator_user_id, COALESCE(v_email, ''), 'diagnostic.inspect', COALESCE(btrim(p_note), ''));

  INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
  VALUES (v_tenant_id, p_operator_user_id, 'support_access.used', 'support_grant', p_grant_id);

  RETURN QUERY
  SELECT
    t.id,
    t.slug,
    t.name,
    v_scope,
    v_expires,
    (SELECT count(*) FROM customers c WHERE c.tenant_id = t.id),
    (SELECT count(*) FROM invoices i WHERE i.tenant_id = t.id AND i.kind = 'invoice' AND i.removed_at IS NULL),
    (SELECT count(*) FROM tickets tk WHERE tk.tenant_id = t.id AND tk.status <> 'closed'),
    (SELECT count(*) FROM documents d WHERE d.tenant_id = t.id AND d.kind = 'document'),
    (SELECT count(*) FROM outbox_jobs oj WHERE oj.tenant_id = t.id AND oj.status IN ('pending', 'failed')),
    (SELECT count(*) FROM webhook_deliveries wd WHERE wd.tenant_id = t.id AND wd.status = 'failed'),
    (SELECT count(*) FROM audit_events ae WHERE ae.tenant_id = t.id)
  FROM tenants t
  WHERE t.id = v_tenant_id;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION operator_inspect_with_grant(uuid, uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION operator_inspect_with_grant(uuid, uuid, text) TO manduo_app;

-- +goose Down
DROP FUNCTION operator_inspect_with_grant(uuid, uuid, text);
DROP FUNCTION operator_list_tenants(uuid);
DROP FUNCTION resolve_operator_user(text, text);
DROP FUNCTION signup_tenant(text, text, text, text, text, text, text);
DROP TABLE support_access_logs;
DROP TABLE support_access_grants;
DROP TABLE saas_invoices;
DROP TABLE tenant_subscriptions;
DROP TABLE saas_plans;
ALTER TABLE users DROP COLUMN is_operator;
