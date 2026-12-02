-- +goose Up
-- Eigene Post: Die Verwaltung druckt Rechnungen und Angebote über ihr Druck-Gateway. Solche
-- Aufträge kosten den Kunden nichts und erscheinen nicht in seinem Portal.
ALTER TABLE print_jobs ADD COLUMN origin text NOT NULL DEFAULT 'portal' CHECK (origin IN ('portal', 'staff'));
ALTER POLICY print_jobs_customer ON print_jobs
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND origin = 'portal')));
ALTER POLICY print_job_events_customer ON print_job_events
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR EXISTS (
    SELECT 1 FROM print_jobs j
    WHERE j.tenant_id = print_job_events.tenant_id AND j.id = print_job_events.job_id
      AND j.customer_id = app_customer_id() AND j.origin = 'portal')));

-- Versandprotokoll von Rechnungen und Angeboten: per E-Mail, per Post oder manuell.
CREATE TABLE document_deliveries (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  document_kind text NOT NULL CHECK (document_kind IN ('invoice', 'quote')),
  document_id uuid NOT NULL,
  channel text NOT NULL CHECK (channel IN ('email', 'post', 'manual')),
  recipient text NOT NULL DEFAULT '',
  sender text NOT NULL DEFAULT '',
  print_job_id uuid,
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, print_job_id) REFERENCES print_jobs (tenant_id, id) ON DELETE SET NULL (print_job_id)
);
CREATE INDEX document_deliveries_document ON document_deliveries (tenant_id, document_kind, document_id, created_at DESC);
ALTER TABLE document_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON document_deliveries
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON document_deliveries TO manduo_app;

-- +goose Down
DROP TABLE document_deliveries;
ALTER POLICY print_job_events_customer ON print_job_events
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR EXISTS (
    SELECT 1 FROM print_jobs j
    WHERE j.tenant_id = print_job_events.tenant_id AND j.id = print_job_events.job_id AND j.customer_id = app_customer_id())));
ALTER POLICY print_jobs_customer ON print_jobs
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));
ALTER TABLE print_jobs DROP COLUMN origin;
