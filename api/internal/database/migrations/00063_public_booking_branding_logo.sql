-- +goose Up
-- Erweitert das öffentliche Buchungsprofil um Mandanten-Logo & Website für durchgängiges Branding
-- auf /buchen/[slug], /buchen/[slug]/[eventSlug] und /buchen/termin/[token].

DROP FUNCTION IF EXISTS public_booking_tenant(text);

-- +goose StatementBegin
CREATE FUNCTION public_booking_tenant(p_slug text)
RETURNS TABLE (
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  accent text,
  secondary text,
  logo_url text,
  has_uploaded_logo boolean,
  logo_mime text,
  website text
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.id,
    t.slug,
    t.name,
    COALESCE(NULLIF(t.brand_accent, ''), '#0052CC'),
    COALESCE(NULLIF(t.brand_secondary, ''), '#111827'),
    COALESCE(t.brand_logo_url, ''),
    (t.brand_logo_data IS NOT NULL),
    COALESCE(t.brand_logo_mime, ''),
    COALESCE(t.brand_website, '')
  FROM tenants t
  WHERE t.slug = lower(btrim(p_slug))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_tenant(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_tenant(text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_booking_tenant_logo(p_slug text)
RETURNS TABLE (
  logo_data bytea,
  logo_mime text
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.brand_logo_data,
    COALESCE(t.brand_logo_mime, '')
  FROM tenants t
  WHERE t.slug = lower(btrim(p_slug))
    AND t.brand_logo_data IS NOT NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_tenant_logo(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_tenant_logo(text) TO manduo_app;

-- +goose Down
DROP FUNCTION IF EXISTS public_booking_tenant_logo(text);
DROP FUNCTION IF EXISTS public_booking_tenant(text);

-- +goose StatementBegin
CREATE FUNCTION public_booking_tenant(p_slug text)
RETURNS TABLE (
  tenant_id uuid,
  tenant_slug text,
  tenant_name text,
  accent text,
  secondary text
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.id,
    t.slug,
    t.name,
    COALESCE(NULLIF(t.brand_accent, ''), '#0052CC'),
    COALESCE(NULLIF(t.brand_secondary, ''), '#111827')
  FROM tenants t
  WHERE t.slug = lower(btrim(p_slug))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_booking_tenant(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_booking_tenant(text) TO manduo_app;
