-- +goose Up
-- Druckservice als Pay-as-you-go: Endkunden kaufen Guthaben auf dem Marktplatz, Druckaufträge
-- verbrauchen es. Guthaben ist netto in Cent, wie die Artikelpreise.

-- Guthabenpakete, die der Mandant auf dem Marktplatz anbietet (Preis kommt aus dem Artikel).
CREATE TABLE print_credit_packs (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  article_id uuid NOT NULL,
  credit_cents bigint NOT NULL CHECK (credit_cents > 0 AND credit_cents <= 10000000),
  active boolean NOT NULL DEFAULT true,
  position integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, id),
  FOREIGN KEY (tenant_id, article_id) REFERENCES articles (tenant_id, id)
);

-- Käufe: Rechnung zuerst, gutgeschrieben wird nach Zahlung.
CREATE TABLE print_credit_orders (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  pack_id uuid NOT NULL,
  name text NOT NULL,
  credit_cents bigint NOT NULL CHECK (credit_cents > 0),
  invoice_id uuid,
  status text NOT NULL DEFAULT 'payment' CHECK (status IN ('payment', 'credited', 'cancelled')),
  requested_by uuid NOT NULL REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  credited_at timestamptz,
  UNIQUE (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, pack_id) REFERENCES print_credit_packs (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES invoices (tenant_id, customer_id, id)
);
CREATE INDEX print_credit_orders_customer ON print_credit_orders (tenant_id, customer_id, created_at DESC);

-- Kontostand je Kunde; die Prüfung verhindert ein negatives Guthaben auch bei gleichzeitigen Aufträgen.
CREATE TABLE print_credit_balances (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  balance_cents bigint NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, customer_id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id)
);

-- Kontobewegungen (nur anfügen): Kauf, Druckauftrag, Erstattung, Korrektur.
CREATE TABLE print_credit_ledger (
  id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  customer_id uuid NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents <> 0),
  balance_after_cents bigint NOT NULL CHECK (balance_after_cents >= 0),
  kind text NOT NULL CHECK (kind IN ('purchase', 'job', 'refund', 'adjustment')),
  order_id uuid,
  reference text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers (tenant_id, id),
  FOREIGN KEY (tenant_id, order_id) REFERENCES print_credit_orders (tenant_id, id)
);
CREATE INDEX print_credit_ledger_customer ON print_credit_ledger (tenant_id, customer_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX print_credit_ledger_order ON print_credit_ledger (tenant_id, order_id) WHERE kind = 'purchase';

ALTER TABLE print_credit_packs ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_credit_packs FORCE ROW LEVEL SECURITY;
ALTER TABLE print_credit_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_credit_orders FORCE ROW LEVEL SECURITY;
ALTER TABLE print_credit_balances ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_credit_balances FORCE ROW LEVEL SECURITY;
ALTER TABLE print_credit_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_credit_ledger FORCE ROW LEVEL SECURITY;

-- Angebote lesen alle des Mandanten, ändern nur die Verwaltung.
CREATE POLICY print_credit_packs_read ON print_credit_packs FOR SELECT USING (tenant_id = app_tenant_id());
CREATE POLICY print_credit_packs_write ON print_credit_packs FOR ALL
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
-- Käufe, Kontostand und Bewegungen sieht ein Endkunde nur für sich; geschrieben wird im Verwaltungskontext.
CREATE POLICY print_credit_orders_customer ON print_credit_orders
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY print_credit_balances_customer ON print_credit_balances
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
CREATE POLICY print_credit_ledger_customer ON print_credit_ledger
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);

GRANT SELECT, INSERT, UPDATE, DELETE ON print_credit_packs TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON print_credit_orders TO manduo_app;
GRANT SELECT, INSERT, UPDATE ON print_credit_balances TO manduo_app;
GRANT SELECT, INSERT ON print_credit_ledger TO manduo_app;

-- +goose Down
DROP TABLE print_credit_ledger;
DROP TABLE print_credit_balances;
DROP TABLE print_credit_orders;
DROP TABLE print_credit_packs;
