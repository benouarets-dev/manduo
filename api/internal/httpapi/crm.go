package httpapi

import (
	"errors"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/crm"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/google/uuid"
)

func (s *server) crmRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/crm", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := crm.ListCatalog(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/crm/packages", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var manifest crm.Manifest
		if err := decode(c, &manifest); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, crm.Import(c.ctx, c.tx, c.actor, manifest)
	}))
	mux.HandleFunc("POST /v1/crm/plugins/{key}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		return result{status: http.StatusNoContent}, crm.InstallPlugin(c.ctx, c.tx, c.actor, c.req.PathValue("key"))
	}))
	mux.HandleFunc("GET /v1/crm/tables/{key}/records", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		out, err := crm.ListRecords(c.ctx, c.tx, c.actor, c.req.PathValue("key"), p)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("GET /v1/crm/tables/{key}/choices", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		out, err := crm.Choices(c.ctx, c.tx, c.actor, c.req.PathValue("key"), p)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/crm/tables/{key}/records", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		return saveCRMRecord(c, uuid.Nil, http.StatusCreated)
	}))
	mux.HandleFunc("PUT /v1/crm/tables/{key}/records/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil || id == uuid.Nil {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		return saveCRMRecord(c, id, http.StatusOK)
	}))
	mux.HandleFunc("DELETE /v1/crm/tables/{key}/records/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		err = crm.DeleteRecord(c.ctx, c.tx, c.actor, c.req.PathValue("key"), id)
		if errors.Is(err, crm.ErrReferenced) {
			return result{}, fail(http.StatusConflict, "crm_record_referenced")
		}
		return result{status: http.StatusNoContent}, err
	}))
	mux.HandleFunc("GET /v1/customers/{id}/crm-records", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := crm.RelatedToCustomer(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	}))
}

func saveCRMRecord(c call, id uuid.UUID, status int) (result, error) {
	var input crm.RecordInput
	if err := decode(c, &input); err != nil {
		return result{}, err
	}
	out, err := crm.SaveRecord(c.ctx, c.tx, c.actor, c.req.PathValue("key"), id, input)
	if errors.Is(err, crm.ErrConflict) {
		return result{}, fail(http.StatusConflict, "crm_record_conflict")
	}
	return result{status: status, body: out}, err
}
