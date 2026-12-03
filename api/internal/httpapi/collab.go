package httpapi

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/realtime"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

func (s *server) collabRoutes(mux *http.ServeMux) {
	staff := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanTrack, fn))
	}
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, fn))
	}
	portal := func(pattern string, allowed func(identity.ContactRole) bool, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.portal(allowed, fn))
	}

	for _, side := range []struct {
		base string
		on   func(pattern string, write bool, fn func(call) (result, error))
	}{
		{"/v1", func(p string, _ bool, fn func(call) (result, error)) { staff(p, fn) }},
		{"/v1/portal", func(p string, write bool, fn func(call) (result, error)) {
			allowed := anyContact
			if write {
				allowed = sales.CanOrder
			}
			portal(p, allowed, fn)
		}},
	} {
		side.on("GET "+side.base+"/documents", false, list(collab.ListDocuments))
		side.on("POST "+side.base+"/documents", true, uploadDocument)
		side.on("GET "+side.base+"/documents/{id}", false, act(collab.GetDocument))
		side.on("GET "+side.base+"/documents/{id}/versions", false, listIn(collab.ListVersions))
		side.on("POST "+side.base+"/documents/{id}/versions", true, uploadVersion)
		side.on("GET "+side.base+"/documents/{id}/file", false, documentFile)
		side.on("GET "+side.base+"/documents/{id}/file-link", false, s.documentFileLink)
		side.on("GET "+side.base+"/tickets", false, list(collab.ListTickets))
		side.on("POST "+side.base+"/tickets", true, createWith(collab.CreateTicket))
		side.on("GET "+side.base+"/tickets/{id}", false, act(collab.GetTicket))
		side.on("GET "+side.base+"/tickets/{id}/messages", false, listIn(collab.ListMessages))
		side.on("POST "+side.base+"/tickets/{id}/messages", true, publishMessage(s, "ticket", collab.Reply))
		side.on("POST "+side.base+"/tickets/{id}/close", true, act(collab.CloseTicket))
		side.on("GET "+side.base+"/projects/{id}/messages", false, listIn(collab.ListProjectMessages))
		side.on("POST "+side.base+"/projects/{id}/messages", true, publishMessage(s, "project", collab.ReplyProject))
		side.on("DELETE "+side.base+"/brand-items/{id}", true, act(collab.DeleteBrandItem))
	}
	mux.HandleFunc("POST /v1/downloads/redeem", s.public(s.redeemDownload))
	staff("GET /v1/document-folders", func(c call) (result, error) {
		items, err := collab.ListDocumentFolders(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})
	staff("POST /v1/document-folders", createWith(collab.CreateDocumentFolder))
	staff("DELETE /v1/document-folders/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, collab.DeleteDocumentFolder(c.ctx, c.tx, c.actor, id)
	})
	staff("POST /v1/documents/compose", createWith(collab.ComposeDocument))
	staff("PUT /v1/documents/{id}/compose", updateComposedDocument)
	staff("POST /v1/documents/{id}/contract-from-template", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in collab.ContractFromTemplateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		doc, err := collab.CreateContractFromTemplate(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: doc}, err
	})
	staff("PUT /v1/documents/{id}", updateDocument)
	staff("GET /v1/documents/{id}/terms", act(collab.GetContractTerms))
	staff("PUT /v1/documents/{id}/terms", choose(collab.SaveContractTerms))
	staff("DELETE /v1/documents/{id}/terms", act(collab.DeleteContractTerms))
	staff("POST /v1/documents/{id}/terms/cancel", act(collab.CancelContract(true)))
	staff("POST /v1/documents/{id}/terms/reinstate", act(collab.CancelContract(false)))
	staff("GET /v1/contract-terms", func(c call) (result, error) {
		items, err := collab.ListContractTerms(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})
	staff("GET /v1/documents/{id}/access", act(collab.GetDocumentAccess))
	staff("PUT /v1/documents/{id}/access", updateDocumentAccess)
	staff("POST /v1/documents/{id}/archive", act(collab.ArchiveDocument(true)))
	staff("POST /v1/documents/{id}/restore", act(collab.ArchiveDocument(false)))
	manage("DELETE /v1/documents/{id}", act(collab.DeleteDocument))
	staff("PUT /v1/tickets/{id}", updateTicket)
	staff("POST /v1/tickets/{id}/archive", act(collab.ArchiveTicket(true)))
	staff("POST /v1/tickets/{id}/restore", act(collab.ArchiveTicket(false)))
	manage("DELETE /v1/tickets/{id}", act(collab.DeleteTicket))
	manage("DELETE /v1/projects/{id}", act(collab.DeleteProject))
	manage("DELETE /v1/customers/{id}", act(collab.DeleteCustomer))

	staff("GET /v1/customers/{id}/brand-kit", act(collab.GetBrandKit))
	staff("PUT /v1/customers/{id}/brand-kit", act(collab.EnableBrandKit))
	staff("GET /v1/customers/{id}/brand-kit/archive", brandArchive)
	staff("GET /v1/customers/{id}/brand-kit/archive-link", s.brandArchiveLink)
	staff("POST /v1/customers/{id}/brand-kit", uploadBrand)
	portal("GET /v1/portal/brand-kit", anyContact, func(c call) (result, error) {
		kit, err := collab.GetBrandKit(c.ctx, c.tx, c.actor, uuid.Nil)
		return result{status: http.StatusOK, body: kit}, err
	})
	portal("GET /v1/portal/brand-kit/archive", anyContact, brandArchive)
	portal("GET /v1/portal/brand-kit/archive-link", anyContact, s.brandArchiveLink)
	portal("POST /v1/portal/brand-kit", sales.CanOrder, uploadBrand)
}

// isUpload: diese Anfragen enthalten die Datei als Rumpf, Angaben stehen in ?data= als JSON.
func isUpload(r *http.Request) bool { return r.Header.Get("X-Manduo-Filename") != "" }

func publishMessage[Out any](
	s *server,
	scope string,
	fn func(context.Context, pgx.Tx, database.Actor, uuid.UUID, collab.MessageInput) (Out, error),
) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in collab.MessageInput
		if c.chatUpload != nil {
			in = *c.chatUpload
		} else if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := fn(c.ctx, c.tx, c.actor, id, in)
		if err != nil {
			return result{}, err
		}
		msgID := id
		if m, ok := any(out).(collab.Message); ok {
			msgID = m.ID
		}
		return result{status: http.StatusCreated, body: out, afterCommit: func() {
			s.hub.PublishMessage(
				realtime.RoomKey{TenantID: c.actor.TenantID, ScopeType: scope, ScopeID: id},
				msgID,
				in.Internal,
			)
		}}, nil
	}
}

func upload[In any](c call, in *In) (filename string, err error) {
	raw := c.req.URL.Query().Get("data")
	if raw == "" {
		raw = "{}"
	}
	if err := json.Unmarshal([]byte(raw), in); err != nil {
		return "", fail(http.StatusBadRequest, "invalid_json")
	}
	if !isUpload(c.req) {
		return "", nil
	}
	// RFC 2047, weil Kopfzeilen kein UTF-8 tragen.
	filename, err = new(mime.WordDecoder).DecodeHeader(c.req.Header.Get("X-Manduo-Filename"))
	if err != nil {
		return "", fail(http.StatusBadRequest, "invalid_filename")
	}
	return filename, nil
}

func uploadDocument(c call) (result, error) {
	var in collab.DocumentInput
	filename, err := upload(c, &in)
	if err != nil {
		return result{}, err
	}
	d, err := collab.CreateDocument(c.ctx, c.tx, c.actor, in, filename, c.body)
	return result{status: http.StatusCreated, body: d}, err
}

func uploadVersion(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in struct{}
	filename, err := upload(c, &in)
	if err != nil {
		return result{}, err
	}
	d, err := collab.AddVersion(c.ctx, c.tx, c.actor, id, filename, c.body)
	return result{status: http.StatusCreated, body: d}, err
}

func updateDocument(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in collab.DocumentInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	d, err := collab.UpdateDocument(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusOK, body: d}, err
}

func updateTicket(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	var in collab.TicketUpdate
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	t, err := collab.UpdateTicket(c.ctx, c.tx, c.actor, id, version, in)
	return result{status: http.StatusOK, etag: etag(t.Version), body: t}, err
}

func updateDocumentAccess(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in collab.DocumentAccessInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	access, err := collab.SetDocumentAccess(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusOK, body: access}, err
}

func updateComposedDocument(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in collab.ComposeDocumentInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	doc, err := collab.UpdateComposedDocument(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusOK, body: doc}, err
}

func uploadBrand(c call) (result, error) {
	var in collab.BrandInput
	filename, err := upload(c, &in)
	if err != nil {
		return result{}, err
	}
	if in.CustomerID, err = customerID(c); err != nil {
		return result{}, err
	}
	content := c.body
	if filename == "" {
		content = nil
	}
	kit, err := collab.AddBrandItem(c.ctx, c.tx, c.actor, in, filename, content)
	return result{status: http.StatusCreated, body: kit}, err
}

func brandArchive(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	f, err := collab.Archive(c.ctx, c.tx, c.actor, id)
	return fileResult(f, true), err
}

// documentFile: ?inline zeigt Bilder und Schriften an, alles andere wird immer heruntergeladen.
func documentFile(c call) (result, error) {
	id, version, download, err := fileRequest(c)
	if err != nil {
		return result{}, err
	}
	f, err := collab.Content(c.ctx, c.tx, c.actor, id, version)
	return fileResult(f, download), err
}

func fileRequest(c call) (uuid.UUID, int, bool, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return id, 0, false, err
	}
	q := c.req.URL.Query()
	version := 0
	if raw := q.Get("version"); raw != "" {
		if version, err = strconv.Atoi(raw); err != nil || version < 1 {
			return id, 0, false, fail(http.StatusBadRequest, "invalid_version")
		}
	}
	return id, version, !q.Has("inline"), nil
}

var inlineTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true, "image/svg+xml": true, "font/woff2": true, "font/woff": true, "font/ttf": true, "font/otf": true}

func fileResult(f collab.File, download bool) result {
	disposition := "attachment"
	csp := "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:"
	if !download && inlineTypes[f.Mime] {
		disposition = "inline"
	}
	// PDFs zum Ansehen im Browser: Dessen PDF-Viewer startet nicht unter „sandbox“, deshalb wie bei
	// der Rechnungsvorschau eine strenge CSP ohne Sandbox. Ausgeliefert wird auf der Download-Domain.
	if !download && f.Mime == "application/pdf" {
		disposition = "inline"
		csp = "default-src 'none'; object-src 'self'; frame-ancestors 'none'"
	}
	return result{status: http.StatusOK, body: f.Content, header: map[string]string{
		"Content-Type":            f.Mime,
		"Content-Length":          strconv.Itoa(len(f.Content)),
		"Content-Disposition":     mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}),
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": csp,
	}}
}
