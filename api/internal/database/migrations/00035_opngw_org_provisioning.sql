-- +goose Up
-- Erlaubt dem mandantenbegrenzten Worker (WithWorkerTenant), die verifizierte opngw-Organisation
-- am eigenen Mandanten zu speichern (weiterhin durch Policy "own" auf app_tenant_id() begrenzt).
GRANT UPDATE (opngw_issuer, opngw_organization_id) ON tenants TO manduo_app;

-- Erlaubt dem Auto-Reconciler im Worker ausschließlich das Auffinden unverknüpfter Mandanten.
CREATE POLICY opngw_org_worker ON tenants FOR SELECT
  USING (current_setting('app.opngw_org_worker', true) = 'on'
    AND app_tenant_id() IS NULL
    AND opngw_organization_id IS NULL);

-- +goose Down
DROP POLICY opngw_org_worker ON tenants;
REVOKE UPDATE (opngw_issuer, opngw_organization_id) ON tenants FROM manduo_app;
