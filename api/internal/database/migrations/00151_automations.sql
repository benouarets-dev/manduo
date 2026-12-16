-- +goose Up
-- Automatisierungen (Flows) auf Basis von api/pkg/flows.
CREATE TABLE automation_flows (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
  active boolean NOT NULL DEFAULT false,
  definition jsonb NOT NULL,
  trigger_type text NOT NULL CHECK (trigger_type IN ('event', 'webhook', 'schedule', 'manual')),
  trigger_event text,
  -- Nächster Start eines Zeitplans; nur für aktive Zeitpläne gesetzt.
  next_run_at timestamptz,
  -- SHA-256 des Tokens in der Webhook-Adresse.
  hook_token_hash bytea UNIQUE,
  hook_token_prefix text,
  -- Signiert ausgehende HTTP-Schritte und prüft optional eingehende Webhooks.
  secret_encrypted bytea NOT NULL,
  require_signature boolean NOT NULL DEFAULT false,
  version int NOT NULL DEFAULT 1,
  -- Läufe handeln mit den Rechten der Person, die den Flow zuletzt gespeichert hat.
  owner_id uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  CHECK ((trigger_type = 'event') = (trigger_event IS NOT NULL))
);

CREATE INDEX automation_flows_event ON automation_flows (tenant_id, trigger_event) WHERE active;
CREATE INDEX automation_flows_schedule ON automation_flows (next_run_at) WHERE active AND trigger_type = 'schedule';

CREATE TABLE automation_runs (
  tenant_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  flow_id uuid NOT NULL,
  flow_version int NOT NULL,
  -- Laufende Läufe behalten die Definition, mit der sie gestartet sind.
  definition jsonb NOT NULL,
  source text NOT NULL CHECK (source IN ('event', 'webhook', 'schedule', 'manual', 'retry')),
  status text NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'running', 'waiting', 'succeeded', 'failed', 'skipped', 'cancelled')),
  input jsonb NOT NULL,
  state jsonb,
  error text,
  -- Ketten aus Flows, die Ereignisse für andere Flows auslösen, enden nach drei Stufen.
  depth int NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 3),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  lease_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, flow_id) REFERENCES automation_flows (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX automation_runs_due ON automation_runs (next_attempt_at, id)
  WHERE status IN ('pending', 'running', 'waiting');
CREATE INDEX automation_runs_flow ON automation_runs (tenant_id, flow_id, created_at DESC);

ALTER TABLE automation_flows ENABLE ROW LEVEL SECURITY;
ALTER TABLE automation_flows FORCE ROW LEVEL SECURITY;
CREATE POLICY automation_flows_staff ON automation_flows
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
-- Eingehende Webhooks finden ihren Flow über den Token-Hash, bevor ein Mandant feststeht.
CREATE POLICY automation_flows_hook ON automation_flows FOR SELECT
  USING (hook_token_hash = decode(NULLIF(current_setting('app.automation_hook_hash', true), ''), 'hex'));
-- Der Worker liest fällige Zeitpläne mandantenübergreifend.
CREATE POLICY automation_flows_scheduler ON automation_flows FOR SELECT
  USING (current_setting('app.automation_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND active AND trigger_type = 'schedule');

ALTER TABLE automation_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE automation_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY automation_runs_staff ON automation_runs
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY automation_runs_worker_read ON automation_runs FOR SELECT
  USING (current_setting('app.automation_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status IN ('pending', 'running', 'waiting'));
CREATE POLICY automation_runs_worker_claim ON automation_runs FOR UPDATE
  USING (current_setting('app.automation_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status IN ('pending', 'running', 'waiting'));

GRANT SELECT, INSERT, UPDATE, DELETE ON automation_flows TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON automation_runs TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION enqueue_automation_runs(t uuid, event_name text, object_kind text, object_key uuid,
  happened_at timestamptz, actor uuid)
RETURNS void LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  depth int;
  origin text;
  prev_tenant text;
  prev_customer text;
BEGIN
  depth := coalesce(nullif(current_setting('app.automation_depth', true), '')::int, 0);
  IF depth >= 3 THEN
    RETURN;
  END IF;
  origin := coalesce(current_setting('app.automation_flow_id', true), '');
  prev_tenant := coalesce(current_setting('app.tenant_id', true), '');
  prev_customer := coalesce(current_setting('app.customer_id', true), '');
  -- Portal- und öffentliche Transaktionen schreiben nur für den Mandanten des Ereignisses.
  PERFORM set_config('app.tenant_id', t::text, true);
  PERFORM set_config('app.customer_id', '', true);
  INSERT INTO automation_runs (tenant_id, flow_id, flow_version, definition, source, input, depth)
    SELECT t, f.id, f.version, f.definition, 'event', jsonb_build_object(
      'event', event_name,
      'objectType', object_kind,
      'objectId', object_key,
      'actorId', actor,
      'timestamp', to_char(happened_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
    ), depth + 1
    FROM automation_flows f
    WHERE f.tenant_id = t AND f.active AND f.trigger_event = event_name
      AND f.id::text <> origin;
  PERFORM set_config('app.tenant_id', prev_tenant, true);
  PERFORM set_config('app.customer_id', prev_customer, true);
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION enqueue_automation_runs(uuid, text, text, uuid, timestamptz, uuid) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION automation_audit_event() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  PERFORM enqueue_automation_runs(NEW.tenant_id, NEW.action, NEW.object_type, NEW.object_id,
    NEW.created_at, NEW.actor_user_id);
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION automation_audit_event() FROM PUBLIC;

CREATE TRIGGER automation_audit_event AFTER INSERT ON audit_events FOR EACH ROW
  EXECUTE FUNCTION automation_audit_event();

-- +goose StatementBegin
CREATE FUNCTION automation_invoice_paid() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  PERFORM enqueue_automation_runs(NEW.tenant_id, 'invoice.paid', 'invoice', NEW.id, now(), NULL);
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION automation_invoice_paid() FROM PUBLIC;

CREATE TRIGGER automation_invoice_paid AFTER UPDATE OF status ON invoices FOR EACH ROW
  WHEN (OLD.status IS DISTINCT FROM 'paid' AND NEW.status = 'paid'
    AND NEW.kind = 'invoice' AND NEW.type <> 'cancellation' AND NEW.removed_at IS NULL)
  EXECUTE FUNCTION automation_invoice_paid();

-- +goose Down
DROP TRIGGER automation_invoice_paid ON invoices;
DROP FUNCTION automation_invoice_paid();
DROP TRIGGER automation_audit_event ON audit_events;
DROP FUNCTION automation_audit_event();
DROP FUNCTION enqueue_automation_runs(uuid, text, text, uuid, timestamptz, uuid);
DROP TABLE automation_runs;
DROP TABLE automation_flows;
