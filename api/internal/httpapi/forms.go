package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/forms"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) formRoutes(mux *http.ServeMux) {
	// Mandanten-Verwaltung (Formular-Builder & Einsendungen).
	mux.HandleFunc("GET /v1/forms", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := forms.List(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapFormError(err)
	}))
	mux.HandleFunc("POST /v1/forms", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in forms.FormInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := forms.Create(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapFormError(err)
	}))
	mux.HandleFunc("PUT /v1/forms/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in forms.FormInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := forms.Update(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, mapFormError(err)
	}))
	mux.HandleFunc("DELETE /v1/forms/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := forms.Delete(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapFormError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("GET /v1/forms/{id}/submissions", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := forms.ListSubmissions(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapFormError(err)
	}))

	// Öffentliche, gecachte Formular-API für Website-SDK (inkl. ETag / 304 Not Modified & CORS).
	mux.HandleFunc("GET /v1/public/forms/{slug}/{formSlug}", s.public(s.publicGetForm))
	mux.HandleFunc("POST /v1/public/forms/{slug}/{formSlug}/submit", s.public(s.publicSubmitForm))
}

func (s *server) publicGetForm(_ http.ResponseWriter, r *http.Request) (result, error) {
	schema, err := forms.GetPublicSchema(r.Context(), s.pool, r.PathValue("slug"), r.PathValue("formSlug"))
	if err != nil {
		return result{}, mapFormError(err)
	}
	headers := map[string]string{
		"Cache-Control":               "public, max-age=60, stale-while-revalidate=300",
		"Access-Control-Allow-Origin": "*",
		"Vary":                        "Accept-Encoding",
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == schema.ETag {
		return result{
			status: http.StatusNotModified,
			etag:   schema.ETag,
			body:   []byte{},
			header: headers,
		}, nil
	}
	return result{
		status: http.StatusOK,
		etag:   schema.ETag,
		body:   schema,
		header: headers,
	}, nil
}

func (s *server) publicSubmitForm(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in forms.PublicSubmitInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	out, err := forms.SubmitPublic(r.Context(), s.pool, r.PathValue("slug"), r.PathValue("formSlug"), in)
	if err != nil {
		return result{}, mapFormError(err)
	}
	return result{
		status: http.StatusCreated,
		body:   out,
		header: map[string]string{
			"Access-Control-Allow-Origin": "*",
		},
	}, nil
}

func mapFormError(err error) error {
	switch {
	case errors.Is(err, forms.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, forms.ErrDuplicate):
		return fail(http.StatusConflict, "already_exists")
	default:
		return err
	}
}
