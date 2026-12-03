-- +goose Up
-- Dateiinhalte dürfen im Objektspeicher liegen (opngw-Bucket, S3). Neben jeder Inhaltsspalte steht
-- der Objektschlüssel <Mandant>/<Art>/<UUID>.<SHA-256>; genau eines von beiden ist gefüllt. Das
-- GoBD-Archiv der Rechnungen (invoice_documents) bleibt in PostgreSQL.
ALTER TABLE expenses ADD COLUMN receipt_key text;
ALTER TABLE document_versions ADD COLUMN content_key text,
  ALTER COLUMN content DROP NOT NULL,
  ADD CONSTRAINT document_versions_content_stored CHECK (content IS NOT NULL OR content_key IS NOT NULL);
ALTER TABLE business_letters ADD COLUMN pdf_key text,
  ALTER COLUMN pdf_content DROP NOT NULL,
  ADD CONSTRAINT business_letters_pdf_stored CHECK (pdf_content IS NOT NULL OR pdf_key IS NOT NULL);
ALTER TABLE delivery_notes ADD COLUMN pdf_key text,
  ALTER COLUMN pdf_content DROP NOT NULL,
  ADD CONSTRAINT delivery_notes_pdf_stored CHECK (pdf_content IS NOT NULL OR pdf_key IS NOT NULL);
ALTER TABLE invoice_reminders ADD COLUMN pdf_key text,
  ALTER COLUMN pdf_content DROP NOT NULL,
  ADD CONSTRAINT invoice_reminders_pdf_stored CHECK (pdf_content IS NOT NULL OR pdf_key IS NOT NULL);
ALTER TABLE print_jobs ADD COLUMN content_key text, ADD COLUMN print_file_key text;

-- Der Worker zieht vorhandene Inhalte in den Objektspeicher um. Einige dieser Tabellen darf die
-- Anwendung nicht ändern; diese Funktion erlaubt genau einen Schritt: Inhalt des eigenen Mandanten
-- durch den Schlüssel eines Objekts mit derselben Prüfsumme ersetzen.
-- +goose StatementBegin
CREATE FUNCTION app_offload_blob(p_kind text, p_row tid, p_key text) RETURNS boolean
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
REVOKE ALL ON FUNCTION app_offload_blob(text, tid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_offload_blob(text, tid, text) TO manduo_app;

-- +goose Down
DROP FUNCTION app_offload_blob(text, tid, text);
ALTER TABLE print_jobs DROP COLUMN content_key, DROP COLUMN print_file_key;
ALTER TABLE invoice_reminders DROP CONSTRAINT invoice_reminders_pdf_stored, DROP COLUMN pdf_key;
ALTER TABLE delivery_notes DROP CONSTRAINT delivery_notes_pdf_stored, DROP COLUMN pdf_key;
ALTER TABLE business_letters DROP CONSTRAINT business_letters_pdf_stored, DROP COLUMN pdf_key;
ALTER TABLE document_versions DROP CONSTRAINT document_versions_content_stored, DROP COLUMN content_key;
ALTER TABLE expenses DROP COLUMN receipt_key;
