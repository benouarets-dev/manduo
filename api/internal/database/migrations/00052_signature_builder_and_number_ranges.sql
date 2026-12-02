-- +goose Up
ALTER TABLE documents
  ADD COLUMN signable boolean NOT NULL DEFAULT false,
  ADD COLUMN signature_fields jsonb NOT NULL DEFAULT '[]';

GRANT UPDATE (signable, signature_fields) ON documents TO manduo_app;

-- Prüft im Portal-Kontext, ob der aktive Kontakt freigabeberechtigt ist.
CREATE FUNCTION app_contact_approver() RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
  SELECT EXISTS (
    SELECT 1 FROM contacts
    WHERE tenant_id = app_tenant_id()
      AND customer_id = app_customer_id()
      AND user_id = app_user_id()
      AND status = 'active'
      AND approver = true
  )
$$;
REVOKE ALL ON FUNCTION app_contact_approver() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_contact_approver() TO manduo_app;

-- Hilfsfunktionen (SECURITY DEFINER) verhindern zyklische RLS-Rekursion zwischen documents und docuseal_submissions.
CREATE FUNCTION document_has_portal_signature(doc_tenant uuid, doc_id uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
  SELECT EXISTS (
    SELECT 1 FROM docuseal_submissions s
    WHERE s.tenant_id = doc_tenant
      AND s.document_id = doc_id
      AND s.status IN ('pending', 'partially_signed', 'completed')
  )
$$;
REVOKE ALL ON FUNCTION document_has_portal_signature(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION document_has_portal_signature(uuid, uuid) TO manduo_app;

CREATE FUNCTION document_is_signable(doc_tenant uuid, doc_id uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
  SELECT COALESCE((
    SELECT d.signable FROM documents d
    WHERE d.tenant_id = doc_tenant AND d.id = doc_id
  ), false)
$$;
REVOKE ALL ON FUNCTION document_is_signable(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION document_is_signable(uuid, uuid) TO manduo_app;

-- Signierbare Dokumente sind immer intern und werden im Portal nur bei aktiver oder
-- abgeschlossener Signaturanfrage und ausschließlich für freigabeberechtigte Kontakte sichtbar.
DROP POLICY no_internal ON documents;
CREATE POLICY no_internal ON documents AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (archived_at IS NULL AND (
    (NOT signable AND (
      visibility = 'customer' OR (visibility = 'contacts' AND EXISTS (
        SELECT 1 FROM document_access a WHERE a.tenant_id = documents.tenant_id AND a.document_id = documents.id
      ))
    ))
    OR
    (signable AND app_contact_approver() AND document_has_portal_signature(documents.tenant_id, documents.id))
  ))
);

DROP POLICY tenant ON docuseal_submissions;
CREATE POLICY tenant ON docuseal_submissions
  USING (
    tenant_id = app_tenant_id() AND (
      app_customer_id() IS NULL OR (
        customer_id = app_customer_id() AND (
          app_contact_approver() OR NOT document_is_signable(docuseal_submissions.tenant_id, docuseal_submissions.document_id)
        )
      )
    )
  )
  WITH CHECK (
    tenant_id = app_tenant_id() AND (
      app_customer_id() IS NULL OR (
        customer_id = app_customer_id() AND provider = 'manduo' AND (
          app_contact_approver() OR NOT document_is_signable(docuseal_submissions.tenant_id, docuseal_submissions.document_id)
        )
      )
    )
  );

-- Konfigurierbare Nummernkreise je Mandant mit dynamischen Platzhaltern ({JAHR}, {JAHR2}, {MONAT}, {TAG}, {NR}, {NR:4}).
CREATE TABLE number_ranges (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  kind text NOT NULL CHECK (kind IN (
    'customer', 'quote', 'order', 'project', 'invoice', 'credit_note',
    'cancellation', 'delivery_note', 'reminder', 'ticket', 'letter', 'withdrawal'
  )),
  pattern text NOT NULL CHECK (btrim(pattern) <> ''),
  min_digits integer NOT NULL DEFAULT 4 CHECK (min_digits BETWEEN 1 AND 8),
  next_value integer NOT NULL DEFAULT 1 CHECK (next_value >= 1),
  reset_period text NOT NULL DEFAULT 'yearly' CHECK (reset_period IN ('never', 'yearly', 'monthly')),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, kind)
);

ALTER TABLE number_ranges ENABLE ROW LEVEL SECURITY;
ALTER TABLE number_ranges FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON number_ranges
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON number_ranges TO manduo_app;

-- +goose Down
DROP TABLE number_ranges;
DROP POLICY tenant ON docuseal_submissions;
CREATE POLICY tenant ON docuseal_submissions
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND provider = 'manduo')));
DROP POLICY no_internal ON documents;
CREATE POLICY no_internal ON documents AS RESTRICTIVE USING (
  app_customer_id() IS NULL OR (archived_at IS NULL AND (
    visibility = 'customer' OR (visibility = 'contacts' AND EXISTS (
      SELECT 1 FROM document_access a WHERE a.tenant_id = documents.tenant_id AND a.document_id = documents.id
    ))
  ))
);
REVOKE ALL ON FUNCTION document_is_signable(uuid, uuid) FROM manduo_app;
DROP FUNCTION document_is_signable(uuid, uuid);
REVOKE ALL ON FUNCTION document_has_portal_signature(uuid, uuid) FROM manduo_app;
DROP FUNCTION document_has_portal_signature(uuid, uuid);
REVOKE ALL ON FUNCTION app_contact_approver() FROM manduo_app;
DROP FUNCTION app_contact_approver();
ALTER TABLE documents DROP COLUMN signature_fields, DROP COLUMN signable;
