package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/reporting"
)

// reportingRoutes bedient eigene Dashboards und die Abfrage der festen Kennzahlen.
func (s *server) reportingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/reporting/metrics", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		return result{status: http.StatusOK, body: map[string]any{
			"items":  reporting.Metrics(),
			"ranges": reporting.Ranges,
		}}, nil
	}))
	mux.HandleFunc("GET /v1/reporting/query", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		q := c.req.URL.Query()
		rangeID := strings.TrimSpace(q.Get("range"))
		if rangeID == "" {
			rangeID = "90d"
		}
		res, err := reporting.Query(c.ctx, c.tx, c.actor, strings.TrimSpace(q.Get("metric")), rangeID)
		return result{status: http.StatusOK, body: res}, mapReportingError(err)
	}))
	mux.HandleFunc("GET /v1/reporting/dashboards", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := reporting.ListDashboards(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/reporting/dashboards", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in reporting.DashboardInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		d, err := reporting.CreateDashboard(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: d}, mapReportingError(err)
	}))
	mux.HandleFunc("GET /v1/reporting/dashboards/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		d, err := reporting.GetDashboard(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: d}, mapReportingError(err)
	}))
	mux.HandleFunc("PUT /v1/reporting/dashboards/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in reporting.DashboardInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		d, err := reporting.UpdateDashboard(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: d}, mapReportingError(err)
	}))
	mux.HandleFunc("DELETE /v1/reporting/dashboards/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, mapReportingError(reporting.DeleteDashboard(c.ctx, c.tx, c.actor, id))
	}))
}

func mapReportingError(err error) error {
	switch {
	case errors.Is(err, reporting.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, reporting.ErrStale):
		return fail(http.StatusConflict, "stale")
	case errors.Is(err, reporting.ErrUnknownMetric):
		return fail(http.StatusBadRequest, "unknown_metric")
	case errors.Is(err, reporting.ErrInvalidRange):
		return fail(http.StatusBadRequest, "invalid_range")
	case errors.Is(err, reporting.ErrInvalid):
		return fail(http.StatusBadRequest, "invalid_dashboard")
	default:
		return err
	}
}
