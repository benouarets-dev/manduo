-- +goose Up
-- Alle Pfade und Query-Parameter der Weboberfläche sind englisch. Die Datenbankfunktionen
-- verlinken Benachrichtigungen auf die neuen Pfade, bestehende Benachrichtigungen werden umgestellt.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_create_booking(p_tenant_id uuid, p_event_type_id uuid, p_starts_at timestamp with time zone, p_ends_at timestamp with time zone, p_timezone text, p_guest_name text, p_guest_email text, p_guest_phone text, p_guest_company text, p_notes text, p_answers jsonb, p_cancel_token_hash bytea, p_host_user_id uuid)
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
    '/bookings'
  );

  RETURN QUERY SELECT v_booking_id, v_number, v_status, v_location, v_ev.title, v_tenant_name, v_customer_id, v_request_id;
END $function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_cancel_booking_by_token(p_token_hash bytea, p_reason text)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
      '/bookings'
    );
  END IF;
  RETURN true;
END $function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_submit_form(p_tenant_id uuid, p_form_id uuid, p_schema_version integer, p_data jsonb, p_is_spam boolean, p_consent_given boolean, p_consent_text text, p_source_url text, p_referrer text, p_mapped_name text, p_mapped_email text, p_mapped_phone text, p_mapped_company text, p_mapped_subject text, p_mapped_message text)
 RETURNS TABLE(submission_id uuid, customer_id uuid, request_id uuid, status text)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
  v_form record;
  v_customer_id uuid;
  v_contact_id uuid;
  v_request_id uuid;
  v_sub_id uuid;
  v_owner_id uuid;
  v_status text;
  v_first text;
  v_last text;
  v_kind text;
  v_display text;
  v_req_title text;
  v_req_desc text;
BEGIN
  SELECT * INTO v_form
  FROM web_forms
  WHERE tenant_id = p_tenant_id AND id = p_form_id AND active = true;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'form_not_found';
  END IF;

  v_status := CASE WHEN p_is_spam THEN 'spam' ELSE 'new' END;

  IF NOT p_is_spam AND v_form.create_request AND btrim(COALESCE(p_mapped_email, '')) <> '' THEN
    -- Bestandskunde oder Kontakt über E-Mail finden.
    SELECT ct.customer_id, ct.id INTO v_customer_id, v_contact_id
    FROM contacts ct
    JOIN customers c ON c.tenant_id = ct.tenant_id AND c.id = ct.customer_id
    WHERE ct.tenant_id = p_tenant_id
      AND c.archived_at IS NULL
      AND lower(ct.email) = lower(btrim(p_mapped_email))
    ORDER BY ct.created_at ASC
    LIMIT 1;

    IF v_customer_id IS NULL THEN
      SELECT c.id INTO v_customer_id
      FROM customers c
      WHERE c.tenant_id = p_tenant_id
        AND c.archived_at IS NULL
        AND lower(c.email) = lower(btrim(p_mapped_email))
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

    IF v_customer_id IS NULL THEN
      v_first := COALESCE(NULLIF(split_part(btrim(COALESCE(p_mapped_name, '')), ' ', 1), ''), 'Website');
      v_last := COALESCE(NULLIF(btrim(substr(btrim(COALESCE(p_mapped_name, '')), length(v_first) + 1)), ''), 'Anfrage');
      IF btrim(COALESCE(p_mapped_company, '')) <> '' THEN
        v_kind := 'organization';
        v_display := btrim(p_mapped_company);
      ELSE
        v_kind := 'person';
        v_display := COALESCE(NULLIF(btrim(COALESCE(p_mapped_name, '')), ''), btrim(p_mapped_email));
      END IF;

      INSERT INTO customers (tenant_id, kind, display_name, email, phone, crm_profile)
      VALUES (p_tenant_id, v_kind, v_display, btrim(p_mapped_email), COALESCE(btrim(p_mapped_phone), ''), jsonb_build_object('customerType', 'lead'))
      RETURNING id INTO v_customer_id;

      INSERT INTO contacts (tenant_id, customer_id, customer_kind, first_name, last_name, email, phone, role)
      VALUES (p_tenant_id, v_customer_id, v_kind, v_first, v_last, btrim(p_mapped_email), COALESCE(btrim(p_mapped_phone), ''), 'admin')
      RETURNING id INTO v_contact_id;
    END IF;

    IF v_customer_id IS NOT NULL AND v_contact_id IS NOT NULL THEN
      v_req_title := COALESCE(NULLIF(btrim(COALESCE(p_mapped_subject, '')), ''), 'Website-Anfrage: ' || v_form.title);
      v_req_desc := COALESCE(NULLIF(btrim(COALESCE(p_mapped_message, '')), ''), p_data::text);
      IF btrim(COALESCE(p_source_url, '')) <> '' THEN
        v_req_desc := v_req_desc || E'\n\nQuelle: ' || btrim(p_source_url);
      END IF;

      INSERT INTO requests (tenant_id, customer_id, contact_id, title, description)
      VALUES (p_tenant_id, v_customer_id, v_contact_id, left(v_req_title, 200), left(v_req_desc, 5000))
      RETURNING id INTO v_request_id;
    END IF;
  END IF;

  INSERT INTO web_form_submissions (
    tenant_id, form_id, customer_id, request_id, schema_version,
    data, consent_given, consent_text, source_url, referrer, status
  )
  VALUES (
    p_tenant_id, p_form_id, v_customer_id, v_request_id, p_schema_version,
    COALESCE(p_data, '{}'::jsonb), p_consent_given, COALESCE(p_consent_text, ''),
    COALESCE(p_source_url, ''), COALESCE(p_referrer, ''), v_status
  )
  RETURNING id INTO v_sub_id;

  IF NOT p_is_spam THEN
    SELECT user_id INTO v_owner_id FROM memberships WHERE tenant_id = p_tenant_id ORDER BY (role = 'owner') DESC LIMIT 1;
    IF v_owner_id IS NOT NULL THEN
      INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
      VALUES (p_tenant_id, v_owner_id, 'form.submitted', 'web_form', p_form_id);
    END IF;

    PERFORM notify_tenant_staff(
      p_tenant_id,
      'form.submitted',
      'Neue Formular-Anfrage: ' || v_form.title,
      COALESCE(NULLIF(btrim(COALESCE(p_mapped_name, '')), ''), btrim(COALESCE(p_mapped_email, 'Website-Besucher'))),
      '/forms'
    );
  END IF;

  RETURN QUERY SELECT v_sub_id, v_customer_id, v_request_id, v_status;
END $function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_reschedule_booking(p_token_hash bytea, p_new_starts_at timestamp with time zone, p_new_ends_at timestamp with time zone, p_host_user_id uuid)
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
    '/bookings'
  );

  RETURN true;
END $function$;
-- +goose StatementEnd

UPDATE notifications SET href = regexp_replace(href, '/mandanten-export(?=[/?#]|$)', '/tenant-export', 'g') WHERE href ~ '/mandanten-export([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/zahlungsmethode(?=[/?#]|$)', '/payment-method', 'g') WHERE href ~ '/zahlungsmethode([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/einstellungen(?=[/?#]|$)', '/settings', 'g') WHERE href ~ '/einstellungen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/freigaberegel(?=[/?#]|$)', '/approval-rules', 'g') WHERE href ~ '/freigaberegel([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/integrationen(?=[/?#]|$)', '/integrations', 'g') WHERE href ~ '/integrationen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/wiederkehrend(?=[/?#]|$)', '/recurring', 'g') WHERE href ~ '/wiederkehrend([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/bestaetigung(?=[/?#]|$)', '/confirmation', 'g') WHERE href ~ '/bestaetigung([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/dsgvo-export(?=[/?#]|$)', '/gdpr-export', 'g') WHERE href ~ '/dsgvo-export([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/kundenportal(?=[/?#]|$)', '/customer-portal', 'g') WHERE href ~ '/kundenportal([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/registrieren(?=[/?#]|$)', '/register', 'g') WHERE href ~ '/registrieren([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/datenschutz(?=[/?#]|$)', '/privacy', 'g') WHERE href ~ '/datenschutz([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/mitarbeiter(?=[/?#]|$)', '/employees', 'g') WHERE href ~ '/mitarbeiter([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/postfaecher(?=[/?#]|$)', '/mailboxes', 'g') WHERE href ~ '/postfaecher([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/rechtliches(?=[/?#]|$)', '/legal', 'g') WHERE href ~ '/rechtliches([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/rechtstexte(?=[/?#]|$)', '/legal-texts', 'g') WHERE href ~ '/rechtstexte([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/abrechnung(?=[/?#]|$)', '/billing', 'g') WHERE href ~ '/abrechnung([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/marktplatz(?=[/?#]|$)', '/marketplace', 'g') WHERE href ~ '/marktplatz([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/rechnungen(?=[/?#]|$)', '/invoices', 'g') WHERE href ~ '/rechnungen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/uebersicht(?=[/?#]|$)', '/overview', 'g') WHERE href ~ '/uebersicht([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/auftraege(?=[/?#]|$)', '/orders', 'g') WHERE href ~ '/auftraege([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/betreiber(?=[/?#]|$)', '/operator', 'g') WHERE href ~ '/betreiber([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/dokumente(?=[/?#]|$)', '/documents', 'g') WHERE href ~ '/dokumente([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/einladung(?=[/?#]|$)', '/invitation', 'g') WHERE href ~ '/einladung([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/entwuerfe(?=[/?#]|$)', '/drafts', 'g') WHERE href ~ '/entwuerfe([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/formulare(?=[/?#]|$)', '/forms', 'g') WHERE href ~ '/formulare([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/mahnungen(?=[/?#]|$)', '/reminders', 'g') WHERE href ~ '/mahnungen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/rueckkehr(?=[/?#]|$)', '/return', 'g') WHERE href ~ '/rueckkehr([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/zahlungen(?=[/?#]|$)', '/payments', 'g') WHERE href ~ '/zahlungen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/anfragen(?=[/?#]|$)', '/requests', 'g') WHERE href ~ '/anfragen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/angebote(?=[/?#]|$)', '/quotes', 'g') WHERE href ~ '/angebote([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/lizenzen(?=[/?#]|$)', '/licenses', 'g') WHERE href ~ '/lizenzen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/projekte(?=[/?#]|$)', '/projects', 'g') WHERE href ~ '/projekte([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/widerruf(?=[/?#]|$)', '/withdrawal', 'g') WHERE href ~ '/widerruf([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/artikel(?=[/?#]|$)', '/articles', 'g') WHERE href ~ '/artikel([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/termine(?=[/?#]|$)', '/bookings', 'g') WHERE href ~ '/termine([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/archiv(?=[/?#]|$)', '/archive', 'g') WHERE href ~ '/archiv([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/belege(?=[/?#]|$)', '/expenses', 'g') WHERE href ~ '/belege([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/briefe(?=[/?#]|$)', '/letters', 'g') WHERE href ~ '/briefe([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/buchen(?=[/?#]|$)', '/book', 'g') WHERE href ~ '/buchen([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/kunden(?=[/?#]|$)', '/customers', 'g') WHERE href ~ '/kunden([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/pakete(?=[/?#]|$)', '/packages', 'g') WHERE href ~ '/pakete([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/termin(?=[/?#]|$)', '/appointment', 'g') WHERE href ~ '/termin([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/beleg(?=[/?#]|$)', '/receipt', 'g') WHERE href ~ '/beleg([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/datei(?=[/?#]|$)', '/file', 'g') WHERE href ~ '/datei([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/hilfe(?=[/?#]|$)', '/help', 'g') WHERE href ~ '/hilfe([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '/lager(?=[/?#]|$)', '/inventory', 'g') WHERE href ~ '/lager([/?#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&])seite=', '\1page=', 'g') WHERE href ~ '[?&]seite=';
UPDATE notifications SET href = regexp_replace(href, '([?&])neu=', '\1new=', 'g') WHERE href ~ '[?&]neu=';
UPDATE notifications SET href = regexp_replace(href, '([?&])ansicht=', '\1view=', 'g') WHERE href ~ '[?&]ansicht=';
UPDATE notifications SET href = regexp_replace(href, '([?&])zuordnung=', '\1assignment=', 'g') WHERE href ~ '[?&]zuordnung=';
UPDATE notifications SET href = regexp_replace(href, '([?&])zeiten=', '\1times=', 'g') WHERE href ~ '[?&]zeiten=';
UPDATE notifications SET href = regexp_replace(href, '([?&])bereich=', '\1area=', 'g') WHERE href ~ '[?&]bereich=';
UPDATE notifications SET href = regexp_replace(href, '([?&])einrichtung=', '\1setup=', 'g') WHERE href ~ '[?&]einrichtung=';
UPDATE notifications SET href = regexp_replace(href, '([?&])projekt=', '\1project=', 'g') WHERE href ~ '[?&]projekt=';
UPDATE notifications SET href = regexp_replace(href, '([?&])konto=', '\1account=', 'g') WHERE href ~ '[?&]konto=';
UPDATE notifications SET href = regexp_replace(href, '([?&])kat=', '\1categories=', 'g') WHERE href ~ '[?&]kat=';
UPDATE notifications SET href = regexp_replace(href, '([?&])dokumente=', '\1documents=', 'g') WHERE href ~ '[?&]dokumente=';
UPDATE notifications SET href = regexp_replace(href, '([?&])aufgaben=', '\1tasks=', 'g') WHERE href ~ '[?&]aufgaben=';
UPDATE notifications SET href = regexp_replace(href, '([?&])zugang=', '\1access=', 'g') WHERE href ~ '[?&]zugang=';
UPDATE notifications SET href = regexp_replace(href, '([?&])terminarten=', '\1event-types=', 'g') WHERE href ~ '[?&]terminarten=';
UPDATE notifications SET href = regexp_replace(href, '([?&])suche=', '\1search=', 'g') WHERE href ~ '[?&]suche=';
UPDATE notifications SET href = regexp_replace(href, '([?&])rolle=', '\1role=', 'g') WHERE href ~ '[?&]rolle=';
UPDATE notifications SET href = regexp_replace(href, '([?&])postfaecher=', '\1mailboxes=', 'g') WHERE href ~ '[?&]postfaecher=';
UPDATE notifications SET href = regexp_replace(href, '([?&])karte=', '\1card=', 'g') WHERE href ~ '[?&]karte=';
UPDATE notifications SET href = regexp_replace(href, '([?&])freigabe=', '\1approval=', 'g') WHERE href ~ '[?&]freigabe=';
UPDATE notifications SET href = regexp_replace(href, '([?&])anlegen=', '\1create=', 'g') WHERE href ~ '[?&]anlegen=';
UPDATE notifications SET href = regexp_replace(href, '([?&])anfragen=', '\1requests=', 'g') WHERE href ~ '[?&]anfragen=';
UPDATE notifications SET href = regexp_replace(href, '([?&])outlook_fehler=', '\1outlook_error=', 'g') WHERE href ~ '[?&]outlook_fehler=';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)mandanten-export(?=[&#]|$)', '\1tenant-export', 'g') WHERE href ~ '[?&][a-z_]+=mandanten-export([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zahlungsmethoden(?=[&#]|$)', '\1payment-methods', 'g') WHERE href ~ '[?&][a-z_]+=zahlungsmethoden([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zahlungsmethode(?=[&#]|$)', '\1payment-method', 'g') WHERE href ~ '[?&][a-z_]+=zahlungsmethode([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)rechnungsprofil(?=[&#]|$)', '\1invoice-profile', 'g') WHERE href ~ '[?&][a-z_]+=rechnungsprofil([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zahlungskonten(?=[&#]|$)', '\1payment-accounts', 'g') WHERE href ~ '[?&][a-z_]+=zahlungskonten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)buchungsregeln(?=[&#]|$)', '\1booking-rules', 'g') WHERE href ~ '[?&][a-z_]+=buchungsregeln([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kontaktdetails(?=[&#]|$)', '\1contact-details', 'g') WHERE href ~ '[?&][a-z_]+=kontaktdetails([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)einstellungen(?=[&#]|$)', '\1settings', 'g') WHERE href ~ '[?&][a-z_]+=einstellungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)freigaberegel(?=[&#]|$)', '\1approval-rules', 'g') WHERE href ~ '[?&][a-z_]+=freigaberegel([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)integrationen(?=[&#]|$)', '\1integrations', 'g') WHERE href ~ '[?&][a-z_]+=integrationen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)wiederkehrend(?=[&#]|$)', '\1recurring', 'g') WHERE href ~ '[?&][a-z_]+=wiederkehrend([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)buchungsseite(?=[&#]|$)', '\1booking-page', 'g') WHERE href ~ '[?&][a-z_]+=buchungsseite([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)interessenten(?=[&#]|$)', '\1leads', 'g') WHERE href ~ '[?&][a-z_]+=interessenten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kostenstellen(?=[&#]|$)', '\1cost-centers', 'g') WHERE href ~ '[?&][a-z_]+=kostenstellen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)bestaetigung(?=[&#]|$)', '\1confirmation', 'g') WHERE href ~ '[?&][a-z_]+=bestaetigung([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)dsgvo-export(?=[&#]|$)', '\1gdpr-export', 'g') WHERE href ~ '[?&][a-z_]+=dsgvo-export([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kundenportal(?=[&#]|$)', '\1customer-portal', 'g') WHERE href ~ '[?&][a-z_]+=kundenportal([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)registrieren(?=[&#]|$)', '\1register', 'g') WHERE href ~ '[?&][a-z_]+=registrieren([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)einsendungen(?=[&#]|$)', '\1submissions', 'g') WHERE href ~ '[?&][a-z_]+=einsendungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kundenpreise(?=[&#]|$)', '\1customer-prices', 'g') WHERE href ~ '[?&][a-z_]+=kundenpreise([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)meilensteine(?=[&#]|$)', '\1milestones', 'g') WHERE href ~ '[?&][a-z_]+=meilensteine([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)textvorlagen(?=[&#]|$)', '\1text-templates', 'g') WHERE href ~ '[?&][a-z_]+=textvorlagen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)unterschrift(?=[&#]|$)', '\1signature', 'g') WHERE href ~ '[?&][a-z_]+=unterschrift([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)datenschutz(?=[&#]|$)', '\1privacy', 'g') WHERE href ~ '[?&][a-z_]+=datenschutz([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)mitarbeiter(?=[&#]|$)', '\1employees', 'g') WHERE href ~ '[?&][a-z_]+=mitarbeiter([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)postfaecher(?=[&#]|$)', '\1mailboxes', 'g') WHERE href ~ '[?&][a-z_]+=postfaecher([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)rechtliches(?=[&#]|$)', '\1legal', 'g') WHERE href ~ '[?&][a-z_]+=rechtliches([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)rechtstexte(?=[&#]|$)', '\1legal-texts', 'g') WHERE href ~ '[?&][a-z_]+=rechtstexte([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)abonnements(?=[&#]|$)', '\1subscriptions', 'g') WHERE href ~ '[?&][a-z_]+=abonnements([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)buchhaltung(?=[&#]|$)', '\1accounting', 'g') WHERE href ~ '[?&][a-z_]+=buchhaltung([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)lieferanten(?=[&#]|$)', '\1suppliers', 'g') WHERE href ~ '[?&][a-z_]+=lieferanten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)terminarten(?=[&#]|$)', '\1event-types', 'g') WHERE href ~ '[?&][a-z_]+=terminarten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zeitplanung(?=[&#]|$)', '\1scheduling', 'g') WHERE href ~ '[?&][a-z_]+=zeitplanung([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)konditionen(?=[&#]|$)', '\1conditions', 'g') WHERE href ~ '[?&][a-z_]+=konditionen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)abrechnung(?=[&#]|$)', '\1billing', 'g') WHERE href ~ '[?&][a-z_]+=abrechnung([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)marktplatz(?=[&#]|$)', '\1marketplace', 'g') WHERE href ~ '[?&][a-z_]+=marktplatz([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)rechnungen(?=[&#]|$)', '\1invoices', 'g') WHERE href ~ '[?&][a-z_]+=rechnungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)uebersicht(?=[&#]|$)', '\1overview', 'g') WHERE href ~ '[?&][a-z_]+=uebersicht([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kategorien(?=[&#]|$)', '\1categories', 'g') WHERE href ~ '[?&][a-z_]+=kategorien([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)positionen(?=[&#]|$)', '\1items', 'g') WHERE href ~ '[?&][a-z_]+=positionen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)grunddaten(?=[&#]|$)', '\1basics', 'g') WHERE href ~ '[?&][a-z_]+=grunddaten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)bewegungen(?=[&#]|$)', '\1movements', 'g') WHERE href ~ '[?&][a-z_]+=bewegungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)bestaetigt(?=[&#]|$)', '\1confirmed', 'g') WHERE href ~ '[?&][a-z_]+=bestaetigt([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)auftraege(?=[&#]|$)', '\1orders', 'g') WHERE href ~ '[?&][a-z_]+=auftraege([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)betreiber(?=[&#]|$)', '\1operator', 'g') WHERE href ~ '[?&][a-z_]+=betreiber([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)dokumente(?=[&#]|$)', '\1documents', 'g') WHERE href ~ '[?&][a-z_]+=dokumente([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)einladung(?=[&#]|$)', '\1invitation', 'g') WHERE href ~ '[?&][a-z_]+=einladung([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)entwuerfe(?=[&#]|$)', '\1drafts', 'g') WHERE href ~ '[?&][a-z_]+=entwuerfe([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)formulare(?=[&#]|$)', '\1forms', 'g') WHERE href ~ '[?&][a-z_]+=formulare([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)mahnungen(?=[&#]|$)', '\1reminders', 'g') WHERE href ~ '[?&][a-z_]+=mahnungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)rueckkehr(?=[&#]|$)', '\1return', 'g') WHERE href ~ '[?&][a-z_]+=rueckkehr([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zahlungen(?=[&#]|$)', '\1payments', 'g') WHERE href ~ '[?&][a-z_]+=zahlungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)buchungen(?=[&#]|$)', '\1bookings', 'g') WHERE href ~ '[?&][a-z_]+=buchungen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)protokoll(?=[&#]|$)', '\1log', 'g') WHERE href ~ '[?&][a-z_]+=protokoll([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)debitoren(?=[&#]|$)', '\1debtors', 'g') WHERE href ~ '[?&][a-z_]+=debitoren([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)allgemein(?=[&#]|$)', '\1general', 'g') WHERE href ~ '[?&][a-z_]+=allgemein([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)anfragen(?=[&#]|$)', '\1requests', 'g') WHERE href ~ '[?&][a-z_]+=anfragen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)angebote(?=[&#]|$)', '\1quotes', 'g') WHERE href ~ '[?&][a-z_]+=angebote([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)lizenzen(?=[&#]|$)', '\1licenses', 'g') WHERE href ~ '[?&][a-z_]+=lizenzen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)projekte(?=[&#]|$)', '\1projects', 'g') WHERE href ~ '[?&][a-z_]+=projekte([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)widerruf(?=[&#]|$)', '\1withdrawal', 'g') WHERE href ~ '[?&][a-z_]+=widerruf([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)abnahmen(?=[&#]|$)', '\1acceptances', 'g') WHERE href ~ '[?&][a-z_]+=abnahmen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)analysen(?=[&#]|$)', '\1analyses', 'g') WHERE href ~ '[?&][a-z_]+=analysen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)finanzen(?=[&#]|$)', '\1finance', 'g') WHERE href ~ '[?&][a-z_]+=finanzen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kalender(?=[&#]|$)', '\1calendar', 'g') WHERE href ~ '[?&][a-z_]+=kalender([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)vorlagen(?=[&#]|$)', '\1templates', 'g') WHERE href ~ '[?&][a-z_]+=vorlagen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)probleme(?=[&#]|$)', '\1problems', 'g') WHERE href ~ '[?&][a-z_]+=probleme([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)freigabe(?=[&#]|$)', '\1approval', 'g') WHERE href ~ '[?&][a-z_]+=freigabe([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kontakte(?=[&#]|$)', '\1contacts', 'g') WHERE href ~ '[?&][a-z_]+=kontakte([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)absender(?=[&#]|$)', '\1sender', 'g') WHERE href ~ '[?&][a-z_]+=absender([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)artikel(?=[&#]|$)', '\1articles', 'g') WHERE href ~ '[?&][a-z_]+=artikel([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)termine(?=[&#]|$)', '\1bookings', 'g') WHERE href ~ '[?&][a-z_]+=termine([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)steuern(?=[&#]|$)', '\1taxes', 'g') WHERE href ~ '[?&][a-z_]+=steuern([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)verlauf(?=[&#]|$)', '\1history', 'g') WHERE href ~ '[?&][a-z_]+=verlauf([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)modelle(?=[&#]|$)', '\1models', 'g') WHERE href ~ '[?&][a-z_]+=modelle([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)archiv(?=[&#]|$)', '\1archive', 'g') WHERE href ~ '[?&][a-z_]+=archiv([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)belege(?=[&#]|$)', '\1expenses', 'g') WHERE href ~ '[?&][a-z_]+=belege([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)briefe(?=[&#]|$)', '\1letters', 'g') WHERE href ~ '[?&][a-z_]+=briefe([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)buchen(?=[&#]|$)', '\1book', 'g') WHERE href ~ '[?&][a-z_]+=buchen([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)kunden(?=[&#]|$)', '\1customers', 'g') WHERE href ~ '[?&][a-z_]+=kunden([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)pakete(?=[&#]|$)', '\1packages', 'g') WHERE href ~ '[?&][a-z_]+=pakete([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)termin(?=[&#]|$)', '\1appointment', 'g') WHERE href ~ '[?&][a-z_]+=termin([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)felder(?=[&#]|$)', '\1fields', 'g') WHERE href ~ '[?&][a-z_]+=felder([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)zeiten(?=[&#]|$)', '\1times', 'g') WHERE href ~ '[?&][a-z_]+=zeiten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)inhalt(?=[&#]|$)', '\1content', 'g') WHERE href ~ '[?&][a-z_]+=inhalt([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)menues(?=[&#]|$)', '\1menus', 'g') WHERE href ~ '[?&][a-z_]+=menues([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)beleg(?=[&#]|$)', '\1receipt', 'g') WHERE href ~ '[?&][a-z_]+=beleg([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)datei(?=[&#]|$)', '\1file', 'g') WHERE href ~ '[?&][a-z_]+=datei([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)hilfe(?=[&#]|$)', '\1help', 'g') WHERE href ~ '[?&][a-z_]+=hilfe([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)lager(?=[&#]|$)', '\1inventory', 'g') WHERE href ~ '[?&][a-z_]+=lager([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)liste(?=[&#]|$)', '\1list', 'g') WHERE href ~ '[?&][a-z_]+=liste([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)daten(?=[&#]|$)', '\1data', 'g') WHERE href ~ '[?&][a-z_]+=daten([&#]|$)';
UPDATE notifications SET href = regexp_replace(href, '([?&][a-z_]+=)alle(?=[&#]|$)', '\1all', 'g') WHERE href ~ '[?&][a-z_]+=alle([&#]|$)';

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_create_booking(p_tenant_id uuid, p_event_type_id uuid, p_starts_at timestamp with time zone, p_ends_at timestamp with time zone, p_timezone text, p_guest_name text, p_guest_email text, p_guest_phone text, p_guest_company text, p_notes text, p_answers jsonb, p_cancel_token_hash bytea, p_host_user_id uuid)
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_cancel_booking_by_token(p_token_hash bytea, p_reason text)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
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
END $function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_submit_form(p_tenant_id uuid, p_form_id uuid, p_schema_version integer, p_data jsonb, p_is_spam boolean, p_consent_given boolean, p_consent_text text, p_source_url text, p_referrer text, p_mapped_name text, p_mapped_email text, p_mapped_phone text, p_mapped_company text, p_mapped_subject text, p_mapped_message text)
 RETURNS TABLE(submission_id uuid, customer_id uuid, request_id uuid, status text)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
  v_form record;
  v_customer_id uuid;
  v_contact_id uuid;
  v_request_id uuid;
  v_sub_id uuid;
  v_owner_id uuid;
  v_status text;
  v_first text;
  v_last text;
  v_kind text;
  v_display text;
  v_req_title text;
  v_req_desc text;
BEGIN
  SELECT * INTO v_form
  FROM web_forms
  WHERE tenant_id = p_tenant_id AND id = p_form_id AND active = true;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'form_not_found';
  END IF;

  v_status := CASE WHEN p_is_spam THEN 'spam' ELSE 'new' END;

  IF NOT p_is_spam AND v_form.create_request AND btrim(COALESCE(p_mapped_email, '')) <> '' THEN
    -- Bestandskunde oder Kontakt über E-Mail finden.
    SELECT ct.customer_id, ct.id INTO v_customer_id, v_contact_id
    FROM contacts ct
    JOIN customers c ON c.tenant_id = ct.tenant_id AND c.id = ct.customer_id
    WHERE ct.tenant_id = p_tenant_id
      AND c.archived_at IS NULL
      AND lower(ct.email) = lower(btrim(p_mapped_email))
    ORDER BY ct.created_at ASC
    LIMIT 1;

    IF v_customer_id IS NULL THEN
      SELECT c.id INTO v_customer_id
      FROM customers c
      WHERE c.tenant_id = p_tenant_id
        AND c.archived_at IS NULL
        AND lower(c.email) = lower(btrim(p_mapped_email))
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

    IF v_customer_id IS NULL THEN
      v_first := COALESCE(NULLIF(split_part(btrim(COALESCE(p_mapped_name, '')), ' ', 1), ''), 'Website');
      v_last := COALESCE(NULLIF(btrim(substr(btrim(COALESCE(p_mapped_name, '')), length(v_first) + 1)), ''), 'Anfrage');
      IF btrim(COALESCE(p_mapped_company, '')) <> '' THEN
        v_kind := 'organization';
        v_display := btrim(p_mapped_company);
      ELSE
        v_kind := 'person';
        v_display := COALESCE(NULLIF(btrim(COALESCE(p_mapped_name, '')), ''), btrim(p_mapped_email));
      END IF;

      INSERT INTO customers (tenant_id, kind, display_name, email, phone, crm_profile)
      VALUES (p_tenant_id, v_kind, v_display, btrim(p_mapped_email), COALESCE(btrim(p_mapped_phone), ''), jsonb_build_object('customerType', 'lead'))
      RETURNING id INTO v_customer_id;

      INSERT INTO contacts (tenant_id, customer_id, customer_kind, first_name, last_name, email, phone, role)
      VALUES (p_tenant_id, v_customer_id, v_kind, v_first, v_last, btrim(p_mapped_email), COALESCE(btrim(p_mapped_phone), ''), 'admin')
      RETURNING id INTO v_contact_id;
    END IF;

    IF v_customer_id IS NOT NULL AND v_contact_id IS NOT NULL THEN
      v_req_title := COALESCE(NULLIF(btrim(COALESCE(p_mapped_subject, '')), ''), 'Website-Anfrage: ' || v_form.title);
      v_req_desc := COALESCE(NULLIF(btrim(COALESCE(p_mapped_message, '')), ''), p_data::text);
      IF btrim(COALESCE(p_source_url, '')) <> '' THEN
        v_req_desc := v_req_desc || E'\n\nQuelle: ' || btrim(p_source_url);
      END IF;

      INSERT INTO requests (tenant_id, customer_id, contact_id, title, description)
      VALUES (p_tenant_id, v_customer_id, v_contact_id, left(v_req_title, 200), left(v_req_desc, 5000))
      RETURNING id INTO v_request_id;
    END IF;
  END IF;

  INSERT INTO web_form_submissions (
    tenant_id, form_id, customer_id, request_id, schema_version,
    data, consent_given, consent_text, source_url, referrer, status
  )
  VALUES (
    p_tenant_id, p_form_id, v_customer_id, v_request_id, p_schema_version,
    COALESCE(p_data, '{}'::jsonb), p_consent_given, COALESCE(p_consent_text, ''),
    COALESCE(p_source_url, ''), COALESCE(p_referrer, ''), v_status
  )
  RETURNING id INTO v_sub_id;

  IF NOT p_is_spam THEN
    SELECT user_id INTO v_owner_id FROM memberships WHERE tenant_id = p_tenant_id ORDER BY (role = 'owner') DESC LIMIT 1;
    IF v_owner_id IS NOT NULL THEN
      INSERT INTO audit_events (tenant_id, actor_user_id, action, object_type, object_id)
      VALUES (p_tenant_id, v_owner_id, 'form.submitted', 'web_form', p_form_id);
    END IF;

    PERFORM notify_tenant_staff(
      p_tenant_id,
      'form.submitted',
      'Neue Formular-Anfrage: ' || v_form.title,
      COALESCE(NULLIF(btrim(COALESCE(p_mapped_name, '')), ''), btrim(COALESCE(p_mapped_email, 'Website-Besucher'))),
      '/formulare'
    );
  END IF;

  RETURN QUERY SELECT v_sub_id, v_customer_id, v_request_id, v_status;
END $function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.public_reschedule_booking(p_token_hash bytea, p_new_starts_at timestamp with time zone, p_new_ends_at timestamp with time zone, p_host_user_id uuid)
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
