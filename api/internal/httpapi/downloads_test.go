package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDocumentDownloadLinks(t *testing.T) {
	p, muster := setupPortal(t)
	p.addOtto()
	doc := p.put(201, userA, "/documents", fmt.Sprintf(`{"customerId":%q,"name":"Datei","visibility":"customer"}`, p.customer), "alt.txt", "Fassung 1")
	path := "/documents/" + doc["id"].(string)

	redeem := func(token string, want int, content string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"token": token})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/v1/downloads/redeem", bytes.NewReader(body))
		// Dieser Endpunkt bekommt weder eine Anwendungssitzung noch eine Identität vom Gateway.
		w := httptest.NewRecorder()
		p.h.ServeHTTP(w, r)
		if w.Code != want || (want == 200 && w.Body.String() != content) {
			t.Fatalf("redeem: %d %q, wanted %d %q", w.Code, w.Body.String(), want, content)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("redeem cache: %v", w.Header())
		}
		if want == 200 && (!strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") ||
			w.Header().Get("X-Content-Type-Options") != "nosniff") {
			t.Fatalf("redeem headers: %v", w.Header())
		}
	}

	status, reply := p.portal("GET", path+"/file-link", "otto", "")
	p.expect(200, status, reply)
	link := reply["token"].(string)
	p.put(201, userA, path+"/versions", `{}`, "neu.txt", "Fassung 2")
	redeem(link, 200, "Fassung 1")
	staffLink := p.as(200, "GET", path+"/file-link", "")["token"].(string)
	redeem(staffLink, 200, "Fassung 2")
	historical := p.as(200, "GET", path+"/file-link?version=1", "")["token"].(string)
	redeem(historical, 200, "Fassung 1")
	p.as(400, "GET", path+"/file-link?version=-1", "")
	p.as(404, "GET", path+"/file-link?version=900", "")

	p.as(200, "PUT", path+"/access", fmt.Sprintf(`{"visibility":"contacts","contactIds":[%q]}`, muster))
	redeem(link, 404, "")
	status, reply = p.portal("GET", path+"/file-link", "otto", "")
	p.expect(404, status, reply)
	status, reply = p.portal("GET", path+"/file-link", "muster", "")
	p.expect(200, status, reply)
	allowed := reply["token"].(string)
	redeem(allowed, 200, "Fassung 2")
	p.as(200, "POST", "/customers/"+p.customer+"/contacts/"+muster+"/disable", "")
	redeem(allowed, 404, "")

	sealed, err := base64.RawURLEncoding.DecodeString(staffLink)
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	redeem(base64.RawURLEncoding.EncodeToString(sealed), 404, "")
	redeem("invalid", 404, "")
	redeem(strings.Repeat("x", maxDownloadToken+1), 404, "")

	s := server{box: testBox(t)}
	if _, err := s.openDownloadGrant(staffLink, time.Now().Add(downloadLifetime)); err == nil {
		t.Fatal("expired grant accepted")
	}
	redeem(base64.RawURLEncoding.EncodeToString(s.box.Seal("test", "another-purpose")), 404, "")

	status, reply = p.do("GET", "/v1"+path+"/file-link", userB, tenantB, "")
	p.expect(404, status, reply)
	status, reply = p.do("GET", "/v1"+path+"/file-link", "", tenantA, "")
	p.expect(401, status, reply)
}
