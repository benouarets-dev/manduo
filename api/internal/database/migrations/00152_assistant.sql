-- +goose Up
-- KI-Assistent als Add-on: Abrechnung über SaaS-Rechnungen, Aufträge mit Live-Protokoll.

CREATE TABLE saas_addons (
  code text PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  monthly_price_cents bigint NOT NULL CHECK (monthly_price_cents >= 0),
  -- Nutzungslimit je Kalendermonat in Tokens (Eingabe + Ausgabe).
  monthly_token_limit bigint NOT NULL CHECK (monthly_token_limit > 0),
  sort_order int NOT NULL DEFAULT 0
);
ALTER TABLE saas_addons ENABLE ROW LEVEL SECURITY;
ALTER TABLE saas_addons FORCE ROW LEVEL SECURITY;
CREATE POLICY public_read ON saas_addons FOR SELECT USING (true);
GRANT SELECT ON saas_addons TO manduo_app;

INSERT INTO saas_addons (code, name, description, monthly_price_cents, monthly_token_limit, sort_order)
VALUES ('assistant', 'KI-Assistent',
  'Erledigt Aufgaben selbstständig bis zum Entwurf: liest Daten, legt Rechnungs- und Angebotsentwürfe an und fragt bei Unklarheiten nach. Festsetzen und Versenden bleibt bei dir.',
  1900, 3000000, 10);

-- Rechnungen für Add-ons laufen über dieselbe Tabelle wie Tarife.
ALTER TABLE saas_invoices ADD COLUMN addon_code text REFERENCES saas_addons (code);

CREATE TABLE tenant_addons (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  addon_code text NOT NULL REFERENCES saas_addons (code),
  current_period_start timestamptz NOT NULL,
  current_period_end timestamptz NOT NULL,
  cancel_at_period_end boolean NOT NULL DEFAULT false,
  invoice_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, addon_code)
);
ALTER TABLE tenant_addons ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_addons FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tenant_addons
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
-- Freigeschaltet wird nur über operator_confirm_saas_payment; Mandanten können nur kündigen.
GRANT SELECT ON tenant_addons TO manduo_app;
GRANT UPDATE (cancel_at_period_end, updated_at) ON tenant_addons TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION tenant_addon_active(t uuid, addon text) RETURNS boolean
LANGUAGE sql STABLE SET search_path = pg_catalog, public AS $$
  SELECT EXISTS (SELECT 1 FROM tenant_addons
    WHERE tenant_id = t AND addon_code = addon
      AND (NOT cancel_at_period_end OR now() < current_period_end));
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operator_confirm_saas_payment(p_operator_user_id uuid, p_tenant_id uuid, p_invoice_id uuid)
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
  IF inv.addon_code IS NOT NULL THEN
    INSERT INTO tenant_addons (tenant_id, addon_code, current_period_start, current_period_end, invoice_id)
    VALUES (p_tenant_id, inv.addon_code, inv.period_start, inv.period_end, inv.id)
    ON CONFLICT (tenant_id, addon_code) DO UPDATE
      SET current_period_start = EXCLUDED.current_period_start,
          current_period_end = EXCLUDED.current_period_end,
          cancel_at_period_end = false,
          invoice_id = EXCLUDED.invoice_id,
          updated_at = now();
    RETURN;
  END IF;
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

-- Aufträge an den Assistenten. Sie gehören der Person, die sie gestartet hat, und laufen mit
-- deren aktuellen Rechten über die normale API.
CREATE TABLE assistant_sessions (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL REFERENCES users (id),
  -- Anmeldung der Person, damit der Worker in ihrem Namen handeln kann.
  issuer text NOT NULL,
  subject text NOT NULL,
  organization uuid,
  title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  status text NOT NULL DEFAULT 'queued'
    CHECK (status IN ('queued', 'running', 'waiting_input', 'waiting_approval', 'idle', 'failed', 'cancelled')),
  -- Verlauf für das Sprachmodell (Nachrichten im Chat-Format).
  messages jsonb NOT NULL DEFAULT '[]',
  -- Offene Frage oder Freigabe: {"kind": "...", "toolCallId": "...", ...}
  pending jsonb,
  error text,
  page text NOT NULL DEFAULT '',
  input_tokens bigint NOT NULL DEFAULT 0,
  output_tokens bigint NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX assistant_sessions_user ON assistant_sessions (tenant_id, user_id, updated_at DESC);
CREATE INDEX assistant_sessions_due ON assistant_sessions (next_attempt_at, id) WHERE status IN ('queued', 'running');

CREATE SEQUENCE assistant_event_rev;

-- Sichtbares Protokoll. rev steigt bei jeder Änderung, damit der Live-Strom nur Neues schickt.
CREATE TABLE assistant_events (
  tenant_id uuid NOT NULL,
  session_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  kind text NOT NULL CHECK (kind IN ('user', 'message', 'tool', 'question', 'approval', 'notice')),
  status text NOT NULL DEFAULT 'done'
    CHECK (status IN ('running', 'done', 'failed', 'pending', 'approved', 'rejected', 'answered', 'cancelled')),
  data jsonb NOT NULL DEFAULT '{}',
  rev bigint NOT NULL DEFAULT nextval('assistant_event_rev'),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, session_id) REFERENCES assistant_sessions (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX assistant_events_session ON assistant_events (tenant_id, session_id, rev);

-- Verbrauch je Kalendermonat für das Nutzungslimit.
CREATE TABLE assistant_usage (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  month date NOT NULL,
  input_tokens bigint NOT NULL DEFAULT 0,
  output_tokens bigint NOT NULL DEFAULT 0,
  requests int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, month)
);

ALTER TABLE assistant_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE assistant_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY assistant_sessions_tenant ON assistant_sessions
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
-- Der Worker sucht fällige Aufträge mandantenübergreifend.
CREATE POLICY assistant_sessions_worker_read ON assistant_sessions FOR SELECT
  USING (current_setting('app.assistant_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status IN ('queued', 'running'));
CREATE POLICY assistant_sessions_worker_claim ON assistant_sessions FOR UPDATE
  USING (current_setting('app.assistant_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status IN ('queued', 'running'));

ALTER TABLE assistant_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE assistant_events FORCE ROW LEVEL SECURITY;
CREATE POLICY assistant_events_tenant ON assistant_events
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

ALTER TABLE assistant_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE assistant_usage FORCE ROW LEVEL SECURITY;
CREATE POLICY assistant_usage_tenant ON assistant_usage
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON assistant_sessions TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON assistant_events TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON assistant_usage TO manduo_app;
GRANT USAGE ON SEQUENCE assistant_event_rev TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION assistant_event_changed() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF TG_OP = 'UPDATE' THEN
    NEW.rev := nextval('assistant_event_rev');
  END IF;
  PERFORM pg_notify('manduo_assistant', NEW.tenant_id::text || ':' || NEW.session_id::text);
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER assistant_event_changed BEFORE INSERT OR UPDATE ON assistant_events
  FOR EACH ROW EXECUTE FUNCTION assistant_event_changed();

-- +goose StatementBegin
CREATE FUNCTION assistant_session_changed() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF NEW.status IS DISTINCT FROM OLD.status OR NEW.pending IS DISTINCT FROM OLD.pending THEN
    PERFORM pg_notify('manduo_assistant', NEW.tenant_id::text || ':' || NEW.id::text);
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER assistant_session_changed AFTER UPDATE ON assistant_sessions
  FOR EACH ROW EXECUTE FUNCTION assistant_session_changed();

-- +goose Down
DROP TABLE assistant_usage;
DROP TABLE assistant_events;
DROP FUNCTION assistant_event_changed();
DROP SEQUENCE assistant_event_rev;
DROP TABLE assistant_sessions;
DROP FUNCTION assistant_session_changed();
DROP TABLE tenant_addons;
DROP FUNCTION tenant_addon_active(uuid, text);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION operator_confirm_saas_payment(p_operator_user_id uuid, p_tenant_id uuid, p_invoice_id uuid)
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
DELETE FROM saas_invoices WHERE addon_code IS NOT NULL;
ALTER TABLE saas_invoices DROP COLUMN addon_code;
DROP TABLE saas_addons;
