package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/collab"
)

func uploadTestDocument(t *testing.T, e env, user, tenant, customerID, name, visibility, filename string, content []byte) map[string]any {
	t.Helper()
	meta, err := json.Marshal(map[string]any{
		"customerId": customerID,
		"name":       name,
		"visibility": visibility,
	})
	if err != nil {
		t.Fatalf("marshal document metadata: %v", err)
	}
	req := httptest.NewRequest("POST", "/v1/documents?data="+url.QueryEscape(string(meta)), bytes.NewReader(content))
	req.Header.Set("X-Dev-Subject", user)
	req.Header.Set("X-Manduo-Tenant", tenant)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Manduo-Filename", filename)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload document %s: %d %s", filename, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode uploaded document: %v", err)
	}
	return out
}

func TestM12DocuSealMultiPartyReplayDeclinedAndIsolation(t *testing.T) {
	e := setup(t)

	const expectedAPIKey = "docuseal_test_api_key_123"
	signedPDFBytes := []byte("%PDF-1.4\n% Signed by DocuSeal\n1 0 obj<<>>endobj\n%%EOF\n")
	auditPDFBytes := []byte("%PDF-1.4\n% Audit Log Certificate\n1 0 obj<<>>endobj\n%%EOF\n")
	sourcePDFBytes := []byte("%PDF-1.4\n% Original Werkvertrag v1\n1 0 obj<<>>endobj\n%%EOF\n")

	type mockSubmission struct {
		ID                  int
		Status              string
		Submitters          []map[string]any
		CombinedDocumentURL string
		AuditLogURL         string
		CompletedAt         *time.Time
	}

	var (
		mu             sync.Mutex
		nextSubID      = 100
		submissions    = map[string]*mockSubmission{}
		getCallCount   = map[string]int{}
		lastDecodedPDF []byte
	)

	var srvURL string
	dsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != expectedAPIKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/templates":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/submissions/pdf":
			var req struct {
				Name      string `json:"name"`
				Documents []struct {
					Name string `json:"name"`
					File string `json:"file"`
				} `json:"documents"`
				Submitters []struct {
					Name  string `json:"name"`
					Email string `json:"email"`
					Role  string `json:"role"`
				} `json:"submitters"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if len(req.Documents) > 0 {
				decoded, _ := base64.StdEncoding.DecodeString(req.Documents[0].File)
				mu.Lock()
				lastDecodedPDF = decoded
				mu.Unlock()
			}
			mu.Lock()
			nextSubID++
			id := nextSubID
			idStr := fmt.Sprintf("%d", id)
			subs := make([]map[string]any, 0, len(req.Submitters))
			for idx, s := range req.Submitters {
				subs = append(subs, map[string]any{
					"id":        id*10 + idx + 1,
					"name":      s.Name,
					"email":     s.Email,
					"role":      s.Role,
					"status":    "sent",
					"embed_src": fmt.Sprintf("%s/s/%s-%d", srvURL, idStr, idx+1),
				})
			}
			sub := &mockSubmission{
				ID:         id,
				Status:     "pending",
				Submitters: subs,
			}
			submissions[idStr] = sub
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         sub.ID,
				"status":     sub.Status,
				"submitters": sub.Submitters,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/submissions":
			mu.Lock()
			list := make([]map[string]any, 0, len(submissions))
			for _, sub := range submissions {
				list = append(list, map[string]any{
					"id":                    sub.ID,
					"name":                  fmt.Sprintf("Bestandsvertrag #%d", sub.ID),
					"status":                sub.Status,
					"submitters":            sub.Submitters,
					"combined_document_url": sub.CombinedDocumentURL,
					"audit_log_url":         sub.AuditLogURL,
					"completed_at":          sub.CompletedAt,
				})
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/submissions/"):
			idStr := strings.TrimPrefix(r.URL.Path, "/api/submissions/")
			mu.Lock()
			sub, ok := submissions[idStr]
			getCallCount[idStr]++
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                    sub.ID,
				"status":                sub.Status,
				"submitters":            sub.Submitters,
				"combined_document_url": sub.CombinedDocumentURL,
				"audit_log_url":         sub.AuditLogURL,
				"completed_at":          sub.CompletedAt,
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/files/signed-"):
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(signedPDFBytes)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/files/audit-"):
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(auditPDFBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer dsServer.Close()
	srvURL = dsServer.URL

	// 1. Kunden, Portal-Kontakt und Dokumente (PDF + Nicht-PDF) anlegen.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"HMA Bau GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	st, cust2 := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Andere Firma GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer 2: %d %v", st, cust2)
	}
	cust2ID := cust2["id"].(string)

	// Portal-Kontakte für cust1 (otto) und cust2 (clara).
	for _, pair := range []struct {
		cid, first, last, email, sub string
	}{
		{custID, "Otto", "Bau", "otto@hma-bau.de", "otto-docuseal"},
		{cust2ID, "Clara", "Fremd", "clara@andere.de", "clara-docuseal"},
	} {
		st, contact := e.do("POST", "/v1/customers/"+pair.cid+"/contacts", userA, tenantA,
			fmt.Sprintf(`{"firstName":%q,"lastName":%q,"email":%q,"role":"admin"}`, pair.first, pair.last, pair.email))
		if st != http.StatusCreated {
			t.Fatalf("create contact %s: %d %v", pair.first, st, contact)
		}
		st, inv := e.do("POST", "/v1/customers/"+pair.cid+"/contacts/"+contact["id"].(string)+"/invitation", userA, tenantA, "")
		if st != http.StatusCreated {
			t.Fatalf("invite contact %s: %d %v", pair.first, st, inv)
		}
		st, acc := e.do("POST", "/v1/invitations/accept", pair.sub, tenantA, fmt.Sprintf(`{"token":%q}`, inv["token"].(string)))
		if st != http.StatusOK {
			t.Fatalf("accept invite %s: %d %v", pair.first, st, acc)
		}
	}

	pdfDoc := uploadTestDocument(t, e, userA, tenantA, custID, "Werkvertrag Rohbau", "customer", "werkvertrag.pdf", sourcePDFBytes)
	pdfDocID := pdfDoc["id"].(string)
	txtDoc := uploadTestDocument(t, e, userA, tenantA, custID, "Notiz", "customer", "notiz.txt", []byte("Kein PDF"))
	txtDocID := txtDoc["id"].(string)

	// 2. Ohne DocuSeal-Konfiguration: Status false, explizites provider=docuseal -> 409,
	//    aber nativer Manduo-Mehrparteien-Signaturvorgang funktioniert vollständig ohne DocuSeal!
	st, cfgEmpty := e.do("GET", "/v1/integrations/docuseal", userA, tenantA, "")
	if st != http.StatusOK || cfgEmpty["connected"] != false {
		t.Fatalf("expected disconnected config, got %d %v", st, cfgEmpty)
	}
	st, _ = e.do("POST", "/v1/documents/"+pdfDocID+"/docuseal-submissions", userA, tenantA, `{
		"provider": "docuseal",
		"version": 1,
		"signers": [{"name":"Otto Bau","email":"otto@hma-bau.de","role":"Auftraggeber"}]
	}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 for explicit docuseal without config, got %d", st)
	}

	// Nativer Manduo-Signaturvorgang (ohne jede DocuSeal-Verbindung): 2 Parteien (Portal + Staff).
	st, nativeSub := e.do("POST", "/v1/documents/"+pdfDocID+"/docuseal-submissions", userA, tenantA, `{
		"version": 1,
		"title": "Werkvertrag Rohbau – Native Manduo-Signatur",
		"signatureLevel": "ses",
		"signers": [
			{"name":"Otto Bau","email":"otto@hma-bau.de","role":"Auftraggeber"},
			{"name":"Max Muster","email":"max@manduo.test","role":"Auftragnehmer"}
		]
	}`)
	if st != http.StatusCreated || nativeSub["provider"] != "manduo" || nativeSub["status"] != "pending" {
		t.Fatalf("expected native manduo submission without docuseal, got %d %v", st, nativeSub)
	}
	nativeSubID := nativeSub["id"].(string)

	// Im Portal nur der eigene Platz: Der Kunde kann nicht für den Auftragnehmer unterschreiben.
	recForeign := e.raw("POST", "/v1/portal/docuseal/submissions/"+nativeSubID+"/sign", "otto-docuseal", tenantA, custID, "application/json",
		[]byte(`{"signerName":"Max Muster","signerEmail":"max@manduo.test","accept":true}`))
	if recForeign.Code != http.StatusForbidden || !strings.Contains(recForeign.Body.String(), "not_signer") {
		t.Fatalf("portal must not sign someone else's slot: %d %s", recForeign.Code, recForeign.Body.String())
	}

	// Partei 1 signiert im Kundenportal -> partially_signed.
	recSign1 := e.raw("POST", "/v1/portal/docuseal/submissions/"+nativeSubID+"/sign", "otto-docuseal", tenantA, custID, "application/json",
		[]byte(`{"signerName":"Otto Bau","signerEmail":"otto@hma-bau.de","accept":true}`))
	if recSign1.Code != http.StatusOK {
		t.Fatalf("portal native sign 1: %d %s", recSign1.Code, recSign1.Body.String())
	}
	var nativeAfter1 map[string]any
	_ = json.Unmarshal(recSign1.Body.Bytes(), &nativeAfter1)
	if nativeAfter1["status"] != "partially_signed" || nativeAfter1["signedDocumentVersion"] != nil {
		t.Fatalf("expected partially_signed after party 1, got %v", nativeAfter1)
	}

	// Partei 2 signiert in Verwaltung -> completed, archiviert Version 2 (Manduo Signatur) & Audit-Protokoll-PDF!
	st, nativeAfter2 := e.do("POST", "/v1/docuseal/submissions/"+nativeSubID+"/sign", userA, tenantA,
		`{"signerName":"Max Muster","signerEmail":"max@manduo.test","accept":true}`)
	if st != http.StatusOK || nativeAfter2["status"] != "completed" || nativeAfter2["hasAuditLog"] != true {
		t.Fatalf("staff native sign 2: %d %v", st, nativeAfter2)
	}
	// Vor Ort für eine andere Partei erfasst: Die erfassende Person steht im Nachweis.
	if signer := nativeAfter2["signers"].([]any)[1].(map[string]any); !strings.Contains(fmt.Sprint(signer["recordedBy"]), "@") {
		t.Fatalf("on-site signature must record the staff member: %v", signer)
	}
	if int(nativeAfter2["signedDocumentVersion"].(float64)) != 2 {
		t.Fatalf("expected native signedDocumentVersion=2, got %v", nativeAfter2["signedDocumentVersion"])
	}
	// Erneutes Signieren nach Abschluss -> 409.
	st, _ = e.do("POST", "/v1/docuseal/submissions/"+nativeSubID+"/sign", userA, tenantA,
		`{"signerName":"Max Muster","accept":true}`)
	if st != http.StatusConflict {
		t.Fatalf("expected 409 on double native sign, got %d", st)
	}
	nativeAudit := e.raw("GET", "/v1/portal/docuseal/submissions/"+nativeSubID+"/audit-log?inline=1", "otto-docuseal", tenantA, custID, "", nil)
	if nativeAudit.Code != http.StatusOK || !bytes.HasPrefix(nativeAudit.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("native audit log PDF failed: %d", nativeAudit.Code)
	}

	// 3. DocuSeal mit falschem API-Key testen -> ok: false, danach korrekt konfigurieren & testen -> ok: true.
	st, badCfg := e.do("PUT", "/v1/integrations/docuseal", userA, tenantA, fmt.Sprintf(`{
		"baseUrl": %q,
		"apiKey": "wrong_key",
		"signatureLevel": "aes"
	}`, dsServer.URL))
	if st != http.StatusOK {
		t.Fatalf("configure docuseal (bad key): %d %v", st, badCfg)
	}
	st, badTest := e.do("POST", "/v1/integrations/docuseal/test", userA, tenantA, "")
	if st != http.StatusOK || badTest["ok"] != false || badTest["error"] == "" {
		t.Fatalf("expected failed test result, got %d %v", st, badTest)
	}

	st, goodCfg := e.do("PUT", "/v1/integrations/docuseal", userA, tenantA, fmt.Sprintf(`{
		"baseUrl": %q,
		"apiKey": %q,
		"signatureLevel": "aes"
	}`, dsServer.URL, expectedAPIKey))
	if st != http.StatusOK {
		t.Fatalf("configure docuseal: %d %v", st, goodCfg)
	}
	// Webhook-Secret wurde beim ersten PUT generiert; setzen wir jetzt explizit einen eigenen Wert für reproduzierbaren Test.
	const webhookSecret = "whsec_docuseal_pilot_secret_01"
	st, rotatedCfg := e.do("PUT", "/v1/integrations/docuseal", userA, tenantA, fmt.Sprintf(`{
		"baseUrl": %q,
		"webhookSecret": %q,
		"signatureLevel": "aes"
	}`, dsServer.URL, webhookSecret))
	if st != http.StatusOK || rotatedCfg["webhookSecret"] != webhookSecret {
		t.Fatalf("rotate webhook secret (keeping apiKey): %d %v", st, rotatedCfg)
	}
	st, goodTest := e.do("POST", "/v1/integrations/docuseal/test", userA, tenantA, "")
	if st != http.StatusOK || goodTest["ok"] != true {
		t.Fatalf("expected successful docuseal test, got %d %v", st, goodTest)
	}
	st, cfgRead := e.do("GET", "/v1/integrations/docuseal", userA, tenantA, "")
	if st != http.StatusOK || cfgRead["connected"] != true || cfgRead["signatureLevel"] != "aes" {
		t.Fatalf("unexpected docuseal config: %d %v", st, cfgRead)
	}
	if _, leakedKey := cfgRead["apiKey"]; leakedKey {
		t.Fatalf("apiKey leaked in GET config")
	}

	// Nicht-PDF-Dokument wird abgelehnt (422).
	st, _ = e.do("POST", "/v1/documents/"+txtDocID+"/docuseal-submissions", userA, tenantA, `{
		"version": 1,
		"signers": [{"name":"Otto Bau","email":"otto@hma-bau.de","role":"Auftraggeber"}]
	}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for non-pdf document, got %d", st)
	}

	// 4. Mehrparteien-Unterschriftsanfrage aus fester Version 1 starten.
	st, sub1 := e.do("POST", "/v1/documents/"+pdfDocID+"/docuseal-submissions", userA, tenantA, `{
		"version": 1,
		"title": "Werkvertrag Rohbau – Beidseitige Unterschrift",
		"signatureLevel": "aes",
		"sendEmail": true,
		"signers": [
			{"name":"Otto Bau","email":"otto@hma-bau.de","role":"Auftraggeber"},
			{"name":"Max Muster","email":"max@manduo.test","role":"Auftragnehmer"}
		]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create docuseal submission: %d %v", st, sub1)
	}
	sub1ID := sub1["id"].(string)
	ext1ID := sub1["externalSubmissionId"].(string)
	if sub1["status"] != "pending" || int(sub1["documentVersion"].(float64)) != 1 || len(sub1["signers"].([]any)) != 2 {
		t.Fatalf("unexpected submission 1: %v", sub1)
	}
	if !bytes.Equal(lastDecodedPDF, sourcePDFBytes) {
		t.Fatalf("docuseal did not receive exact source PDF bytes")
	}

	// Portal-Sichtbarkeit für Kunde 1 vs. Kunde 2 (strikt getrennt).
	portalList := func(user, cid string) (int, map[string]any) {
		rec := e.raw("GET", "/v1/portal/docuseal/submissions?documentId="+pdfDocID, user, tenantA, cid, "", nil)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	st, p1 := portalList("otto-docuseal", custID)
	if st != http.StatusOK || len(p1["items"].([]any)) != 2 {
		t.Fatalf("portal customer 1 should see 2 submissions (native + docuseal): %d %v", st, p1)
	}
	st, p2 := portalList("clara-docuseal", cust2ID)
	if st != http.StatusOK || len(p2["items"].([]any)) != 0 {
		t.Fatalf("portal customer 2 must not see customer 1 submissions: %d %v", st, p2)
	}

	// Webhook-Helfer.
	sendWebhook := func(payload, sigHeader, secretHeader string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/v1/webhooks/signatures/docuseal/"+tenantA, bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		if sigHeader != "" {
			req.Header.Set("X-DocuSeal-Signature", sigHeader)
		}
		if secretHeader != "" {
			req.Header.Set("X-DocuSeal-Secret", secretHeader)
		}
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// 5. Ungültig signierter Webhook -> 401.
	badPayload := fmt.Sprintf(`{"event_type":"submission.completed","timestamp":"2026-11-26T09:00:00Z","data":{"id":%s}}`, ext1ID)
	st, _ = sendWebhook(badPayload, "sha256=deadbeef", "")
	if st != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad webhook signature, got %d", st)
	}

	// 6. Zwischenstand (1 von 2 Parteien hat unterschrieben) -> partially_signed, noch keine Version 2.
	mu.Lock()
	now1 := time.Now().UTC()
	submissions[ext1ID].Submitters[0]["status"] = "completed"
	submissions[ext1ID].Submitters[0]["completed_at"] = now1
	mu.Unlock()

	partialPayload := fmt.Sprintf(`{"event_type":"form.completed","timestamp":"2026-11-26T09:01:00Z","data":{"submission_id":%s}}`, ext1ID)
	st, partialRes := sendWebhook(partialPayload, collab.SignDocuSealWebhook(webhookSecret, []byte(partialPayload)), "")
	if st != http.StatusOK || partialRes["status"] != "partially_signed" || partialRes["signedDocumentVersion"] != nil {
		t.Fatalf("expected partially_signed without archived version, got %d %v", st, partialRes)
	}

	// 7. Mehrparteien-Abschluss: Beide Parteien fertig -> serverseitige Bestätigung + Archivierung v2 + Audit-Protokoll.
	mu.Lock()
	now2 := time.Now().UTC()
	submissions[ext1ID].Status = "completed"
	submissions[ext1ID].Submitters[1]["status"] = "completed"
	submissions[ext1ID].Submitters[1]["completed_at"] = now2
	submissions[ext1ID].CompletedAt = &now2
	submissions[ext1ID].CombinedDocumentURL = srvURL + "/files/signed-" + ext1ID + ".pdf"
	submissions[ext1ID].AuditLogURL = srvURL + "/files/audit-" + ext1ID + ".pdf"
	mu.Unlock()

	completePayload := fmt.Sprintf(`{"event_type":"submission.completed","timestamp":"2026-11-26T09:05:00Z","data":{"id":%s}}`, ext1ID)
	st, doneRes := sendWebhook(completePayload, collab.SignDocuSealWebhook(webhookSecret, []byte(completePayload)), "")
	if st != http.StatusOK || doneRes["status"] != "completed" || doneRes["hasAuditLog"] != true {
		t.Fatalf("expected completed submission with audit log, got %d %v", st, doneRes)
	}
	if int(doneRes["signedDocumentVersion"].(float64)) != 3 {
		t.Fatalf("expected archived signedDocumentVersion=3, got %v", doneRes["signedDocumentVersion"])
	}

	// 8. Wiederholter Webhook (Replay mit gleicher Signatur & erneut mit Custom Secret Header):
	// Keine doppelte Version, kein unnötiger erneuter DocuSeal-Abruf!
	mu.Lock()
	callsBeforeReplay := getCallCount[ext1ID]
	mu.Unlock()

	st, replay1 := sendWebhook(completePayload, collab.SignDocuSealWebhook(webhookSecret, []byte(completePayload)), "")
	if st != http.StatusOK || replay1["status"] != "completed" || int(replay1["signedDocumentVersion"].(float64)) != 3 {
		t.Fatalf("replay 1 failed: %d %v", st, replay1)
	}
	st, replay2 := sendWebhook(completePayload, "", webhookSecret)
	if st != http.StatusOK || replay2["status"] != "completed" || int(replay2["signedDocumentVersion"].(float64)) != 3 {
		t.Fatalf("replay 2 failed: %d %v", st, replay2)
	}
	mu.Lock()
	callsAfterReplay := getCallCount[ext1ID]
	mu.Unlock()
	if callsAfterReplay != callsBeforeReplay {
		t.Fatalf("expected no extra DocuSeal API calls on replay, before=%d after=%d", callsBeforeReplay, callsAfterReplay)
	}

	// Dokument-Versionen prüfen: genau 3 Versionen (v1 Original + v2 Manduo Signatur + v3 DocuSeal).
	st, versions := e.do("GET", "/v1/documents/"+pdfDocID+"/versions", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("list versions: %d %v", st, versions)
	}
	vItems := versions["items"].([]any)
	if len(vItems) != 3 {
		t.Fatalf("expected exactly 3 versions after replay, got %d: %v", len(vItems), vItems)
	}
	newest := vItems[0].(map[string]any)
	if int(newest["version"].(float64)) != 3 || newest["author"] != "DocuSeal" || newest["filename"] != "werkvertrag-signiert.pdf" {
		t.Fatalf("unexpected archived signed version: %v", newest)
	}

	// Audit-Protokoll PDF für Staff (?inline=1), Portal Kunde 1 erlaubt; Fremdmandant & Kunde 2 -> 404.
	auditStaff := e.raw("GET", "/v1/docuseal/submissions/"+sub1ID+"/audit-log?inline=1", userA, tenantA, "", "", nil)
	if auditStaff.Code != http.StatusOK || !bytes.Equal(auditStaff.Body.Bytes(), auditPDFBytes) ||
		!strings.HasPrefix(auditStaff.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("staff audit log failed: %d %q", auditStaff.Code, auditStaff.Header().Get("Content-Disposition"))
	}
	auditPortal := e.raw("GET", "/v1/portal/docuseal/submissions/"+sub1ID+"/audit-log", "otto-docuseal", tenantA, custID, "", nil)
	if auditPortal.Code != http.StatusOK || !bytes.Equal(auditPortal.Body.Bytes(), auditPDFBytes) {
		t.Fatalf("portal audit log failed: %d", auditPortal.Code)
	}
	auditOtherCust := e.raw("GET", "/v1/portal/docuseal/submissions/"+sub1ID+"/audit-log", "clara-docuseal", tenantA, cust2ID, "", nil)
	if auditOtherCust.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for other customer audit log, got %d", auditOtherCust.Code)
	}
	auditOtherTenant := e.raw("GET", "/v1/docuseal/submissions/"+sub1ID+"/audit-log", userB, tenantB, "", "", nil)
	if auditOtherTenant.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for other tenant audit log, got %d", auditOtherTenant.Code)
	}

	// 9. Abgebrochener / abgelehnter Vorgang (submission.declined): keine neue Dokumentversion.
	st, sub2 := e.do("POST", "/v1/documents/"+pdfDocID+"/docuseal-submissions", userA, tenantA, `{
		"version": 1,
		"title": "Nachtrag – Abbruch-Test",
		"signers": [{"name":"Otto Bau","email":"otto@hma-bau.de","role":"Auftraggeber"}]
	}`)
	if st != http.StatusCreated {
		t.Fatalf("create submission 2: %d %v", st, sub2)
	}
	ext2ID := sub2["externalSubmissionId"].(string)
	mu.Lock()
	declinedAt := time.Now().UTC()
	submissions[ext2ID].Status = "declined"
	submissions[ext2ID].Submitters[0]["status"] = "declined"
	submissions[ext2ID].Submitters[0]["declined_at"] = declinedAt
	mu.Unlock()

	declinePayload := fmt.Sprintf(`{"event_type":"submission.declined","timestamp":"2026-11-26T09:10:00Z","data":{"id":%s}}`, ext2ID)
	st, declRes := sendWebhook(declinePayload, "", webhookSecret)
	if st != http.StatusOK || declRes["status"] != "declined" || declRes["signedDocumentVersion"] != nil {
		t.Fatalf("expected declined submission without signed version, got %d %v", st, declRes)
	}

	st, versionsAfterDecline := e.do("GET", "/v1/documents/"+pdfDocID+"/versions", userA, tenantA, "")
	if st != http.StatusOK || len(versionsAfterDecline["items"].([]any)) != 3 {
		t.Fatalf("declined submission must not add a document version, got %v", versionsAfterDecline)
	}

	// 10. Migration bestehender DocuSeal-Inhalte nach Manduo (idempotent + optionales Trennen).
	mu.Lock()
	histTime := time.Now().UTC()
	submissions["999"] = &mockSubmission{
		ID:     999,
		Status: "completed",
		Submitters: []map[string]any{
			{"id": 9991, "name": "Otto Bau", "email": "otto@hma-bau.de", "role": "Auftraggeber", "status": "completed", "completed_at": histTime},
		},
		CombinedDocumentURL: srvURL + "/files/signed-999.pdf",
		AuditLogURL:         srvURL + "/files/audit-999.pdf",
		CompletedAt:         &histTime,
	}
	mu.Unlock()

	st, mig1 := e.do("POST", "/v1/integrations/docuseal/migrate", userA, tenantA, `{"disconnectAfter":false}`)
	if st != http.StatusOK || int(mig1["imported"].(float64)) != 1 || int(mig1["skipped"].(float64)) != 2 || mig1["disconnected"] != false {
		t.Fatalf("expected 1 imported & 2 skipped on first migration, got %d %v", st, mig1)
	}
	migratedItem := mig1["items"].([]any)[0].(map[string]any)
	if migratedItem["provider"] != "manduo" || migratedItem["customerId"] != custID || migratedItem["hasAuditLog"] != true {
		t.Fatalf("unexpected migrated submission: %v", migratedItem)
	}

	// Wiederholte Migration mit disconnectAfter=true: überspringt alle 3 und trennt DocuSeal sauber!
	st, mig2 := e.do("POST", "/v1/integrations/docuseal/migrate", userA, tenantA, `{"disconnectAfter":true}`)
	if st != http.StatusOK || int(mig2["imported"].(float64)) != 0 || int(mig2["skipped"].(float64)) != 3 || mig2["disconnected"] != true {
		t.Fatalf("expected idempotent 2nd migration with disconnect, got %d %v", st, mig2)
	}
	st, cfgAfterDisconnect := e.do("GET", "/v1/integrations/docuseal", userA, tenantA, "")
	if st != http.StatusOK || cfgAfterDisconnect["connected"] != false {
		t.Fatalf("expected disconnected after migration disconnectAfter=true, got %d %v", st, cfgAfterDisconnect)
	}
	auditAfterDisconnect := e.raw("GET", "/v1/docuseal/submissions/"+sub1ID+"/audit-log", userA, tenantA, "", "", nil)
	if auditAfterDisconnect.Code != http.StatusOK {
		t.Fatalf("archived audit log must remain readable after disconnect, got %d", auditAfterDisconnect.Code)
	}
	migratedAudit := e.raw("GET", "/v1/portal/docuseal/submissions/"+migratedItem["id"].(string)+"/audit-log", "otto-docuseal", tenantA, custID, "", nil)
	if migratedAudit.Code != http.StatusOK || !bytes.Equal(migratedAudit.Body.Bytes(), auditPDFBytes) {
		t.Fatalf("migrated audit log must be readable in portal, got %d", migratedAudit.Code)
	}

	// 11. Einmal-Migration aus DocuSeal OHNE bestehende Verbindung (mit Einmal-Zugangsdaten, danach weiter nicht verbunden).
	mu.Lock()
	submissions["1000"] = &mockSubmission{
		ID:     1000,
		Status: "completed",
		Submitters: []map[string]any{
			{"id": 10001, "name": "Otto Bau", "email": "otto@hma-bau.de", "role": "Auftraggeber", "status": "completed", "completed_at": histTime},
		},
		CombinedDocumentURL: srvURL + "/files/signed-1000.pdf",
		AuditLogURL:         srvURL + "/files/audit-1000.pdf",
		CompletedAt:         &histTime,
	}
	mu.Unlock()
	st, migStandalone := e.do("POST", "/v1/integrations/docuseal/migrate", userA, tenantA, fmt.Sprintf(`{
		"baseUrl": %q,
		"apiKey": %q
	}`, dsServer.URL, expectedAPIKey))
	if st != http.StatusOK || int(migStandalone["imported"].(float64)) != 1 || int(migStandalone["skipped"].(float64)) != 3 {
		t.Fatalf("standalone docuseal migration failed: %d %v", st, migStandalone)
	}
	st, cfgStillOff := e.do("GET", "/v1/integrations/docuseal", userA, tenantA, "")
	if st != http.StatusOK || cfgStillOff["connected"] != false {
		t.Fatalf("docuseal must stay disconnected after standalone migration, got %d %v", st, cfgStillOff)
	}

	// 12. Mandantenweite Signatur-Einstellungen (unabhängig von DocuSeal, strikt mandantenisoliert).
	st, sigDefault := e.do("GET", "/v1/signature-settings", userA, tenantA, "")
	if st != http.StatusOK || sigDefault["defaultLevel"] != "ses" || sigDefault["preferredProvider"] != "manduo" {
		t.Fatalf("unexpected default signature settings: %d %v", st, sigDefault)
	}
	st, sigUpdated := e.do("PUT", "/v1/signature-settings", userA, tenantA, `{
		"defaultLevel": "aes",
		"preferredProvider": "manduo",
		"retentionYears": 10,
		"defaultMessage": "Bitte Bauabnahme verbindlich unterzeichnen.",
		"requireIdentityCheckForAes": true
	}`)
	if st != http.StatusOK || sigUpdated["defaultLevel"] != "aes" || int(sigUpdated["retentionYears"].(float64)) != 10 || sigUpdated["requireIdentityCheckForAes"] != true {
		t.Fatalf("update signature settings failed: %d %v", st, sigUpdated)
	}
	// Fremdmandant behält eigene Standardwerte (RLS-Isolation).
	st, sigTenantB := e.do("GET", "/v1/signature-settings", userB, tenantB, "")
	if st != http.StatusOK || sigTenantB["defaultLevel"] != "ses" {
		t.Fatalf("tenant B signature settings leaked: %d %v", st, sigTenantB)
	}
}
