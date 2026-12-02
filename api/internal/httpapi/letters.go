package httpapi

import (
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) letterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/letters", s.staff(identity.Role.CanTrack, list(collab.ListBusinessLetters)))
	mux.HandleFunc("POST /v1/letters", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in collab.BusinessLetterInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.CreateBusinessLetters(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/letters/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in collab.BusinessLetterUpdateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.UpdateBusinessLetter(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/letters/{id}/send", s.staff(identity.Role.CanTrack, act(collab.SendBusinessLetter)))
	mux.HandleFunc("GET /v1/letters/{id}/pdf", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		f, err := collab.GetBusinessLetterPDF(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return pdfResult(c, f.Name, f.Content), nil
	}))
	mux.HandleFunc("GET /v1/letters/batch/{id}/pdf", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		f, err := collab.GetBusinessLetterBatchPDF(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return pdfResult(c, f.Name, f.Content), nil
	}))
	mux.HandleFunc("DELETE /v1/letters/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := collab.DeleteBusinessLetter(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, nil
	}))

	mux.HandleFunc("GET /v1/portal/letters", s.portal(anyContact, list(collab.ListBusinessLetters)))
	mux.HandleFunc("GET /v1/portal/letters/{id}/pdf", s.portal(anyContact, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		f, err := collab.GetBusinessLetterPDF(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return pdfResult(c, f.Name, f.Content), nil
	}))
}
