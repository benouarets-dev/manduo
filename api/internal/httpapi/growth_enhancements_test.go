package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestM16M19GrowthEnhancementsRescheduleFeedCMSRestoreFunnelsAndWebhooks(t *testing.T) {
	e := setup(t)

	// 0. Webhook für alle neuen M16/M17/M18-Events anlegen.
	st, _ := e.do("POST", "/v1/webhooks", userA, tenantA, `{
		"name": "Growth Automation",
		"url": "https://hooks.example.org/manduo-growth",
		"events": [
			"booking.created",
			"booking.rescheduled",
			"booking.cancelled",
			"form.submitted",
			"cms_entry.published"
		]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create webhook: %d", st)
	}

	// 1. M18 CMS: Beitrag anlegen, ändern (Rev 2), Rev 1 wiederherstellen (Rev 3).
	st, cols := e.do("GET", "/v1/cms/collections", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list collections: %d", st)
	}
	var blogID string
	for _, raw := range cols["items"].([]any) {
		c := raw.(map[string]any)
		if c["slug"] == "blog" {
			blogID = c["id"].(string)
		}
	}

	// Eigene modulare Felder an der Blog-Collection über PUT /v1/cms/collections/{id} aktualisieren.
	st, updCol := e.do("PUT", "/v1/cms/collections/"+blogID, userA, tenantA, `{
		"slug": "blog",
		"name": "Blog",
		"singularName": "Beitrag",
		"hasRss": true,
		"fields": [
			{"key": "lesezeit", "label": "Lesezeit", "type": "number", "required": false},
			{"key": "highlight", "label": "Highlight", "type": "boolean", "required": false}
		]
	}`)
	if st != http.StatusOK || len(updCol["fields"].([]any)) != 2 {
		t.Fatalf("update cms collection fields: %d %+v", st, updCol)
	}

	st, created := e.do("POST", "/v1/cms/entries", userA, tenantA, `{
		"collectionId": "`+blogID+`",
		"slug": "revisions-test",
		"title": "Erste Fassung",
		"body": "# Original\n\nInhalt v1",
		"fields": {"lesezeit": 5, "highlight": true, "customBadge": "Neu"},
		"status": "published"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create cms entry: %d %+v", st, created)
	}
	entryID := created["id"].(string)

	st, _ = e.do("PUT", "/v1/cms/entries/"+entryID, userA, tenantA, `{
		"collectionId": "`+blogID+`",
		"slug": "revisions-test",
		"title": "Zweite Fassung",
		"body": "# Geändert\n\nInhalt v2",
		"status": "draft"
	}`)
	if st != http.StatusOK {
		t.Fatalf("update cms entry: %d", st)
	}

	st, fetched := e.do("GET", "/v1/cms/entries/"+entryID, userA, tenantA, "")
	if st != http.StatusOK || fetched["title"] != "Zweite Fassung" {
		t.Fatalf("get cms entry: %d %+v", st, fetched)
	}

	st, restored := e.do("POST", "/v1/cms/entries/"+entryID+"/revisions/1/restore", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("restore revision: %d %+v", st, restored)
	}
	if restored["title"] != "Erste Fassung" || int(restored["revision"].(float64)) != 3 {
		t.Fatalf("expected restored title 'Erste Fassung' rev 3, got %+v", restored)
	}

	// 2. M16 Cal.eu: Terminart anlegen, buchen, umbuchen (Reschedule), iCal-Feed rotieren & abrufen.
	st, _ = e.do("POST", "/v1/booking/event-types", userA, tenantA, `{
		"slug": "beratung",
		"title": "Beratungsgespräch",
		"durationMinutes": 30,
		"minNoticeMinutes": 0
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create event type: %d", st)
	}

	base := time.Now().UTC().AddDate(0, 0, 3)
	for base.Weekday() == time.Saturday || base.Weekday() == time.Sunday {
		base = base.AddDate(0, 0, 1)
	}
	slot1 := time.Date(base.Year(), base.Month(), base.Day(), 10, 0, 0, 0, time.UTC)
	slot2 := slot1.Add(1 * time.Hour)
	slot3 := slot1.Add(2 * time.Hour)

	pubPost := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec
	}

	_, me := e.do("GET", "/v1/me", userA, tenantA, "")
	tenantSlug := me["tenantSlug"].(string)

	b1Rec := pubPost("/v1/public/booking/"+tenantSlug+"/beratung/book", `{
		"startsAt": "`+slot1.Format(time.RFC3339)+`",
		"guestName": "Anna Gast",
		"guestEmail": "anna@example.org"
	}`)
	if b1Rec.Code != http.StatusCreated {
		t.Fatalf("book1: %d %s", b1Rec.Code, b1Rec.Body.String())
	}
	var receipt1 struct {
		Number      string `json:"number"`
		ManageToken string `json:"manageToken"`
	}
	_ = json.Unmarshal(b1Rec.Body.Bytes(), &receipt1)

	b2Rec := pubPost("/v1/public/booking/"+tenantSlug+"/beratung/book", `{
		"startsAt": "`+slot2.Format(time.RFC3339)+`",
		"guestName": "Bernd Block",
		"guestEmail": "bernd@example.org"
	}`)
	if b2Rec.Code != http.StatusCreated {
		t.Fatalf("book2: %d %s", b2Rec.Code, b2Rec.Body.String())
	}

	// Konflikt bei Umbuchung auf bereits belegten Slot -> 409.
	confRec := pubPost("/v1/public/booking/manage/"+receipt1.ManageToken+"/reschedule", `{
		"startsAt": "`+slot2.Format(time.RFC3339)+`"
	}`)
	if confRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on reschedule conflict, got %d %s", confRec.Code, confRec.Body.String())
	}

	// Umbuchung auf freien Slot -> 200.
	okRec := pubPost("/v1/public/booking/manage/"+receipt1.ManageToken+"/reschedule", `{
		"startsAt": "`+slot3.Format(time.RFC3339)+`"
	}`)
	if okRec.Code != http.StatusOK {
		t.Fatalf("reschedule to free slot: %d %s", okRec.Code, okRec.Body.String())
	}

	// Persönlicher iCal-Feed.
	st, feedTok := e.do("POST", "/v1/booking/feed/rotate", userA, tenantA, "")
	if st != http.StatusCreated {
		t.Fatalf("rotate feed: %d %+v", st, feedTok)
	}
	feedReq := httptest.NewRequest("GET", feedTok["feedPath"].(string), nil)
	feedRec := httptest.NewRecorder()
	e.h.ServeHTTP(feedRec, feedReq)
	if feedRec.Code != http.StatusOK || !strings.Contains(feedRec.Body.String(), "BEGIN:VCALENDAR") || !strings.Contains(feedRec.Body.String(), receipt1.Number) {
		t.Fatalf("expected VCALENDAR with %s, got %d %s", receipt1.Number, feedRec.Code, feedRec.Body.String())
	}

	// 3. M19 Analytics: Conversion-Funnel & DSGVO Consent CSV-Export.
	st, site := e.do("POST", "/v1/analytics/sites", userA, tenantA, `{"name":"Funnel Site","domain":"funnel.example.org"}`)
	if st != http.StatusCreated {
		t.Fatalf("create site: %d", st)
	}
	siteID := site["id"].(string)
	siteKey := site["siteKey"].(string)

	for _, payload := range []string{
		`{"eventType":"pageview","path":"/"}`,
		`{"eventType":"pageview","path":"/preise"}`,
		`{"eventType":"event","eventName":"signup_click","path":"/preise"}`,
	} {
		rec := pubPost("/v1/public/analytics/"+siteKey+"/collect", payload)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("collect: %d %s", rec.Code, rec.Body.String())
		}
	}

	cRec := pubPost("/v1/public/analytics/"+siteKey+"/consent", `{
		"consentId":"c-csv-1","analytics":true,"replay":false,"marketing":false,"decision":"custom","sourceUrl":"https://funnel.example.org/preise"
	}`)
	if cRec.Code != http.StatusCreated {
		t.Fatalf("consent: %d %s", cRec.Code, cRec.Body.String())
	}

	csvReq := httptest.NewRequest("GET", "/v1/analytics/sites/"+siteID+"/consents/export", nil)
	csvReq.Header.Set("X-Dev-Subject", userA)
	csvReq.Header.Set("X-Manduo-Tenant", tenantA)
	csvRec := httptest.NewRecorder()
	e.h.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK || !strings.Contains(csvRec.Body.String(), "c-csv-1") || !strings.Contains(csvRec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("unexpected consent csv: %d %s", csvRec.Code, csvRec.Body.String())
	}

	st, _ = e.do("POST", "/v1/analytics/sites/"+siteID+"/funnels", userA, tenantA, `{
		"name": "Website-Anfrage",
		"steps": [
			{"label": "Startseite", "matchType": "path", "matchValue": "/"},
			{"label": "Preise", "matchType": "path", "matchValue": "/preise"},
			{"label": "Signup-Klick", "matchType": "event", "matchValue": "signup_click"}
		]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create funnel: %d", st)
	}

	st, fList := e.do("GET", "/v1/analytics/sites/"+siteID+"/funnels?days=30", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list funnels: %d", st)
	}
	items := fList["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 funnel, got %d", len(items))
	}
	steps := items[0].(map[string]any)["steps"].([]any)
	if int(steps[0].(map[string]any)["visitors"].(float64)) != 1 || int(steps[2].(map[string]any)["conversionFromStartPercent"].(float64)) != 100 {
		t.Fatalf("unexpected funnel steps: %+v", steps)
	}

	// 4. Prüfen, dass transaktionale Webhook-Zustellungen für booking.created, booking.rescheduled & cms_entry.published vorgemerkt wurden.
	if n := e.count("SELECT count(*) FROM webhook_deliveries WHERE event IN ('booking.created','booking.rescheduled','cms_entry.published')"); n < 4 {
		t.Fatalf("expected >=4 queued webhook deliveries for growth events, got %d", n)
	}
}
