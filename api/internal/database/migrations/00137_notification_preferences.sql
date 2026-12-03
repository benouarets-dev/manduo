-- +goose Up
-- Benachrichtigungen je Kategorie abbestellen oder zusätzlich per E-Mail bekommen, live zustellen
-- und Ereignisse nur einmal melden.

-- Kategorie aus der Art ("invoice.paid" → billing); Go und SQL nutzen dieselbe Zuordnung.
-- +goose StatementBegin
CREATE FUNCTION notification_category(kind text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE split_part(kind, '.', 1)
    WHEN 'invoice' THEN 'billing' WHEN 'payment' THEN 'billing' WHEN 'bank' THEN 'billing'
    WHEN 'quote' THEN 'sales' WHEN 'order' THEN 'sales' WHEN 'approval' THEN 'sales'
    WHEN 'contract' THEN 'contracts' WHEN 'docuseal' THEN 'contracts'
    WHEN 'ticket' THEN 'tickets'
    WHEN 'mail' THEN 'mail'
    WHEN 'print' THEN 'print'
    WHEN 'website' THEN 'websites'
    WHEN 'form' THEN 'requests' WHEN 'booking' THEN 'requests'
    ELSE 'system'
  END
$$;
-- +goose StatementEnd

CREATE TABLE notification_preferences (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  category text NOT NULL CHECK (category IN ('billing', 'sales', 'contracts', 'tickets', 'mail', 'print', 'websites', 'requests', 'system')),
  in_app boolean NOT NULL DEFAULT true,
  email boolean NOT NULL DEFAULT false,
  PRIMARY KEY (tenant_id, user_id, category)
);
ALTER TABLE notification_preferences ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_preferences FORCE ROW LEVEL SECURITY;
CREATE POLICY own ON notification_preferences
  USING (tenant_id = app_tenant_id() AND user_id = app_user_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON notification_preferences TO manduo_app;

-- hidden: nur per E-Mail gewünscht, erscheint nicht in der Glocke. email_pending: wartet auf Versand.
ALTER TABLE notifications
  ADD COLUMN hidden boolean NOT NULL DEFAULT false,
  ADD COLUMN email_pending boolean NOT NULL DEFAULT false;
CREATE INDEX notifications_email_pending ON notifications (created_at) WHERE email_pending;

-- Einmalige Meldungen ("Rechnung überfällig", "Postfach fast voll"): Der Schlüssel merkt sich,
-- dass ein Ereignis schon gemeldet wurde; wird er gelöscht, darf es erneut gemeldet werden.
CREATE TABLE notification_marks (
  tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
  key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, key)
);
ALTER TABLE notification_marks ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_marks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON notification_marks USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, DELETE ON notification_marks TO manduo_app;

-- Mitarbeiter benachrichtigen, unter Beachtung ihrer Einstellungen. Ohne passenden Mandanten
-- im Kontext passiert nichts (statt eines Fehlers), damit Trigger sicher aufrufen können.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_tenant_staff(
  t uuid,
  notif_kind text,
  notif_title text,
  notif_body text,
  notif_href text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF t IS DISTINCT FROM app_tenant_id() THEN
    RETURN;
  END IF;
  INSERT INTO notifications (tenant_id, user_id, kind, title, body, href, hidden, email_pending)
    SELECT m.tenant_id, m.user_id, notif_kind, notif_title, notif_body, notif_href,
           NOT coalesce(p.in_app, true), coalesce(p.email, false)
    FROM memberships m
    LEFT JOIN notification_preferences p
      ON p.tenant_id = m.tenant_id AND p.user_id = m.user_id AND p.category = notification_category(notif_kind)
    WHERE m.tenant_id = t
      AND m.role IN ('owner', 'admin', 'sales')
      AND m.user_id IS DISTINCT FROM app_user_id()
      AND (coalesce(p.in_app, true) OR coalesce(p.email, false));
END;
$$;
-- +goose StatementEnd

-- Live-Zustellung: Die API lauscht auf diesem Kanal und stößt die Glocke des Empfängers an,
-- auch wenn die Benachrichtigung im Worker-Prozess entstanden ist.
-- +goose StatementBegin
CREATE FUNCTION notifications_announce() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT NEW.hidden THEN
    PERFORM pg_notify('manduo_notifications', NEW.tenant_id::text || ':' || NEW.user_id::text);
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER notifications_announce AFTER INSERT ON notifications
  FOR EACH ROW EXECUTE FUNCTION notifications_announce();

-- Zahlungseingang: Jede Rechnung, die vollständig bezahlt wird (manuell, per Bankabgleich, online
-- oder per Lastschrift), meldet sich einmal bei den Mitarbeitern.
-- +goose StatementBegin
CREATE FUNCTION invoices_notify_paid() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  customer_name text;
BEGIN
  IF NEW.status = 'paid' AND OLD.status IS DISTINCT FROM 'paid' AND NEW.kind <> 'quote' AND NEW.issuer = 'manduo' THEN
    SELECT display_name INTO customer_name FROM customers WHERE tenant_id = NEW.tenant_id AND id = NEW.customer_id;
    PERFORM notify_tenant_staff(NEW.tenant_id, 'invoice.paid',
      'Zahlung eingegangen: ' || NEW.number,
      coalesce(customer_name, '') || ' hat ' || replace(to_char(NEW.gross_cents / 100.0, 'FM999999990.00'), '.', ',') || ' € bezahlt.',
      '/invoices/' || NEW.id::text);
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER invoices_notify_paid AFTER UPDATE OF status ON invoices
  FOR EACH ROW EXECUTE FUNCTION invoices_notify_paid();

-- E-Mail-Versand im Worker: holt fällige Benachrichtigungen mandantenübergreifend und markiert
-- sie sofort (höchstens einmal zustellen).
-- +goose StatementBegin
CREATE FUNCTION claim_notification_emails(max_rows integer)
RETURNS TABLE (tenant_id uuid, id uuid, email text, display_name text, kind text, title text, body text, href text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF current_setting('app.worker', true) IS DISTINCT FROM 'on' THEN
    RETURN;
  END IF;
  RETURN QUERY
  WITH picked AS (
    SELECT n.tenant_id, n.id FROM notifications n
    WHERE n.email_pending
    ORDER BY n.created_at
    LIMIT max_rows
    FOR UPDATE SKIP LOCKED
  ), done AS (
    UPDATE notifications n SET email_pending = false
    FROM picked WHERE n.tenant_id = picked.tenant_id AND n.id = picked.id
    RETURNING n.tenant_id, n.id, n.user_id, n.kind, n.title, n.body, n.href
  )
  SELECT d.tenant_id, d.id, u.email, u.display_name, d.kind, d.title, d.body, d.href
  FROM done d JOIN users u ON u.id = d.user_id;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION claim_notification_emails(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION claim_notification_emails(integer) TO manduo_app;

-- Der Meldungs-Worker geht stündlich alle Mandanten durch (überfällige Rechnungen, Fristen).
CREATE POLICY worker_list ON tenants FOR SELECT
  USING (current_setting('app.worker', true) = 'on' AND app_tenant_id() IS NULL);

-- +goose Down
DROP POLICY worker_list ON tenants;
DROP FUNCTION claim_notification_emails(integer);
DROP TRIGGER invoices_notify_paid ON invoices;
DROP FUNCTION invoices_notify_paid();
DROP TRIGGER notifications_announce ON notifications;
DROP FUNCTION notifications_announce();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notify_tenant_staff(
  t uuid,
  notif_kind text,
  notif_title text,
  notif_body text,
  notif_href text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF t IS DISTINCT FROM app_tenant_id() THEN
    RETURN;
  END IF;
  INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
    SELECT m.tenant_id, m.user_id, notif_kind, notif_title, notif_body, notif_href
    FROM memberships m
    WHERE m.tenant_id = t
      AND m.role IN ('owner', 'admin', 'sales')
      AND m.user_id IS DISTINCT FROM app_user_id();
END;
$$;
-- +goose StatementEnd
DROP TABLE notification_marks;
DROP INDEX notifications_email_pending;
ALTER TABLE notifications DROP COLUMN email_pending, DROP COLUMN hidden;
DROP TABLE notification_preferences;
DROP FUNCTION notification_category(text);
