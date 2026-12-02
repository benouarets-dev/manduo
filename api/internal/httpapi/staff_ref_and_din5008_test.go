package httpapi

import (
	"net/http"
	"regexp"
	"testing"
)

func TestStaffExternalReferenceAndLetterAutoOurRef(t *testing.T) {
	e := setup(t)

	// 1. /v1/me returns automatically assigned employeeNumber (>=1000) & externalRef (e.g. AA-1000).
	st, meResp := e.do("GET", "/v1/me", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %v", st, meResp)
	}
	empNo, ok := meResp["employeeNumber"].(float64)
	if !ok || empNo < 1000 {
		t.Fatalf("expected employeeNumber >= 1000, got %v", meResp["employeeNumber"])
	}
	extRef, _ := meResp["externalRef"].(string)
	if !regexp.MustCompile(`^[A-ZÄÖÜ]{2}-\d{4,}$`).MatchString(extRef) {
		t.Fatalf("expected externalRef like XX-1000, got %q", extRef)
	}

	// 2. GET /v1/members?all=1 lists members with employeeNumber & externalRef.
	st, listResp := e.do("GET", "/v1/members?all=1", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("GET /v1/members?all=1: %d %v", st, listResp)
	}
	items := listResp["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("expected at least one member")
	}
	first := items[0].(map[string]any)
	memberID := first["id"].(string)
	if first["externalRef"] == "" {
		t.Fatalf("expected externalRef on member, got %v", first)
	}

	// 3. PUT /v1/members/{id} updates employeeNumber & externalRef (e.g. BB-1000).
	st, upd := e.do("PUT", "/v1/members/"+memberID, userA, tenantA, `{"employeeNumber":1000,"externalRef":"bb-1000"}`)
	if st != http.StatusOK {
		t.Fatalf("PUT /v1/members/%s: %d %v", memberID, st, upd)
	}
	if upd["externalRef"] != "BB-1000" || upd["employeeNumber"].(float64) != 1000 {
		t.Fatalf("unexpected updated member: %v", upd)
	}

	// Verify /v1/me reflects BB-1000 immediately.
	st, meAfter := e.do("GET", "/v1/me", userA, tenantA, "")
	if st != http.StatusOK || meAfter["externalRef"] != "BB-1000" {
		t.Fatalf("expected /v1/me externalRef BB-1000, got %d %v", st, meAfter)
	}

	// 4. Creating a business letter without explicit ourRef automatically populates BB-1000,
	// generates a numeric-only reference (digits only), includes customer's primary contact,
	// allows editing while draft, and locks editing after send.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Fensterbrief GmbH","email":"info@fensterbrief.de","street":"Poststraße 1","postalCode":"91710","city":"Gunzenhausen"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)
	st, contact := e.do("POST", "/v1/customers/"+custID+"/contacts", userA, tenantA, `{"firstName":"Erika","lastName":"Muster","email":"erika@fensterbrief.de","role":"admin"}`)
	if st != http.StatusCreated {
		t.Fatalf("create contact: %d %v", st, contact)
	}
	st, custAfter := e.do("GET", "/v1/customers/"+custID, userA, tenantA, "")
	if st != http.StatusOK || custAfter["primaryContact"] != "Erika Muster" {
		t.Fatalf("expected primaryContact Erika Muster, got %d %v", st, custAfter["primaryContact"])
	}

	st, letterRes := e.do("POST", "/v1/letters", userA, tenantA, `{
		"kind": "single",
		"customerId": "`+custID+`",
		"subject": "Willkommen",
		"body": "Vielen Dank für Ihre Anfrage."
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create letter: %d %v", st, letterRes)
	}
	letterItems := letterRes["items"].([]any)
	letter := letterItems[0].(map[string]any)
	letterID := letter["id"].(string)
	if letter["ourRef"] != "BB-1000" {
		t.Fatalf("expected auto-populated ourRef BB-1000 on letter, got %q", letter["ourRef"])
	}
	if letter["status"] != "draft" {
		t.Fatalf("expected new letter status draft, got %v", letter["status"])
	}
	if letter["recipientContact"] != "Erika Muster" {
		t.Fatalf("expected recipientContact Erika Muster, got %q", letter["recipientContact"])
	}
	if !regexp.MustCompile(`^\d+$`).MatchString(letter["number"].(string)) {
		t.Fatalf("expected numeric-only letter reference, got %q", letter["number"])
	}

	// Edit draft letter succeeds.
	st, edited := e.do("PUT", "/v1/letters/"+letterID, userA, tenantA, `{
		"customerId": "`+custID+`",
		"recipientContact": "Erika Muster",
		"subject": "Willkommen (aktualisiert)",
		"salutation": "Sehr geehrte Frau Muster,",
		"body": "Aktualisierter Brieftext.",
		"closing": "Viele Grüße",
		"letterDate": "2026-11-26",
		"ourRef": "BB-1000",
		"visibility": "internal"
	}`)
	if st != http.StatusOK || edited["subject"] != "Willkommen (aktualisiert)" {
		t.Fatalf("update draft letter: %d %v", st, edited)
	}

	// Send letter -> status sent; subsequent edit must fail with 409 letter_sent.
	st, sent := e.do("POST", "/v1/letters/"+letterID+"/send", userA, tenantA, "")
	if st != http.StatusOK || sent["status"] != "sent" {
		t.Fatalf("send letter: %d %v", st, sent)
	}
	st, locked := e.do("PUT", "/v1/letters/"+letterID, userA, tenantA, `{"subject":"Darf nicht mehr","body":"Text"}`)
	if st != http.StatusConflict || locked["code"] != "letter_sent" {
		t.Fatalf("expected 409 letter_sent after send, got %d %v", st, locked)
	}

	// 5. Draft native invoice: create -> edit -> send (assigns RE-number & locks).
	st, invDraft := e.do("POST", "/v1/invoices", userA, tenantA, `{
		"customerId": "`+custID+`",
		"title": "Entwurfsrechnung",
		"date": "2026-11-26",
		"serviceDate": "2026-11-26",
		"taxRegime": "standard",
		"draft": true,
		"items": [{"name":"Beratung","unit":"Std","quantityMilli":2000,"priceCents":10000,"taxRate":1900}]
	}`)
	if st != http.StatusCreated || invDraft["status"] != "draft" {
		t.Fatalf("create draft invoice: %d %v", st, invDraft)
	}
	invID := invDraft["id"].(string)
	st, invUpdated := e.do("PUT", "/v1/invoices/"+invID, userA, tenantA, `{
		"customerId": "`+custID+`",
		"title": "Bearbeitete Entwurfsrechnung",
		"date": "2026-11-26",
		"serviceDate": "2026-11-26",
		"taxRegime": "standard",
		"items": [{"name":"Beratung Premium","unit":"Std","quantityMilli":3000,"priceCents":12000,"taxRate":1900}]
	}`)
	if st != http.StatusOK || invUpdated["title"] != "Bearbeitete Entwurfsrechnung" {
		t.Fatalf("update draft invoice: %d %v", st, invUpdated)
	}
	st, invSent := e.do("POST", "/v1/invoices/"+invID+"/send", userA, tenantA, "")
	if st != http.StatusOK || invSent["status"] != "open" || invSent["number"] == "" {
		t.Fatalf("send draft invoice: %d %v", st, invSent)
	}
	st, _ = e.do("PUT", "/v1/invoices/"+invID, userA, tenantA, `{
		"customerId": "`+custID+`",
		"title": "Darf nicht mehr",
		"date": "2026-11-26",
		"serviceDate": "2026-11-26",
		"taxRegime": "standard",
		"items": [{"name":"X","unit":"Std","quantityMilli":1000,"priceCents":1000,"taxRate":1900}]
	}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 editing sent invoice, got %d", st)
	}

	// 6. Empty externalRef on PUT regenerates <Initials>-<EmployeeNumber> via trigger.
	st, regen := e.do("PUT", "/v1/members/"+memberID, userA, tenantA, `{"employeeNumber":1042,"externalRef":""}`)
	if st != http.StatusOK {
		t.Fatalf("PUT regenerate externalRef: %d %v", st, regen)
	}
	if regen["employeeNumber"].(float64) != 1042 || !regexp.MustCompile(`-1042$`).MatchString(regen["externalRef"].(string)) {
		t.Fatalf("expected regenerated *-1042 ref, got %v", regen)
	}
}
