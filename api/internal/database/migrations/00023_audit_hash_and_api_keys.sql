-- +goose Up
ALTER TABLE audit_events
  ADD COLUMN seq bigint,
  ADD COLUMN prev_hash bytea,
  ADD COLUMN event_hash bytea;

-- Bestehende Einträge je Mandant in chronologischer Reihenfolge verketten.
-- +goose StatementBegin
DO $$
DECLARE
  t uuid;
  r record;
  s bigint;
  prev bytea;
  payload text;
  h bytea;
BEGIN
  FOR t IN SELECT DISTINCT tenant_id FROM audit_events LOOP
    s := 0;
    prev := decode('0000000000000000000000000000000000000000000000000000000000000000', 'hex');
    FOR r IN
      SELECT id, actor_user_id, action, object_type, object_id, created_at
      FROM audit_events
      WHERE tenant_id = t
      ORDER BY created_at, id
    LOOP
      s := s + 1;
      payload := s::text || '|' || t::text || '|' || coalesce(r.actor_user_id::text, '') || '|' ||
        r.action || '|' || r.object_type || '|' || r.object_id::text || '|' ||
        to_char(r.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"');
      h := sha256(prev || convert_to(payload, 'UTF8'));
      UPDATE audit_events SET seq = s, prev_hash = prev, event_hash = h WHERE tenant_id = t AND id = r.id;
      prev := h;
    END LOOP;
  END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE audit_events
  ALTER COLUMN seq SET NOT NULL,
  ALTER COLUMN prev_hash SET NOT NULL,
  ALTER COLUMN event_hash SET NOT NULL;

CREATE UNIQUE INDEX audit_events_tenant_seq ON audit_events (tenant_id, seq);

-- +goose StatementBegin
CREATE FUNCTION audit_events_chain() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  last_seq bigint;
  last_hash bytea;
  payload text;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('audit:' || NEW.tenant_id::text));
  SELECT seq, event_hash INTO last_seq, last_hash
  FROM audit_events
  WHERE tenant_id = NEW.tenant_id
  ORDER BY seq DESC
  LIMIT 1;
  IF last_seq IS NULL THEN
    NEW.seq := 1;
    NEW.prev_hash := decode('0000000000000000000000000000000000000000000000000000000000000000', 'hex');
  ELSE
    NEW.seq := last_seq + 1;
    NEW.prev_hash := last_hash;
  END IF;
  IF NEW.created_at IS NULL THEN
    NEW.created_at := now();
  END IF;
  payload := NEW.seq::text || '|' || NEW.tenant_id::text || '|' || coalesce(NEW.actor_user_id::text, '') || '|' ||
    NEW.action || '|' || NEW.object_type || '|' || NEW.object_id::text || '|' ||
    to_char(NEW.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"');
  NEW.event_hash := sha256(NEW.prev_hash || convert_to(payload, 'UTF8'));
  RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER audit_events_chain_before_insert
  BEFORE INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_events_chain();

-- +goose StatementBegin
CREATE FUNCTION audit_events_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_events is append-only';
END $$;
-- +goose StatementEnd

CREATE TRIGGER audit_events_immutable_trigger
  BEFORE UPDATE OR DELETE ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_events_immutable();

CREATE TABLE api_keys (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (btrim(name) <> ''),
  prefix text NOT NULL,
  key_hash bytea NOT NULL UNIQUE,
  scopes text[] NOT NULL CHECK (cardinality(scopes) > 0),
  created_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at timestamptz,
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX api_keys_tenant ON api_keys (tenant_id, created_at DESC);

ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON api_keys
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY lookup ON api_keys FOR SELECT
  USING (key_hash = decode(NULLIF(current_setting('app.api_key_hash', true), ''), 'hex'));
CREATE POLICY touch ON api_keys FOR UPDATE
  USING (key_hash = decode(NULLIF(current_setting('app.api_key_hash', true), ''), 'hex'));

GRANT SELECT, INSERT, UPDATE (revoked_at, last_used_at) ON api_keys TO manduo_app;

-- +goose Down
DROP TABLE api_keys;
DROP TRIGGER audit_events_immutable_trigger ON audit_events;
DROP FUNCTION audit_events_immutable();
DROP TRIGGER audit_events_chain_before_insert ON audit_events;
DROP FUNCTION audit_events_chain();
DROP INDEX audit_events_tenant_seq;
ALTER TABLE audit_events DROP COLUMN event_hash, DROP COLUMN prev_hash, DROP COLUMN seq;
