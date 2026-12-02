-- +goose Up
-- M17: Dynamischer Formular-Builder & gecachte Public-Schema-API mit direkter Übergabe in Manduo-Anfragen.

CREATE TABLE web_forms (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
  title text NOT NULL CHECK (btrim(title) <> ''),
  description text NOT NULL DEFAULT '',
  submit_label text NOT NULL DEFAULT 'Anfrage absenden',
  success_message text NOT NULL DEFAULT 'Vielen Dank! Deine Anfrage ist bei uns eingegangen.',
  redirect_url text NOT NULL DEFAULT '',
  create_request boolean NOT NULL DEFAULT true,
  fields jsonb NOT NULL DEFAULT '[]',
  honeypot_field text NOT NULL DEFAULT '_website',
  allowed_origins text[] NOT NULL DEFAULT '{}',
  schema_version integer NOT NULL DEFAULT 1,
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, slug)
);

ALTER TABLE web_forms ENABLE ROW LEVEL SECURITY;
ALTER TABLE web_forms FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON web_forms
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON web_forms TO manduo_app;

CREATE TABLE web_form_submissions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  form_id uuid NOT NULL,
  customer_id uuid,
  request_id uuid,
  schema_version integer NOT NULL DEFAULT 1,
  data jsonb NOT NULL DEFAULT '{}',
  consent_given boolean NOT NULL DEFAULT false,
  consent_text text NOT NULL DEFAULT '',
  source_url text NOT NULL DEFAULT '',
  referrer text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'reviewed', 'spam', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, form_id) REFERENCES web_forms (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE SET NULL
);

CREATE INDEX web_form_submissions_form ON web_form_submissions (tenant_id, form_id, created_at DESC);

ALTER TABLE web_form_submissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE web_form_submissions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON web_form_submissions
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON web_form_submissions TO manduo_app;

-- Öffentliches Laden eines aktiven Formular-Schemas für das Website-SDK (ohne Mandantensitzung).
-- +goose StatementBegin
CREATE FUNCTION public_get_form(p_tenant_slug text, p_form_slug text)
RETURNS TABLE (
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  accent text,
  form_id uuid,
  slug text,
  title text,
  description text,
  submit_label text,
  success_message text,
  redirect_url text,
  fields jsonb,
  honeypot_field text,
  allowed_origins text[],
  schema_version integer,
  updated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.id,
    t.slug,
    t.name,
    COALESCE(NULLIF(t.brand_accent, ''), '#0052CC'),
    f.id,
    f.slug,
    f.title,
    f.description,
    f.submit_label,
    f.success_message,
    f.redirect_url,
    f.fields,
    f.honeypot_field,
    f.allowed_origins,
    f.schema_version,
    f.updated_at
  FROM tenants t
  JOIN web_forms f ON f.tenant_id = t.id
  WHERE t.slug = lower(btrim(p_tenant_slug))
    AND f.slug = lower(btrim(p_form_slug))
    AND f.active = true
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_get_form(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_get_form(text, text) TO manduo_app;

-- Öffentliche Formular-Einsendung inkl. Spam-Filter, automatischer Kunden-/Kontakt-Zuordnung & Manduo-Anfrage.
-- +goose StatementBegin
CREATE FUNCTION public_submit_form(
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
REVOKE ALL ON FUNCTION public_submit_form(uuid, uuid, integer, jsonb, boolean, boolean, text, text, text, text, text, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_submit_form(uuid, uuid, integer, jsonb, boolean, boolean, text, text, text, text, text, text, text, text, text) TO manduo_app;

-- +goose Down
DROP FUNCTION public_submit_form(uuid, uuid, integer, jsonb, boolean, boolean, text, text, text, text, text, text, text, text, text);
DROP FUNCTION public_get_form(text, text);
DROP TABLE web_form_submissions;
DROP TABLE web_forms;
