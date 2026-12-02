-- +goose Up
-- Managed Service Druckservice (PLAN §12a, M20): Einstellungen, Umschläge und Portotabelle.
-- Druckaufträge und Gateways folgen in eigenen Migrationen.

-- Artikel mandantengenau referenzieren (Artikel eines anderen Mandanten sind ausgeschlossen).
CREATE UNIQUE INDEX articles_tenant_id_key ON articles (tenant_id, id);

CREATE TABLE print_settings (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id),
  paper_gsm integer NOT NULL DEFAULT 80 CHECK (paper_gsm BETWEEN 40 AND 300),
  sheet_thickness_um integer NOT NULL DEFAULT 100 CHECK (sheet_thickness_um BETWEEN 40 AND 500),
  ink_bw_article_id uuid,
  ink_color_article_id uuid,
  paper_article_id uuid,
  invoice_article_s_id uuid,
  invoice_article_k_id uuid,
  invoice_article_g_id uuid,
  invoice_article_m_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, ink_bw_article_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, ink_color_article_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, paper_article_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_article_s_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_article_k_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_article_g_id) REFERENCES articles (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_article_m_id) REFERENCES articles (tenant_id, id)
);

CREATE TABLE print_envelopes (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  length_mm integer NOT NULL CHECK (length_mm BETWEEN 50 AND 500),
  width_mm integer NOT NULL CHECK (width_mm BETWEEN 50 AND 500),
  -- Gewicht in Milligramm, damit 4,5 g genau bleiben.
  weight_mg integer NOT NULL CHECK (weight_mg BETWEEN 0 AND 200000),
  -- Gefaltete Blätter liegen in mehreren Lagen (DIN lang: 3), ungefaltete in einer.
  fold_layers integer NOT NULL DEFAULT 1 CHECK (fold_layers BETWEEN 1 AND 4),
  max_sheets integer CHECK (max_sheets > 0),
  article_id uuid,
  position integer NOT NULL DEFAULT 0,
  FOREIGN KEY (tenant_id, article_id) REFERENCES articles (tenant_id, id)
);
CREATE INDEX print_envelopes_tenant ON print_envelopes (tenant_id, position);

-- Porto je Format bzw. Zusatzleistung mit Gültigkeitsbeginn; der jeweils jüngste gültige Satz zählt.
CREATE TABLE postage_rates (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  kind text NOT NULL CHECK (kind IN ('letter', 'service')),
  code text NOT NULL CHECK (code ~ '^[a-z][a-z0-9_]{0,39}$'),
  label text NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
  size text CHECK (size IN ('S', 'K', 'G', 'M')),
  max_weight_g integer CHECK (max_weight_g > 0),
  min_length_mm integer NOT NULL DEFAULT 0,
  max_length_mm integer,
  min_width_mm integer NOT NULL DEFAULT 0,
  max_width_mm integer,
  max_height_mm numeric(4,1),
  price_cents integer NOT NULL CHECK (price_cents >= 0),
  valid_from date NOT NULL,
  UNIQUE (tenant_id, code, valid_from),
  CHECK (kind = 'service' OR (size IS NOT NULL AND max_weight_g IS NOT NULL
    AND max_length_mm IS NOT NULL AND max_width_mm IS NOT NULL AND max_height_mm IS NOT NULL))
);

ALTER TABLE print_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_settings FORCE ROW LEVEL SECURITY;
ALTER TABLE print_envelopes ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_envelopes FORCE ROW LEVEL SECURITY;
ALTER TABLE postage_rates ENABLE ROW LEVEL SECURITY;
ALTER TABLE postage_rates FORCE ROW LEVEL SECURITY;

-- Lesen dürfen Verwaltung und Portal (Preisberechnung), ändern nur die Verwaltung.
CREATE POLICY print_settings_read ON print_settings FOR SELECT USING (tenant_id = app_tenant_id());
CREATE POLICY print_settings_write ON print_settings FOR ALL
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY print_envelopes_read ON print_envelopes FOR SELECT USING (tenant_id = app_tenant_id());
CREATE POLICY print_envelopes_write ON print_envelopes FOR ALL
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY postage_rates_read ON postage_rates FOR SELECT USING (tenant_id = app_tenant_id());
CREATE POLICY postage_rates_write ON postage_rates FOR ALL
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE ON print_settings TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON print_envelopes TO manduo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON postage_rates TO manduo_app;

-- +goose Down
DROP TABLE postage_rates;
DROP TABLE print_envelopes;
DROP TABLE print_settings;
DROP INDEX articles_tenant_id_key;
