-- +goose Up
-- M10: DSGVO-Betroffenenrechte (Datenexport Art. 15/20, Löschung Art. 17 & Einschränkung Art. 18 mit GoBD-Vorrang).

ALTER TABLE customers
  ADD COLUMN gdpr_restricted_at timestamptz,
  ADD COLUMN gdpr_erased_at timestamptz;

ALTER TABLE contacts
  ADD COLUMN gdpr_restricted_at timestamptz,
  ADD COLUMN gdpr_erased_at timestamptz;

GRANT UPDATE (gdpr_restricted_at, gdpr_erased_at) ON customers, contacts TO manduo_app;

CREATE TABLE gdpr_requests (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  contact_id uuid,
  kind text NOT NULL CHECK (kind IN ('export', 'erasure')),
  status text NOT NULL CHECK (status IN ('pending', 'completed', 'restricted', 'rejected')),
  requested_by_user_id uuid NOT NULL REFERENCES users (id),
  requested_by_role text NOT NULL CHECK (requested_by_role IN ('staff', 'portal')),
  reason text NOT NULL DEFAULT '',
  resolution_note text NOT NULL DEFAULT '',
  retention_until date,
  retention_reasons jsonb NOT NULL DEFAULT '[]',
  anonymized_fields jsonb NOT NULL DEFAULT '[]',
  created_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz,
  processed_by_user_id uuid REFERENCES users (id),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id) ON DELETE SET NULL
);

CREATE INDEX gdpr_requests_customer ON gdpr_requests (tenant_id, customer_id, created_at DESC);

ALTER TABLE gdpr_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE gdpr_requests FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant ON gdpr_requests
  USING (
    tenant_id = app_tenant_id()
    AND (app_customer_id() IS NULL OR customer_id = app_customer_id())
  )
  WITH CHECK (
    tenant_id = app_tenant_id()
    AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND requested_by_role = 'portal'))
  );

GRANT SELECT, INSERT, UPDATE ON gdpr_requests TO manduo_app;

-- +goose Down
DROP TABLE gdpr_requests;
ALTER TABLE contacts DROP COLUMN gdpr_erased_at, DROP COLUMN gdpr_restricted_at;
ALTER TABLE customers DROP COLUMN gdpr_erased_at, DROP COLUMN gdpr_restricted_at;
