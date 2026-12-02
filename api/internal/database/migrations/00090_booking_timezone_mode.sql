-- +goose Up
ALTER TABLE booking_event_types
  ADD COLUMN timezone_mode text NOT NULL DEFAULT 'fixed'
  CHECK (timezone_mode IN ('fixed', 'visitor'));

-- +goose StatementBegin
CREATE FUNCTION public_booking_timezone_modes(p_tenant_id uuid)
RETURNS TABLE (id uuid, timezone_mode text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT e.id, e.timezone_mode
  FROM booking_event_types e
  WHERE e.tenant_id = p_tenant_id AND e.active
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_timezone_modes(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_timezone_modes(uuid) TO manduo_app;

-- +goose Down
DROP FUNCTION public_booking_timezone_modes(uuid);
ALTER TABLE booking_event_types DROP COLUMN timezone_mode;
