-- +goose Up
-- Laufzeit und Kündigungsfrist eines Vertrags (eines Dokuments, ob in Manduo verfasst oder
-- hochgeladen). end_date ist das Ende der laufenden Periode; bei automatischer Verlängerung
-- schiebt der Worker es um renewal_months weiter.
CREATE TABLE contract_terms (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  document_id uuid NOT NULL,
  start_date date NOT NULL,
  end_date date,
  renewal_months integer NOT NULL DEFAULT 0 CHECK (renewal_months BETWEEN 0 AND 120),
  notice_period integer NOT NULL DEFAULT 0 CHECK (notice_period BETWEEN 0 AND 365),
  notice_unit text NOT NULL DEFAULT 'months' CHECK (notice_unit IN ('days', 'weeks', 'months')),
  reminder_days integer NOT NULL DEFAULT 30 CHECK (reminder_days BETWEEN 0 AND 365),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cancelled', 'ended')),
  cancelled_at timestamptz,
  note text NOT NULL DEFAULT '' CHECK (length(note) <= 2000),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, document_id),
  FOREIGN KEY (tenant_id, document_id) REFERENCES documents (tenant_id, id) ON DELETE CASCADE,
  CHECK (end_date IS NULL OR end_date >= start_date),
  CHECK (renewal_months = 0 OR end_date IS NOT NULL)
);
CREATE INDEX contract_terms_end ON contract_terms (tenant_id, end_date) WHERE status = 'active';

ALTER TABLE contract_terms ENABLE ROW LEVEL SECURITY;
ALTER TABLE contract_terms FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON contract_terms USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON contract_terms TO manduo_app;

-- +goose Down
DROP TABLE contract_terms;
