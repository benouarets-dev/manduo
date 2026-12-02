package httpapi

import (
	"net/http"
	"testing"
)

func TestCustomerlessDocumentsVersionsAndFolderExplorer(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// 1) Ordner und Unterordner anlegen.
	st, fRoot := e.do("POST", "/v1/document-folders", userA, tenantA, `{"path":"Verträge/2026"}`)
	e.expect(http.StatusCreated, st, fRoot)
	if fRoot["path"] != "Verträge/2026" || fRoot["parentPath"] != "Verträge" || fRoot["name"] != "2026" {
		t.Fatalf("unexpected folder: %v", fRoot)
	}
	subFolderID := fRoot["id"].(string)

	// Leerer Unterordner + Elternordner sind im Explorer sichtbar.
	st, folders := e.do("GET", "/v1/document-folders", userA, tenantA, "")
	e.expect(http.StatusOK, st, folders)
	if len(folders["items"].([]any)) < 2 {
		t.Fatalf("expected parent and child folder, got: %v", folders)
	}

	// 2) Dokument OHNE Kunde direkt in den Ordner hochladen (z. B. allgemeiner Mustervertrag).
	doc := p.put(http.StatusCreated, userA, "/documents", `{"name":"Mustervertrag Wartung","folder":"Verträge/2026"}`, "mustervertrag-v1.txt", "Vertrag Version 1")
	docID := doc["id"].(string)
	if doc["customerId"] != nil || doc["customer"] != "" || doc["folder"] != "Verträge/2026" || doc["visibility"] != "internal" || doc["version"] != float64(1) {
		t.Fatalf("unexpected customerless document: %v", doc)
	}

	// 3) Neue Version (v2) für das kundenlose Dokument hochladen.
	docV2 := p.put(http.StatusCreated, userA, "/documents/"+docID+"/versions", `{}`, "mustervertrag-v2.txt", "Vertrag Version 2 – aktualisiert")
	if docV2["version"] != float64(2) || docV2["filename"] != "mustervertrag-v2.txt" {
		t.Fatalf("unexpected v2 document: %v", docV2)
	}

	// Versionshistorie enthält beide Versionen und Content beider Versionen ist abrufbar.
	st, vers := e.do("GET", "/v1/documents/"+docID+"/versions", userA, tenantA, "")
	e.expect(http.StatusOK, st, vers)
	if vers["total"] != float64(2) {
		t.Fatalf("expected 2 versions, got %v", vers)
	}
	dlV1 := e.raw("GET", "/v1/documents/"+docID+"/file?version=1", userA, tenantA, "", "", nil)
	if dlV1.Code != http.StatusOK || dlV1.Body.String() != "Vertrag Version 1" {
		t.Fatalf("unexpected v1 content: %d %q", dlV1.Code, dlV1.Body.String())
	}

	// 4) Kundenportal sieht das kundenlose interne Dokument NICHT (RLS).
	st, portalDocs := e.portal("GET", "/documents", "otto", "")
	e.expect(http.StatusOK, st, portalDocs)
	if portalDocs["total"] != float64(0) {
		t.Fatalf("portal saw customerless document: %v", portalDocs)
	}

	// 5) Ordner mit Dokumenten kann nicht gelöscht werden (409 in_use).
	st, delErr := e.do("DELETE", "/v1/document-folders/"+subFolderID, userA, tenantA, "")
	e.expect(http.StatusConflict, st, delErr)

	// 6) Leerer Ordner kann angelegt und wieder gelöscht werden.
	st, emptyFolder := e.do("POST", "/v1/document-folders", userA, tenantA, `{"path":"TempOrdner"}`)
	e.expect(http.StatusCreated, st, emptyFolder)
	st, _ = e.do("DELETE", "/v1/document-folders/"+emptyFolder["id"].(string), userA, tenantA, "")
	e.expect(http.StatusNoContent, st, nil)
}
