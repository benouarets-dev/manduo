package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/benouarets-dev/manduo/api/internal/cms"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) cmsRoutes(mux *http.ServeMux) {
	// Mandanten-Verwaltung (EmDash-CMS: Collections, Einträge, Revisionen, Menüs).
	mux.HandleFunc("GET /v1/cms/collections", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := cms.ListCollections(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapCMSError(err)
	}))
	mux.HandleFunc("POST /v1/cms/collections", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in cms.CollectionInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := cms.CreateCollection(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapCMSError(err)
	}))
	mux.HandleFunc("PUT /v1/cms/collections/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in cms.CollectionInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := cms.UpdateCollection(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapCMSError(err)
	}))
	mux.HandleFunc("DELETE /v1/cms/collections/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := cms.DeleteCollection(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapCMSError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))

	mux.HandleFunc("GET /v1/cms/entries", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		q := c.req.URL.Query()
		items, err := cms.ListEntries(c.ctx, c.tx, c.actor, q.Get("collection"), q.Get("status"))
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapCMSError(err)
	}))
	mux.HandleFunc("POST /v1/cms/entries", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in cms.EntryInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := cms.CreateEntry(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapCMSError(err)
	}))
	mux.HandleFunc("GET /v1/cms/entries/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := cms.GetEntry(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, mapCMSError(err)
	}))
	mux.HandleFunc("PUT /v1/cms/entries/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in cms.EntryInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := cms.UpdateEntry(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapCMSError(err)
	}))
	mux.HandleFunc("DELETE /v1/cms/entries/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := cms.DeleteEntry(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapCMSError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("GET /v1/cms/entries/{id}/revisions", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := cms.ListRevisions(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapCMSError(err)
	}))
	mux.HandleFunc("POST /v1/cms/entries/{id}/revisions/{revision}/restore", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		rev, err := strconv.Atoi(c.req.PathValue("revision"))
		if err != nil || rev < 1 {
			return result{}, fail(http.StatusBadRequest, "invalid_revision")
		}
		out, err := cms.RestoreRevision(c.ctx, c.tx, c.actor, id, rev)
		return result{status: http.StatusOK, body: out}, mapCMSError(err)
	}))

	mux.HandleFunc("GET /v1/cms/menus", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := cms.ListMenus(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapCMSError(err)
	}))
	mux.HandleFunc("PUT /v1/cms/menus", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in cms.MenuInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := cms.UpsertMenu(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: out}, mapCMSError(err)
	}))

	// Öffentliche, gecachte Headless-Delivery-API (ETag / 304 / CORS / RSS 2.0).
	mux.HandleFunc("GET /v1/public/cms-menus/{slug}/{menuSlug}", s.public(s.publicCMSMenu))
	mux.HandleFunc("GET /v1/public/cms/{slug}/{collection}/rss.xml", s.public(s.publicCMSRSS))
	mux.HandleFunc("GET /v1/public/cms/{slug}/{collection}", s.public(s.publicCMSCollection))
	mux.HandleFunc("GET /v1/public/cms/{slug}/{collection}/{entrySlug}", s.public(s.publicCMSEntry))
}

func (s *server) publicCMSCollection(_ http.ResponseWriter, r *http.Request) (result, error) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	resp, err := cms.PublicListEntries(
		r.Context(), s.pool,
		r.PathValue("slug"), r.PathValue("collection"),
		q.Get("tag"), q.Get("category"), q.Get("search"), limit,
	)
	if err != nil {
		return result{}, mapCMSError(err)
	}
	headers := map[string]string{
		"Cache-Control":               "public, max-age=60, stale-while-revalidate=300",
		"Access-Control-Allow-Origin": "*",
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == resp.ETag {
		return result{status: http.StatusNotModified, etag: resp.ETag, body: []byte{}, header: headers}, nil
	}
	return result{status: http.StatusOK, etag: resp.ETag, body: resp, header: headers}, nil
}

func (s *server) publicCMSEntry(_ http.ResponseWriter, r *http.Request) (result, error) {
	entry, etag, err := cms.PublicGetEntry(
		r.Context(), s.pool,
		r.PathValue("slug"), r.PathValue("collection"), r.PathValue("entrySlug"),
	)
	if err != nil {
		return result{}, mapCMSError(err)
	}
	headers := map[string]string{
		"Cache-Control":               "public, max-age=60, stale-while-revalidate=300",
		"Access-Control-Allow-Origin": "*",
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == etag {
		return result{status: http.StatusNotModified, etag: etag, body: []byte{}, header: headers}, nil
	}
	return result{status: http.StatusOK, etag: etag, body: entry, header: headers}, nil
}

func (s *server) publicCMSMenu(_ http.ResponseWriter, r *http.Request) (result, error) {
	menu, etag, err := cms.PublicGetMenu(r.Context(), s.pool, r.PathValue("slug"), r.PathValue("menuSlug"))
	if err != nil {
		return result{}, mapCMSError(err)
	}
	headers := map[string]string{
		"Cache-Control":               "public, max-age=60, stale-while-revalidate=300",
		"Access-Control-Allow-Origin": "*",
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == etag {
		return result{status: http.StatusNotModified, etag: etag, body: []byte{}, header: headers}, nil
	}
	return result{status: http.StatusOK, etag: etag, body: menu, header: headers}, nil
}

func (s *server) publicCMSRSS(_ http.ResponseWriter, r *http.Request) (result, error) {
	resp, err := cms.PublicListEntries(r.Context(), s.pool, r.PathValue("slug"), r.PathValue("collection"), "", "", "", 50)
	if err != nil {
		return result{}, mapCMSError(err)
	}
	if !resp.HasRSS {
		return result{}, fail(http.StatusNotFound, "rss_disabled")
	}
	xmlBytes, err := cms.RenderRSS(resp, "https://"+r.PathValue("slug")+".manduo.app")
	if err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		etag:   resp.ETag,
		body:   xmlBytes,
		header: map[string]string{
			"Content-Type":                "application/rss+xml; charset=utf-8",
			"Cache-Control":               "public, max-age=120, stale-while-revalidate=600",
			"Access-Control-Allow-Origin": "*",
		},
	}, nil
}

func mapCMSError(err error) error {
	switch {
	case errors.Is(err, cms.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, cms.ErrDuplicate):
		return fail(http.StatusConflict, "already_exists")
	default:
		return err
	}
}
