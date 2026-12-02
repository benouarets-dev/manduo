-- +goose Up
ALTER TABLE tenants
  ADD COLUMN brand_secondary text NOT NULL DEFAULT '#111827',
  ADD COLUMN brand_logo_data bytea,
  ADD COLUMN brand_logo_mime text NOT NULL DEFAULT '',
  ADD COLUMN brand_website text NOT NULL DEFAULT '',
  ADD COLUMN brand_bank_name text NOT NULL DEFAULT '',
  ADD COLUMN brand_bic text NOT NULL DEFAULT '',
  ADD COLUMN brand_legal_form text NOT NULL DEFAULT 'einzelunternehmen',
  ADD COLUMN brand_owner_label text NOT NULL DEFAULT 'Inhaber/-in:',
  ADD COLUMN brand_owner_name text NOT NULL DEFAULT '',
  ADD COLUMN brand_commercial_register text NOT NULL DEFAULT '',
  ADD COLUMN brand_register_court text NOT NULL DEFAULT '',
  ADD COLUMN brand_sender_line text NOT NULL DEFAULT '',
  ADD COLUMN brand_show_fold_marks boolean NOT NULL DEFAULT true;

GRANT UPDATE (
  brand_secondary,
  brand_logo_data,
  brand_logo_mime,
  brand_website,
  brand_bank_name,
  brand_bic,
  brand_legal_form,
  brand_owner_label,
  brand_owner_name,
  brand_commercial_register,
  brand_register_court,
  brand_sender_line,
  brand_show_fold_marks
) ON tenants TO manduo_app;

CREATE TABLE text_templates (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (btrim(name) <> ''),
  doc_type text NOT NULL CHECK (doc_type IN (
    'quote_header',
    'quote_footer',
    'invoice_header',
    'invoice_footer',
    'reminder_header',
    'reminder_footer',
    'delivery_note_header',
    'delivery_note_footer',
    'letter_body',
    'email_all',
    'email_quote',
    'email_invoice',
    'email_invoice_signature',
    'email_payment_confirmation'
  )),
  body text NOT NULL CHECK (btrim(body) <> ''),
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

CREATE UNIQUE INDEX text_templates_default_per_type
  ON text_templates (tenant_id, doc_type)
  WHERE is_default = true;
CREATE INDEX text_templates_tenant_type ON text_templates (tenant_id, doc_type, name);

ALTER TABLE text_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE text_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON text_templates
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON text_templates TO manduo_app;

CREATE TABLE business_letters (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  batch_id uuid,
  batch_title text NOT NULL DEFAULT '',
  customer_id uuid NOT NULL,
  number text NOT NULL CHECK (btrim(number) <> ''),
  kind text NOT NULL CHECK (kind IN ('single', 'bulk')),
  subject text NOT NULL CHECK (btrim(subject) <> ''),
  salutation text NOT NULL DEFAULT '',
  body text NOT NULL CHECK (btrim(body) <> ''),
  closing text NOT NULL DEFAULT 'Mit freundlichen Grüßen',
  sender_name text NOT NULL DEFAULT '',
  letter_date date NOT NULL DEFAULT current_date,
  our_ref text NOT NULL DEFAULT '',
  visibility text NOT NULL DEFAULT 'internal' CHECK (visibility IN ('internal', 'customer')),
  pdf_content bytea NOT NULL,
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX business_letters_tenant_date ON business_letters (tenant_id, letter_date DESC, id DESC);
CREATE INDEX business_letters_batch ON business_letters (tenant_id, batch_id, id ASC) WHERE batch_id IS NOT NULL;
CREATE INDEX business_letters_customer ON business_letters (tenant_id, customer_id, letter_date DESC);

ALTER TABLE business_letters ENABLE ROW LEVEL SECURITY;
ALTER TABLE business_letters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON business_letters
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR (customer_id = app_customer_id() AND visibility = 'customer')))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, DELETE ON business_letters TO manduo_app;

-- +goose Down
DROP TABLE business_letters, text_templates;
ALTER TABLE tenants
  DROP COLUMN brand_show_fold_marks,
  DROP COLUMN brand_sender_line,
  DROP COLUMN brand_register_court,
  DROP COLUMN brand_commercial_register,
  DROP COLUMN brand_owner_name,
  DROP COLUMN brand_owner_label,
  DROP COLUMN brand_legal_form,
  DROP COLUMN brand_bic,
  DROP COLUMN brand_bank_name,
  DROP COLUMN brand_website,
  DROP COLUMN brand_logo_mime,
  DROP COLUMN brand_logo_data,
  DROP COLUMN brand_secondary;
