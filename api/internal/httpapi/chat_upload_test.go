package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatUploadsAreAtomicAndIdempotent(t *testing.T) {
	p, _ := setupPortal(t)
	p.addOtto()
	project := p.as(201, "POST", "/projects", fmt.Sprintf(`{"customerId":%q,"title":"Anhänge","billing":"fixed"}`, p.customer))
	projectID := project["id"].(string)
	ticket := p.as(201, "POST", "/tickets", fmt.Sprintf(`{"customerId":%q,"projectId":%q,"type":"support","subject":"Anhänge","body":"Anfrage"}`, p.customer, projectID))
	ticketID := ticket["id"].(string)
	type attachment struct {
		name    string
		content []byte
	}
	files := []attachment{{"Größe.txt", bytes.Repeat([]byte("x"), 2<<20)}, {"Details.txt", []byte("Details")}}

	send := func(want int, url, user, key, message string, items ...attachment) {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("message", message); err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			part, err := writer.CreateFormFile("file", item.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(item.content); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", url, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("X-Dev-Subject", user)
		req.Header.Set("X-Manduo-Tenant", tenantA)
		req.Header.Set("Idempotency-Key", key)
		if user != userA {
			req.Header.Set("X-Manduo-Customer", p.customer)
		}
		rec := httptest.NewRecorder()
		p.h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("POST %s = %d, want %d: %s", url, rec.Code, want, rec.Body)
		}
	}
	ticketPath := "/v1/tickets/" + ticketID + "/messages"
	projectPath := "/v1/portal/projects/" + projectID + "/messages"
	for range 2 {
		send(201, ticketPath, userA, "ticket-attachment", `{"body":"Intern","internal":true}`, files...)
		send(201, projectPath, "otto", "project-attachment", `{"body":"Für das Projekt"}`, files...)
	}
	send(422, projectPath, "otto", "project-attachment", `{"body":"Anderer Inhalt"}`, files...)
	send(422, ticketPath, userA, "broken", `{"body":"Muss zurückgerollt werden"}`, files[1], attachment{strings.Repeat("a", 201) + ".txt", []byte("Text")})
	if n := p.count("SELECT count(*) FROM ticket_messages"); n != 2 {
		t.Fatalf("expected the original ticket message and one reply, got %d", n)
	}
	if n := p.count("SELECT count(*) FROM project_messages"); n != 1 {
		t.Fatalf("expected one project message, got %d", n)
	}
	if n := p.count("SELECT count(*) FROM documents"); n != 4 {
		t.Fatalf("expected four committed documents, got %d", n)
	}
	status, portal := p.portal("GET", "/documents?project="+projectID, "otto", "")
	p.expect(200, status, portal)
	items := portal["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("portal sees %d documents instead of two", len(items))
	}
	for _, item := range items {
		document := item.(map[string]any)
		if document["visibility"] != "customer" || document["ticketId"] != nil {
			t.Fatalf("unexpected portal attachment: %v", document)
		}
		if document["filename"] != files[0].name {
			continue
		}
		rec := p.raw("GET", "/v1/portal/documents/"+document["id"].(string)+"/file", "otto", tenantA, p.customer, "", nil)
		content, err := io.ReadAll(rec.Result().Body)
		if err != nil || rec.Code != 200 || !bytes.Equal(content, files[0].content) {
			t.Fatalf("attachment download: %d, %d bytes, %v", rec.Code, len(content), err)
		}
		return
	}
	t.Fatal("Unicode filename was lost")
}
