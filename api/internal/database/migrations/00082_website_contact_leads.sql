-- +goose Up
-- Neue Kontakte aus Website-Anfragen sind Interessenten. Bestandskontakte behalten ihre Beziehung.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public_submit_form(
  p_tenant_id uuid,
  p_form_id uuid,
  p_schema_version integer,
  p_data jsonb,
  p_is_spam boolean,
  p_consent_given boolean,
  p_consent_text text,
  p_source_url text,
  p_referrer text,
  p_mapped_name text,
  p_mapped_email text,
  p_mapped_phone text,
  p_mapped_company text,
  p_mapped_subject text,
  p_mapped_message text
) RETURNS TABLE (
  submission_id uuid,
  customer_id uuid,
  request_id uuid,
  status text
)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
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
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public_submit_form(
  p_tenant_id uuid,
  p_form_id uuid,
  p_schema_version integer,
  p_data jsonb,
  p_is_spam boolean,
  p_consent_given boolean,
  p_consent_text text,
  p_source_url text,
  p_referrer text,
  p_mapped_name text,
  p_mapped_email text,
  p_mapped_phone text,
  p_mapped_company text,
  p_mapped_subject text,
  p_mapped_message text
) RETURNS TABLE (
  submission_id uuid,
  customer_id uuid,
  request_id uuid,
  status text
)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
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

      INSERT INTO customers (tenant_id, kind, display_name, email, phone)
      VALUES (p_tenant_id, v_kind, v_display, btrim(p_mapped_email), COALESCE(btrim(p_mapped_phone), ''))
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
END $$;
-- +goose StatementEnd
