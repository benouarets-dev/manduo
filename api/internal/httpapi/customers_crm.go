package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *server) customerCRMRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/portal/files", s.portal(anyContact, list(func(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[collab.CustomerFile], error) {
		return collab.ListCustomerFiles(ctx, tx, a, a.CustomerID, p)
	})))
	mux.HandleFunc("GET /v1/customers/{id}/crm", s.handle(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := customers.GetCRMDetails(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/customers/{id}/crm", s.handle(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.CRMUpdateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := customers.UpdateCRMProfile(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/customers/{id}/payment-method", s.handle(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Method json.RawMessage `json:"paymentMethodId"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		var method *uuid.UUID
		if err := json.Unmarshal(in.Method, &method); err != nil {
			return result{}, customers.ValidationError{"paymentMethodId": "Zahlungsmethode oder keine Zuordnung angeben."}
		}
		err = customers.SetPaymentMethod(c.ctx, c.tx, c.actor, id, method)
		return result{status: http.StatusNoContent}, err
	}))
	mux.HandleFunc("PUT /v1/customers/{id}/subscription-payment", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			AllowSEPA *bool `json:"allowSepa"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		if in.AllowSEPA == nil {
			return result{}, customers.ValidationError{"allowSepa": "Bitte wähle, ob Überweisung für Abonnements erlaubt ist."}
		}
		err = customers.SetSubscriptionSEPAAllowed(c.ctx, c.tx, c.actor, id, *in.AllowSEPA)
		return result{status: http.StatusNoContent}, err
	}))
	mux.HandleFunc("GET /v1/customers/{id}/notes", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if _, err := customers.Get(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		if p.Offset != 0 {
			return result{}, fail(http.StatusBadRequest, "invalid_page")
		}
		items, err := customers.ListCustomerNotes(c.ctx, c.tx, c.actor, id, p.Limit+1, p.Cursor)
		if err != nil {
			return result{}, err
		}
		var next *uuid.UUID
		if len(items) > p.Limit {
			items = items[:p.Limit]
			next = &items[len(items)-1].ID
		}
		return result{status: http.StatusOK, body: map[string]any{"items": items, "nextCursor": next}}, nil
	}))
	mux.HandleFunc("POST /v1/customers/{id}/notes", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.CustomerNoteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		note, err := customers.CreateCustomerNote(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: note}, err
	}))
	mux.HandleFunc("PUT /v1/customers/{id}/notes/{noteId}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		noteID, err := pathID(c, "noteId")
		if err != nil {
			return result{}, err
		}
		var in customers.CustomerNoteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		note, err := customers.UpdateCustomerNote(c.ctx, c.tx, c.actor, id, noteID, in)
		return result{status: http.StatusOK, body: note}, err
	}))
	mux.HandleFunc("DELETE /v1/customers/{id}/notes/{noteId}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		noteID, err := pathID(c, "noteId")
		if err != nil {
			return result{}, err
		}
		if err := customers.DeleteCustomerNote(c.ctx, c.tx, c.actor, id, noteID); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("POST /v1/customers/{id}/prices", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.CustomerPriceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		price, err := customers.UpsertCustomerPrice(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: price}, err
	}))
	mux.HandleFunc("DELETE /v1/customers/{id}/prices/{priceId}", s.staff(identity.Role.CanWriteSales, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		priceID, err := pathID(c, "priceId")
		if err != nil {
			return result{}, err
		}
		if err := customers.DeleteCustomerPrice(c.ctx, c.tx, c.actor, id, priceID); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("GET /v1/customers/{id}/files", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		if c.req.URL.Query().Get("include") == "records" {
			files, err := collab.ListCustomerRecords(c.ctx, c.tx, c.actor, id, p)
			return result{status: http.StatusOK, body: files}, err
		}
		files, err := collab.ListCustomerFiles(c.ctx, c.tx, c.actor, id, p)
		return result{status: http.StatusOK, body: files}, err
	}))
	mux.HandleFunc("GET /v1/customers/{id}/analytics", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		year := 0
		if raw := strings.TrimSpace(c.req.URL.Query().Get("year")); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 2000 || parsed > 2200 {
				return result{}, fail(http.StatusBadRequest, "invalid_year")
			}
			year = parsed
		}
		report, err := billing.GetCustomerAnalytics(c.ctx, c.tx, c.actor, id, year)
		return result{status: http.StatusOK, body: report}, err
	}))
}
