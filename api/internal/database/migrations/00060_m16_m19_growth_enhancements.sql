-- +goose Up
-- M16–M19 Erweiterungen: Cal.eu Reschedule & persönlicher .ics-Feed,
-- Umami Conversion-Funnels sowie automatische ausgehende Webhooks für Buchungen, Formulare & CMS.

-- 1. Persönlicher iCal-Abo-Feed je Mandant (nur SHA-256-Hash gespeichert).
CREATE TABLE booking_feed_tokens (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE booking_feed_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_feed_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_feed_tokens
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON booking_feed_tokens TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_booking_feed_events(p_token_hash bytea)
RETURNS TABLE (
  tenant_name text,
  booking_id uuid,
  booking_number text,
  event_title text,
  guest_name text,
  guest_email text,
  location text,
  notes text,
  starts_at timestamptz,
  ends_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.name,
    b.id,
    b.number,
    e.title,
    b.guest_name,
    b.guest_email,
    b.location,
    b.notes,
    b.starts_at,
    b.ends_at
  FROM booking_feed_tokens ft
  JOIN tenants t ON t.id = ft.tenant_id
  LEFT JOIN bookings b ON b.tenant_id = ft.tenant_id AND b.status IN ('confirmed', 'pending')
  LEFT JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
  WHERE ft.token_hash = p_token_hash
  ORDER BY b.starts_at ASC NULLS LAST
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_feed_events(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_feed_events(bytea) TO manduo_app;

-- 2. Gast-Umbuchung (Reschedule) mit transaktionalem Doppelbuchungsschutz inkl. Pufferzeiten.
-- +goose StatementBegin
CREATE FUNCTION public_reschedule_booking(
  p_token_hash bytea,
  p_new_starts_at timestamptz,
  p_new_ends_at timestamptz
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_b record;
  v_owner_id uuid;
BEGIN
  SELECT b.id, b.tenant_id, b.event_type_id, b.number, b.guest_name, b.status,
         e.buffer_before_minutes, e.buffer_after_minutes, e.title AS event_title
  INTO v_b
  FROM bookings b
  JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
  WHERE b.cancel_token_hash = p_token_hash
  FOR UPDATE OF b;

  IF NOT FOUND OR v_b.status = 'cancelled' THEN
    RETURN false;
  END IF;

  PERFORM pg_advisory_xact_lock(hashtext('booking:' || v_b.tenant_id::text));

  IF EXISTS (
    SELECT 1
    FROM bookings b
    JOIN booking_event_types be ON be.tenant_id = b.tenant_id AND be.id = b.event_type_id
    WHERE b.tenant_id = v_b.tenant_id
      AND b.id <> v_b.id
      AND b.status IN ('confirmed', 'pending')
      AND (b.starts_at - make_interval(mins => be.buffer_before_minutes)) < (p_new_ends_at + make_interval(mins => v_b.buffer_after_minutes))
      AND (b.ends_at + make_interval(mins => be.buffer_after_minutes)) > (p_new_starts_at - make_interval(mins => v_b.buffer_before_minutes))
  ) THEN
    RAISE EXCEPTION 'slot_unavailable';
  END IF;

  UPDATE bookings
  SET starts_at = p_new_starts_at,
      ends_at = p_new_ends_at,
      updated_at = now()
  WHERE tenant_id = v_b.tenant_id AND id = v_b.id;

  SELECT user_id INTO v_owner_id FROM memberships WHERE tenant_id = v_b.tenant_id ORDER BY (role = 'owner') DESC LIMIT 1;
  IF v_owner_id IS NOT NULL THEN
    INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
    VALUES (v_b.tenant_id, v_owner_id, 'booking.rescheduled', 'booking', v_b.id);
  END IF;

  PERFORM notify_tenant_staff(
    v_b.tenant_id,
    'booking.rescheduled',
    'Termin umgebucht (' || v_b.number || ')',
    v_b.guest_name || ' · neu: ' || to_char(p_new_starts_at AT TIME ZONE 'Europe/Berlin', 'DD.MM.YYYY HH24:MI') || ' Uhr',
    '/termine'
  );

  RETURN true;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz) TO manduo_app;

-- 3. Umami Conversion-Funnels je Website.
CREATE TABLE analytics_funnels (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  site_id uuid NOT NULL,
  name text NOT NULL CHECK (btrim(name) <> ''),
  steps jsonb NOT NULL DEFAULT '[]',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, site_id) REFERENCES analytics_sites (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX analytics_funnels_site ON analytics_funnels (tenant_id, site_id, created_at ASC);

ALTER TABLE analytics_funnels ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics_funnels FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON analytics_funnels
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON analytics_funnels TO manduo_app;

-- 4. Transaktionale Webhook-Zustellungen für Buchungen, Formulare & CMS-Veröffentlichungen
-- (funktioniert sowohl aus authentifizierten Staff-Transaktionen als auch aus öffentlichen SECURITY-DEFINER-Funktionen).
-- +goose StatementBegin
CREATE FUNCTION webhook_growth_audit_event() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  prev_tenant text;
  prev_customer text;
BEGIN
  prev_tenant := coalesce(current_setting('app.tenant_id', true), '');
  prev_customer := coalesce(current_setting('app.customer_id', true), '');
  PERFORM set_config('app.tenant_id', NEW.tenant_id::text, true);
  PERFORM set_config('app.customer_id', '', true);
  INSERT INTO webhook_deliveries (tenant_id, webhook_id, event, payload, status)
    SELECT NEW.tenant_id, h.id, NEW.action, jsonb_build_object(
      'event', NEW.action,
      'tenantId', NEW.tenant_id,
      'objectType', NEW.object_type,
      'objectId', NEW.object_id,
      'timestamp', to_char(NEW.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
    ), 'pending'
    FROM webhooks h
    WHERE h.tenant_id = NEW.tenant_id AND h.active AND NEW.action = ANY(h.events);
  PERFORM set_config('app.tenant_id', prev_tenant, true);
  PERFORM set_config('app.customer_id', prev_customer, true);
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION webhook_growth_audit_event() FROM PUBLIC;

CREATE TRIGGER webhook_growth_audit_event AFTER INSERT ON audit_events FOR EACH ROW
  WHEN (NEW.action IN (
    'booking.created',
    'booking.rescheduled',
    'booking.cancelled',
    'form.submitted',
    'cms_entry.published'
  ))
  EXECUTE FUNCTION webhook_growth_audit_event();

-- +goose Down
DROP TRIGGER webhook_growth_audit_event ON audit_events;
DROP FUNCTION webhook_growth_audit_event();
DROP TABLE analytics_funnels;
DROP FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz);
DROP FUNCTION public_booking_feed_events(bytea);
DROP TABLE booking_feed_tokens;
