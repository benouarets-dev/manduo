-- +goose Up
-- Druck-Gateways beim Mandanten (Vertrag: proto/manduo/printgateway/v1/gateway.proto).

CREATE TABLE print_gateways (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'revoked')),
  -- Nur Hashes: Kopplungscode (kurzlebig) und Zugangsgeheimnis.
  pairing_code_hash bytea,
  pairing_expires_at timestamptz,
  secret_hash bytea,
  version text NOT NULL DEFAULT '',
  hostname text NOT NULL DEFAULT '',
  last_seen_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX print_gateways_pairing ON print_gateways (pairing_code_hash) WHERE pairing_code_hash IS NOT NULL;

CREATE TABLE print_printers (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  gateway_id uuid NOT NULL,
  printer_id text NOT NULL CHECK (length(printer_id) BETWEEN 1 AND 200),
  name text NOT NULL DEFAULT '',
  uri text NOT NULL DEFAULT '',
  color boolean NOT NULL DEFAULT false,
  duplex boolean NOT NULL DEFAULT false,
  state text NOT NULL DEFAULT 'unknown',
  state_message text NOT NULL DEFAULT '',
  supplies jsonb NOT NULL DEFAULT '{}',
  is_default boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, gateway_id, printer_id),
  FOREIGN KEY (tenant_id, gateway_id) REFERENCES print_gateways (tenant_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX print_printers_default ON print_printers (tenant_id) WHERE is_default;

-- Zuweisung an ein Gateway; die Druckdatei wird dabei einmal erzeugt (Prüfsumme bleibt gleich).
ALTER TABLE print_jobs
  ADD COLUMN gateway_id uuid,
  ADD COLUMN printer_id text,
  ADD COLUMN assigned_at timestamptz,
  ADD COLUMN attempts integer NOT NULL DEFAULT 0,
  ADD COLUMN print_file bytea,
  ADD COLUMN print_sha256 bytea,
  ADD CONSTRAINT print_jobs_gateway_fk FOREIGN KEY (tenant_id, gateway_id) REFERENCES print_gateways (tenant_id, id);

ALTER TABLE print_gateways ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_gateways FORCE ROW LEVEL SECURITY;
ALTER TABLE print_printers ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_printers FORCE ROW LEVEL SECURITY;

-- Nur die Verwaltung des Mandanten; Endkunden sehen keine Gateways.
CREATE POLICY print_gateways_staff ON print_gateways
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY print_printers_staff ON print_printers
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
-- Kopplung und Anmeldung finden das Gateway ohne Mandantenkontext (nur lesen).
CREATE POLICY print_gateways_worker ON print_gateways FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON print_gateways TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON print_printers TO manduo_app;

-- +goose Down
ALTER TABLE print_jobs DROP CONSTRAINT print_jobs_gateway_fk;
ALTER TABLE print_jobs DROP COLUMN gateway_id, DROP COLUMN printer_id, DROP COLUMN assigned_at,
  DROP COLUMN attempts, DROP COLUMN print_file, DROP COLUMN print_sha256;
DROP TABLE print_printers;
DROP TABLE print_gateways;
