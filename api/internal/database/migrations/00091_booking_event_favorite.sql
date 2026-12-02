-- +goose Up
ALTER TABLE booking_event_types ADD COLUMN favorite boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX booking_event_types_favorite
  ON booking_event_types (tenant_id) WHERE favorite;

-- +goose StatementBegin
CREATE FUNCTION public_booking_favorite(p_tenant_id uuid)
RETURNS uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT e.id FROM booking_event_types e
  WHERE e.tenant_id = p_tenant_id AND e.active AND e.favorite
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_favorite(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_favorite(uuid) TO manduo_app;

-- +goose Down
DROP FUNCTION public_booking_favorite(uuid);
DROP INDEX booking_event_types_favorite;
ALTER TABLE booking_event_types DROP COLUMN favorite;
