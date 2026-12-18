-- +goose Up
-- Zahlungsbuch für die EÜR (Zuflussprinzip, § 11 EStG): jeder Zahlungseingang einer Rechnung mit
-- Datum und Herkunft. Erstattungen sind negative Beträge. „estimated“ kennzeichnet Daten, die
-- nachträglich geschätzt wurden (Altbestand, Abgleich aus sevDesk) und geprüft werden sollten.
CREATE TABLE invoice_payments (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  invoice_id uuid NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents <> 0),
  paid_on date NOT NULL,
  source text NOT NULL CHECK (source IN ('manual', 'bank', 'online', 'card', 'refund', 'adjustment', 'backfill')),
  estimated boolean NOT NULL DEFAULT false,
  bank_transaction_id uuid,
  online_payment_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, bank_transaction_id) REFERENCES bank_transactions (tenant_id, id) ON DELETE SET NULL (bank_transaction_id),
  FOREIGN KEY (tenant_id, online_payment_id) REFERENCES online_payments (tenant_id, id) ON DELETE SET NULL (online_payment_id)
);

CREATE INDEX invoice_payments_tenant_date_idx ON invoice_payments (tenant_id, paid_on, id);
CREATE INDEX invoice_payments_invoice_idx ON invoice_payments (tenant_id, invoice_id);

ALTER TABLE invoice_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_payments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON invoice_payments
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON invoice_payments TO manduo_app;

-- Ausgaben: Tag der Bezahlung (Abfluss). Bei Bankabgleich die Buchung, sonst das Belegdatum.
ALTER TABLE expenses
  ADD COLUMN paid_on date,
  ADD COLUMN paid_on_estimated boolean NOT NULL DEFAULT false;

-- Altbestand Rechnungen: Online-Zahlungen mit Zahltag, Erstattungen (Tag unbekannt), Bankabgleiche
-- mit Buchungstag; was danach am bezahlten Betrag fehlt, gilt geschätzt am Rechnungsdatum.
INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, online_payment_id)
SELECT tenant_id, invoice_id, amount_cents, (coalesce(paid_at, updated_at) AT TIME ZONE 'Europe/Berlin')::date, 'online', id
FROM online_payments
WHERE status IN ('paid', 'partially_refunded', 'refunded') AND amount_cents > 0;

INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, estimated, online_payment_id)
SELECT tenant_id, invoice_id, -refunded_cents, (updated_at AT TIME ZONE 'Europe/Berlin')::date, 'refund', true, id
FROM online_payments
WHERE refunded_cents > 0;

INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, bank_transaction_id)
SELECT b.tenant_id, b.matched_invoice_id, b.amount_cents, b.booking_date, 'bank', b.id
FROM bank_transactions b
WHERE b.matched_invoice_id IS NOT NULL AND b.amount_cents > 0;

INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, estimated)
SELECT i.tenant_id, i.id, i.paid_cents - coalesce(p.sum, 0), i.invoice_date, 'backfill', true
FROM invoices i
LEFT JOIN (
  SELECT tenant_id, invoice_id, sum(amount_cents) AS sum FROM invoice_payments GROUP BY tenant_id, invoice_id
) p ON p.tenant_id = i.tenant_id AND p.invoice_id = i.id
WHERE i.paid_cents - coalesce(p.sum, 0) <> 0;

-- Altbestand Ausgaben.
UPDATE expenses e
SET paid_on = coalesce(b.booking_date, e.expense_date), paid_on_estimated = b.booking_date IS NULL
FROM (SELECT e2.tenant_id, e2.id, max(bt.booking_date) AS booking_date
      FROM expenses e2
      LEFT JOIN bank_transactions bt ON bt.tenant_id = e2.tenant_id AND bt.matched_expense_id = e2.id
      GROUP BY e2.tenant_id, e2.id) b
WHERE b.tenant_id = e.tenant_id AND b.id = e.id AND e.status = 'paid';

-- Absicherung: Ändert ein Weg den bezahlten Betrag, ohne vorher ins Zahlungsbuch zu schreiben
-- (etwa der Abgleich mit sevDesk), gleicht ein geschätzter Eintrag mit dem heutigen Tag aus.
-- +goose StatementBegin
CREATE FUNCTION app_invoice_payments_balance() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  v_booked bigint;
BEGIN
  SELECT coalesce(sum(amount_cents), 0) INTO v_booked
  FROM invoice_payments WHERE tenant_id = NEW.tenant_id AND invoice_id = NEW.id;
  IF NEW.paid_cents <> v_booked THEN
    INSERT INTO invoice_payments (tenant_id, invoice_id, amount_cents, paid_on, source, estimated)
    VALUES (NEW.tenant_id, NEW.id, NEW.paid_cents - v_booked, (now() AT TIME ZONE 'Europe/Berlin')::date, 'adjustment', true);
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER invoice_payments_balance_insert
AFTER INSERT ON invoices
FOR EACH ROW WHEN (NEW.paid_cents <> 0)
EXECUTE FUNCTION app_invoice_payments_balance();

CREATE TRIGGER invoice_payments_balance_update
AFTER UPDATE OF paid_cents ON invoices
FOR EACH ROW WHEN (NEW.paid_cents IS DISTINCT FROM OLD.paid_cents)
EXECUTE FUNCTION app_invoice_payments_balance();

-- +goose Down
DROP TRIGGER invoice_payments_balance_update ON invoices;
DROP TRIGGER invoice_payments_balance_insert ON invoices;
DROP FUNCTION app_invoice_payments_balance();
ALTER TABLE expenses DROP COLUMN paid_on_estimated, DROP COLUMN paid_on;
DROP TABLE invoice_payments;
