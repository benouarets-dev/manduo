package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestM18CMSEmDashCollectionsEntriesRevisionsMenusRSSAndETag(t *testing.T) {
	e := setup(t)

	st, me := e.do("GET", "/v1/me", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %+v", st, me)
	}
	tenantSlug := me["tenantSlug"].(string)

	// 1. Starter-Collections (blog, pages, portfolio) werden automatisch bereitgestellt.
	st, cols := e.do("GET", "/v1/cms/collections", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list collections: %d %+v", st, cols)
	}
	colItems := cols["items"].([]any)
	if len(colItems) < 3 {
		t.Fatalf("expected 3 starter collections, got %d", len(colItems))
	}
	var blogID string
	for _, raw := range colItems {
		c := raw.(map[string]any)
		if c["slug"] == "blog" {
			blogID = c["id"].(string)
		}
	}
	if blogID == "" {
		t.Fatal("missing default blog collection")
	}

	// 2. Entwurf anlegen -> darf öffentlich NICHT sichtbar sein!
	st, draft := e.do("POST", "/v1/cms/entries", userA, tenantA, `{
		"collectionId": "`+blogID+`",
		"slug": "e-rechnung-2027",
		"title": "E-Rechnungspflicht 2027 im Überblick",
		"excerpt": "Alles Wichtige zu XRechnung und ZUGFeRD.",
		"body": "# E-Rechnung\n\nAb 2027 gilt die Ausstellungspflicht...",
		"category": "Steuern",
		"tags": ["e-rechnung", "gobd"],
		"status": "draft"
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create draft: %d %+v", st, draft)
	}
	entryID := draft["id"].(string)

	if rec := e.raw("GET", "/v1/public/cms/"+tenantSlug+"/blog/e-rechnung-2027", "", "", "", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("draft must not be publicly visible, got %d", rec.Code)
	}

	// 3. Veröffentlichen (Revision 2) -> öffentlich abrufbar mit ETag + 304 + Volltextsuche + Tag-Filter + RSS!
	st, pub := e.do("PUT", "/v1/cms/entries/"+entryID, userA, tenantA, `{
		"collectionId": "`+blogID+`",
		"slug": "e-rechnung-2027",
		"title": "E-Rechnungspflicht 2027 im Überblick",
		"excerpt": "Alles Wichtige zu XRechnung und ZUGFeRD.",
		"body": "# E-Rechnung\n\nAb 2027 gilt die Ausstellungspflicht für B2B.",
		"authorName": "Björn Benouarets",
		"category": "Steuern",
		"tags": ["e-rechnung", "gobd"],
		"seoTitle": "E-Rechnung 2027 Guide",
		"status": "published"
	}`)
	if st != http.StatusOK || int(pub["revision"].(float64)) != 2 {
		t.Fatalf("publish entry: %d %+v", st, pub)
	}

	// Revisionen prüfen (v1 Entwurf + v2 Veröffentlicht).
	st, revs := e.do("GET", "/v1/cms/entries/"+entryID+"/revisions", userA, tenantA, "")
	if st != http.StatusOK || len(revs["items"].([]any)) != 2 {
		t.Fatalf("expected 2 revisions, got %d %+v", st, revs)
	}

	// Public Delivery + ETag + 304 Not Modified.
	req1 := httptest.NewRequest("GET", "/v1/public/cms/"+tenantSlug+"/blog?tag=gobd&search=Ausstellungspflicht", nil)
	rec1 := httptest.NewRecorder()
	e.h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("public list blog: %d %s", rec1.Code, rec1.Body.String())
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" || !strings.Contains(rec1.Body.String(), "E-Rechnungspflicht 2027") {
		t.Fatalf("unexpected public list response: etag=%q body=%s", etag, rec1.Body.String())
	}
	req304 := httptest.NewRequest("GET", "/v1/public/cms/"+tenantSlug+"/blog?tag=gobd&search=Ausstellungspflicht", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	e.h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching CMS ETag, got %d", rec304.Code)
	}

	// RSS 2.0 Feed prüfen.
	rssRec := e.raw("GET", "/v1/public/cms/"+tenantSlug+"/blog/rss.xml", "", "", "", "", nil)
	if rssRec.Code != http.StatusOK || !strings.Contains(rssRec.Body.String(), "<rss version=\"2.0\">") || !strings.Contains(rssRec.Body.String(), "E-Rechnungspflicht 2027") {
		t.Fatalf("unexpected RSS response: %d %s", rssRec.Code, rssRec.Body.String())
	}

	// 4. Menü anlegen & öffentlich gecacht abrufen.
	st, menu := e.do("PUT", "/v1/cms/menus", userA, tenantA, `{
		"slug": "main",
		"name": "Hauptnavigation",
		"items": [{"label":"Leistungen","href":"/leistungen"},{"label":"Blog","href":"/blog"},{"label":"Kontakt","href":"/kontakt"}]
	}`)
	if st != http.StatusOK || menu["slug"] != "main" {
		t.Fatalf("upsert menu: %d %+v", st, menu)
	}
	pubMenu := e.raw("GET", "/v1/public/cms-menus/"+tenantSlug+"/main", "", "", "", "", nil)
	if pubMenu.Code != http.StatusOK {
		t.Fatalf("public menu: %d %s", pubMenu.Code, pubMenu.Body.String())
	}
	var mBody map[string]any
	_ = json.Unmarshal(pubMenu.Body.Bytes(), &mBody)
	if len(mBody["items"].([]any)) != 3 {
		t.Fatalf("expected 3 menu items, got %+v", mBody)
	}

	// Mandant B sieht Einträge von Mandant A nicht (RLS).
	st, entriesB := e.do("GET", "/v1/cms/entries", userB, tenantB, "")
	if st != http.StatusOK || len(entriesB["items"].([]any)) != 0 {
		t.Fatalf("tenant isolation violated on CMS entries: %d %+v", st, entriesB)
	}
}
