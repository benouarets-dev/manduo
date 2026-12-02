-- +goose Up
ALTER TABLE webhook_deliveries ADD COLUMN lease_id uuid;
CREATE INDEX webhook_deliveries_due ON webhook_deliveries (next_attempt_at, id)
  WHERE status = 'pending' AND event <> 'test.ping';

CREATE POLICY webhook_worker ON webhooks FOR SELECT
  USING (current_setting('app.webhook_worker', true) = 'on' AND app_tenant_id() IS NULL);
CREATE POLICY webhook_worker_read ON webhook_deliveries FOR SELECT
  USING (current_setting('app.webhook_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status = 'pending' AND event <> 'test.ping');
CREATE POLICY webhook_worker_claim ON webhook_deliveries FOR UPDATE
  USING (current_setting('app.webhook_worker', true) = 'on' AND app_tenant_id() IS NULL
    AND status = 'pending' AND event <> 'test.ping');

-- +goose StatementBegin
CREATE FUNCTION enqueue_webhook_delivery(t uuid, event_name text, object_kind text, object_key uuid, happened_at timestamptz)
RETURNS void LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  customer_context text;
BEGIN
  IF t IS DISTINCT FROM app_tenant_id() THEN
    RETURN;
  END IF;
  -- Trigger rufen diese Funktion mit den Rechten des Migrationseigentümers auf.
  -- Portal-Transaktionen schreiben nur eine Zustellung für den aktiven Mandanten.
  customer_context := coalesce(current_setting('app.customer_id', true), '');
  PERFORM set_config('app.customer_id', '', true);
  INSERT INTO webhook_deliveries (tenant_id, webhook_id, event, payload, status)
    SELECT t, h.id, event_name, jsonb_build_object(
      'event', event_name,
      'tenantId', t,
      'objectType', object_kind,
      'objectId', object_key,
      'timestamp', to_char(happened_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
    ), 'pending'
    FROM webhooks h
    WHERE h.tenant_id = t AND h.active AND event_name = ANY(h.events);
  PERFORM set_config('app.customer_id', customer_context, true);
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION enqueue_webhook_delivery(uuid, text, text, uuid, timestamptz) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION webhook_audit_event() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  PERFORM enqueue_webhook_delivery(NEW.tenant_id, NEW.action, NEW.object_type, NEW.object_id, NEW.created_at);
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION webhook_audit_event() FROM PUBLIC;

CREATE TRIGGER webhook_audit_event AFTER INSERT ON audit_events FOR EACH ROW
  WHEN (NEW.action IN ('customer.created', 'request.created', 'ticket.created', 'ticket.replied',
    'quote.accepted', 'invoice.created', 'project.created'))
  EXECUTE FUNCTION webhook_audit_event();

-- +goose StatementBegin
CREATE FUNCTION webhook_invoice_paid() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  PERFORM enqueue_webhook_delivery(NEW.tenant_id, 'invoice.paid', 'invoice', NEW.id, now());
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION webhook_invoice_paid() FROM PUBLIC;

CREATE TRIGGER webhook_invoice_paid AFTER UPDATE OF status ON invoices FOR EACH ROW
  WHEN (OLD.status IS DISTINCT FROM 'paid' AND NEW.status = 'paid'
    AND NEW.kind = 'invoice' AND NEW.type <> 'cancellation' AND NEW.removed_at IS NULL)
  EXECUTE FUNCTION webhook_invoice_paid();

-- +goose Down
DROP TRIGGER webhook_invoice_paid ON invoices;
DROP FUNCTION webhook_invoice_paid();
DROP TRIGGER webhook_audit_event ON audit_events;
DROP FUNCTION webhook_audit_event();
DROP FUNCTION enqueue_webhook_delivery(uuid, text, text, uuid, timestamptz);
DROP POLICY webhook_worker_claim ON webhook_deliveries;
DROP POLICY webhook_worker_read ON webhook_deliveries;
DROP POLICY webhook_worker ON webhooks;
DROP INDEX webhook_deliveries_due;
ALTER TABLE webhook_deliveries DROP COLUMN lease_id;
