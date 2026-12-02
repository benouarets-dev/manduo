package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestM17FormsBuilderETagCacheValidationSpamAndAutoRequest(t *testing.T) {
	e := setup(t)

	st, me := e.do("GET", "/v1/me", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %+v", st, me)
	}
	tenantSlug := me["tenantSlug"].(string)

	// 1. Dynamisches Kontaktformular in Manduo anlegen.
	st, form := e.do("POST", "/v1/forms", userA, tenantA, `{
		"slug": "kontakt",
		"title": "Projektanfrage",
		"description": "Erzähl uns kurz von deinem Vorhaben.",
		"submitLabel": "Jetzt anfragen",
		"createRequest": true,
		"fields": [
			{"key":"name","label":"Name","type":"text","required":true,"mapTo":"name"},
			{"key":"email","label":"E-Mail","type":"email","required":true,"mapTo":"email"},
			{"key":"company","label":"Unternehmen","type":"text","required":false,"mapTo":"company"},
			{"key":"topic","label":"Thema","type":"select","required":true,"options":["Website","Web-App","Beratung"],"mapTo":"subject"},
			{"key":"message","label":"Nachricht","type":"textarea","required":true,"mapTo":"message"},
			{"key":"privacy","label":"Ich stimme der Datenschutzerklärung zu.","type":"consent","required":true}
		]
	}`)
	if st != http.StatusCreated || form["slug"] != "kontakt" {
		t.Fatalf("create form: %d %+v", st, form)
	}
	formID := form["id"].(string)

	// 2. Öffentliches Schema abrufen -> ETag & Cache-Control prüfen.
	req1 := httptest.NewRequest("GET", "/v1/public/forms/"+tenantSlug+"/kontakt", nil)
	rec1 := httptest.NewRecorder()
	e.h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("public get form: %d %s", rec1.Code, rec1.Body.String())
	}
	etag1 := rec1.Header().Get("ETag")
	if etag1 == "" || !strings.Contains(rec1.Header().Get("Cache-Control"), "stale-while-revalidate") {
		t.Fatalf("missing cache headers: etag=%q cc=%q", etag1, rec1.Header().Get("Cache-Control"))
	}

	// Mit If-None-Match liefert die API 304 Not Modified!
	req304 := httptest.NewRequest("GET", "/v1/public/forms/"+tenantSlug+"/kontakt", nil)
	req304.Header.Set("If-None-Match", etag1)
	rec304 := httptest.NewRecorder()
	e.h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec304.Code)
	}

	// 3. Pflichtfeld- und Consent-Validierung.
	badSub := e.raw("POST", "/v1/public/forms/"+tenantSlug+"/kontakt/submit", "", "", "", "", []byte(`{
		"data": {"name":"Max","email":"keine-mail","message":"Hallo","privacy":false}
	}`))
	if badSub.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid fields/consent, got %d %s", badSub.Code, badSub.Body.String())
	}

	// 4. Honeypot-Spam erzeugt KEINE Anfrage, markiert aber die Einsendung als spam.
	spamSub := e.raw("POST", "/v1/public/forms/"+tenantSlug+"/kontakt/submit", "", "", "", "", []byte(`{
		"data": {"name":"Bot","email":"bot@spam.example","topic":"Website","message":"Buy now","privacy":true,"_website":"https://spam.example"}
	}`))
	if spamSub.Code != http.StatusCreated {
		t.Fatalf("spam submission should return 201 silently, got %d %s", spamSub.Code, spamSub.Body.String())
	}
	var spamRes map[string]any
	_ = json.Unmarshal(spamSub.Body.Bytes(), &spamRes)
	if spamRes["requestId"] != nil {
		t.Fatalf("spam must not create a Manduo request: %+v", spamRes)
	}

	// 5. Echte Website-Einsendung erzeugt automatisch Interessent und Manduo-Anfrage.
	okSub := e.raw("POST", "/v1/public/forms/"+tenantSlug+"/kontakt/submit", "", "", "", "", []byte(`{
		"sourceUrl": "https://benouarets.digital/kontakt",
		"data": {
			"name": "Lisa Weber",
			"email": "lisa@weber-bau.de",
			"company": "Weber Bau GmbH",
			"topic": "Web-App",
			"message": "Wir benötigen ein Kundenportal mit Angeboten.",
			"privacy": true
		}
	}`))
	if okSub.Code != http.StatusCreated {
		t.Fatalf("valid submit: %d %s", okSub.Code, okSub.Body.String())
	}
	var okRes map[string]any
	if err := json.Unmarshal(okSub.Body.Bytes(), &okRes); err != nil {
		t.Fatal(err)
	}
	if okRes["customerId"] == nil || okRes["requestId"] == nil {
		t.Fatalf("expected auto-created customer & request, got %+v", okRes)
	}

	st, leads := e.do("GET", "/v1/customers?customerType=lead&search=Weber", userA, tenantA, "")
	if st != http.StatusOK || len(leads["items"].([]any)) != 1 {
		t.Fatalf("expected the website contact in the leads list, got %d %+v", st, leads)
	}
	lead := leads["items"].([]any)[0].(map[string]any)
	if lead["id"] != okRes["customerId"] || lead["customerType"] != "lead" {
		t.Fatalf("expected the submission to use the new lead, got %+v", lead)
	}

	// Einsendungen in Verwaltung sichtbar, für Mandant B isoliert (RLS).
	st, subs := e.do("GET", "/v1/forms/"+formID+"/submissions", userA, tenantA, "")
	if st != http.StatusOK || len(subs["items"].([]any)) != 2 {
		t.Fatalf("expected 2 submissions (1 valid + 1 spam), got %d %+v", st, subs)
	}
	st, formsB := e.do("GET", "/v1/forms", userB, tenantB, "")
	if st != http.StatusOK || len(formsB["items"].([]any)) != 0 {
		t.Fatalf("tenant isolation violated on web forms: %d %+v", st, formsB)
	}

	// Update erhöht schemaVersion und invalidiert den alten ETag.
	st, updated := e.do("PUT", "/v1/forms/"+formID, userA, tenantA, `{
		"slug": "kontakt",
		"title": "Projektanfrage v2",
		"fields": [
			{"key":"name","label":"Name","type":"text","required":true,"mapTo":"name"},
			{"key":"email","label":"E-Mail","type":"email","required":true,"mapTo":"email"}
		]
	}`)
	if st != http.StatusOK || int(updated["schemaVersion"].(float64)) != 2 {
		t.Fatalf("expected schemaVersion=2, got %d %+v", st, updated)
	}
	req2 := httptest.NewRequest("GET", "/v1/public/forms/"+tenantSlug+"/kontakt", nil)
	req2.Header.Set("If-None-Match", etag1)
	rec2 := httptest.NewRecorder()
	e.h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("ETag") == etag1 {
		t.Fatalf("expected fresh 200 with new ETag after update, got %d etag=%q", rec2.Code, rec2.Header().Get("ETag"))
	}
}
