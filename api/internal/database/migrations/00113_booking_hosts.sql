-- +goose Up
-- Terminarten können Mitarbeiter zugeordnet werden. Ein Zeitslot ist frei, sobald mindestens einer
-- von ihnen frei ist; die Buchung erhält einen Mitarbeiter (Round Robin). Buchungen mit Mitarbeiter
-- blockieren nur diesen, Buchungen ohne Mitarbeiter weiterhin alle.
CREATE TABLE booking_event_type_hosts (
  tenant_id uuid NOT NULL,
  event_type_id uuid NOT NULL,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  position int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, event_type_id, user_id),
  FOREIGN KEY (tenant_id, event_type_id) REFERENCES booking_event_types (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE booking_event_type_hosts ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_event_type_hosts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON booking_event_type_hosts
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON booking_event_type_hosts TO manduo_app;

ALTER TABLE bookings ADD COLUMN host_user_id uuid REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX bookings_host_round_robin ON bookings (tenant_id, event_type_id, host_user_id, created_at DESC)
  WHERE host_user_id IS NOT NULL;

DROP FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea);
-- +goose StatementBegin
CREATE FUNCTION public.public_create_booking(p_tenant_id uuid, p_event_type_id uuid, p_starts_at timestamp with time zone, p_ends_at timestamp with time zone, p_timezone text, p_guest_name text, p_guest_email text, p_guest_phone text, p_guest_company text, p_notes text, p_answers jsonb, p_cancel_token_hash bytea, p_host_user_id uuid)
 RETURNS TABLE(booking_id uuid, booking_number text, booking_status text, booking_location text, event_title text, tenant_name text, customer_id uuid, request_id uuid)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
      -- Mit zugewiesenem Mitarbeiter blockieren nur dessen Buchungen und solche ohne Mitarbeiter.
      AND (p_host_user_id IS NULL OR b.host_user_id IS NULL OR b.host_user_id = p_host_user_id)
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
    guest_company, notes, answers, location, cancel_token_hash, host_user_id
  )
  VALUES (
    p_tenant_id, p_event_type_id, v_customer_id, v_request_id, v_number, v_status,
    p_starts_at, p_ends_at, COALESCE(NULLIF(btrim(p_timezone), ''), v_ev.timezone),
    btrim(p_guest_name), btrim(p_guest_email), COALESCE(btrim(p_guest_phone), ''),
    COALESCE(btrim(p_guest_company), ''), COALESCE(btrim(p_notes), ''),
    COALESCE(p_answers, '{}'::jsonb), v_location, p_cancel_token_hash, p_host_user_id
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
END $function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea, uuid) TO manduo_app;

DROP FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION public.public_reschedule_booking(p_token_hash bytea, p_new_starts_at timestamp with time zone, p_new_ends_at timestamp with time zone, p_host_user_id uuid)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
  v_b record;
  v_owner_id uuid;
BEGIN
  SELECT b.id, b.tenant_id, b.event_type_id, b.number, b.guest_name, b.status, b.host_user_id,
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
      AND (COALESCE(p_host_user_id, v_b.host_user_id) IS NULL OR b.host_user_id IS NULL
           OR b.host_user_id = COALESCE(p_host_user_id, v_b.host_user_id))
      AND (b.starts_at - make_interval(mins => be.buffer_before_minutes)) < (p_new_ends_at + make_interval(mins => v_b.buffer_after_minutes))
      AND (b.ends_at + make_interval(mins => be.buffer_after_minutes)) > (p_new_starts_at - make_interval(mins => v_b.buffer_before_minutes))
  ) THEN
    RAISE EXCEPTION 'slot_unavailable';
  END IF;

  UPDATE bookings
  SET starts_at = p_new_starts_at,
      ends_at = p_new_ends_at,
      host_user_id = COALESCE(p_host_user_id, host_user_id),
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
END $function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz, uuid) TO manduo_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_booking_schedule_data(p_tenant_id uuid, p_from timestamp with time zone, p_to timestamp with time zone)
 RETURNS jsonb
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
    'id', b.id,
    'hostUserId', b.host_user_id,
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
END $function$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea, uuid);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_create_booking(p_tenant_id uuid, p_event_type_id uuid, p_starts_at timestamp with time zone, p_ends_at timestamp with time zone, p_timezone text, p_guest_name text, p_guest_email text, p_guest_phone text, p_guest_company text, p_notes text, p_answers jsonb, p_cancel_token_hash bytea)
 RETURNS TABLE(booking_id uuid, booking_number text, booking_status text, booking_location text, event_title text, tenant_name text, customer_id uuid, request_id uuid)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
END $function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_create_booking(uuid, uuid, timestamptz, timestamptz, text, text, text, text, text, text, jsonb, bytea) TO manduo_app;
DROP FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz, uuid);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_reschedule_booking(p_token_hash bytea, p_new_starts_at timestamp with time zone, p_new_ends_at timestamp with time zone)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
END $function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_reschedule_booking(bytea, timestamptz, timestamptz) TO manduo_app;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_booking_schedule_data(p_tenant_id uuid, p_from timestamp with time zone, p_to timestamp with time zone)
 RETURNS jsonb
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
END $function$;
-- +goose StatementEnd
DROP INDEX bookings_host_round_robin;
ALTER TABLE bookings DROP COLUMN host_user_id;
DROP TABLE booking_event_type_hosts;
