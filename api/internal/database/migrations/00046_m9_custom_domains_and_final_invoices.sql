-- +goose Up
-- M14: Schlussrechnungen mit Abschlagsverrechnung und Bauabzugsteuer (§ 48 EStG).
ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type,
  ADD CONSTRAINT invoices_service_date_type CHECK (service_date IS NULL OR type IN ('invoice', 'partial', 'final', 'cancellation', 'credit_note'));

ALTER TABLE invoices
  ADD COLUMN final_settlement jsonb,
  ADD COLUMN withholding_tax_cents bigint NOT NULL DEFAULT 0 CHECK (withholding_tax_cents >= 0);

CREATE TABLE invoice_advance_links (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  final_invoice_id uuid NOT NULL,
  advance_invoice_id uuid NOT NULL,
  PRIMARY KEY (tenant_id, final_invoice_id, advance_invoice_id),
  UNIQUE (tenant_id, advance_invoice_id),
  FOREIGN KEY (tenant_id, final_invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, advance_invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE,
  CHECK (final_invoice_id <> advance_invoice_id)
);

-- M9: Eigene Portal-Domains je Mandant mit TXT- und DNS-Verifikation.
CREATE TABLE tenant_domains (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  host text NOT NULL,
  status text NOT NULL DEFAULT 'pending_txt'
    CHECK (status IN ('pending_txt', 'pending_dns', 'provisioning_tls', 'active', 'degraded', 'disabled')),
  txt_token text NOT NULL,
  txt_verified_at timestamptz,
  dns_verified_at timestamptz,
  tls_provisioned_at timestamptz,
  last_checked_at timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (host)
);
CREATE INDEX tenant_domains_tenant ON tenant_domains (tenant_id, created_at DESC);

ALTER TABLE invoice_advance_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_advance_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON invoice_advance_links
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, DELETE ON invoice_advance_links TO manduo_app;

ALTER TABLE tenant_domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_domains FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tenant_domains
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON tenant_domains TO manduo_app;

-- Öffentliche Host-Auflösung: liefert ausschließlich aktive, verifizierte Portal-Domains.
-- +goose StatementBegin
CREATE FUNCTION resolve_portal_host(want_host text)
RETURNS TABLE (tenant_id uuid, slug text, name text, opngw_organization_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT t.id, t.slug, t.name, t.opngw_organization_id
  FROM tenant_domains d
  JOIN tenants t ON t.id = d.tenant_id
  WHERE d.host = lower(btrim(want_host))
    AND d.status = 'active'
  LIMIT 1;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION resolve_portal_host(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION resolve_portal_host(text) TO manduo_app;

-- +goose Down
REVOKE ALL ON FUNCTION resolve_portal_host(text) FROM PUBLIC;
DROP FUNCTION resolve_portal_host(text);
DROP TABLE tenant_domains;
DROP TABLE invoice_advance_links;
ALTER TABLE invoices
  DROP COLUMN withholding_tax_cents,
  DROP COLUMN final_settlement;
ALTER TABLE invoices DROP CONSTRAINT invoices_service_date_type,
  ADD CONSTRAINT invoices_service_date_type CHECK (service_date IS NULL OR type IN ('invoice', 'partial', 'cancellation', 'credit_note')) NOT VALID;
