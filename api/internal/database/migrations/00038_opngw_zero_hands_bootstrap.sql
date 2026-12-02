-- +goose Up
-- Erlaubt dem Zero-Hands-Bootstrap-Reconciler im Worker, alle Mandanten-Slugs zu lesen,
-- um mandantenspezifische Gruppen (manduo-tenant-<slug>) anzulegen und nach Schema-Updates
-- einen vollständigen Mitglieder-/Rollen-/Attribut-Sync anzustoßen.
DROP POLICY opngw_org_worker ON tenants;
CREATE POLICY opngw_org_worker ON tenants FOR SELECT
  USING (current_setting('app.opngw_org_worker', true) = 'on' AND app_tenant_id() IS NULL);

-- +goose Down
DROP POLICY opngw_org_worker ON tenants;
CREATE POLICY opngw_org_worker ON tenants FOR SELECT
  USING (current_setting('app.opngw_org_worker', true) = 'on'
    AND app_tenant_id() IS NULL
    AND opngw_organization_id IS NULL);
