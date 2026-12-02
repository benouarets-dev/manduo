-- +goose Up
CREATE TABLE counters (
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL,
  value integer NOT NULL,
  PRIMARY KEY (tenant_id, name)
);

CREATE TABLE requests (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  title text NOT NULL,
  description text NOT NULL,
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'quoted', 'closed')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, contact_id) REFERENCES contacts (tenant_id, customer_id, id)
);

CREATE TABLE quotes (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  customer_kind text NOT NULL,
  request_id uuid,
  number text,
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent', 'accepted', 'declined', 'withdrawn')),
  revision integer NOT NULL DEFAULT 1,
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_id, id),
  UNIQUE (tenant_id, number),
  FOREIGN KEY (tenant_id, customer_id, customer_kind) REFERENCES customers (tenant_id, id, kind),
  FOREIGN KEY (tenant_id, customer_id, request_id) REFERENCES requests (tenant_id, customer_id, id),
  CHECK (status = 'draft' OR number IS NOT NULL)
);

-- Eine Revision ist ab dem Versand unveränderlich.
CREATE TABLE quote_revisions (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  quote_id uuid NOT NULL,
  revision integer NOT NULL,
  title text NOT NULL,
  intro text NOT NULL,
  valid_until date NOT NULL,
  items jsonb NOT NULL,
  sent_at timestamptz,
  PRIMARY KEY (tenant_id, quote_id, revision),
  UNIQUE (tenant_id, customer_id, quote_id, revision),
  FOREIGN KEY (tenant_id, customer_id, quote_id) REFERENCES quotes (tenant_id, customer_id, id)
);

CREATE TABLE approval_rules (
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  customer_kind text NOT NULL DEFAULT 'organization' CHECK (customer_kind = 'organization'),
  enabled boolean NOT NULL,
  threshold_cents bigint NOT NULL CHECK (threshold_cents >= 0),
  basis text NOT NULL CHECK (basis IN ('net', 'gross')),
  window_days integer NOT NULL CHECK (window_days BETWEEN 0 AND 365),
  allow_self boolean NOT NULL,
  version integer NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, customer_id),
  FOREIGN KEY (tenant_id, customer_id, customer_kind) REFERENCES customers (tenant_id, id, kind)
);

-- Eine Freigabe gilt für genau eine Revision und Auswahl optionaler Positionen.
CREATE TABLE approvals (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  quote_id uuid NOT NULL,
  revision integer NOT NULL,
  selection integer[] NOT NULL,
  amount_cents bigint NOT NULL,
  basis text NOT NULL,
  requested_by uuid NOT NULL,
  decided_by uuid,
  decision text CHECK (decision IN ('approved', 'rejected')),
  comment text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, quote_id, id),
  FOREIGN KEY (tenant_id, customer_id, quote_id, revision) REFERENCES quote_revisions (tenant_id, customer_id, quote_id, revision),
  FOREIGN KEY (tenant_id, customer_id, requested_by) REFERENCES contacts (tenant_id, customer_id, id),
  FOREIGN KEY (tenant_id, customer_id, decided_by) REFERENCES contacts (tenant_id, customer_id, id),
  CHECK ((decision IS NULL) = (decided_by IS NULL) AND (decision IS NULL) = (decided_at IS NULL))
);
-- Höchstens eine offene oder erteilte Freigabe je Revision und Auswahl.
CREATE UNIQUE INDEX approvals_live ON approvals (tenant_id, quote_id, revision, selection) WHERE decision IS DISTINCT FROM 'rejected';

CREATE TABLE orders (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  quote_id uuid NOT NULL,
  revision integer NOT NULL,
  number text NOT NULL,
  selection integer[] NOT NULL,
  net_cents bigint NOT NULL,
  tax_cents bigint NOT NULL,
  gross_cents bigint NOT NULL,
  approval_id uuid,
  accepted_by uuid NOT NULL,
  accepted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, number),
  UNIQUE (tenant_id, quote_id),
  FOREIGN KEY (tenant_id, customer_id, quote_id, revision) REFERENCES quote_revisions (tenant_id, customer_id, quote_id, revision),
  FOREIGN KEY (tenant_id, quote_id, approval_id) REFERENCES approvals (tenant_id, quote_id, id),
  FOREIGN KEY (tenant_id, customer_id, accepted_by) REFERENCES contacts (tenant_id, customer_id, id)
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['counters', 'requests', 'quotes', 'quote_revisions', 'approval_rules', 'approvals', 'orders'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    IF t = 'counters' THEN
      EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id())', t);
    ELSE
      EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = app_tenant_id() AND (app_customer_id() IS NULL OR customer_id = app_customer_id()))', t);
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

-- Entwürfe bleiben im Portal unsichtbar.
CREATE POLICY no_drafts ON quotes AS RESTRICTIVE USING (app_customer_id() IS NULL OR status <> 'draft');
CREATE POLICY no_drafts ON quote_revisions AS RESTRICTIVE USING (app_customer_id() IS NULL OR sent_at IS NOT NULL);
-- Versandte Revisionen und getroffene Entscheidungen sind unveränderlich.
CREATE POLICY frozen ON quote_revisions AS RESTRICTIVE FOR UPDATE USING (sent_at IS NULL) WITH CHECK (true);
CREATE POLICY frozen ON approvals AS RESTRICTIVE FOR UPDATE USING (decision IS NULL) WITH CHECK (decision IS NOT NULL);

GRANT SELECT, INSERT, UPDATE ON counters, requests, quotes, quote_revisions, approval_rules TO manduo_app;
GRANT SELECT, INSERT ON approvals, orders TO manduo_app;
GRANT UPDATE (decision, decided_by, decided_at, comment) ON approvals TO manduo_app;

-- +goose Down
DROP TABLE orders, approvals, approval_rules, quote_revisions, quotes, requests, counters;
