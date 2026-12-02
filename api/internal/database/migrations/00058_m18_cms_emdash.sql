-- +goose Up
-- M18: CMS-Addon (EmDash-Modell: typisierte Collections, Einträge, Revisionen, Taxonomien, Menüs, RSS & gecachte Delivery-API).

CREATE TABLE cms_collections (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
  name text NOT NULL CHECK (btrim(name) <> ''),
  description text NOT NULL DEFAULT '',
  singular_name text NOT NULL DEFAULT '',
  fields jsonb NOT NULL DEFAULT '[]',
  has_rss boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, slug)
);

ALTER TABLE cms_collections ENABLE ROW LEVEL SECURITY;
ALTER TABLE cms_collections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cms_collections
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON cms_collections TO manduo_app;

CREATE TABLE cms_entries (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  collection_id uuid NOT NULL,
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,120}[a-z0-9])?$'),
  title text NOT NULL CHECK (btrim(title) <> ''),
  excerpt text NOT NULL DEFAULT '',
  body text NOT NULL DEFAULT '',
  fields jsonb NOT NULL DEFAULT '{}',
  cover_image_url text NOT NULL DEFAULT '',
  author_name text NOT NULL DEFAULT '',
  category text NOT NULL DEFAULT '',
  tags text[] NOT NULL DEFAULT '{}',
  seo_title text NOT NULL DEFAULT '',
  seo_description text NOT NULL DEFAULT '',
  og_image_url text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'scheduled', 'archived')),
  published_at timestamptz,
  revision integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, collection_id, slug),
  FOREIGN KEY (tenant_id, collection_id) REFERENCES cms_collections (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX cms_entries_delivery ON cms_entries (tenant_id, collection_id, status, published_at DESC);

ALTER TABLE cms_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE cms_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cms_entries
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON cms_entries TO manduo_app;

CREATE TABLE cms_entry_revisions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  entry_id uuid NOT NULL,
  revision integer NOT NULL,
  title text NOT NULL,
  excerpt text NOT NULL DEFAULT '',
  body text NOT NULL DEFAULT '',
  fields jsonb NOT NULL DEFAULT '{}',
  status text NOT NULL,
  created_by uuid REFERENCES users (id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, entry_id, revision),
  FOREIGN KEY (tenant_id, entry_id) REFERENCES cms_entries (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE cms_entry_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE cms_entry_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cms_entry_revisions
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON cms_entry_revisions TO manduo_app;

CREATE TABLE cms_menus (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
  name text NOT NULL CHECK (btrim(name) <> ''),
  items jsonb NOT NULL DEFAULT '[]',
  version integer NOT NULL DEFAULT 1,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, slug)
);

ALTER TABLE cms_menus ENABLE ROW LEVEL SECURITY;
ALTER TABLE cms_menus FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cms_menus
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON cms_menus TO manduo_app;

-- Öffentliche Headless-Delivery-Funktionen (SECURITY DEFINER, nur veröffentlichte/fällige Inhalte).
-- +goose StatementBegin
CREATE FUNCTION public_cms_list_entries(
  p_tenant_slug text,
  p_collection_slug text,
  p_tag text,
  p_category text,
  p_search text,
  p_limit integer
) RETURNS TABLE (
  tenant_name text,
  collection_name text,
  collection_slug text,
  has_rss boolean,
  entry_id uuid,
  slug text,
  title text,
  excerpt text,
  body text,
  fields jsonb,
  cover_image_url text,
  author_name text,
  category text,
  tags text[],
  seo_title text,
  seo_description text,
  og_image_url text,
  published_at timestamptz,
  revision integer,
  updated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    t.name,
    c.name,
    c.slug,
    c.has_rss,
    e.id,
    e.slug,
    e.title,
    e.excerpt,
    e.body,
    e.fields,
    e.cover_image_url,
    e.author_name,
    e.category,
    e.tags,
    e.seo_title,
    e.seo_description,
    e.og_image_url,
    COALESCE(e.published_at, e.created_at),
    e.revision,
    e.updated_at
  FROM tenants t
  JOIN cms_collections c ON c.tenant_id = t.id AND c.slug = lower(btrim(p_collection_slug))
  LEFT JOIN cms_entries e ON e.tenant_id = t.id
    AND e.collection_id = c.id
    AND (
      e.status = 'published'
      OR (e.status = 'scheduled' AND e.published_at IS NOT NULL AND e.published_at <= now())
    )
    AND (NULLIF(btrim(COALESCE(p_tag, '')), '') IS NULL OR lower(btrim(p_tag)) = ANY(SELECT lower(x) FROM unnest(e.tags) x))
    AND (NULLIF(btrim(COALESCE(p_category, '')), '') IS NULL OR lower(e.category) = lower(btrim(p_category)))
    AND (
      NULLIF(btrim(COALESCE(p_search, '')), '') IS NULL
      OR e.title ILIKE '%' || btrim(p_search) || '%'
      OR e.excerpt ILIKE '%' || btrim(p_search) || '%'
      OR e.body ILIKE '%' || btrim(p_search) || '%'
    )
  WHERE t.slug = lower(btrim(p_tenant_slug))
  ORDER BY COALESCE(e.published_at, e.created_at) DESC NULLS LAST, e.id DESC
  LIMIT GREATEST(1, LEAST(COALESCE(p_limit, 50), 200))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_cms_list_entries(text, text, text, text, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_cms_list_entries(text, text, text, text, text, integer) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_cms_get_entry(
  p_tenant_slug text,
  p_collection_slug text,
  p_entry_slug text
) RETURNS TABLE (
  entry_id uuid,
  collection_slug text,
  slug text,
  title text,
  excerpt text,
  body text,
  fields jsonb,
  cover_image_url text,
  author_name text,
  category text,
  tags text[],
  seo_title text,
  seo_description text,
  og_image_url text,
  published_at timestamptz,
  revision integer,
  updated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    e.id, c.slug, e.slug, e.title, e.excerpt, e.body, e.fields,
    e.cover_image_url, e.author_name, e.category, e.tags,
    e.seo_title, e.seo_description, e.og_image_url,
    COALESCE(e.published_at, e.created_at), e.revision, e.updated_at
  FROM tenants t
  JOIN cms_collections c ON c.tenant_id = t.id AND c.slug = lower(btrim(p_collection_slug))
  JOIN cms_entries e ON e.tenant_id = t.id AND e.collection_id = c.id AND e.slug = lower(btrim(p_entry_slug))
  WHERE t.slug = lower(btrim(p_tenant_slug))
    AND (
      e.status = 'published'
      OR (e.status = 'scheduled' AND e.published_at IS NOT NULL AND e.published_at <= now())
    )
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_cms_get_entry(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_cms_get_entry(text, text, text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_cms_get_menu(p_tenant_slug text, p_menu_slug text)
RETURNS TABLE (id uuid, slug text, name text, items jsonb, version integer, updated_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT m.id, m.slug, m.name, m.items, m.version, m.updated_at
  FROM tenants t
  JOIN cms_menus m ON m.tenant_id = t.id AND m.slug = lower(btrim(p_menu_slug))
  WHERE t.slug = lower(btrim(p_tenant_slug))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_cms_get_menu(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_cms_get_menu(text, text) TO manduo_app;

-- +goose Down
DROP FUNCTION public_cms_get_menu(text, text);
DROP FUNCTION public_cms_get_entry(text, text, text);
DROP FUNCTION public_cms_list_entries(text, text, text, text, text, integer);
DROP TABLE cms_menus;
DROP TABLE cms_entry_revisions;
DROP TABLE cms_entries;
DROP TABLE cms_collections;
