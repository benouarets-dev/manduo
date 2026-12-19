-- +goose Up
-- Offene Eingangsrechnungen: Skonto (Satz in Basispunkten, 200 = 2 %, und Frist) sowie eingegangene
-- Mahnungen zu einer Ausgabe. Eine Mahnung verschiebt die Fälligkeit; Mahngebühren werden als
-- eigene Ausgabe gebucht, damit die ursprüngliche Rechnung unverändert bleibt.
ALTER TABLE expenses
  ADD COLUMN discount_rate integer NOT NULL DEFAULT 0 CHECK (discount_rate BETWEEN 0 AND 2000),
  ADD COLUMN discount_until date;

CREATE INDEX expenses_open_due_idx ON expenses (tenant_id, due_date) WHERE status = 'open';

CREATE TABLE expense_dunnings (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  expense_id uuid NOT NULL,
  level smallint NOT NULL DEFAULT 1 CHECK (level BETWEEN 1 AND 9),
  dunning_date date NOT NULL,
  due_date date,
  previous_due_date date,
  fee_cents bigint NOT NULL DEFAULT 0 CHECK (fee_cents >= 0),
  fee_expense_id uuid,
  reference text NOT NULL DEFAULT '' CHECK (char_length(reference) <= 120),
  file_name text NOT NULL DEFAULT '',
  file_mime text NOT NULL DEFAULT '',
  file_data bytea,
  file_key text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, expense_id) REFERENCES expenses (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, fee_expense_id) REFERENCES expenses (tenant_id, id) ON DELETE SET NULL (fee_expense_id)
);
CREATE INDEX expense_dunnings_expense_idx ON expense_dunnings (tenant_id, expense_id);

ALTER TABLE expense_dunnings ENABLE ROW LEVEL SECURITY;
ALTER TABLE expense_dunnings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON expense_dunnings
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON expense_dunnings TO manduo_app;

-- Meldungen zu Ausgaben (fällig, überfällig, Skonto) gehören zur Kategorie Rechnungen & Zahlungen.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notification_category(kind text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE split_part(kind, '.', 1)
    WHEN 'invoice' THEN 'billing' WHEN 'payment' THEN 'billing' WHEN 'bank' THEN 'billing'
    WHEN 'expense' THEN 'billing'
    WHEN 'quote' THEN 'sales' WHEN 'order' THEN 'sales' WHEN 'approval' THEN 'sales'
    WHEN 'contract' THEN 'contracts' WHEN 'docuseal' THEN 'contracts'
    WHEN 'ticket' THEN 'tickets'
    WHEN 'mail' THEN 'mail'
    WHEN 'print' THEN 'print'
    WHEN 'website' THEN 'websites'
    WHEN 'form' THEN 'requests' WHEN 'booking' THEN 'requests'
    ELSE 'system'
  END
$$;
-- +goose StatementEnd

-- Mahnungsdateien dürfen wie Belege in den Objektspeicher.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION app_offload_blob(p_kind text, p_row tid, p_key text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_tenant uuid := app_tenant_id();
  v_table text;
  v_data text;
  v_key text;
  v_count int;
BEGIN
  CASE p_kind
    WHEN 'receipts' THEN v_table := 'expenses'; v_data := 'receipt_data'; v_key := 'receipt_key';
    WHEN 'expense-dunnings' THEN v_table := 'expense_dunnings'; v_data := 'file_data'; v_key := 'file_key';
    WHEN 'documents' THEN v_table := 'document_versions'; v_data := 'content'; v_key := 'content_key';
    WHEN 'letters' THEN v_table := 'business_letters'; v_data := 'pdf_content'; v_key := 'pdf_key';
    WHEN 'delivery-notes' THEN v_table := 'delivery_notes'; v_data := 'pdf_content'; v_key := 'pdf_key';
    WHEN 'reminders' THEN v_table := 'invoice_reminders'; v_data := 'pdf_content'; v_key := 'pdf_key';
    WHEN 'print-uploads' THEN v_table := 'print_jobs'; v_data := 'content'; v_key := 'content_key';
    WHEN 'print-files' THEN v_table := 'print_jobs'; v_data := 'print_file'; v_key := 'print_file_key';
    ELSE RAISE EXCEPTION 'unknown blob kind %', p_kind USING ERRCODE = '22023';
  END CASE;
  IF v_tenant IS NULL OR app_customer_id() IS NOT NULL
     OR p_key !~ ('^' || v_tenant::text || '/' || p_kind || '/[0-9a-f-]{36}\.[0-9a-f]{64}$') THEN
    RAISE EXCEPTION 'blob_forbidden' USING ERRCODE = '42501';
  END IF;
  EXECUTE format('UPDATE %I SET %I = $1, %I = NULL WHERE ctid = $2 AND tenant_id = $3 AND %I IS NULL AND %I IS NOT NULL AND encode(sha256(%I), ''hex'') = $4',
    v_table, v_key, v_data, v_key, v_data, v_data)
    USING p_key, p_row, v_tenant, right(p_key, 64);
  GET DIAGNOSTICS v_count = ROW_COUNT;
  RETURN v_count = 1;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE expense_dunnings;
DROP INDEX expenses_open_due_idx;
ALTER TABLE expenses DROP COLUMN discount_until, DROP COLUMN discount_rate;
