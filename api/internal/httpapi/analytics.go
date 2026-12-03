package httpapi

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/analytics"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) analyticsRoutes(mux *http.ServeMux) {
	// Mandanten-Verwaltung (Umami-Analytics, Cookie-Banner, Consents & Session Replays).
	mux.HandleFunc("GET /v1/analytics/sites", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := analytics.ListSites(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapAnalyticsError(err)
	}))
	// Erreichbarkeit, SSL und Wochenbericht der Websites.
	mux.HandleFunc("GET /v1/analytics/monitors", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := analytics.ListMonitors(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/monitor", s.staff(identity.Role.CanTrack, act(analytics.GetMonitor)))
	mux.HandleFunc("PUT /v1/analytics/sites/{id}/monitor", s.staff(identity.Role.CanManage, choose(analytics.SaveMonitor)))
	mux.HandleFunc("POST /v1/analytics/sites", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in analytics.SiteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := analytics.CreateSite(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("PUT /v1/analytics/sites/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in analytics.SiteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := analytics.UpdateSite(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("DELETE /v1/analytics/sites/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := analytics.DeleteSite(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapAnalyticsError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/summary", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		days := 30
		if raw := c.req.URL.Query().Get("days"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				days = n
			}
		}
		out, err := analytics.GetSummary(c.ctx, c.tx, c.actor, id, days)
		return result{status: http.StatusOK, body: out}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/consents", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := analytics.ListConsents(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/consents/export", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		filename, csvBytes, err := analytics.ExportConsentsCSV(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, mapAnalyticsError(err)
		}
		return result{
			status: http.StatusOK,
			body:   csvBytes,
			header: map[string]string{
				"Content-Type":           "text/csv; charset=utf-8",
				"Content-Length":         strconv.Itoa(len(csvBytes)),
				"Content-Disposition":    mime.FormatMediaType("attachment", map[string]string{"filename": filename}),
				"X-Content-Type-Options": "nosniff",
			},
		}, nil
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/funnels", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		days := 30
		if raw := c.req.URL.Query().Get("days"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				days = n
			}
		}
		items, err := analytics.ListFunnels(c.ctx, c.tx, c.actor, id, days)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("POST /v1/analytics/sites/{id}/funnels", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in analytics.FunnelInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := analytics.CreateFunnel(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: out}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("DELETE /v1/analytics/sites/{id}/funnels/{funnelId}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		fid, err := uuid.Parse(c.req.PathValue("funnelId"))
		if err != nil || fid == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		if err := analytics.DeleteFunnel(c.ctx, c.tx, c.actor, id, fid); err != nil {
			return result{}, mapAnalyticsError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/replays", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := analytics.ListReplays(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapAnalyticsError(err)
	}))
	mux.HandleFunc("GET /v1/analytics/sites/{id}/replays/{replayId}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		replayID, err := uuid.Parse(c.req.PathValue("replayId"))
		if err != nil || replayID == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		out, err := analytics.GetReplay(c.ctx, c.tx, c.actor, id, replayID)
		return result{status: http.StatusOK, body: out}, mapAnalyticsError(err)
	}))

	// Öffentliche SDK-Endpunkte (Banner-Config mit ETag, anonymer Event-Collect, DSGVO-Consent & Replay).
	mux.HandleFunc("GET /v1/public/analytics/{siteKey}/config", s.public(s.publicAnalyticsConfig))
	mux.HandleFunc("POST /v1/public/analytics/{siteKey}/collect", s.public(s.publicAnalyticsCollect))
	mux.HandleFunc("POST /v1/public/analytics/{siteKey}/consent", s.public(s.publicAnalyticsConsent))
	mux.HandleFunc("POST /v1/public/analytics/{siteKey}/replay", s.public(s.publicAnalyticsReplay))
}

func (s *server) publicAnalyticsConfig(_ http.ResponseWriter, r *http.Request) (result, error) {
	cfg, err := analytics.PublicGetConfig(r.Context(), s.pool, r.PathValue("siteKey"))
	if err != nil {
		return result{}, mapAnalyticsError(err)
	}
	headers := map[string]string{
		"Cache-Control":               "public, max-age=60, stale-while-revalidate=300",
		"Access-Control-Allow-Origin": "*",
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == cfg.ETag {
		return result{status: http.StatusNotModified, etag: cfg.ETag, body: []byte{}, header: headers}, nil
	}
	return result{status: http.StatusOK, etag: cfg.ETag, body: cfg, header: headers}, nil
}

func (s *server) publicAnalyticsCollect(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in analytics.CollectInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	// Roh-IP wird niemals gespeichert – dient ausschließlich dem tagesrotierenden SHA-256-Hash.
	remote := r.Header.Get("X-Forwarded-For")
	if remote == "" {
		remote = r.RemoteAddr
	}
	country := r.Header.Get("CF-IPCountry")
	if err := analytics.PublicCollect(r.Context(), s.pool, r.PathValue("siteKey"), remote, r.UserAgent(), country, in); err != nil {
		return result{}, mapAnalyticsError(err)
	}
	return result{
		status: http.StatusAccepted,
		body:   map[string]bool{"ok": true},
		header: map[string]string{"Access-Control-Allow-Origin": "*"},
	}, nil
}

func (s *server) publicAnalyticsConsent(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in analytics.ConsentInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	id, err := analytics.PublicRecordConsent(r.Context(), s.pool, r.PathValue("siteKey"), r.UserAgent(), in)
	if err != nil {
		return result{}, mapAnalyticsError(err)
	}
	return result{
		status: http.StatusCreated,
		body:   map[string]any{"id": id, "recorded": true},
		header: map[string]string{"Access-Control-Allow-Origin": "*"},
	}, nil
}

func (s *server) publicAnalyticsReplay(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in analytics.ReplayIngestInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	if err := analytics.PublicAppendReplay(r.Context(), s.pool, r.PathValue("siteKey"), r.UserAgent(), in); err != nil {
		return result{}, mapAnalyticsError(err)
	}
	return result{
		status: http.StatusAccepted,
		body:   map[string]bool{"ok": true},
		header: map[string]string{"Access-Control-Allow-Origin": "*"},
	}, nil
}

func mapAnalyticsError(err error) error {
	if errors.Is(err, analytics.ErrNotFound) {
		return fail(http.StatusNotFound, "not_found")
	}
	return err
}
