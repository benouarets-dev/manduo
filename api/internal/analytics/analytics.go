// Package analytics bildet M19 DSGVO-konformes Web-Analytics (Umami-Stil),
// Cookie-Banner-Konfiguration, revisionssicheres Consent-Protokoll & Session Replays ab.
package analytics

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var ErrNotFound = errors.New("not found")

type BannerConfig struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	PrivacyURL     string `json:"privacyUrl"`
	AcceptAllLabel string `json:"acceptAllLabel"`
	RejectAllLabel string `json:"rejectAllLabel"`
	SaveLabel      string `json:"saveLabel"`
	Position       string `json:"position"` // bottom-left | bottom-right | bottom-bar
}

func defaultBannerConfig() BannerConfig {
	return BannerConfig{
		Title:          "Datenschutz & Cookies",
		Description:    "Wir verwenden datenschutzfreundliche, anonyme Reichweitenmessung ohne Weitergabe an Dritte. Du entscheidest selbst über optionale Kategorien.",
		PrivacyURL:     "/datenschutz",
		AcceptAllLabel: "Alle akzeptieren",
		RejectAllLabel: "Nur notwendige",
		SaveLabel:      "Auswahl speichern",
		Position:       "bottom-right",
	}
}

type Site struct {
	ID                uuid.UUID    `json:"id"`
	Name              string       `json:"name"`
	Domain            string       `json:"domain"`
	SiteKey           string       `json:"siteKey"`
	CookielessDefault bool         `json:"cookielessDefault"`
	RespectDNT        bool         `json:"respectDnt"`
	ReplayEnabled     bool         `json:"replayEnabled"`
	ReplaySampleRate  int          `json:"replaySampleRate"`
	ReplayMaskInputs  bool         `json:"replayMaskInputs"`
	BannerEnabled     bool         `json:"bannerEnabled"`
	BannerConfig      BannerConfig `json:"bannerConfig"`
	BannerVersion     int          `json:"bannerVersion"`
	CreatedAt         time.Time    `json:"createdAt"`
	UpdatedAt         time.Time    `json:"updatedAt"`
}

type SiteInput struct {
	Name              string        `json:"name"`
	Domain            string        `json:"domain"`
	CookielessDefault *bool         `json:"cookielessDefault"`
	RespectDNT        *bool         `json:"respectDnt"`
	ReplayEnabled     bool          `json:"replayEnabled"`
	ReplaySampleRate  int           `json:"replaySampleRate"`
	ReplayMaskInputs  *bool         `json:"replayMaskInputs"`
	BannerEnabled     *bool         `json:"bannerEnabled"`
	BannerConfig      *BannerConfig `json:"bannerConfig"`
}

type PublicSiteConfig struct {
	SiteName          string       `json:"siteName"`
	Domain            string       `json:"domain"`
	CookielessDefault bool         `json:"cookielessDefault"`
	RespectDNT        bool         `json:"respectDnt"`
	ReplayEnabled     bool         `json:"replayEnabled"`
	ReplaySampleRate  int          `json:"replaySampleRate"`
	ReplayMaskInputs  bool         `json:"replayMaskInputs"`
	BannerEnabled     bool         `json:"bannerEnabled"`
	BannerConfig      BannerConfig `json:"bannerConfig"`
	BannerVersion     int          `json:"bannerVersion"`
	ETag              string       `json:"etag"`
}

type CollectInput struct {
	EventType   string         `json:"eventType"` // pageview | event
	EventName   string         `json:"eventName"`
	Path        string         `json:"path"`
	Referrer    string         `json:"referrer"`
	UTMSource   string         `json:"utmSource"`
	UTMMedium   string         `json:"utmMedium"`
	UTMCampaign string         `json:"utmCampaign"`
	Language    string         `json:"language"`
	ScreenWidth int            `json:"screenWidth"`
	DurationMs  int            `json:"durationMs"`
	Props       map[string]any `json:"props"`
}

type ConsentInput struct {
	ConsentID string `json:"consentId"`
	Analytics bool   `json:"analytics"`
	Replay    bool   `json:"replay"`
	Marketing bool   `json:"marketing"`
	Decision  string `json:"decision"` // accept_all | reject_all | custom
	SourceURL string `json:"sourceUrl"`
}

type ConsentRecord struct {
	ID            uuid.UUID `json:"id"`
	ConsentID     string    `json:"consentId"`
	BannerVersion int       `json:"bannerVersion"`
	Necessary     bool      `json:"necessary"`
	Analytics     bool      `json:"analytics"`
	Replay        bool      `json:"replay"`
	Marketing     bool      `json:"marketing"`
	Decision      string    `json:"decision"`
	SourceURL     string    `json:"sourceUrl"`
	CreatedAt     time.Time `json:"createdAt"`
}

type ReplayEvent struct {
	T       int64  `json:"t"`    // ms seit Session-Start
	Type    string `json:"type"` // move | click | scroll | navigate | resize
	X       int    `json:"x,omitempty"`
	Y       int    `json:"y,omitempty"`
	ScrollY int    `json:"scrollY,omitempty"`
	Path    string `json:"path,omitempty"`
	Target  string `json:"target,omitempty"`
	Label   string `json:"label,omitempty"`
}

type ReplayIngestInput struct {
	ReplaySessionID string        `json:"replaySessionId"`
	EntryPath       string        `json:"entryPath"`
	ViewportWidth   int           `json:"viewportWidth"`
	ViewportHeight  int           `json:"viewportHeight"`
	DurationMs      int           `json:"durationMs"`
	Events          []ReplayEvent `json:"events"`
}

type ReplaySummary struct {
	ID              uuid.UUID `json:"id"`
	ReplaySessionID string    `json:"replaySessionId"`
	EntryPath       string    `json:"entryPath"`
	DeviceType      string    `json:"deviceType"`
	Browser         string    `json:"browser"`
	ViewportWidth   int       `json:"viewportWidth"`
	ViewportHeight  int       `json:"viewportHeight"`
	EventCount      int       `json:"eventCount"`
	DurationMs      int       `json:"durationMs"`
	StartedAt       time.Time `json:"startedAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type ReplayDetail struct {
	ReplaySummary
	Events []ReplayEvent `json:"events"`
}

type MetricBucket struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

type DailyPoint struct {
	Date      string `json:"date"`
	Pageviews int64  `json:"pageviews"`
	Visitors  int64  `json:"visitors"`
}

type ConsentStats struct {
	Total          int64 `json:"total"`
	AnalyticsOptIn int64 `json:"analyticsOptIn"`
	ReplayOptIn    int64 `json:"replayOptIn"`
	MarketingOptIn int64 `json:"marketingOptIn"`
}

type Summary struct {
	SiteID            uuid.UUID      `json:"siteId"`
	Days              int            `json:"days"`
	Pageviews         int64          `json:"pageviews"`
	Visitors          int64          `json:"visitors"`
	CustomEvents      int64          `json:"customEvents"`
	ActiveVisitors5m  int64          `json:"activeVisitors5m"`
	BounceRatePercent int            `json:"bounceRatePercent"`
	AvgDurationSec    int            `json:"avgDurationSec"`
	Daily             []DailyPoint   `json:"daily"`
	TopPages          []MetricBucket `json:"topPages"`
	TopReferrers      []MetricBucket `json:"topReferrers"`
	TopEvents         []MetricBucket `json:"topEvents"`
	TopCampaigns      []MetricBucket `json:"topCampaigns"`
	Devices           []MetricBucket `json:"devices"`
	Browsers          []MetricBucket `json:"browsers"`
	OperatingSystems  []MetricBucket `json:"operatingSystems"`
	Consents          ConsentStats   `json:"consents"`
}

func normalizeSiteInput(in *SiteInput) (cookieless, dnt, maskInputs, bannerOn bool, cfg BannerConfig, err error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Domain = strings.ToLower(strings.TrimSpace(in.Domain))
	in.Domain = strings.TrimPrefix(in.Domain, "https://")
	in.Domain = strings.TrimPrefix(in.Domain, "http://")
	in.Domain = strings.TrimRight(in.Domain, "/")
	if in.ReplaySampleRate == 0 {
		in.ReplaySampleRate = 25
	}
	cookieless = true
	if in.CookielessDefault != nil {
		cookieless = *in.CookielessDefault
	}
	dnt = true
	if in.RespectDNT != nil {
		dnt = *in.RespectDNT
	}
	maskInputs = true
	if in.ReplayMaskInputs != nil {
		maskInputs = *in.ReplayMaskInputs
	}
	bannerOn = true
	if in.BannerEnabled != nil {
		bannerOn = *in.BannerEnabled
	}
	cfg = defaultBannerConfig()
	if in.BannerConfig != nil {
		if strings.TrimSpace(in.BannerConfig.Title) != "" {
			cfg.Title = strings.TrimSpace(in.BannerConfig.Title)
		}
		if strings.TrimSpace(in.BannerConfig.Description) != "" {
			cfg.Description = strings.TrimSpace(in.BannerConfig.Description)
		}
		if strings.TrimSpace(in.BannerConfig.PrivacyURL) != "" {
			cfg.PrivacyURL = strings.TrimSpace(in.BannerConfig.PrivacyURL)
		}
		if strings.TrimSpace(in.BannerConfig.AcceptAllLabel) != "" {
			cfg.AcceptAllLabel = strings.TrimSpace(in.BannerConfig.AcceptAllLabel)
		}
		if strings.TrimSpace(in.BannerConfig.RejectAllLabel) != "" {
			cfg.RejectAllLabel = strings.TrimSpace(in.BannerConfig.RejectAllLabel)
		}
		if strings.TrimSpace(in.BannerConfig.SaveLabel) != "" {
			cfg.SaveLabel = strings.TrimSpace(in.BannerConfig.SaveLabel)
		}
		if in.BannerConfig.Position == "bottom-left" || in.BannerConfig.Position == "bottom-right" || in.BannerConfig.Position == "bottom-bar" {
			cfg.Position = in.BannerConfig.Position
		}
	}

	v := customers.ValidationError{}
	if in.Name == "" {
		v["name"] = "Bezeichnung ist erforderlich."
	} else if utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Höchstens 120 Zeichen."
	}
	if in.Domain == "" {
		v["domain"] = "Domain ist erforderlich (z. B. benouarets.digital)."
	}
	if in.ReplaySampleRate < 1 || in.ReplaySampleRate > 100 {
		v["replaySampleRate"] = "Sample-Rate zwischen 1 und 100 %."
	}
	if len(v) > 0 {
		return false, false, false, false, cfg, v
	}
	return cookieless, dnt, maskInputs, bannerOn, cfg, nil
}

func scanSite(row pgx.Row) (Site, error) {
	var s Site
	var rawCfg []byte
	err := row.Scan(
		&s.ID, &s.Name, &s.Domain, &s.SiteKey, &s.CookielessDefault, &s.RespectDNT,
		&s.ReplayEnabled, &s.ReplaySampleRate, &s.ReplayMaskInputs,
		&s.BannerEnabled, &rawCfg, &s.BannerVersion, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return Site{}, err
	}
	s.BannerConfig = defaultBannerConfig()
	if len(rawCfg) > 0 {
		_ = json.Unmarshal(rawCfg, &s.BannerConfig)
	}
	return s, nil
}

const siteCols = `id, name, domain, site_key, cookieless_default, respect_dnt,
  replay_enabled, replay_sample_rate, replay_mask_inputs,
  banner_enabled, banner_config, banner_version, created_at, updated_at`

func ListSites(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Site, error) {
	rows, err := tx.Query(ctx, `SELECT `+siteCols+` FROM analytics_sites WHERE tenant_id = $1 ORDER BY created_at ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Site{}
	for rows.Next() {
		item, err := scanSite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func CreateSite(ctx context.Context, tx pgx.Tx, a database.Actor, in SiteInput) (Site, error) {
	cookieless, dnt, maskInputs, bannerOn, cfg, err := normalizeSiteInput(&in)
	if err != nil {
		return Site{}, err
	}
	keyBytes := make([]byte, 12)
	_, _ = rand.Read(keyBytes)
	siteKey := "mdu_site_" + hex.EncodeToString(keyBytes)
	cfgJSON, _ := json.Marshal(cfg)

	s, err := scanSite(tx.QueryRow(ctx, `
INSERT INTO analytics_sites (
  tenant_id, name, domain, site_key, cookieless_default, respect_dnt,
  replay_enabled, replay_sample_rate, replay_mask_inputs,
  banner_enabled, banner_config
)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
RETURNING `+siteCols,
		a.TenantID, in.Name, in.Domain, siteKey, cookieless, dnt,
		in.ReplayEnabled, in.ReplaySampleRate, maskInputs, bannerOn, cfgJSON))
	if err != nil {
		return Site{}, err
	}
	if err := database.Audit(ctx, tx, a, "analytics_site.created", "analytics_site", s.ID); err != nil {
		return Site{}, err
	}
	return s, nil
}

func UpdateSite(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in SiteInput) (Site, error) {
	cookieless, dnt, maskInputs, bannerOn, cfg, err := normalizeSiteInput(&in)
	if err != nil {
		return Site{}, err
	}
	cfgJSON, _ := json.Marshal(cfg)
	s, err := scanSite(tx.QueryRow(ctx, `
UPDATE analytics_sites
SET name = $3, domain = $4, cookieless_default = $5, respect_dnt = $6,
    replay_enabled = $7, replay_sample_rate = $8, replay_mask_inputs = $9,
    banner_enabled = $10, banner_config = $11::jsonb,
    banner_version = banner_version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING `+siteCols,
		a.TenantID, id, in.Name, in.Domain, cookieless, dnt,
		in.ReplayEnabled, in.ReplaySampleRate, maskInputs, bannerOn, cfgJSON))
	if errors.Is(err, pgx.ErrNoRows) {
		return Site{}, ErrNotFound
	}
	if err != nil {
		return Site{}, err
	}
	if err := database.Audit(ctx, tx, a, "analytics_site.updated", "analytics_site", s.ID); err != nil {
		return Site{}, err
	}
	return s, nil
}

func DeleteSite(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM analytics_sites WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "analytics_site.deleted", "analytics_site", id)
}

func GetSummary(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID, days int) (Summary, error) {
	if days <= 0 || days > 365 {
		days = 30
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM analytics_sites WHERE tenant_id = $1 AND id = $2)`, a.TenantID, siteID).Scan(&exists); err != nil {
		return Summary{}, err
	}
	if !exists {
		return Summary{}, ErrNotFound
	}

	since := time.Now().UTC().AddDate(0, 0, -days)
	out := Summary{
		SiteID:           siteID,
		Days:             days,
		Daily:            []DailyPoint{},
		TopPages:         []MetricBucket{},
		TopReferrers:     []MetricBucket{},
		TopEvents:        []MetricBucket{},
		TopCampaigns:     []MetricBucket{},
		Devices:          []MetricBucket{},
		Browsers:         []MetricBucket{},
		OperatingSystems: []MetricBucket{},
	}

	var totalDur int64
	if err := tx.QueryRow(ctx, `
SELECT
  COUNT(*) FILTER (WHERE event_type = 'pageview'),
  COUNT(DISTINCT session_hash),
  COUNT(*) FILTER (WHERE event_type = 'event'),
  COALESCE(AVG(duration_ms) FILTER (WHERE duration_ms > 0), 0)::bigint,
  COUNT(DISTINCT session_hash) FILTER (WHERE created_at >= now() - interval '5 minutes')
FROM analytics_events
WHERE tenant_id = $1 AND site_id = $2 AND created_at >= $3`,
		a.TenantID, siteID, since).Scan(&out.Pageviews, &out.Visitors, &out.CustomEvents, &totalDur, &out.ActiveVisitors5m); err != nil {
		return Summary{}, err
	}
	out.AvgDurationSec = int(totalDur / 1000)

	// Absprungrate: Anteil der Sessions mit genau 1 Pageview.
	if out.Visitors > 0 {
		var bounces int64
		if err := tx.QueryRow(ctx, `
SELECT COUNT(*) FROM (
  SELECT session_hash
  FROM analytics_events
  WHERE tenant_id = $1 AND site_id = $2 AND created_at >= $3 AND event_type = 'pageview'
  GROUP BY session_hash
  HAVING COUNT(*) = 1
) b`, a.TenantID, siteID, since).Scan(&bounces); err == nil {
			out.BounceRatePercent = int((bounces * 100) / out.Visitors)
		}
	}

	// Tagesreihe.
	dayRows, err := tx.Query(ctx, `
SELECT to_char((created_at AT TIME ZONE 'Europe/Berlin')::date, 'YYYY-MM-DD') AS d,
       COUNT(*) FILTER (WHERE event_type = 'pageview'),
       COUNT(DISTINCT session_hash)
FROM analytics_events
WHERE tenant_id = $1 AND site_id = $2 AND created_at >= $3
GROUP BY 1
ORDER BY 1 ASC`, a.TenantID, siteID, since)
	if err != nil {
		return Summary{}, err
	}
	for dayRows.Next() {
		var p DailyPoint
		if err := dayRows.Scan(&p.Date, &p.Pageviews, &p.Visitors); err != nil {
			dayRows.Close()
			return Summary{}, err
		}
		out.Daily = append(out.Daily, p)
	}
	dayRows.Close()

	queryBuckets := func(sql string) ([]MetricBucket, error) {
		rows, err := tx.Query(ctx, sql, a.TenantID, siteID, since)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		res := []MetricBucket{}
		for rows.Next() {
			var b MetricBucket
			if err := rows.Scan(&b.Label, &b.Count); err != nil {
				return nil, err
			}
			res = append(res, b)
		}
		return res, rows.Err()
	}

	out.TopPages, _ = queryBuckets(`SELECT path, COUNT(*) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 AND event_type='pageview' GROUP BY path ORDER BY 2 DESC LIMIT 10`)
	out.TopReferrers, _ = queryBuckets(`SELECT CASE WHEN referrer_host='' THEN 'Direkt' ELSE referrer_host END, COUNT(*) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 AND event_type='pageview' GROUP BY 1 ORDER BY 2 DESC LIMIT 10`)
	out.TopEvents, _ = queryBuckets(`SELECT event_name, COUNT(*) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 AND event_type='event' AND event_name<>'' GROUP BY event_name ORDER BY 2 DESC LIMIT 10`)
	out.TopCampaigns, _ = queryBuckets(`SELECT utm_campaign, COUNT(*) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 AND utm_campaign<>'' GROUP BY utm_campaign ORDER BY 2 DESC LIMIT 10`)
	out.Devices, _ = queryBuckets(`SELECT device_type, COUNT(DISTINCT session_hash) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 GROUP BY device_type ORDER BY 2 DESC`)
	out.Browsers, _ = queryBuckets(`SELECT browser, COUNT(DISTINCT session_hash) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 GROUP BY browser ORDER BY 2 DESC LIMIT 8`)
	out.OperatingSystems, _ = queryBuckets(`SELECT os, COUNT(DISTINCT session_hash) FROM analytics_events WHERE tenant_id=$1 AND site_id=$2 AND created_at>=$3 GROUP BY os ORDER BY 2 DESC LIMIT 8`)

	_ = tx.QueryRow(ctx, `
SELECT
  COUNT(*),
  COUNT(*) FILTER (WHERE analytics = true),
  COUNT(*) FILTER (WHERE replay = true),
  COUNT(*) FILTER (WHERE marketing = true)
FROM analytics_consents
WHERE tenant_id = $1 AND site_id = $2 AND created_at >= $3`,
		a.TenantID, siteID, since).Scan(
		&out.Consents.Total, &out.Consents.AnalyticsOptIn,
		&out.Consents.ReplayOptIn, &out.Consents.MarketingOptIn,
	)

	return out, nil
}

func ListConsents(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID) ([]ConsentRecord, error) {
	rows, err := tx.Query(ctx, `
SELECT id, consent_id, banner_version, necessary, analytics, replay, marketing, decision, source_url, created_at
FROM analytics_consents
WHERE tenant_id = $1 AND site_id = $2
ORDER BY created_at DESC
LIMIT 200`, a.TenantID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConsentRecord{}
	for rows.Next() {
		var r ConsentRecord
		if err := rows.Scan(&r.ID, &r.ConsentID, &r.BannerVersion, &r.Necessary, &r.Analytics, &r.Replay, &r.Marketing, &r.Decision, &r.SourceURL, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func ListReplays(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID) ([]ReplaySummary, error) {
	rows, err := tx.Query(ctx, `
SELECT id, replay_session_id, entry_path, device_type, browser,
       viewport_width, viewport_height, event_count, duration_ms, started_at, updated_at
FROM analytics_replays
WHERE tenant_id = $1 AND site_id = $2
ORDER BY updated_at DESC
LIMIT 100`, a.TenantID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReplaySummary{}
	for rows.Next() {
		var r ReplaySummary
		if err := rows.Scan(&r.ID, &r.ReplaySessionID, &r.EntryPath, &r.DeviceType, &r.Browser, &r.ViewportWidth, &r.ViewportHeight, &r.EventCount, &r.DurationMs, &r.StartedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func GetReplay(ctx context.Context, tx pgx.Tx, a database.Actor, siteID, replayID uuid.UUID) (ReplayDetail, error) {
	var d ReplayDetail
	var raw []byte
	err := tx.QueryRow(ctx, `
SELECT id, replay_session_id, entry_path, device_type, browser,
       viewport_width, viewport_height, event_count, duration_ms, started_at, updated_at, events
FROM analytics_replays
WHERE tenant_id = $1 AND site_id = $2 AND id = $3`, a.TenantID, siteID, replayID).Scan(
		&d.ID, &d.ReplaySessionID, &d.EntryPath, &d.DeviceType, &d.Browser,
		&d.ViewportWidth, &d.ViewportHeight, &d.EventCount, &d.DurationMs,
		&d.StartedAt, &d.UpdatedAt, &raw,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReplayDetail{}, ErrNotFound
	}
	if err != nil {
		return ReplayDetail{}, err
	}
	d.Events = []ReplayEvent{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &d.Events)
	}
	return d, nil
}

// PublicGetConfig lädt die Banner- & Tracking-Konfiguration für das Website-SDK inkl. ETag.
func PublicGetConfig(ctx context.Context, pool *pgxpool.Pool, siteKey string) (PublicSiteConfig, error) {
	var tid, sid uuid.UUID
	var out PublicSiteConfig
	var rawCfg []byte
	var updatedAt time.Time
	err := pool.QueryRow(ctx, `SELECT * FROM public_analytics_site_config($1)`, siteKey).Scan(
		&tid, &sid, &out.SiteName, &out.Domain,
		&out.CookielessDefault, &out.RespectDNT,
		&out.ReplayEnabled, &out.ReplaySampleRate, &out.ReplayMaskInputs,
		&out.BannerEnabled, &rawCfg, &out.BannerVersion, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicSiteConfig{}, ErrNotFound
	}
	if err != nil {
		return PublicSiteConfig{}, err
	}
	out.BannerConfig = defaultBannerConfig()
	if len(rawCfg) > 0 {
		_ = json.Unmarshal(rawCfg, &out.BannerConfig)
	}
	out.ETag = fmt.Sprintf(`"site-%s-v%d"`, sid.String()[:8], out.BannerVersion)
	return out, nil
}

// ParseUserAgent leitet Gerätetyp, Browser und OS anonym aus dem User-Agent ab (keine Speicherung des vollen UA).
func ParseUserAgent(ua string) (device, browser, osName string) {
	l := strings.ToLower(ua)
	device = "desktop"
	switch {
	case strings.Contains(l, "ipad") || strings.Contains(l, "tablet"):
		device = "tablet"
	case strings.Contains(l, "mobile") || strings.Contains(l, "iphone") || strings.Contains(l, "android"):
		device = "mobile"
	}
	browser = "Other"
	switch {
	case strings.Contains(l, "edg/"):
		browser = "Edge"
	case strings.Contains(l, "firefox/"):
		browser = "Firefox"
	case strings.Contains(l, "chrome/") && !strings.Contains(l, "edg/"):
		browser = "Chrome"
	case strings.Contains(l, "safari/") && !strings.Contains(l, "chrome/"):
		browser = "Safari"
	}
	osName = "Other"
	switch {
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad"):
		osName = "iOS"
	case strings.Contains(l, "android"):
		osName = "Android"
	case strings.Contains(l, "mac os x"):
		osName = "macOS"
	case strings.Contains(l, "windows"):
		osName = "Windows"
	case strings.Contains(l, "linux"):
		osName = "Linux"
	}
	return device, browser, osName
}

// DailyAnonymousSessionHash bildet einen nicht umkehrbaren Tages-Session-Hash ohne PII-Speicherung.
func DailyAnonymousSessionHash(siteKey, remoteAddr, ua string) string {
	day := time.Now().UTC().Format(time.DateOnly)
	h := sha256.Sum256([]byte(siteKey + "|" + day + "|" + remoteAddr + "|" + ua))
	return hex.EncodeToString(h[:16])
}

func PublicCollect(ctx context.Context, pool *pgxpool.Pool, siteKey, remoteAddr, ua, country string, in CollectInput) error {
	evType := strings.ToLower(strings.TrimSpace(in.EventType))
	if evType == "" {
		evType = "pageview"
	}
	if evType != "pageview" && evType != "event" {
		return customers.ValidationError{"eventType": "Erlaubt sind pageview oder event."}
	}
	refHost := ""
	if strings.TrimSpace(in.Referrer) != "" {
		if u, err := url.Parse(strings.TrimSpace(in.Referrer)); err == nil {
			refHost = strings.ToLower(u.Hostname())
		}
	}
	device, browser, osName := ParseUserAgent(ua)
	sessionHash := DailyAnonymousSessionHash(siteKey, remoteAddr, ua)
	propsJSON, _ := json.Marshal(in.Props)
	if in.Props == nil {
		propsJSON = []byte("{}")
	}

	var ok bool
	err := pool.QueryRow(ctx, `
SELECT public_analytics_ingest($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb)`,
		siteKey, sessionHash, evType, strings.TrimSpace(in.EventName), strings.TrimSpace(in.Path),
		refHost, strings.TrimSpace(in.UTMSource), strings.TrimSpace(in.UTMMedium), strings.TrimSpace(in.UTMCampaign),
		device, browser, osName, strings.ToUpper(strings.TrimSpace(country)), strings.TrimSpace(in.Language),
		in.ScreenWidth, in.DurationMs, propsJSON).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func PublicRecordConsent(ctx context.Context, pool *pgxpool.Pool, siteKey, ua string, in ConsentInput) (uuid.UUID, error) {
	in.ConsentID = strings.TrimSpace(in.ConsentID)
	in.Decision = strings.ToLower(strings.TrimSpace(in.Decision))
	v := customers.ValidationError{}
	if in.ConsentID == "" {
		v["consentId"] = "consentId ist erforderlich."
	} else if utf8.RuneCountInString(in.ConsentID) > 100 {
		v["consentId"] = "Höchstens 100 Zeichen."
	}
	if utf8.RuneCountInString(in.SourceURL) > 2000 {
		v["sourceUrl"] = "Höchstens 2000 Zeichen."
	}
	if in.Decision != "accept_all" && in.Decision != "reject_all" && in.Decision != "custom" {
		v["decision"] = "Erlaubt sind accept_all, reject_all oder custom."
	}
	if len(v) > 0 {
		return uuid.Nil, v
	}
	uaHash := sha256.Sum256([]byte(ua))
	var id *uuid.UUID
	err := pool.QueryRow(ctx, `
SELECT public_analytics_record_consent($1,$2,$3,$4,$5,$6,$7,$8)`,
		siteKey, in.ConsentID, in.Analytics, in.Replay, in.Marketing, in.Decision,
		strings.TrimSpace(in.SourceURL), hex.EncodeToString(uaHash[:])).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	if id == nil {
		return uuid.Nil, ErrNotFound
	}
	return *id, nil
}

func PublicAppendReplay(ctx context.Context, pool *pgxpool.Pool, siteKey, ua string, in ReplayIngestInput) error {
	in.ReplaySessionID = strings.TrimSpace(in.ReplaySessionID)
	if in.ReplaySessionID == "" {
		return customers.ValidationError{"replaySessionId": "replaySessionId ist erforderlich."}
	}
	if len(in.Events) > 200 {
		in.Events = in.Events[:200]
	}
	device, browser, _ := ParseUserAgent(ua)
	evJSON, _ := json.Marshal(in.Events)

	var ok bool
	err := pool.QueryRow(ctx, `
SELECT public_analytics_append_replay($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)`,
		siteKey, in.ReplaySessionID, strings.TrimSpace(in.EntryPath), device, browser,
		in.ViewportWidth, in.ViewportHeight, in.DurationMs, evJSON).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// --- Umami Conversion-Funnels & DSGVO Consent CSV-Export ---

type FunnelStep struct {
	Label      string `json:"label"`
	MatchType  string `json:"matchType"`  // path | event
	MatchValue string `json:"matchValue"` // z. B. /preise oder signup_click
}

type FunnelInput struct {
	Name  string       `json:"name"`
	Steps []FunnelStep `json:"steps"`
}

type FunnelStepResult struct {
	Label                      string `json:"label"`
	MatchType                  string `json:"matchType"`
	MatchValue                 string `json:"matchValue"`
	Visitors                   int64  `json:"visitors"`
	ConversionFromStartPercent int    `json:"conversionFromStartPercent"`
	StepConversionPercent      int    `json:"stepConversionPercent"`
	DropOffPercent             int    `json:"dropOffPercent"`
}

type FunnelResult struct {
	ID        uuid.UUID          `json:"id"`
	Name      string             `json:"name"`
	Days      int                `json:"days"`
	Steps     []FunnelStepResult `json:"steps"`
	CreatedAt time.Time          `json:"createdAt"`
}

func CreateFunnel(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID, in FunnelInput) (FunnelResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	v := customers.ValidationError{}
	if in.Name == "" {
		v["name"] = "Funnel-Name ist erforderlich."
	}
	cleanSteps := []FunnelStep{}
	for _, st := range in.Steps {
		st.Label = strings.TrimSpace(st.Label)
		st.MatchType = strings.ToLower(strings.TrimSpace(st.MatchType))
		st.MatchValue = strings.TrimSpace(st.MatchValue)
		if st.MatchType != "path" && st.MatchType != "event" {
			st.MatchType = "path"
		}
		if st.MatchValue == "" {
			continue
		}
		if st.Label == "" {
			st.Label = st.MatchValue
		}
		cleanSteps = append(cleanSteps, st)
	}
	if len(cleanSteps) < 2 {
		v["steps"] = "Ein Funnel benötigt mindestens zwei Schritte."
	}
	if len(cleanSteps) > 10 {
		v["steps"] = "Höchstens 10 Funnel-Schritte."
	}
	if len(v) > 0 {
		return FunnelResult{}, v
	}

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM analytics_sites WHERE tenant_id = $1 AND id = $2)`, a.TenantID, siteID).Scan(&exists); err != nil {
		return FunnelResult{}, err
	}
	if !exists {
		return FunnelResult{}, ErrNotFound
	}

	rawSteps, _ := json.Marshal(cleanSteps)
	var id uuid.UUID
	var createdAt time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO analytics_funnels (tenant_id, site_id, name, steps)
VALUES ($1, $2, $3, $4::jsonb)
RETURNING id, created_at`, a.TenantID, siteID, in.Name, rawSteps).Scan(&id, &createdAt)
	if err != nil {
		return FunnelResult{}, err
	}
	if err := database.Audit(ctx, tx, a, "analytics_funnel.created", "analytics_funnel", id); err != nil {
		return FunnelResult{}, err
	}
	stepsOut := make([]FunnelStepResult, 0, len(cleanSteps))
	for _, st := range cleanSteps {
		stepsOut = append(stepsOut, FunnelStepResult{Label: st.Label, MatchType: st.MatchType, MatchValue: st.MatchValue})
	}
	return FunnelResult{ID: id, Name: in.Name, Days: 30, Steps: stepsOut, CreatedAt: createdAt}, nil
}

func DeleteFunnel(ctx context.Context, tx pgx.Tx, a database.Actor, siteID, funnelID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM analytics_funnels WHERE tenant_id = $1 AND site_id = $2 AND id = $3`, a.TenantID, siteID, funnelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "analytics_funnel.deleted", "analytics_funnel", funnelID)
}

func ListFunnels(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID, days int) ([]FunnelResult, error) {
	if days <= 0 || days > 365 {
		days = 30
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM analytics_sites WHERE tenant_id = $1 AND id = $2)`, a.TenantID, siteID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}

	type funnelRow struct {
		id        uuid.UUID
		name      string
		steps     []FunnelStep
		createdAt time.Time
	}
	rows, err := tx.Query(ctx, `
SELECT id, name, steps, created_at
FROM analytics_funnels
WHERE tenant_id = $1 AND site_id = $2
ORDER BY created_at ASC`, a.TenantID, siteID)
	if err != nil {
		return nil, err
	}
	funnels := []funnelRow{}
	for rows.Next() {
		var r funnelRow
		var raw []byte
		if err := rows.Scan(&r.id, &r.name, &raw, &r.createdAt); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal(raw, &r.steps)
		funnels = append(funnels, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(funnels) == 0 {
		return []FunnelResult{}, nil
	}

	// Lade chronologische Events pro Session im Zeitraum und werte strikte Schrittfolge je Funnel aus.
	since := time.Now().UTC().AddDate(0, 0, -days)
	type evItem struct {
		eventType string
		eventName string
		path      string
	}
	evRows, err := tx.Query(ctx, `
SELECT session_hash, event_type, event_name, path
FROM analytics_events
WHERE tenant_id = $1 AND site_id = $2 AND created_at >= $3
ORDER BY created_at ASC, id ASC`, a.TenantID, siteID, since)
	if err != nil {
		return nil, err
	}
	sessions := map[string][]evItem{}
	for evRows.Next() {
		var sh string
		var ev evItem
		if err := evRows.Scan(&sh, &ev.eventType, &ev.eventName, &ev.path); err != nil {
			evRows.Close()
			return nil, err
		}
		sessions[sh] = append(sessions[sh], ev)
	}
	evRows.Close()
	if err := evRows.Err(); err != nil {
		return nil, err
	}

	out := make([]FunnelResult, 0, len(funnels))
	for _, f := range funnels {
		counts := make([]int64, len(f.steps))
		for _, seq := range sessions {
			stepIdx := 0
			for _, ev := range seq {
				if stepIdx >= len(f.steps) {
					break
				}
				st := f.steps[stepIdx]
				matched := false
				if st.MatchType == "event" {
					matched = ev.eventType == "event" && ev.eventName == st.MatchValue
				} else {
					matched = ev.eventType == "pageview" && (ev.path == st.MatchValue || strings.HasPrefix(ev.path, st.MatchValue+"?"))
				}
				if matched {
					counts[stepIdx]++
					stepIdx++
				}
			}
		}
		stepResults := make([]FunnelStepResult, len(f.steps))
		for i, st := range f.steps {
			convStart := 0
			convStep := 0
			dropOff := 0
			if i == 0 {
				if counts[0] > 0 {
					convStart = 100
					convStep = 100
				}
			} else {
				if counts[0] > 0 {
					convStart = int((counts[i] * 100) / counts[0])
				}
				if counts[i-1] > 0 {
					convStep = int((counts[i] * 100) / counts[i-1])
					dropOff = 100 - convStep
				}
			}
			stepResults[i] = FunnelStepResult{
				Label:                      st.Label,
				MatchType:                  st.MatchType,
				MatchValue:                 st.MatchValue,
				Visitors:                   counts[i],
				ConversionFromStartPercent: convStart,
				StepConversionPercent:      convStep,
				DropOffPercent:             dropOff,
			}
		}
		out = append(out, FunnelResult{
			ID:        f.id,
			Name:      f.name,
			Days:      days,
			Steps:     stepResults,
			CreatedAt: f.createdAt,
		})
	}
	return out, nil
}

// ExportConsentsCSV exportiert das DSGVO-Consent-Protokoll einer Website als UTF-8-BOM-CSV.
func ExportConsentsCSV(ctx context.Context, tx pgx.Tx, a database.Actor, siteID uuid.UUID) (string, []byte, error) {
	var domain string
	err := tx.QueryRow(ctx, `SELECT domain FROM analytics_sites WHERE tenant_id = $1 AND id = $2`, a.TenantID, siteID).Scan(&domain)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT created_at, consent_id, decision, banner_version, necessary, analytics, replay, marketing, source_url
FROM analytics_consents
WHERE tenant_id = $1 AND site_id = $2
ORDER BY created_at DESC
LIMIT 10000`, a.TenantID, siteID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{"Zeitpunkt (UTC)", "Consent-ID", "Entscheidung", "Banner-Version", "Notwendig", "Analytics", "Session-Replay", "Marketing", "Quell-URL"})
	for rows.Next() {
		var (
			ts                 time.Time
			cid, dec, src      string
			ver                int
			nec, ana, rep, mkt bool
		)
		if err := rows.Scan(&ts, &cid, &dec, &ver, &nec, &ana, &rep, &mkt, &src); err != nil {
			return "", nil, err
		}
		_ = w.Write([]string{
			ts.UTC().Format(time.RFC3339),
			csvCell(cid),
			dec,
			strconv.Itoa(ver),
			strconv.FormatBool(nec),
			strconv.FormatBool(ana),
			strconv.FormatBool(rep),
			strconv.FormatBool(mkt),
			csvCell(src),
		})
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	w.Flush()
	if err := database.Audit(ctx, tx, a, "analytics_consents.exported", "analytics_site", siteID); err != nil {
		return "", nil, err
	}
	safeDomain := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			return r
		}
		return '-'
	}, domain)
	return fmt.Sprintf("consents-%s-%s.csv", safeDomain, time.Now().UTC().Format("20060102")), buf.Bytes(), nil
}

// csvCell entschärft Werte aus öffentlichen Eingaben für Tabellenprogramme: Ein führendes
// =, +, -, @, Tab oder CR würde in Excel sonst als Formel ausgeführt (CSV-Injection).
func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}
