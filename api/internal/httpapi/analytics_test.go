package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestM19AnalyticsCookieConsentAndSessionReplays(t *testing.T) {
	e := setup(t)

	// 1. Website-Property mit Cookie-Banner und Session Replays anlegen.
	st, site := e.do("POST", "/v1/analytics/sites", userA, tenantA, `{
		"name": "Benouarets Website",
		"domain": "benouarets.digital",
		"cookielessDefault": true,
		"respectDnt": true,
		"replayEnabled": true,
		"replaySampleRate": 100,
		"bannerEnabled": true
	}`)
	if st != http.StatusCreated || !strings.HasPrefix(site["siteKey"].(string), "mdu_site_") {
		t.Fatalf("create analytics site: %d %+v", st, site)
	}
	siteID := site["id"].(string)
	siteKey := site["siteKey"].(string)

	// 2. Öffentliche Banner-Konfiguration mit ETag & 304 Not Modified abrufen.
	cfgReq := httptest.NewRequest("GET", "/v1/public/analytics/"+siteKey+"/config", nil)
	cfgRec := httptest.NewRecorder()
	e.h.ServeHTTP(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusOK || cfgRec.Header().Get("ETag") == "" {
		t.Fatalf("public config: %d etag=%q", cfgRec.Code, cfgRec.Header().Get("ETag"))
	}
	etag := cfgRec.Header().Get("ETag")
	cfg304 := httptest.NewRequest("GET", "/v1/public/analytics/"+siteKey+"/config", nil)
	cfg304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	e.h.ServeHTTP(rec304, cfg304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on matching analytics config ETag, got %d", rec304.Code)
	}

	// 3. Anonyme Pageviews & Custom Events erfassen.
	sendCollect := func(ua, body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/v1/public/analytics/"+siteKey+"/collect", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", ua)
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("collect failed: %d %s", rec.Code, rec.Body.String())
		}
	}
	sendCollect("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) Chrome/128.0.0.0", `{
		"eventType":"pageview","path":"/","referrer":"https://google.de/search?q=manduo","utmSource":"google","utmCampaign":"launch-2026","durationMs":12000
	}`)
	sendCollect("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) Chrome/128.0.0.0", `{
		"eventType":"pageview","path":"/kontakt","durationMs":24000
	}`)
	sendCollect("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) Chrome/128.0.0.0", `{
		"eventType":"event","eventName":"form_submit","path":"/kontakt"
	}`)

	// 4. DSGVO-Cookie-Banner-Consent protokollieren.
	consentRec := e.raw("POST", "/v1/public/analytics/"+siteKey+"/consent", "", "", "", "", []byte(`{
		"consentId": "cns-anon-001",
		"analytics": true,
		"replay": true,
		"marketing": false,
		"decision": "custom",
		"sourceUrl": "https://benouarets.digital/"
	}`))
	if consentRec.Code != http.StatusCreated {
		t.Fatalf("record consent: %d %s", consentRec.Code, consentRec.Body.String())
	}

	// 5. Datenschutzmaskiertes Session Replay (2 Batches für dieselbe Session) senden.
	replay1 := e.raw("POST", "/v1/public/analytics/"+siteKey+"/replay", "", "", "", "", []byte(`{
		"replaySessionId": "rpl-session-42",
		"entryPath": "/",
		"viewportWidth": 1440,
		"viewportHeight": 900,
		"durationMs": 4500,
		"events": [
			{"t": 0, "type": "navigate", "path": "/"},
			{"t": 1200, "type": "move", "x": 420, "y": 280},
			{"t": 2400, "type": "click", "x": 420, "y": 280, "target": "button.cta", "label": "Erstgespräch buchen"}
		]
	}`))
	if replay1.Code != http.StatusAccepted {
		t.Fatalf("replay batch 1: %d %s", replay1.Code, replay1.Body.String())
	}
	replay2 := e.raw("POST", "/v1/public/analytics/"+siteKey+"/replay", "", "", "", "", []byte(`{
		"replaySessionId": "rpl-session-42",
		"entryPath": "/",
		"viewportWidth": 1440,
		"viewportHeight": 900,
		"durationMs": 8000,
		"events": [
			{"t": 5000, "type": "scroll", "scrollY": 640},
			{"t": 7800, "type": "navigate", "path": "/kontakt"}
		]
	}`))
	if replay2.Code != http.StatusAccepted {
		t.Fatalf("replay batch 2: %d %s", replay2.Code, replay2.Body.String())
	}

	// 6. Umami-Summary, Consent-Protokoll & Replay-Detail prüfen.
	st, sum := e.do("GET", "/v1/analytics/sites/"+siteID+"/summary?days=30", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("summary: %d %+v", st, sum)
	}
	if int(sum["pageviews"].(float64)) != 2 || int(sum["customEvents"].(float64)) != 1 || int(sum["visitors"].(float64)) != 1 {
		t.Fatalf("unexpected summary counts: %+v", sum)
	}
	consentsStats := sum["consents"].(map[string]any)
	if int(consentsStats["total"].(float64)) != 1 || int(consentsStats["replayOptIn"].(float64)) != 1 {
		t.Fatalf("unexpected consent stats: %+v", consentsStats)
	}

	st, consentList := e.do("GET", "/v1/analytics/sites/"+siteID+"/consents", userA, tenantA, "")
	if st != http.StatusOK || len(consentList["items"].([]any)) != 1 {
		t.Fatalf("consent list: %d %+v", st, consentList)
	}

	st, replays := e.do("GET", "/v1/analytics/sites/"+siteID+"/replays", userA, tenantA, "")
	if st != http.StatusOK || len(replays["items"].([]any)) != 1 {
		t.Fatalf("replays list: %d %+v", st, replays)
	}
	replayID := replays["items"].([]any)[0].(map[string]any)["id"].(string)

	st, detail := e.do("GET", "/v1/analytics/sites/"+siteID+"/replays/"+replayID, userA, tenantA, "")
	if st != http.StatusOK || len(detail["events"].([]any)) != 5 {
		b, _ := json.Marshal(detail)
		t.Fatalf("expected 5 merged replay events, got %d %s", st, string(b))
	}

	// Mandant B sieht weder Sites noch Consents noch Replays (RLS).
	st, sitesB := e.do("GET", "/v1/analytics/sites", userB, tenantB, "")
	if st != http.StatusOK || len(sitesB["items"].([]any)) != 0 {
		t.Fatalf("tenant isolation violated on analytics sites: %d %+v", st, sitesB)
	}
}
