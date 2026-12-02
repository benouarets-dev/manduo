package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{R: 0, G: 82, B: 204, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestBrandingLogoTextTemplatesAndBusinessLettersDIN5008(t *testing.T) {
	e := setup(t)

	// 1. Branding inkl. Rechtsform (Einzelunternehmen), Bankname, BIC, Website, Farben & Logo-Upload.
	st, br := e.do("PUT", "/v1/branding", userA, tenantA, `{
		"accent": "#0052CC",
		"secondary": "#111827",
		"website": "https://benouarets.digital",
		"bankName": "FINOM PAYMENTS",
		"bic": "FNOMDEB2",
		"legalForm": "einzelunternehmen",
		"ownerName": "Björn Benouarets",
		"showFoldMarks": true
	}`)
	if st != http.StatusOK || br["accent"] != "#0052CC" || br["ownerLabel"] != "Inhaber/-in:" || br["bankName"] != "FINOM PAYMENTS" {
		t.Fatalf("update branding: %d %v", st, br)
	}

	// Direkter PNG-Logo-Upload -> GET liefert PNG zurück.
	pngBytes := makeTinyPNG(t)
	upReq := httptest.NewRequest("POST", "/v1/branding/logo", bytes.NewReader(pngBytes))
	upReq.Header.Set("X-Dev-Subject", userA)
	upReq.Header.Set("X-Manduo-Tenant", tenantA)
	upReq.Header.Set("Content-Type", "image/png")
	upReq.Header.Set("X-Manduo-Filename", "logo.png")
	upRec := httptest.NewRecorder()
	e.h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload logo: %d %s", upRec.Code, upRec.Body.String())
	}
	logoRec := e.raw("GET", "/v1/branding/logo", userA, tenantA, "", "", nil)
	if logoRec.Code != http.StatusOK || !bytes.Equal(logoRec.Body.Bytes(), pngBytes) {
		t.Fatalf("get logo failed: %d len=%d", logoRec.Code, logoRec.Body.Len())
	}
	// Fremdmandant hat kein Logo -> 404.
	otherLogo := e.raw("GET", "/v1/branding/logo", userB, tenantB, "", "", nil)
	if otherLogo.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for tenant B logo, got %d", otherLogo.Code)
	}

	// 2. Textvorlagen: Standardvorlagen werden beim ersten Aufruf automatisch angelegt.
	st, tpls := e.do("GET", "/v1/text-templates", userA, tenantA, "")
	if st != http.StatusOK || len(tpls["items"].([]any)) < 10 {
		t.Fatalf("expected seeded text templates, got %d %v", st, tpls)
	}
	st, createdTpl := e.do("POST", "/v1/text-templates", userA, tenantA, `{
		"name": "Weihnachtsgruß",
		"docType": "letter_body",
		"body": "wir danken Ihnen herzlich für die vertrauensvolle Zusammenarbeit im vergangenen Jahr.",
		"isDefault": true
	}`)
	if st != http.StatusCreated || createdTpl["isDefault"] != true {
		t.Fatalf("create text template: %d %v", st, createdTpl)
	}
	tplID := createdTpl["id"].(string)
	st, updTpl := e.do("PUT", "/v1/text-templates/"+tplID, userA, tenantA, `{
		"name": "Weihnachtsgruß 2026",
		"docType": "letter_body",
		"body": "herzlichen Dank für die Zusammenarbeit in 2026!",
		"isDefault": true
	}`)
	if st != http.StatusOK || updTpl["name"] != "Weihnachtsgruß 2026" {
		t.Fatalf("update text template: %d %v", st, updTpl)
	}

	// 3. Kunden & Portal-Kontakt anlegen.
	st, c1 := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"HMA Bau GmbH","street":"In der Bellersbach 2","postalCode":"57610","city":"Altenkirchen"}`)
	if st != http.StatusCreated {
		t.Fatalf("create c1: %d %v", st, c1)
	}
	c1ID := c1["id"].(string)
	st, c2 := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Hussein","lastName":"Abboud","street":"In der Bellersbach 2","postalCode":"57610","city":"Altenkirchen"}`)
	if st != http.StatusCreated {
		t.Fatalf("create c2: %d %v", st, c2)
	}
	c2ID := c2["id"].(string)

	st, contact := e.do("POST", "/v1/customers/"+c1ID+"/contacts", userA, tenantA, `{"firstName":"Otto","lastName":"Bau","email":"otto-letter@hma.de","role":"admin"}`)
	if st != http.StatusCreated {
		t.Fatalf("create contact: %d %v", st, contact)
	}
	st, inv := e.do("POST", "/v1/customers/"+c1ID+"/contacts/"+contact["id"].(string)+"/invitation", userA, tenantA, "")
	if st != http.StatusCreated {
		t.Fatalf("invite: %d %v", st, inv)
	}
	st, _ = e.do("POST", "/v1/invitations/accept", "otto-letter", tenantA, fmt.Sprintf(`{"token":%q}`, inv["token"].(string)))
	if st != http.StatusOK {
		t.Fatalf("accept invite: %d", st)
	}

	// 4. Persönliches Schreiben (Einzelbrief, im Portal sichtbar) + Massenbrief (2 Kunden, intern).
	st, single := e.do("POST", "/v1/letters", userA, tenantA, fmt.Sprintf(`{
		"kind": "single",
		"customerId": %q,
		"subject": "Persönliche Projektrückmeldung",
		"salutation": "{{anrede}}",
		"body": "vielen Dank für das angenehme Gespräch mit {{kunde}}.",
		"closing": "Mit freundlichen Grüßen",
		"visibility": "customer"
	}`, c1ID))
	if st != http.StatusCreated || int(single["count"].(float64)) != 1 {
		t.Fatalf("create single letter: %d %v", st, single)
	}
	singleItem := single["items"].([]any)[0].(map[string]any)
	singleID := singleItem["id"].(string)

	st, bulk := e.do("POST", "/v1/letters", userA, tenantA, fmt.Sprintf(`{
		"kind": "bulk",
		"batchTitle": "Jahreswechsel 2026",
		"customerIds": [%q, %q],
		"subject": "Frohe Festtage für {{kunde}}",
		"salutation": "{{anrede}}",
		"body": "wir wünschen {{kunde}} alles Gute!",
		"visibility": "internal"
	}`, c1ID, c2ID))
	if st != http.StatusCreated || int(bulk["count"].(float64)) != 2 || bulk["batchId"] == nil {
		t.Fatalf("create bulk letters: %d %v", st, bulk)
	}
	batchID := bulk["batchId"].(string)

	st, found := e.do("GET", "/v1/letters?search="+url.QueryEscape("projektrückmeldung")+"&limit=1&page=1", userA, tenantA, "")
	e.expect(http.StatusOK, st, found)
	if items := found["items"].([]any); found["total"] != float64(1) || len(items) != 1 || items[0].(map[string]any)["id"] != singleID {
		t.Fatalf("expected only the matching business letter: %+v", found)
	}

	docData := url.QueryEscape(fmt.Sprintf(`{"customerId":%q,"name":"Projektrückmeldung Anlage","visibility":"internal"}`, c1ID))
	doc := e.raw("POST", "/v1/documents?data="+docData, userA, tenantA, "", "anlage.txt", []byte("Anlage"))
	if doc.Code != http.StatusCreated {
		t.Fatalf("document: %d %s", doc.Code, doc.Body)
	}
	filesPath := "/v1/customers/" + c1ID + "/files"
	st, mixed := e.do("GET", filesPath+"?search="+url.QueryEscape("Projektrückmeldung"), userA, tenantA, "")
	e.expect(http.StatusOK, st, mixed)
	items := mixed["items"].([]any)
	kinds := map[string]bool{}
	for _, item := range items {
		kinds[item.(map[string]any)["kind"].(string)] = true
	}
	if mixed["total"] != float64(2) || !kinds["document"] || !kinds["letter"] {
		t.Fatalf("expected document and letter in the same search: %v", mixed)
	}
	st, first := e.do("GET", filesPath+"?limit=1", userA, tenantA, "")
	e.expect(http.StatusOK, st, first)
	st, next := e.do("GET", filesPath+"?limit=1&cursor="+first["nextCursor"].(string), userA, tenantA, "")
	e.expect(http.StatusOK, st, next)
	if first["items"].([]any)[0].(map[string]any)["id"] == next["items"].([]any)[0].(map[string]any)["id"] {
		t.Fatalf("mixed list cursor repeated the first file: %v", next)
	}
	st, lettersOnly := e.do("GET", filesPath+"?kind=letter", userA, tenantA, "")
	e.expect(http.StatusOK, st, lettersOnly)
	if lettersOnly["total"] != float64(2) {
		t.Fatalf("unexpected filtered letters: %v", lettersOnly)
	}
	st, otherTenant := e.do("GET", filesPath, userB, tenantB, "")
	e.expect(http.StatusOK, st, otherTenant)
	if otherTenant["total"] != float64(0) {
		t.Fatalf("tenant B saw tenant A's files: %v", otherTenant)
	}

	// Einzel-PDF (?inline=1) und Sammel-PDF für Massenbrief prüfen.
	singlePDF := e.raw("GET", "/v1/letters/"+singleID+"/pdf?inline=1", userA, tenantA, "", "", nil)
	if singlePDF.Code != http.StatusOK || !bytes.HasPrefix(singlePDF.Body.Bytes(), []byte("%PDF-")) ||
		!strings.HasPrefix(singlePDF.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("single letter pdf failed: %d", singlePDF.Code)
	}
	batchPDF := e.raw("GET", "/v1/letters/batch/"+batchID+"/pdf", userA, tenantA, "", "", nil)
	if batchPDF.Code != http.StatusOK || !bytes.HasPrefix(batchPDF.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("batch letter pdf failed: %d", batchPDF.Code)
	}

	// Portal sieht nur den für c1 freigegebenen Einzelbrief, NICHT den internen Massenbrief!
	portalList := e.raw("GET", "/v1/portal/letters", "otto-letter", tenantA, c1ID, "", nil)
	if portalList.Code != http.StatusOK {
		t.Fatalf("portal letters: %d %s", portalList.Code, portalList.Body.String())
	}
	var pOut map[string]any
	_ = json.Unmarshal(portalList.Body.Bytes(), &pOut)
	if len(pOut["items"].([]any)) != 1 {
		t.Fatalf("portal must see exactly 1 customer-visible letter, got %v", pOut)
	}
	sharedData := url.QueryEscape(fmt.Sprintf(`{"customerId":%q,"name":"Geteilte Anlage","visibility":"customer"}`, c1ID))
	if shared := e.raw("POST", "/v1/documents?data="+sharedData, userA, tenantA, "", "geteilt.txt", []byte("Anlage")); shared.Code != http.StatusCreated {
		t.Fatalf("shared document: %d %s", shared.Code, shared.Body)
	}
	st, portalFiles := e.do("GET", "/v1/portal/files", "otto-letter", tenantA, "", "X-Manduo-Customer", c1ID)
	e.expect(200, st, portalFiles)
	fileKinds := map[string]int{}
	for _, item := range portalFiles["items"].([]any) {
		file := item.(map[string]any)
		fileKinds[file["kind"].(string)]++
		if file["visibility"] != "customer" {
			t.Fatalf("inaccessible file was rendered: %v", file)
		}
	}
	if portalFiles["total"] != float64(2) || fileKinds["document"] != 1 || fileKinds["letter"] != 1 {
		t.Fatalf("unexpected portal files: %v", portalFiles)
	}
	portalPDF := e.raw("GET", "/v1/portal/letters/"+singleID+"/pdf", "otto-letter", tenantA, c1ID, "", nil)
	if portalPDF.Code != http.StatusOK || !bytes.HasPrefix(portalPDF.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("portal letter pdf failed: %d", portalPDF.Code)
	}

	// Fremdmandant -> 404.
	otherPDF := e.raw("GET", "/v1/letters/"+singleID+"/pdf", userB, tenantB, "", "", nil)
	if otherPDF.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for tenant B letter pdf, got %d", otherPDF.Code)
	}

	// Logo wieder löschen.
	st, delLogo := e.do("DELETE", "/v1/branding/logo", userA, tenantA, "")
	if st != http.StatusOK || delLogo["hasUploadedLogo"] != false {
		t.Fatalf("delete logo failed: %d %v", st, delLogo)
	}
}

func TestSignableDocumentBuilderApproverRLSAndNumberRanges(t *testing.T) {
	e := setup(t)

	// 1. Konfigurierbare Nummernkreise mit dynamischen Platzhaltern ({JAHR}, {MONAT}, {NR:4}).
	st, listRanges := e.do("GET", "/v1/number-ranges", userA, tenantA, "")
	if st != http.StatusOK || len(listRanges["items"].([]any)) != 14 {
		t.Fatalf("list number ranges: %d %v", st, listRanges)
	}

	// Vorausgefüllte Artikelnummer (Standard-Vorschau ART-1001) zählt beim Anlegen automatisch auf ART-1002 hoch.
	st, art1 := e.do("POST", "/v1/articles", userA, tenantA, `{"number":"ART-1001","name":"Beratungspaket","unit":"Std","priceCents":12000,"taxRate":1900}`)
	if st != http.StatusCreated || art1["number"] != "ART-1001" {
		t.Fatalf("create prefilled article: %d %v", st, art1)
	}
	st, rangesAfterArt := e.do("GET", "/v1/number-ranges", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list ranges after article: %d %v", st, rangesAfterArt)
	}
	var artPreview string
	for _, raw := range rangesAfterArt["items"].([]any) {
		m := raw.(map[string]any)
		if m["kind"] == "article" {
			artPreview = m["preview"].(string)
		}
	}
	if artPreview != "ART-1002" {
		t.Fatalf("expected next article preview ART-1002, got %q", artPreview)
	}
	// Artikel ohne manuelle Nummer übernimmt direkt die nächste Nummer ART-1002.
	st, art2 := e.do("POST", "/v1/articles", userA, tenantA, `{"number":"","name":"Folgepaket","unit":"Std","priceCents":9500,"taxRate":1900}`)
	if st != http.StatusCreated || art2["number"] != "ART-1002" {
		t.Fatalf("create auto article: %d %v", st, art2)
	}

	// Ungültiges Muster ohne {NR} -> 422.
	st, _ = e.do("PUT", "/v1/number-ranges/customer", userA, tenantA, `{"pattern":"KD-{JAHR}","minDigits":4,"nextValue":1050,"resetPeriod":"never"}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing {NR}, got %d", st)
	}

	loc, _ := time.LoadLocation("Europe/Berlin")
	now := time.Now().In(loc)
	ym := fmt.Sprintf("%04d-%02d", now.Year(), int(now.Month()))

	for _, tc := range []struct {
		kind    string
		pattern string
		next    int
		reset   string
	}{
		{"customer", "KD-{JAHR}-{MONAT}-{NR:4}", 1050, "never"},
		{"project", "PR-{JAHR}-{MONAT}-{NR:4}", 42, "monthly"},
		{"letter", "BR-{JAHR}-{MONAT}-{NR:4}", 7, "yearly"},
	} {
		st, out := e.do("PUT", "/v1/number-ranges/"+tc.kind, userA, tenantA, fmt.Sprintf(
			`{"pattern":%q,"minDigits":4,"nextValue":%d,"resetPeriod":%q}`, tc.pattern, tc.next, tc.reset))
		if st != http.StatusOK || out["configured"] != true {
			t.Fatalf("update range %s: %d %v", tc.kind, st, out)
		}
	}

	// Kunde ohne manuelle Nummer -> bekommt automatisch KD-YYYY-MM-1050.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Signatur Test GmbH","street":"Hauptstr. 1","postalCode":"10115","city":"Berlin"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	wantCustNum := "KD-" + ym + "-1050"
	if cust["number"] != wantCustNum {
		t.Fatalf("expected auto customer number %q, got %v", wantCustNum, cust["number"])
	}
	custID := cust["id"].(string)

	// Projekt bekommt PR-YYYY-MM-0042.
	st, proj := e.do("POST", "/v1/projects", userA, tenantA, fmt.Sprintf(`{"customerId":%q,"title":"Website Relaunch","billing":"hourly"}`, custID))
	if st != http.StatusCreated {
		t.Fatalf("create project: %d %v", st, proj)
	}
	wantProjNum := "PR-" + ym + "-0042"
	if proj["number"] != wantProjNum {
		t.Fatalf("expected auto project number %q, got %v", wantProjNum, proj["number"])
	}

	// Geschäftsbrief bekommt BR-YYYY-MM-0007.
	st, letterRes := e.do("POST", "/v1/letters", userA, tenantA, fmt.Sprintf(
		`{"kind":"single","customerId":%q,"subject":"Willkommen","salutation":"{{anrede}}","body":"Hallo {{kunde}}","visibility":"internal"}`, custID))
	if st != http.StatusCreated {
		t.Fatalf("create letter: %d %v", st, letterRes)
	}
	letterNum := letterRes["items"].([]any)[0].(map[string]any)["number"].(string)
	wantLetterNum := "BR-" + ym + "-0007"
	if letterNum != wantLetterNum {
		t.Fatalf("expected auto letter number %q, got %q", wantLetterNum, letterNum)
	}

	// 2. Zwei Kontakte auf demselben Kunden: 1x freigabeberechtigt (approver: true), 1x nicht freigabeberechtigt (approver: false).
	st, approverC := e.do("POST", "/v1/customers/"+custID+"/contacts", userA, tenantA, `{"firstName":"Anna","lastName":"Freigeber","email":"anna-approver@sig.de","role":"admin","approver":true}`)
	if st != http.StatusCreated {
		t.Fatalf("create approver contact: %d %v", st, approverC)
	}
	st, approverInv := e.do("POST", "/v1/customers/"+custID+"/contacts/"+approverC["id"].(string)+"/invitation", userA, tenantA, "")
	if st != http.StatusCreated {
		t.Fatalf("invite approver: %d %v", st, approverInv)
	}
	st, _ = e.do("POST", "/v1/invitations/accept", "anna-approver", tenantA, fmt.Sprintf(`{"token":%q}`, approverInv["token"].(string)))
	if st != http.StatusOK {
		t.Fatalf("accept approver: %d", st)
	}

	st, regularC := e.do("POST", "/v1/customers/"+custID+"/contacts", userA, tenantA, `{"firstName":"Ben","lastName":"Normal","email":"ben-normal@sig.de","role":"employee","approver":false}`)
	if st != http.StatusCreated {
		t.Fatalf("create regular contact: %d %v", st, regularC)
	}
	st, regularInv := e.do("POST", "/v1/customers/"+custID+"/contacts/"+regularC["id"].(string)+"/invitation", userA, tenantA, "")
	if st != http.StatusCreated {
		t.Fatalf("invite regular: %d %v", st, regularInv)
	}
	st, _ = e.do("POST", "/v1/invitations/accept", "ben-normal", tenantA, fmt.Sprintf(`{"token":%q}`, regularInv["token"].(string)))
	if st != http.StatusOK {
		t.Fatalf("accept regular: %d", st)
	}

	// 3. Dokument zum Signieren hochladen (absichtlich mit visibility="customer" -> Server erzwingt "internal").
	pdfBytes := []byte("%PDF-1.4\n% Dienstleistungsvertrag v1\n1 0 obj<<>>endobj\n%%EOF\n")
	meta, _ := json.Marshal(map[string]any{
		"customerId": custID,
		"name":       "Dienstleistungsvertrag 2026",
		"visibility": "customer",
		"signable":   true,
	})
	upReq := httptest.NewRequest("POST", "/v1/documents?data="+url.QueryEscape(string(meta)), bytes.NewReader(pdfBytes))
	upReq.Header.Set("X-Dev-Subject", userA)
	upReq.Header.Set("X-Manduo-Tenant", tenantA)
	upReq.Header.Set("Content-Type", "application/octet-stream")
	upReq.Header.Set("X-Manduo-Filename", "vertrag.pdf")
	upRec := httptest.NewRecorder()
	e.h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload signable doc: %d %s", upRec.Code, upRec.Body.String())
	}
	var doc map[string]any
	_ = json.Unmarshal(upRec.Body.Bytes(), &doc)
	if doc["signable"] != true || doc["visibility"] != "internal" {
		t.Fatalf("expected signable=true and forced visibility=internal, got %v", doc)
	}
	docID := doc["id"].(string)

	// Vor aktiver Signaturanfrage: WEDER Freigeber NOCH normaler Kontakt sieht das Dokument!
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "anna-approver", tenantA, custID, "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("approver must NOT see signable doc before active request, got %d", r.Code)
	}
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "ben-normal", tenantA, custID, "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("non-approver must NOT see signable doc before active request, got %d", r.Code)
	}

	// Auswahlfelder brauchen Optionen; die übrigen DocuSeal-Typen sind erlaubt.
	if st, body := e.do("PUT", "/v1/documents/"+docID+"/signature-fields", userA, tenantA, `{
		"fields": [{"id":"r-1","type":"radio","label":"Paket","role":"Partei 1","page":1,"xPct":10,"yPct":10,"wPct":20,"hPct":5,"required":true,"options":[" "]}]
	}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("radio without options: %d %v", st, body)
	}
	st, typed := e.do("PUT", "/v1/documents/"+docID+"/signature-fields", userA, tenantA, `{
		"fields": [
			{"id":"s-1","type":"select","label":"Paket","role":"","page":1,"xPct":10,"yPct":10,"wPct":20,"hPct":5,"required":true,"options":["S","M","S"]},
			{"id":"st-1","type":"stamp","label":"Stempel","role":"Partei 1","page":1,"xPct":10,"yPct":20,"wPct":20,"hPct":10,"required":false,"options":["x"]}
		]
	}`)
	if st != http.StatusOK {
		t.Fatalf("save typed fields: %d %v", st, typed)
	}
	saved := typed["signatureFields"].([]any)
	sel, stamp := saved[0].(map[string]any), saved[1].(map[string]any)
	if sel["role"] != "Partei 1" || len(sel["options"].([]any)) != 2 || stamp["options"] != nil {
		t.Fatalf("typed fields not normalized: %v", saved)
	}

	// 4. Signaturfelder über den Builder speichern (PUT /v1/documents/{id}/signature-fields).
	st, updatedDoc := e.do("PUT", "/v1/documents/"+docID+"/signature-fields", userA, tenantA, `{
		"fields": [
			{"id":"sig-1","type":"signature","label":"Unterschrift Kunde","role":"Kunde","page":1,"xPct":12,"yPct":78,"wPct":28,"hPct":7,"required":true},
			{"id":"date-1","type":"date","label":"Datum","role":"Kunde","page":1,"xPct":45,"yPct":78,"wPct":18,"hPct":5,"required":true,"autoDate":true},
			{"id":"ort-1","type":"location","label":"Ort","role":"Kunde","page":1,"xPct":65,"yPct":78,"wPct":18,"hPct":5,"required":true}
		]
	}`)
	if st != http.StatusOK || len(updatedDoc["signatureFields"].([]any)) != 3 {
		t.Fatalf("save signature fields: %d %v", st, updatedDoc)
	}

	// 5. Aktive Signaturanfrage starten (nativ über Manduo, ohne DocuSeal).
	st, sub := e.do("POST", "/v1/documents/"+docID+"/docuseal-submissions", userA, tenantA, `{
		"provider": "manduo",
		"title": "Dienstleistungsvertrag 2026",
		"signatureLevel": "ses",
		"signers": [{"name":"Anna Freigeber","email":"anna-approver@sig.de","role":"Kunde"}]
	}`)
	if st != http.StatusCreated || sub["status"] != "pending" {
		t.Fatalf("create native submission: %d %v", st, sub)
	}
	subID := sub["id"].(string)

	// Jetzt: Freigeber (approver=true) sieht Dokument + Signaturanfrage; normaler Kontakt (approver=false) bleibt ausgesperrt!
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "anna-approver", tenantA, custID, "", nil); r.Code != http.StatusOK {
		t.Fatalf("approver MUST see signable doc during active request, got %d %s", r.Code, r.Body.String())
	}
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "ben-normal", tenantA, custID, "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("non-approver MUST NOT see signable doc during active request, got %d", r.Code)
	}
	if r := e.raw("GET", "/v1/portal/docuseal/submissions", "ben-normal", tenantA, custID, "", nil); r.Code == http.StatusOK {
		var list map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &list)
		if len(list["items"].([]any)) != 0 {
			t.Fatalf("non-approver MUST NOT see signable submission, got %v", list)
		}
	}

	// 6. Freigeber unterschreibt im Portal -> signierte Version (v2) wird archiviert und bleibt für Freigeber sichtbar, für Nicht-Freigeber gesperrt!
	signRec := e.raw("POST", "/v1/portal/docuseal/submissions/"+subID+"/sign", "anna-approver", tenantA, custID, "",
		[]byte(`{"signerEmail":"anna-approver@sig.de","signerName":"Anna Freigeber","accept":true}`))
	if signRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("location is required: %d %s", signRec.Code, signRec.Body.String())
	}
	signRec = e.raw("POST", "/v1/portal/docuseal/submissions/"+subID+"/sign", "anna-approver", tenantA, custID, "",
		[]byte(`{"signerEmail":"anna-approver@sig.de","signerName":"Anna Freigeber","accept":true,"fieldValues":{"ort-1":"Gunzenhausen","date-1":"01.01.1999"}}`))
	if signRec.Code != http.StatusOK {
		t.Fatalf("approver portal sign failed: %d %s", signRec.Code, signRec.Body.String())
	}
	var signedSub map[string]any
	_ = json.Unmarshal(signRec.Body.Bytes(), &signedSub)
	berlin, _ := time.LoadLocation("Europe/Berlin")
	values := signedSub["signers"].([]any)[0].(map[string]any)["fieldValues"].(map[string]any)
	if values["ort-1"] != "Gunzenhausen" || values["date-1"] != time.Now().In(berlin).Format("02.01.2006") {
		t.Fatalf("signing date and place not recorded: %v", values)
	}
	if signedSub["status"] != "completed" || int(signedSub["signedDocumentVersion"].(float64)) != 2 {
		t.Fatalf("expected completed submission with version 2, got %v", signedSub)
	}

	// Freigeber sieht unterschriebene Version 2, Nicht-Freigeber bleibt 404.
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "anna-approver", tenantA, custID, "", nil); r.Code != http.StatusOK {
		t.Fatalf("approver MUST see signed doc, got %d", r.Code)
	} else {
		var pDoc map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &pDoc)
		if int(pDoc["version"].(float64)) != 2 {
			t.Fatalf("expected signed version 2 for approver, got %v", pDoc["version"])
		}
	}
	if r := e.raw("GET", "/v1/portal/documents/"+docID, "ben-normal", tenantA, custID, "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("non-approver MUST NOT see signed doc, got %d", r.Code)
	}

	// Reihenfolge beibehalten: die zweite Partei wartet auf die erste.
	st, ordered := e.do("POST", "/v1/documents/"+docID+"/docuseal-submissions", userA, tenantA, `{
		"provider": "manduo", "ordered": true,
		"signers": [
			{"name":"Ben Normal","email":"ben-normal@sig.de","role":"Partei 1"},
			{"name":"Anna Freigeber","email":"anna-approver@sig.de","role":"Partei 2"}
		]
	}`)
	if st != http.StatusCreated || ordered["ordered"] != true {
		t.Fatalf("create ordered submission: %d %v", st, ordered)
	}
	orderedID := ordered["id"].(string)
	if r := e.raw("POST", "/v1/portal/docuseal/submissions/"+orderedID+"/sign", "anna-approver", tenantA, custID, "",
		[]byte(`{"signerName":"Anna Freigeber","accept":true,"fieldValues":{"ort-1":"Ansbach"}}`)); r.Code != http.StatusConflict {
		t.Fatalf("second party must wait for the first: %d %s", r.Code, r.Body.String())
	}
	if st, body := e.do("GET", "/v1/documents/"+docID+"/signing-preferences", userA, tenantA, ""); st != http.StatusOK || body["ordered"] != false {
		t.Fatalf("default preferences: %d %v", st, body)
	}
	if st, body := e.do("PUT", "/v1/documents/"+docID+"/signing-preferences", userA, tenantA,
		`{"recipients":[{"role":"Partei 1","name":"","email":"Ben-Normal@Sig.de"}],"ordered":true,"completionMessage":"Danke!","redirectUrl":"javascript:alert(1)"}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("redirect must be http(s): %d %v", st, body)
	}
	st, prefs := e.do("PUT", "/v1/documents/"+docID+"/signing-preferences", userA, tenantA,
		`{"recipients":[{"role":"Partei 1","name":"","email":"Ben-Normal@Sig.de"}],"ordered":true,"completionMessage":"Danke!","redirectUrl":"https://example.com/danke"}`)
	if st != http.StatusOK || prefs["recipients"].([]any)[0].(map[string]any)["email"] != "ben-normal@sig.de" {
		t.Fatalf("save preferences: %d %v", st, prefs)
	}
}
