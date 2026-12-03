-- +goose Up
-- Druck-Gateways: Lastverteilung über alle passenden Drucker, Umbuchen bei Fehlern und Ausfall,
-- Dashboard-Zugang per TOTP (Vertrag: proto/manduo/printgateway/v1/gateway.proto).

-- Parallelität und Fähigkeiten aus dem Hello; ältere Gateways melden nichts (ein Auftrag).
ALTER TABLE print_gateways
  ADD COLUMN max_parallel_jobs integer NOT NULL DEFAULT 1 CHECK (max_parallel_jobs BETWEEN 1 AND 64),
  ADD COLUMN capabilities text[] NOT NULL DEFAULT '{}';

-- Bei gleicher Auslastung bekommt der am längsten unbenutzte Drucker den nächsten Auftrag.
ALTER TABLE print_printers ADD COLUMN last_assigned_at timestamptz;

-- Versuchsverlauf: An welchem Drucker ist ein Auftrag gescheitert oder wurde umgebucht.
CREATE TABLE print_job_attempts (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL,
  job_id uuid NOT NULL,
  gateway_id uuid NOT NULL,
  printer_id text NOT NULL,
  result text NOT NULL CHECK (result IN ('failed', 'rejected', 'rebooked')),
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, job_id) REFERENCES print_jobs (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX print_job_attempts_job ON print_job_attempts (tenant_id, job_id);

ALTER TABLE print_job_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_job_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY print_job_attempts_staff ON print_job_attempts
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON print_job_attempts TO manduo_app;

-- Dashboard-Zugänge: TOTP-Schlüssel, nur versiegelt gespeichert; Entziehen löscht die Zeile.
CREATE TABLE print_gateway_dashboard_keys (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  gateway_id uuid NOT NULL,
  label text NOT NULL CHECK (length(label) BETWEEN 1 AND 80),
  secret_sealed bytea NOT NULL,
  digits integer NOT NULL DEFAULT 6 CHECK (digits IN (6, 8)),
  period_seconds integer NOT NULL DEFAULT 30 CHECK (period_seconds BETWEEN 15 AND 120),
  algorithm text NOT NULL DEFAULT 'SHA1' CHECK (algorithm IN ('SHA1', 'SHA256', 'SHA512')),
  created_by text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, gateway_id) REFERENCES print_gateways (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX print_gateway_dashboard_keys_gateway ON print_gateway_dashboard_keys (tenant_id, gateway_id);

ALTER TABLE print_gateway_dashboard_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_gateway_dashboard_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY print_gateway_dashboard_keys_staff ON print_gateway_dashboard_keys
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, DELETE ON print_gateway_dashboard_keys TO manduo_app;

-- +goose Down
DROP TABLE print_gateway_dashboard_keys;
DROP TABLE print_job_attempts;
ALTER TABLE print_printers DROP COLUMN last_assigned_at;
