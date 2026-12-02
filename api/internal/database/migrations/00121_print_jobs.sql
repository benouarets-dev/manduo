-- +goose Up
-- Druckaufträge (PLAN §12a): Kunden laden ein PDF hoch, der Preis wird vom Druckguthaben
-- abgebucht. Ablauf: queued → printing → printed → posted; cancelled nur aus queued,
-- failed erstattet das Guthaben.

CREATE TABLE print_jobs (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  requested_by uuid NOT NULL REFERENCES users (id),
  title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
  filename text NOT NULL,
  size_bytes integer NOT NULL CHECK (size_bytes > 0),
  sha256 bytea NOT NULL,
  -- Wird nach Abschluss und Frist gelöscht; Metadaten und Hash bleiben.
  content bytea,
  recipient text NOT NULL CHECK (length(recipient) BETWEEN 1 AND 500),
  pages integer NOT NULL CHECK (pages > 0),
  sheets integer NOT NULL CHECK (sheets > 0),
  duplex boolean NOT NULL,
  color boolean NOT NULL,
  service text NOT NULL DEFAULT '',
  envelope text NOT NULL,
  postal_format text NOT NULL,
  size text NOT NULL CHECK (size IN ('S', 'K', 'G', 'M')),
  weight_g numeric(8,1) NOT NULL,
  total_cents bigint NOT NULL CHECK (total_cents >= 0),
  booking_name text NOT NULL,
  booking_text text NOT NULL,
  -- Interne Einzelkosten zum Zeitpunkt des Auftrags (Nachvollziehbarkeit).
  quote jsonb NOT NULL,
  status text NOT NULL DEFAULT 'queued'
    CHECK (status IN ('queued', 'printing', 'printed', 'posted', 'cancelled', 'failed')),
  status_note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  printing_at timestamptz,
  printed_at timestamptz,
  posted_at timestamptz,
  cancelled_at timestamptz,
  UNIQUE (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id)
);
CREATE INDEX print_jobs_queue ON print_jobs (tenant_id, status, created_at);
CREATE INDEX print_jobs_customer ON print_jobs (tenant_id, customer_id, created_at DESC);

CREATE TABLE print_job_events (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  job_id uuid NOT NULL,
  status text NOT NULL,
  source text NOT NULL CHECK (source IN ('portal', 'staff', 'gateway', 'system')),
  note text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, job_id) REFERENCES print_jobs (tenant_id, id)
);
CREATE INDEX print_job_events_job ON print_job_events (tenant_id, job_id, created_at);

-- Kontobewegungen verweisen auf den Auftrag; je Auftrag höchstens eine Belastung und eine Erstattung.
ALTER TABLE print_credit_ledger ADD COLUMN job_id uuid;
ALTER TABLE print_credit_ledger ADD CONSTRAINT print_credit_ledger_job_fk
  FOREIGN KEY (tenant_id, job_id) REFERENCES print_jobs (tenant_id, id);
CREATE UNIQUE INDEX print_credit_ledger_job_once ON print_credit_ledger (tenant_id, job_id, kind)
  WHERE job_id IS NOT NULL;

ALTER TABLE print_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE print_job_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_job_events FORCE ROW LEVEL SECURITY;

-- Endkunden sehen eigene Aufträge; geschrieben wird im Verwaltungskontext.
CREATE POLICY print_jobs_customer ON print_jobs
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY print_job_events_customer ON print_job_events
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR EXISTS (
    SELECT 1 FROM print_jobs j WHERE j.tenant_id = print_job_events.tenant_id
      AND j.id = print_job_events.job_id AND j.customer_id = app_customer_id())))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON print_jobs TO manduo_app;
GRANT SELECT, INSERT ON print_job_events TO manduo_app;

-- +goose Down
DROP INDEX print_credit_ledger_job_once;
ALTER TABLE print_credit_ledger DROP CONSTRAINT print_credit_ledger_job_fk;
ALTER TABLE print_credit_ledger DROP COLUMN job_id;
DROP TABLE print_job_events;
DROP TABLE print_jobs;
