-- +goose Up
ALTER TABLE tenants
  ADD COLUMN opngw_issuer text,
  ADD COLUMN opngw_organization_id uuid,
  ADD CONSTRAINT tenants_opngw_organization_pair CHECK (
    (opngw_issuer IS NULL AND opngw_organization_id IS NULL) OR
    (opngw_issuer IS NOT NULL AND opngw_issuer <> '' AND opngw_organization_id IS NOT NULL
      AND opngw_organization_id <> '00000000-0000-0000-0000-000000000000')
  ),
  ADD UNIQUE (opngw_issuer, opngw_organization_id);

CREATE POLICY opngw_organization ON tenants FOR SELECT USING (
  opngw_issuer = current_setting('app.opngw_issuer', true) AND
  opngw_organization_id = NULLIF(current_setting('app.opngw_organization', true), '')::uuid
);

-- +goose Down
DROP POLICY opngw_organization ON tenants;
ALTER TABLE tenants DROP COLUMN opngw_issuer, DROP COLUMN opngw_organization_id;
