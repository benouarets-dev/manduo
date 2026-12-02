-- +goose Up
-- M16: Kalender & Terminbuchung (Cal.eu-Nachbau in Manduo).

CREATE TABLE booking_event_types (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
  title text NOT NULL CHECK (btrim(title) <> ''),
  description text NOT NULL DEFAULT '',
  duration_minutes integer NOT NULL DEFAULT 30 CHECK (duration_minutes BETWEEN 5 AND 480),
  buffer_before_minutes integer NOT NULL DEFAULT 0 CHECK (buffer_before_minutes BETWEEN 0 AND 240),
  buffer_after_minutes integer NOT NULL DEFAULT 0 CHECK (buffer_after_minutes BETWEEN 0 AND 240),
  min_notice_minutes integer NOT NULL DEFAULT 60 CHECK (min_notice_minutes BETWEEN 0 AND 43200),
  max_advance_days integer NOT NULL DEFAULT 60 CHECK (max_advance_days BETWEEN 1 AND 365),
  slot_interval_minutes integer NOT NULL DEFAULT 15 CHECK (slot_interval_minutes BETWEEN 5 AND 120),
  location_type text NOT NULL DEFAULT 'video' CHECK (location_type IN ('video', 'phone', 'in_person', 'custom')),
  location_value text NOT NULL DEFAULT '',
  timezone text NOT NULL DEFAULT 'Europe/Berlin',
  color text NOT NULL DEFAULT '#0052CC',
  requires_confirmation boolean NOT NULL DEFAULT false,
  create_request boolean NOT NULL DEFAULT true,
  questions jsonb NOT NULL DEFAULT '[]',
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, slug)
);

ALTER TABLE booking_event_types ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_event_types FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_event_types
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON booking_event_types TO manduo_app;

-- Wöchentliche Verfügbarkeitsfenster (0 = Sonntag .. 6 = Samstag; Minuten ab Mitternacht).
CREATE TABLE booking_availabilities (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  weekday integer NOT NULL CHECK (weekday BETWEEN 0 AND 6),
  start_minute integer NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
  end_minute integer NOT NULL CHECK (end_minute BETWEEN 1 AND 1440 AND end_minute > start_minute),
  PRIMARY KEY (tenant_id, id)
);

CREATE INDEX booking_availabilities_day ON booking_availabilities (tenant_id, weekday, start_minute);

ALTER TABLE booking_availabilities ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_availabilities FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_availabilities
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON booking_availabilities TO manduo_app;

-- Datums-Ausnahmen (Urlaub, Feiertage, abweichende Öffnungszeiten).
CREATE TABLE booking_date_overrides (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  override_date date NOT NULL,
  is_unavailable boolean NOT NULL DEFAULT true,
  start_minute integer CHECK (start_minute IS NULL OR start_minute BETWEEN 0 AND 1439),
  end_minute integer CHECK (end_minute IS NULL OR (end_minute BETWEEN 1 AND 1440 AND (start_minute IS NULL OR end_minute > start_minute))),
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, override_date)
);

ALTER TABLE booking_date_overrides ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_date_overrides FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_date_overrides
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON booking_date_overrides TO manduo_app;

-- Gebuchte Termine inkl. optionaler Verknüpfung zu Kunde & Manduo-Anfrage.
CREATE TABLE bookings (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  event_type_id uuid NOT NULL,
  customer_id uuid,
  request_id uuid,
  number text NOT NULL,
  status text NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'pending', 'cancelled')),
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
  timezone text NOT NULL DEFAULT 'Europe/Berlin',
  guest_name text NOT NULL CHECK (btrim(guest_name) <> ''),
  guest_email text NOT NULL CHECK (btrim(guest_email) <> ''),
  guest_phone text NOT NULL DEFAULT '',
  guest_company text NOT NULL DEFAULT '',
  notes text NOT NULL DEFAULT '',
  answers jsonb NOT NULL DEFAULT '{}',
  location text NOT NULL DEFAULT '',
  cancel_token_hash bytea NOT NULL UNIQUE,
  cancelled_at timestamptz,
  cancellation_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, event_type_id) REFERENCES booking_event_types (tenant_id, id) ON DELETE RESTRICT,
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE SET NULL
);

CREATE INDEX bookings_range ON bookings (tenant_id, starts_at, ends_at) WHERE status IN ('confirmed', 'pending');

ALTER TABLE bookings ENABLE ROW LEVEL SECURITY;
ALTER TABLE bookings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON bookings
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON bookings TO manduo_app;

-- Öffentliche SECURITY DEFINER Hilfsfunktionen für Cal.eu-Buchungsseiten ohne Mandantensitzung.
-- +goose StatementBegin
CREATE FUNCTION public_booking_tenant(p_slug text)
RETURNS TABLE (
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  accent text,
  secondary text
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.id,
    t.slug,
    t.name,
    COALESCE(NULLIF(t.brand_accent, ''), '#0052CC'),
    COALESCE(NULLIF(t.brand_secondary, ''), '#111827')
  FROM tenants t
  WHERE t.slug = lower(btrim(p_slug))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_tenant(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_tenant(text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_booking_event_types(p_tenant_id uuid)
RETURNS TABLE (
  id uuid,
  slug text,
  title text,
  description text,
  duration_minutes integer,
  buffer_before_minutes integer,
  buffer_after_minutes integer,
  min_notice_minutes integer,
  max_advance_days integer,
  slot_interval_minutes integer,
  location_type text,
  location_value text,
  timezone text,
  color text,
  requires_confirmation boolean,
  create_request boolean,
  questions jsonb
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    e.id, e.slug, e.title, e.description, e.duration_minutes,
    e.buffer_before_minutes, e.buffer_after_minutes,
    e.min_notice_minutes, e.max_advance_days, e.slot_interval_minutes,
    e.location_type, e.location_value, e.timezone, e.color,
    e.requires_confirmation, e.create_request, e.questions
  FROM booking_event_types e
  WHERE e.tenant_id = p_tenant_id
    AND e.active = true
  ORDER BY e.duration_minutes ASC, e.title ASC
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_event_types(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_event_types(uuid) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_booking_schedule_data(p_tenant_id uuid, p_from timestamptz, p_to timestamptz)
RETURNS jsonb
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_avail jsonb;
  v_overrides jsonb;
  v_busy jsonb;
BEGIN
  SELECT COALESCE(jsonb_agg(jsonb_build_object(
    'weekday', a.weekday,
    'startMinute', a.start_minute,
    'endMinute', a.end_minute
  ) ORDER BY a.weekday, a.start_minute), '[]'::jsonb)
  INTO v_avail
  FROM booking_availabilities a
  WHERE a.tenant_id = p_tenant_id;

  SELECT COALESCE(jsonb_agg(jsonb_build_object(
    'date', to_char(o.override_date, 'YYYY-MM-DD'),
    'isUnavailable', o.is_unavailable,
    'startMinute', o.start_minute,
    'endMinute', o.end_minute
  ) ORDER BY o.override_date), '[]'::jsonb)
  INTO v_overrides
  FROM booking_date_overrides o
  WHERE o.tenant_id = p_tenant_id
    AND o.override_date >= (p_from AT TIME ZONE 'Europe/Berlin')::date - 1
    AND o.override_date <= (p_to AT TIME ZONE 'Europe/Berlin')::date + 1;

  SELECT COALESCE(jsonb_agg(jsonb_build_object(
    'startsAt', b.starts_at,
    'endsAt', b.ends_at,
    'bufferBefore', e.buffer_before_minutes,
    'bufferAfter', e.buffer_after_minutes
  ) ORDER BY b.starts_at), '[]'::jsonb)
  INTO v_busy
  FROM bookings b
  JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
  WHERE b.tenant_id = p_tenant_id
    AND b.status IN ('confirmed', 'pending')
    AND b.ends_at > p_from - interval '6 hours'
    AND b.starts_at < p_to + interval '6 hours';

  RETURN jsonb_build_object(
    'availabilities', v_avail,
    'overrides', v_overrides,
    'busy', v_busy
  );
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_schedule_data(uuid, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_schedule_data(uuid, timestamptz, timestamptz) TO manduo_app;

-- Atomare öffentliche Buchung inkl. Advisory-Lock-Doppelbuchungsschutz, Kunden-Zuordnung & Anfrage-Anlage.
-- +goose StatementBegin
CREATE FUNCTION public_create_booking(
  p_tenant_id uuid,
  p_event_type_id uuid,
  p_starts_at timestamptz,
  p_ends_at timestamptz,
  p_timezone text,
  p_guest_name text,
  p_guest_email text,
  p_guest_phone text,
  p_guest_company text,
  p_notes text,
  p_answers jsonb,
  p_cancel_token_hash bytea
) RETURNS TABLE (
  booking_id uuid,
  booking_number text,
  booking_status text,
  booking_location text,
  event_title text,
  tenant_name text,
  customer_id uuid,
  request_id uuid
)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_ev record;
  v_tenant_name text;
  v_status text;
  v_year int;
  v_seq int;
  v_number text;
  v_customer_id uuid;
  v_contact_id uuid;
  v_request_id uuid;
  v_booking_id uuid;
  v_owner_id uuid;
  v_location text;
  v_req_title text;
  v_req_desc text;
  v_first text;
  v_last text;
  v_kind text;
  v_display text;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('booking:' || p_tenant_id::text));

  SELECT name INTO v_tenant_name FROM tenants WHERE id = p_tenant_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'tenant_not_found';
  END IF;

  SELECT * INTO v_ev
  FROM booking_event_types
  WHERE tenant_id = p_tenant_id AND id = p_event_type_id AND active = true;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'event_type_not_found';
  END IF;

  -- Doppelbuchungsschutz inkl. Pufferzeiten.
  IF EXISTS (
    SELECT 1
    FROM bookings b
    JOIN booking_event_types be ON be.tenant_id = b.tenant_id AND be.id = b.event_type_id
    WHERE b.tenant_id = p_tenant_id
      AND b.status IN ('confirmed', 'pending')
      AND (b.starts_at - make_interval(mins => be.buffer_before_minutes)) < (p_ends_at + make_interval(mins => v_ev.buffer_after_minutes))
      AND (b.ends_at + make_interval(mins => be.buffer_after_minutes)) > (p_starts_at - make_interval(mins => v_ev.buffer_before_minutes))
  ) THEN
    RAISE EXCEPTION 'slot_unavailable';
  END IF;

  v_status := CASE WHEN v_ev.requires_confirmation THEN 'pending' ELSE 'confirmed' END;
  v_location := COALESCE(NULLIF(btrim(v_ev.location_value), ''), v_ev.location_type);

  -- Fortlaufende Terminnummer TM-YYYY-NNNN.
  v_year := extract(year FROM now() AT TIME ZONE 'Europe/Berlin')::int;
  INSERT INTO counters (tenant_id, name, value)
  VALUES (p_tenant_id, 'TM-' || v_year::text, 1)
  ON CONFLICT (tenant_id, name) DO UPDATE SET value = counters.value + 1
  RETURNING value INTO v_seq;
  v_number := 'TM-' || v_year::text || '-' || lpad(v_seq::text, 4, '0');

  -- Bestandskunden & Kontakt per E-Mail zuordnen, falls vorhanden.
  SELECT ct.customer_id, ct.id INTO v_customer_id, v_contact_id
  FROM contacts ct
  JOIN customers c ON c.tenant_id = ct.tenant_id AND c.id = ct.customer_id
  WHERE ct.tenant_id = p_tenant_id
    AND c.archived_at IS NULL
    AND lower(ct.email) = lower(btrim(p_guest_email))
  ORDER BY ct.created_at ASC
  LIMIT 1;

  IF v_customer_id IS NULL THEN
    SELECT c.id INTO v_customer_id
    FROM customers c
    WHERE c.tenant_id = p_tenant_id
      AND c.archived_at IS NULL
      AND lower(c.email) = lower(btrim(p_guest_email))
    ORDER BY c.created_at ASC
    LIMIT 1;
    IF v_customer_id IS NOT NULL THEN
      SELECT ct.id INTO v_contact_id
      FROM contacts ct
      WHERE ct.tenant_id = p_tenant_id AND ct.customer_id = v_customer_id
      ORDER BY ct.created_at ASC
      LIMIT 1;
    END IF;
  END IF;

  -- Bei create_request = true: neuen Website-Lead bei Bedarf als Kunden + Kontakt anlegen und Anfrage erstellen.
  IF v_ev.create_request THEN
    IF v_customer_id IS NULL THEN
      v_first := split_part(btrim(p_guest_name), ' ', 1);
      v_last := COALESCE(NULLIF(btrim(substr(btrim(p_guest_name), length(v_first) + 1)), ''), v_first);
      IF btrim(COALESCE(p_guest_company, '')) <> '' THEN
        v_kind := 'organization';
        v_display := btrim(p_guest_company);
      ELSE
        v_kind := 'person';
        v_display := btrim(p_guest_name);
      END IF;
      INSERT INTO customers (tenant_id, kind, display_name, email, phone)
      VALUES (p_tenant_id, v_kind, v_display, btrim(p_guest_email), COALESCE(btrim(p_guest_phone), ''))
      RETURNING id INTO v_customer_id;

      INSERT INTO contacts (tenant_id, customer_id, customer_kind, first_name, last_name, email, phone, role)
      VALUES (p_tenant_id, v_customer_id, v_kind, v_first, v_last, btrim(p_guest_email), COALESCE(btrim(p_guest_phone), ''), 'admin')
      RETURNING id INTO v_contact_id;
    END IF;

    IF v_customer_id IS NOT NULL AND v_contact_id IS NOT NULL THEN
      v_req_title := 'Terminbuchung: ' || v_ev.title || ' (' || v_number || ')';
      v_req_desc := 'Gebucht von ' || p_guest_name || ' <' || p_guest_email || '>' ||
        CASE WHEN btrim(COALESCE(p_guest_company, '')) <> '' THEN ' (' || btrim(p_guest_company) || ')' ELSE '' END ||
        E'\nZeitpunkt: ' || to_char(p_starts_at AT TIME ZONE 'Europe/Berlin', 'DD.MM.YYYY HH24:MI') || ' Uhr' ||
        CASE WHEN btrim(COALESCE(p_notes, '')) <> '' THEN E'\n\nHinweise:\n' || btrim(p_notes) ELSE '' END;

      INSERT INTO requests (tenant_id, customer_id, contact_id, title, description)
      VALUES (p_tenant_id, v_customer_id, v_contact_id, v_req_title, v_req_desc)
      RETURNING id INTO v_request_id;
    END IF;
  END IF;

  INSERT INTO bookings (
    tenant_id, event_type_id, customer_id, request_id, number, status,
    starts_at, ends_at, timezone, guest_name, guest_email, guest_phone,
    guest_company, notes, answers, location, cancel_token_hash
  )
  VALUES (
    p_tenant_id, p_event_type_id, v_customer_id, v_request_id, v_number, v_status,
    p_starts_at, p_ends_at, COALESCE(NULLIF(btrim(p_timezone), ''), v_ev.timezone),
    btrim(p_guest_name), btrim(p_guest_email), COALESCE(btrim(p_guest_phone), ''),
    COALESCE(btrim(p_guest_company), ''), COALESCE(btrim(p_notes), ''),
    COALESCE(p_answers, '{}'::jsonb), v_location, p_cancel_token_hash
  )
  RETURNING id INTO v_booking_id;

  -- Audit-Event mit Mandanten-Owner als System-Referenz, damit Hashkette lückenlos bleibt.
  SELECT user_id INTO v_owner_id FROM memberships WHERE tenant_id = p_tenant_id ORDER BY (role = 'owner') DESC LIMIT 1;
  IF v_owner_id IS NOT NULL THEN
    INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
    VALUES (p_tenant_id, v_owner_id, 'booking.created', 'booking', v_booking_id);
  END IF;

  PERFORM notify_tenant_staff(
    p_tenant_id,
    'booking.created',
    'Neue Terminbuchung: ' || v_ev.title,
    p_guest_name || ' (' || to_char(p_starts_at AT TIME ZONE 'Europe/Berlin', 'DD.MM.YYYY HH24:MI') || ' Uhr)',
    '/termine'
  );

  RETURN QUERY SELECT v_booking_id, v_number, v_status, v_location, v_ev.title, v_tenant_name, v_customer_id, v_request_id;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea) TO manduo_app;

-- Öffentlicher Abruf & Stornierung durch Gast per geheimem Token-Hash.
-- +goose StatementBegin
CREATE FUNCTION public_get_booking_by_token(p_token_hash bytea)
RETURNS TABLE (
  id uuid,
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  event_slug text,
  event_title text,
  number text,
  status text,
  starts_at timestamptz,
  ends_at timestamptz,
  timezone text,
  guest_name text,
  guest_email text,
  guest_phone text,
  guest_company text,
  notes text,
  location text,
  cancelled_at timestamptz,
  cancellation_reason text
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    b.id, b.tenant_id, t.slug, t.name, e.slug, e.title,
    b.number, b.status, b.starts_at, b.ends_at, b.timezone,
    b.guest_name, b.guest_email, b.guest_phone, b.guest_company,
    b.notes, b.location, b.cancelled_at, b.cancellation_reason
  FROM bookings b
  JOIN tenants t ON t.id = b.tenant_id
  JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
  WHERE b.cancel_token_hash = p_token_hash
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_get_booking_by_token(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_get_booking_by_token(bytea) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_cancel_booking_by_token(p_token_hash bytea, p_reason text)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_b record;
  v_owner_id uuid;
BEGIN
  SELECT b.id, b.tenant_id, b.number, b.guest_name, b.status
  INTO v_b
  FROM bookings b
  WHERE b.cancel_token_hash = p_token_hash
  FOR UPDATE;
  IF NOT FOUND THEN
    RETURN false;
  END IF;

  IF v_b.status <> 'cancelled' THEN
    UPDATE bookings
    SET status = 'cancelled',
        cancelled_at = now(),
        cancellation_reason = COALESCE(btrim(p_reason), ''),
        updated_at = now()
    WHERE tenant_id = v_b.tenant_id AND id = v_b.id;

    SELECT user_id INTO v_owner_id FROM memberships WHERE tenant_id = v_b.tenant_id ORDER BY (role = 'owner') DESC LIMIT 1;
    IF v_owner_id IS NOT NULL THEN
      INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
      VALUES (v_b.tenant_id, v_owner_id, 'booking.cancelled', 'booking', v_b.id);
    END IF;

    PERFORM notify_tenant_staff(
      v_b.tenant_id,
      'booking.cancelled',
      'Termin storniert (' || v_b.number || ')',
      v_b.guest_name || ' hat den Termin storniert.',
      '/termine'
    );
  END IF;
  RETURN true;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_cancel_booking_by_token(bytea, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_cancel_booking_by_token(bytea, text) TO manduo_app;

-- +goose Down
DROP FUNCTION public_cancel_booking_by_token(bytea, text);
DROP FUNCTION public_get_booking_by_token(bytea);
DROP FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea);
DROP FUNCTION public_booking_schedule_data(uuid, timestamptz, timestamptz);
DROP FUNCTION public_booking_event_types(uuid);
DROP FUNCTION public_booking_tenant(text);
DROP TABLE bookings;
DROP TABLE booking_date_overrides;
DROP TABLE booking_availabilities;
DROP TABLE booking_event_types;
