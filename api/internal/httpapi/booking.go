package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/booking"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) bookingRoutes(mux *http.ServeMux) {
	// Mandanten-Verwaltung: Terminarten, Verfügbarkeit, Sperrtage & Buchungen.
	mux.HandleFunc("GET /v1/booking/event-types", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := booking.ListEventTypes(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapBookingError(err)
	}))
	mux.HandleFunc("POST /v1/booking/event-types", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in booking.EventTypeInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		ev, err := booking.CreateEventType(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: ev}, mapBookingError(err)
	}))
	mux.HandleFunc("PUT /v1/booking/event-types/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in booking.EventTypeInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		var expected time.Time
		if match := c.req.Header.Get("If-Match"); match != "" {
			version, err := strconv.Unquote(match)
			if err != nil {
				return result{}, customers.ErrStale
			}
			expected, err = time.Parse(time.RFC3339Nano, version)
			if err != nil || expected.IsZero() {
				return result{}, customers.ErrStale
			}
		}
		ev, err := booking.UpdateEventType(c.ctx, c.tx, c.actor, id, in, expected)
		return result{status: http.StatusOK, body: ev}, mapBookingError(err)
	}))
	mux.HandleFunc("DELETE /v1/booking/event-types/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := booking.DeleteEventType(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapBookingError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))

	mux.HandleFunc("PUT /v1/booking/event-types/{id}/favorite", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Favorite *bool `json:"favorite"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		if in.Favorite == nil {
			return result{}, customers.ValidationError{"favorite": "Bitte gib an, ob die Terminart als Favorit markiert sein soll."}
		}
		if err := booking.SetEventTypeFavorite(c.ctx, c.tx, c.actor, id, *in.Favorite); err != nil {
			return result{}, mapBookingError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"favorite": *in.Favorite}}, nil
	}))

	mux.HandleFunc("GET /v1/booking/availability", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := booking.ListAvailabilities(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapBookingError(err)
	}))
	mux.HandleFunc("PUT /v1/booking/availability", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in struct {
			Items []booking.AvailabilityWindow `json:"items"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		items, err := booking.ReplaceAvailabilities(c.ctx, c.tx, c.actor, in.Items)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapBookingError(err)
	}))

	mux.HandleFunc("GET /v1/booking/overrides", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := booking.ListOverrides(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapBookingError(err)
	}))
	mux.HandleFunc("POST /v1/booking/overrides", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		var in booking.DateOverrideInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := booking.UpsertOverride(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapBookingError(err)
	}))
	mux.HandleFunc("DELETE /v1/booking/overrides/{id}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := booking.DeleteOverride(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapBookingError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))

	mux.HandleFunc("GET /v1/bookings", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		search, err := parseListSearch(c.req.URL.Query().Get("search"))
		if err != nil {
			return result{}, err
		}
		var within booking.BookingRange
		for name, target := range map[string]**time.Time{"from": &within.From, "to": &within.To} {
			raw := strings.TrimSpace(c.req.URL.Query().Get(name))
			if raw == "" {
				continue
			}
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				return result{}, customers.ValidationError{name: "Zeitpunkt im Format RFC 3339 angeben."}
			}
			*target = &t
		}
		if within.From != nil && within.To != nil && (!within.To.After(*within.From) || within.To.Sub(*within.From) > 62*24*time.Hour) {
			return result{}, customers.ValidationError{"to": "Zeitraum von höchstens 62 Tagen angeben."}
		}
		items, err := booking.ListBookings(c.ctx, c.tx, c.actor, c.req.URL.Query().Get("status"), search, within)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapBookingError(err)
	}))
	mux.HandleFunc("POST /v1/bookings/{id}/confirm", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := booking.UpdateBookingStatus(c.ctx, c.tx, c.actor, id, "confirmed", "")
		tenant := c.actor.TenantID
		return result{status: http.StatusOK, body: out, afterCommit: func() {
			s.syncOutlook(context.Background(), tenant, id)
		}}, mapBookingError(err)
	}))
	mux.HandleFunc("POST /v1/bookings/{id}/cancel", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Reason string `json:"reason"`
		}
		if len(c.body) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		out, err := booking.UpdateBookingStatus(c.ctx, c.tx, c.actor, id, "cancelled", in.Reason)
		tenant := c.actor.TenantID
		return result{status: http.StatusOK, body: out, afterCommit: func() {
			s.syncOutlook(context.Background(), tenant, id)
		}}, mapBookingError(err)
	}))
	mux.HandleFunc("GET /v1/bookings/{id}/ics", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		b, err := booking.GetBooking(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, mapBookingError(err)
		}
		ics := booking.RenderICS(b.ID.String(), b.Number, b.EventTitle, b.Notes, b.Location, b.StartsAt, b.EndsAt)
		return icsResponse(b.Number+".ics", ics), nil
	}))

	mux.HandleFunc("GET /v1/booking/feed", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := booking.GetFeedStatus(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, mapBookingError(err)
	}))
	mux.HandleFunc("POST /v1/booking/feed/rotate", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		out, err := booking.RotateFeedToken(c.ctx, c.tx, c.actor)
		return result{status: http.StatusCreated, body: out}, mapBookingError(err)
	}))

	// Öffentliche Cal.eu-Buchungs-API (CORS-freundlich für Website-Einbettung & SDK).
	mux.HandleFunc("GET /v1/public/booking/feed/{token}", s.public(s.publicBookingFeedICS))
	mux.HandleFunc("GET /v1/public/booking/logo/{slug}", s.public(s.publicBookingLogo))
	mux.HandleFunc("GET /v1/public/booking/{slug}", s.public(s.publicBookingProfile))
	mux.HandleFunc("GET /v1/public/booking/{slug}/{eventSlug}/slots", s.public(s.publicBookingSlots))
	mux.HandleFunc("POST /v1/public/booking/{slug}/{eventSlug}/book", s.public(s.publicBookingCreate))
	mux.HandleFunc("GET /v1/public/booking/manage/{token}", s.public(s.publicBookingGetManaged))
	mux.HandleFunc("POST /v1/public/booking/manage/{token}/reschedule", s.public(s.publicBookingRescheduleManaged))
	mux.HandleFunc("POST /v1/public/booking/manage/{token}/cancel", s.public(s.publicBookingCancelManaged))
	mux.HandleFunc("GET /v1/public/booking/manage/{token}/ics", s.public(s.publicBookingManagedICS))
}

func (s *server) publicBookingProfile(_ http.ResponseWriter, r *http.Request) (result, error) {
	_, prof, err := booking.GetPublicProfile(r.Context(), s.pool, r.PathValue("slug"))
	if err != nil {
		return result{}, mapBookingError(err)
	}
	return result{
		status: http.StatusOK,
		body:   prof,
		header: map[string]string{
			"Cache-Control": "public, max-age=60, stale-while-revalidate=300",
		},
	}, nil
}

func (s *server) publicBookingLogo(_ http.ResponseWriter, r *http.Request) (result, error) {
	data, mimeType, err := booking.GetPublicLogo(r.Context(), s.pool, r.PathValue("slug"))
	if err != nil {
		return result{}, mapBookingError(err)
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":           mimeType,
			"Content-Length":         strconv.Itoa(len(data)),
			"Cache-Control":          "public, max-age=300, stale-while-revalidate=600",
			"X-Content-Type-Options": "nosniff",
			// Logos dürfen SVG sein: als eigenes Dokument geöffnet nie Skripte ausführen.
			"Content-Security-Policy": "sandbox; default-src 'none'; style-src 'unsafe-inline'",
		},
	}, nil
}

func (s *server) publicBookingSlots(_ http.ResponseWriter, r *http.Request) (result, error) {
	q := r.URL.Query()
	ev, slots, err := booking.ComputePublicSlots(
		r.Context(), s.pool, s.calendars(),
		r.PathValue("slug"), r.PathValue("eventSlug"),
		q.Get("from"), q.Get("to"), q.Get("tz"),
	)
	if err != nil {
		return result{}, mapBookingError(err)
	}
	return result{
		status: http.StatusOK,
		body: map[string]any{
			"eventType": ev,
			"slots":     slots,
		},
	}, nil
}

func (s *server) publicBookingCreate(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in booking.PublicBookInput
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	out, err := booking.BookPublic(r.Context(), s.pool, s.calendars(), r.PathValue("slug"), r.PathValue("eventSlug"), in)
	if err != nil {
		return result{}, mapBookingError(err)
	}
	// Synchron, damit die Bestätigung bereits den Teams-Link zeigt.
	if res := s.syncOutlook(r.Context(), out.TenantID, out.ID); res.Location != "" {
		out.Location = res.Location
	}
	return result{status: http.StatusCreated, body: out}, nil
}

func (s *server) publicBookingGetManaged(_ http.ResponseWriter, r *http.Request) (result, error) {
	out, err := booking.GetPublicBookingByToken(r.Context(), s.pool, r.PathValue("token"))
	if err != nil {
		return result{}, mapBookingError(err)
	}
	return result{status: http.StatusOK, body: out}, nil
}

func (s *server) publicBookingCancelManaged(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_json")
		}
	}
	out, err := booking.CancelPublicBookingByToken(r.Context(), s.pool, r.PathValue("token"), in.Reason)
	if err != nil {
		return result{}, mapBookingError(err)
	}
	s.syncOutlook(r.Context(), out.TenantID, out.ID)
	return result{status: http.StatusOK, body: out}, nil
}

func (s *server) publicBookingRescheduleManaged(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := s.readBody(w, r)
	if err != nil {
		return result{}, err
	}
	var in struct {
		StartsAt string `json:"startsAt"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_json")
	}
	out, err := booking.ReschedulePublicBookingByToken(r.Context(), s.pool, s.calendars(), r.PathValue("token"), in.StartsAt)
	if err != nil {
		return result{}, mapBookingError(err)
	}
	s.syncOutlook(r.Context(), out.TenantID, out.ID)
	return result{status: http.StatusOK, body: out}, nil
}

func (s *server) publicBookingFeedICS(_ http.ResponseWriter, r *http.Request) (result, error) {
	ics, err := booking.RenderPublicFeedICS(r.Context(), s.pool, r.PathValue("token"))
	if err != nil {
		return result{}, mapBookingError(err)
	}
	return result{
		status: http.StatusOK,
		body:   ics,
		header: map[string]string{
			"Content-Type":           "text/calendar; charset=utf-8",
			"Content-Length":         strconv.Itoa(len(ics)),
			"Cache-Control":          "private, max-age=60",
			"X-Content-Type-Options": "nosniff",
		},
	}, nil
}

func (s *server) publicBookingManagedICS(_ http.ResponseWriter, r *http.Request) (result, error) {
	b, err := booking.GetPublicBookingByToken(r.Context(), s.pool, r.PathValue("token"))
	if err != nil {
		return result{}, mapBookingError(err)
	}
	ics := booking.RenderICS(b.ID.String(), b.Number, b.EventTitle+" · "+b.TenantName, b.Notes, b.Location, b.StartsAt, b.EndsAt)
	return icsResponse(b.Number+".ics", ics), nil
}

func icsResponse(filename string, data []byte) result {
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":           "text/calendar; charset=utf-8",
			"Content-Length":         strconv.Itoa(len(data)),
			"Content-Disposition":    mime.FormatMediaType("attachment", map[string]string{"filename": filename}),
			"X-Content-Type-Options": "nosniff",
		},
	}
}

func mapBookingError(err error) error {
	switch {
	case errors.Is(err, booking.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, booking.ErrDuplicate):
		return fail(http.StatusConflict, "already_exists")
	case errors.Is(err, booking.ErrSlotUnavailable):
		return fail(http.StatusConflict, "slot_unavailable")
	case errors.Is(err, booking.ErrInUse):
		return fail(http.StatusConflict, "event_type_in_use")
	case errors.Is(err, booking.ErrCalendarUnavailable):
		return fail(http.StatusServiceUnavailable, "calendar_unavailable")
	default:
		return err
	}
}
