-- +goose Up
-- M19: Datenschutzkonformes Web-Analytics (Umami-Stil), Cookie-Banner, DSGVO-Consent-Protokoll & Session Replays.

CREATE TABLE analytics_sites (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  name text NOT NULL CHECK (btrim(name) <> ''),
  domain text NOT NULL CHECK (btrim(domain) <> ''),
  site_key text NOT NULL UNIQUE CHECK (btrim(site_key) <> ''),
  cookieless_default boolean NOT NULL DEFAULT true,
  respect_dnt boolean NOT NULL DEFAULT true,
  replay_enabled boolean NOT NULL DEFAULT false,
  replay_sample_rate integer NOT NULL DEFAULT 25 CHECK (replay_sample_rate BETWEEN 1 AND 100),
  replay_mask_inputs boolean NOT NULL DEFAULT true,
  banner_enabled boolean NOT NULL DEFAULT true,
  banner_config jsonb NOT NULL DEFAULT '{}',
  banner_version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id)
);

ALTER TABLE analytics_sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics_sites FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON analytics_sites
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON analytics_sites TO manduo_app;

-- Anonyme Seitenaufrufe & Custom Events (niemals Roh-IP-Speicherung; tagesrotierender Session-Hash).
CREATE TABLE analytics_events (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  site_id uuid NOT NULL,
  session_hash text NOT NULL,
  event_type text NOT NULL CHECK (event_type IN ('pageview', 'event')),
  event_name text NOT NULL DEFAULT '',
  path text NOT NULL DEFAULT '/',
  referrer_host text NOT NULL DEFAULT '',
  utm_source text NOT NULL DEFAULT '',
  utm_medium text NOT NULL DEFAULT '',
  utm_campaign text NOT NULL DEFAULT '',
  device_type text NOT NULL DEFAULT 'desktop' CHECK (device_type IN ('desktop', 'mobile', 'tablet')),
  browser text NOT NULL DEFAULT 'Unknown',
  os text NOT NULL DEFAULT 'Unknown',
  country text NOT NULL DEFAULT '',
  language text NOT NULL DEFAULT '',
  screen_width integer NOT NULL DEFAULT 0,
  duration_ms integer NOT NULL DEFAULT 0,
  props jsonb NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, site_id) REFERENCES analytics_sites (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX analytics_events_site_time ON analytics_events (tenant_id, site_id, created_at DESC);
CREATE INDEX analytics_events_session ON analytics_events (tenant_id, site_id, session_hash, created_at DESC);

ALTER TABLE analytics_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON analytics_events
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON analytics_events TO manduo_app;

-- Revisionssicheres DSGVO-Consent-Protokoll (Art. 7 Abs. 1 DSGVO, nur anfügbar).
CREATE TABLE analytics_consents (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  site_id uuid NOT NULL,
  consent_id text NOT NULL CHECK (btrim(consent_id) <> ''),
  banner_version integer NOT NULL DEFAULT 1,
  necessary boolean NOT NULL DEFAULT true,
  analytics boolean NOT NULL DEFAULT false,
  replay boolean NOT NULL DEFAULT false,
  marketing boolean NOT NULL DEFAULT false,
  decision text NOT NULL CHECK (decision IN ('accept_all', 'reject_all', 'custom')),
  source_url text NOT NULL DEFAULT '',
  user_agent_hash text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, site_id) REFERENCES analytics_sites (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX analytics_consents_site_time ON analytics_consents (tenant_id, site_id, created_at DESC);

ALTER TABLE analytics_consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics_consents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON analytics_consents
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT ON analytics_consents TO manduo_app;

-- Datenschutzmaskierte Session Replays (Maus/Klick/Scroll/Navigation ohne Eingabewerte).
CREATE TABLE analytics_replays (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL REFERENCES tenants (id),
  site_id uuid NOT NULL,
  replay_session_id text NOT NULL,
  entry_path text NOT NULL DEFAULT '/',
  device_type text NOT NULL DEFAULT 'desktop',
  browser text NOT NULL DEFAULT 'Unknown',
  viewport_width integer NOT NULL DEFAULT 1280,
  viewport_height integer NOT NULL DEFAULT 720,
  event_count integer NOT NULL DEFAULT 0,
  duration_ms integer NOT NULL DEFAULT 0,
  events jsonb NOT NULL DEFAULT '[]',
  started_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, site_id, replay_session_id),
  FOREIGN KEY (tenant_id, site_id) REFERENCES analytics_sites (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX analytics_replays_site_time ON analytics_replays (tenant_id, site_id, updated_at DESC);

ALTER TABLE analytics_replays ENABLE ROW LEVEL SECURITY;
ALTER TABLE analytics_replays FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON analytics_replays
  USING (tenant_id = app_tenant_id() AND app_customer_id() IS NULL)
  WITH CHECK (tenant_id = app_tenant_id() AND app_customer_id() IS NULL);
GRANT SELECT, INSERT, UPDATE, DELETE ON analytics_replays TO manduo_app;

-- Öffentliche SECURITY DEFINER Funktionen für SDK (Banner-Config, Event-Ingest, Consent & Replay).
-- +goose StatementBegin
CREATE FUNCTION public_analytics_site_config(p_site_key text)
RETURNS TABLE (
  tenant_id uuid,
  site_id uuid,
  site_name text,
  domain text,
  cookieless_default boolean,
  respect_dnt boolean,
  replay_enabled boolean,
  replay_sample_rate integer,
  replay_mask_inputs boolean,
  banner_enabled boolean,
  banner_config jsonb,
  banner_version integer,
  updated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT
    s.tenant_id, s.id, s.name, s.domain,
    s.cookieless_default, s.respect_dnt,
    s.replay_enabled, s.replay_sample_rate, s.replay_mask_inputs,
    s.banner_enabled, s.banner_config, s.banner_version, s.updated_at
  FROM analytics_sites s
  WHERE s.site_key = btrim(p_site_key)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_analytics_site_config(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_analytics_site_config(text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_analytics_ingest(
  p_site_key text,
  p_session_hash text,
  p_event_type text,
  p_event_name text,
  p_path text,
  p_referrer_host text,
  p_utm_source text,
  p_utm_medium text,
  p_utm_campaign text,
  p_device_type text,
  p_browser text,
  p_os text,
  p_country text,
  p_language text,
  p_screen_width integer,
  p_duration_ms integer,
  p_props jsonb
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_tenant_id uuid;
  v_site_id uuid;
BEGIN
  SELECT tenant_id, id INTO v_tenant_id, v_site_id
  FROM analytics_sites
  WHERE site_key = btrim(p_site_key);
  IF NOT FOUND THEN
    RETURN false;
  END IF;

  INSERT INTO analytics_events (
    tenant_id, site_id, session_hash, event_type, event_name, path,
    referrer_host, utm_source, utm_medium, utm_campaign,
    device_type, browser, os, country, language, screen_width, duration_ms, props
  )
  VALUES (
    v_tenant_id, v_site_id, p_session_hash, p_event_type, COALESCE(p_event_name, ''),
    COALESCE(NULLIF(p_path, ''), '/'), COALESCE(p_referrer_host, ''),
    COALESCE(p_utm_source, ''), COALESCE(p_utm_medium, ''), COALESCE(p_utm_campaign, ''),
    COALESCE(NULLIF(p_device_type, ''), 'desktop'), COALESCE(NULLIF(p_browser, ''), 'Unknown'),
    COALESCE(NULLIF(p_os, ''), 'Unknown'), COALESCE(p_country, ''), COALESCE(p_language, ''),
    GREATEST(0, COALESCE(p_screen_width, 0)), GREATEST(0, COALESCE(p_duration_ms, 0)),
    COALESCE(p_props, '{}'::jsonb)
  );
  RETURN true;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_analytics_ingest(text, text, text, text, text, text, text, text, text, text, text, text, text, text, integer, integer, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_analytics_ingest(text, text, text, text, text, text, text, text, text, text, text, text, text, text, integer, integer, jsonb) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_analytics_record_consent(
  p_site_key text,
  p_consent_id text,
  p_analytics boolean,
  p_replay boolean,
  p_marketing boolean,
  p_decision text,
  p_source_url text,
  p_ua_hash text
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_site record;
  v_id uuid;
BEGIN
  SELECT tenant_id, id, banner_version INTO v_site
  FROM analytics_sites
  WHERE site_key = btrim(p_site_key);
  IF NOT FOUND THEN
    RETURN NULL;
  END IF;

  INSERT INTO analytics_consents (
    tenant_id, site_id, consent_id, banner_version,
    necessary, analytics, replay, marketing, decision, source_url, user_agent_hash
  )
  VALUES (
    v_site.tenant_id, v_site.id, btrim(p_consent_id), v_site.banner_version,
    true, p_analytics, p_replay, p_marketing, p_decision,
    COALESCE(p_source_url, ''), COALESCE(p_ua_hash, '')
  )
  RETURNING id INTO v_id;
  RETURN v_id;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_analytics_record_consent(text, text, boolean, boolean, boolean, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_analytics_record_consent(text, text, boolean, boolean, boolean, text, text, text) TO manduo_app;

-- +goose StatementBegin
CREATE FUNCTION public_analytics_append_replay(
  p_site_key text,
  p_replay_session_id text,
  p_entry_path text,
  p_device_type text,
  p_browser text,
  p_viewport_width integer,
  p_viewport_height integer,
  p_duration_ms integer,
  p_events jsonb
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  v_site record;
  v_added integer;
BEGIN
  SELECT tenant_id, id, replay_enabled INTO v_site
  FROM analytics_sites
  WHERE site_key = btrim(p_site_key);
  IF NOT FOUND OR NOT v_site.replay_enabled THEN
    RETURN false;
  END IF;

  v_added := COALESCE(jsonb_array_length(p_events), 0);
  IF v_added = 0 THEN
    RETURN true;
  END IF;

  INSERT INTO analytics_replays (
    tenant_id, site_id, replay_session_id, entry_path, device_type, browser,
    viewport_width, viewport_height, event_count, duration_ms, events
  )
  VALUES (
    v_site.tenant_id, v_site.id, btrim(p_replay_session_id),
    COALESCE(NULLIF(p_entry_path, ''), '/'),
    COALESCE(NULLIF(p_device_type, ''), 'desktop'),
    COALESCE(NULLIF(p_browser, ''), 'Unknown'),
    GREATEST(320, COALESCE(p_viewport_width, 1280)),
    GREATEST(320, COALESCE(p_viewport_height, 720)),
    v_added, GREATEST(0, COALESCE(p_duration_ms, 0)), p_events
  )
  ON CONFLICT (tenant_id, site_id, replay_session_id) DO UPDATE SET
    event_count = LEAST(2000, analytics_replays.event_count + v_added),
    duration_ms = GREATEST(analytics_replays.duration_ms, EXCLUDED.duration_ms),
    events = CASE
      WHEN jsonb_array_length(analytics_replays.events) < 2000 THEN analytics_replays.events || EXCLUDED.events
      ELSE analytics_replays.events
    END,
    updated_at = now();

  RETURN true;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_analytics_append_replay(text, text, text, text, text, integer, integer, integer, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_analytics_append_replay(text, text, text, text, text, integer, integer, integer, jsonb) TO manduo_app;

-- +goose Down
DROP FUNCTION public_analytics_append_replay(text, text, text, text, text, integer, integer, integer, jsonb);
DROP FUNCTION public_analytics_record_consent(text, text, boolean, boolean, boolean, text, text, text);
DROP FUNCTION public_analytics_ingest(text, text, text, text, text, text, text, text, text, text, text, text, text, text, integer, integer, jsonb);
DROP FUNCTION public_analytics_site_config(text);
DROP TABLE analytics_replays;
DROP TABLE analytics_consents;
DROP TABLE analytics_events;
DROP TABLE analytics_sites;
