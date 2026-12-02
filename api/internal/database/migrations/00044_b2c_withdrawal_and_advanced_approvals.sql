-- +goose Up
-- M5: Zweistufige B2C-Widerrufsfunktion (§ 356a BGB) mit Eingangsbestätigung.
ALTER TABLE orders
  ADD COLUMN withdrawn_at timestamptz;
GRANT UPDATE (withdrawn_at) ON orders TO manduo_app;

CREATE TABLE order_withdrawals (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  order_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed')),
  reason text NOT NULL DEFAULT '',
  customer_name text NOT NULL,
  contact_email text NOT NULL,
  receipt_code text,
  receipt_hash bytea,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  confirmed_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id),
  CHECK ((status = 'confirmed') = (confirmed_at IS NOT NULL) AND (status = 'confirmed') = (receipt_code IS NOT NULL))
);
CREATE UNIQUE INDEX order_withdrawals_confirmed
  ON order_withdrawals (tenant_id, order_id) WHERE status = 'confirmed';
CREATE INDEX order_withdrawals_order
  ON order_withdrawals (tenant_id, order_id, created_at DESC);

ALTER TABLE order_withdrawals ENABLE ROW LEVEL SECURITY;
ALTER TABLE order_withdrawals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON order_withdrawals
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));
GRANT SELECT, INSERT, UPDATE ON order_withdrawals TO manduo_app;

-- M4: Vertretung mit Zeitraum, mehrstufige Freigaben (2-stufig) und Periodenbudgets.
ALTER TABLE approval_rules
  ADD COLUMN second_threshold_cents bigint CHECK (second_threshold_cents IS NULL OR second_threshold_cents >= threshold_cents),
  ADD COLUMN budget_cents bigint CHECK (budget_cents IS NULL OR budget_cents >= 0),
  ADD COLUMN budget_period text NOT NULL DEFAULT 'monthly' CHECK (budget_period IN ('monthly', 'quarterly', 'yearly'));

ALTER TABLE approvals
  ADD COLUMN required_steps integer NOT NULL DEFAULT 1 CHECK (required_steps IN (1, 2)),
  ADD COLUMN completed_steps integer NOT NULL DEFAULT 0 CHECK (completed_steps BETWEEN 0 AND required_steps),
  ADD COLUMN step1_decided_by uuid,
  ADD COLUMN step1_decided_at timestamptz,
  ADD COLUMN step1_comment text NOT NULL DEFAULT '',
  ADD FOREIGN KEY (tenant_id, customer_id, step1_decided_by) REFERENCES contacts (tenant_id, customer_id, id);

DROP POLICY frozen ON approvals;
CREATE POLICY frozen ON approvals AS RESTRICTIVE FOR UPDATE
  USING (decision IS NULL)
  WITH CHECK (decision IS NOT NULL OR completed_steps > 0);
GRANT UPDATE (completed_steps, step1_decided_by, step1_decided_at, step1_comment) ON approvals TO manduo_app;

CREATE TABLE approval_delegations (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  approver_id uuid NOT NULL,
  delegate_id uuid NOT NULL,
  starts_on date NOT NULL,
  ends_on date NOT NULL,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  CHECK (approver_id <> delegate_id AND ends_on >= starts_on),
  FOREIGN KEY (tenant_id, customer_id, approver_id) REFERENCES contacts (tenant_id, customer_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, customer_id, delegate_id) REFERENCES contacts (tenant_id, customer_id, id) ON DELETE CASCADE
);
CREATE INDEX approval_delegations_lookup
  ON approval_delegations (tenant_id, customer_id, delegate_id, starts_on, ends_on)
  WHERE revoked_at IS NULL;

ALTER TABLE approval_delegations ENABLE ROW LEVEL SECURITY;
ALTER TABLE approval_delegations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON approval_delegations
  USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()));
GRANT SELECT, INSERT ON approval_delegations TO manduo_app;
GRANT UPDATE (revoked_at) ON approval_delegations TO manduo_app;

-- +goose Down
DROP TABLE approval_delegations;
DROP POLICY frozen ON approvals;
CREATE POLICY frozen ON approvals AS RESTRICTIVE FOR UPDATE
  USING (decision IS NULL) WITH CHECK (decision IS NOT NULL);
ALTER TABLE approvals
  DROP COLUMN step1_comment,
  DROP COLUMN step1_decided_at,
  DROP COLUMN step1_decided_by,
  DROP COLUMN completed_steps,
  DROP COLUMN required_steps;
ALTER TABLE approval_rules
  DROP COLUMN budget_period,
  DROP COLUMN budget_cents,
  DROP COLUMN second_threshold_cents;
DROP TABLE order_withdrawals;
REVOKE UPDATE (withdrawn_at) ON orders FROM manduo_app;
ALTER TABLE orders DROP COLUMN withdrawn_at;
