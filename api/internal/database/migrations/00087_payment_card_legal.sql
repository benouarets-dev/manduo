-- +goose Up
CREATE TABLE payment_card_legal (
  tenant_id uuid PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
  revision uuid NOT NULL,
  privacy_notice text NOT NULL CHECK (char_length(privacy_notice) <= 20000),
  terms text NOT NULL CHECK (char_length(terms) BETWEEN 1 AND 20000)
);
ALTER TABLE payment_card_legal ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_card_legal FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_read ON payment_card_legal FOR SELECT
  USING (tenant_id = app_tenant_id());
CREATE POLICY staff ON payment_card_legal
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE ON payment_card_legal TO manduo_app;

ALTER TABLE customer_payment_cards ADD COLUMN legal_snapshot jsonb;

-- +goose Down
ALTER TABLE customer_payment_cards DROP COLUMN legal_snapshot;
DROP TABLE payment_card_legal;
