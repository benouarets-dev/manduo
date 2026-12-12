package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

func (s *server) salesRoutes(mux *http.ServeMux) {
	staff := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanWriteSales, fn))
	}
	staff("GET /v1/requests", list(sales.ListRequests))
	staff("POST /v1/requests/{id}/close", act(sales.CloseRequest))
	staff("GET /v1/quotes", list(sales.ListQuotes))
	staff("POST /v1/quotes", createQuote)
	staff("GET /v1/quotes/{id}", getOffer)
	staff("GET /v1/quotes/{id}/pdf", offerPDF)
	staff("PUT /v1/quotes/{id}", updateQuote)
	staff("DELETE /v1/quotes/{id}", deleteQuoteDraft)
	staff("POST /v1/quotes/{id}/copy", copyQuote)
	staff("POST /v1/quotes/{id}/send", act(sales.SendQuote))
	staff("POST /v1/quotes/{id}/revise", act(sales.ReviseQuote))
	staff("POST /v1/quotes/{id}/withdraw", act(sales.WithdrawQuote))
	staff("POST /v1/quotes/{id}/record-acceptance", choose(sales.RecordAcceptance))
	staff("GET /v1/orders", list(sales.ListOrders))
	staff("POST /v1/orders/{id}/project", act(sales.CreateOrderProject))
	staff("POST /v1/orders/{id}/complete", act(sales.CompleteOrder))
	staff("POST /v1/orders/{id}/cancel", act(sales.CancelOrder))
	staff("GET /v1/orders/{id}/withdrawal/receipt", withdrawalReceiptPDF)

	portal := func(pattern string, allowed func(identity.ContactRole) bool, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.portal(allowed, fn))
	}
	portal("GET /v1/portal/records", anyContact, list(listPortalRecords))
	portal("GET /v1/portal/requests", anyContact, list(sales.ListRequests))
	portal("GET /v1/portal/requests/{id}", anyContact, act(sales.GetRequest))
	portal("POST /v1/portal/requests", sales.CanOrder, createRequest)
	portal("GET /v1/portal/quotes", anyContact, list(sales.ListQuotes))
	portal("GET /v1/portal/quotes/{id}", anyContact, getOffer)
	portal("GET /v1/portal/quotes/{id}/pdf", anyContact, offerPDF)
	portal("POST /v1/portal/quotes/{id}/accept", sales.CanOrder, choose(sales.Accept))
	portal("POST /v1/portal/quotes/{id}/decline", sales.CanOrder, choose(sales.Decline))
	portal("POST /v1/portal/quotes/{id}/approval", sales.CanOrder, choose(sales.RequestApproval))
	portal("POST /v1/portal/quotes/{id}/decision", anyContact, choose(sales.Decide))
	portal("GET /v1/portal/orders", anyContact, list(sales.ListOrders))
	portal("POST /v1/portal/orders/{id}/withdrawal", sales.CanOrder, prepareWithdrawal)
	portal("POST /v1/portal/orders/{id}/withdrawal/confirm", sales.CanOrder, choose(sales.ConfirmWithdrawal))
	portal("GET /v1/portal/orders/{id}/withdrawal/receipt", anyContact, withdrawalReceiptPDF)
	portal("GET /v1/portal/approval-rule", anyContact, getRule)
	portal("PUT /v1/portal/approval-rule", adminContact, setRule)
	portal("GET /v1/portal/approval-delegations", anyContact, listDelegations)
	portal("POST /v1/portal/approval-delegations", anyContact, createDelegation)
	portal("DELETE /v1/portal/approval-delegations/{id}", anyContact, act(sales.RevokeDelegation))
	staff("GET /v1/external-quotes/{id}", act(sales.GetExternal))
	portal("GET /v1/portal/external-quotes/{id}", anyContact, act(sales.GetExternal))
	portal("POST /v1/portal/external-quotes/{id}/accept", sales.CanOrder, choose(sales.AcceptExternal))
	portal("POST /v1/portal/external-quotes/{id}/decline", sales.CanOrder, choose(sales.DeclineExternal))
	portal("POST /v1/portal/external-quotes/{id}/approval", sales.CanOrder, choose(sales.RequestExternalApproval))
	portal("POST /v1/portal/external-quotes/{id}/decision", anyContact, choose(sales.DecideExternal))
	staff("GET /v1/customers/{id}/approval-rule", getRule)
	staff("GET /v1/customers/{id}/approval-delegations", listDelegations)
}

func list[T any](fn func(context.Context, pgx.Tx, database.Actor, database.Paging) (database.List[T], error)) func(call) (result, error) {
	return func(c call) (result, error) {
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		page, err := fn(c.ctx, c.tx, c.actor, p)
		return result{status: http.StatusOK, body: page}, err
	}
}

func act[T any](fn func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (T, error)) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		body, err := fn(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: body}, err
	}
}

// choose bedient Vorgänge zu einer bestimmten Revision und Auswahl.
func choose[T, Out any](fn func(context.Context, pgx.Tx, database.Actor, uuid.UUID, T) (Out, error)) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in T
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		offer, err := fn(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: offer}, err
	}
}

func createRequest(c call) (result, error) {
	var in sales.RequestInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	r, err := sales.CreateRequest(c.ctx, c.tx, c.actor, in)
	return result{status: http.StatusCreated, body: r}, err
}

func createQuote(c call) (result, error) {
	var in sales.QuoteInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	q, err := sales.CreateQuote(c.ctx, c.tx, c.actor, in)
	return result{status: http.StatusCreated, etag: etag(q.Version), body: q}, err
}

func updateQuote(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	var in sales.QuoteInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	q, err := sales.UpdateQuote(c.ctx, c.tx, c.actor, id, version, in)
	return result{status: http.StatusOK, etag: etag(q.Version), body: q}, err
}

func copyQuote(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	q, err := sales.CopyQuote(c.ctx, c.tx, c.actor, id)
	return result{status: http.StatusCreated, etag: etag(q.Version), body: q}, err
}

func deleteQuoteDraft(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	return result{status: http.StatusNoContent}, sales.DeleteQuoteDraft(c.ctx, c.tx, c.actor, id, version)
}

// getOffer liest die Auswahl aus ?selection=0,2; ein leerer Wert wählt nichts aus.
func getOffer(c call) (result, error) {
	o, err := offerFromRequest(c)
	return result{status: http.StatusOK, etag: etag(o.Version), body: o}, err
}

func offerFromRequest(c call) (sales.Offer, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return sales.Offer{}, err
	}
	var selection []int
	query := c.req.URL.Query()
	if query.Has("selection") {
		selection = []int{}
	}
	if raw := query.Get("selection"); raw != "" {
		for part := range strings.SplitSeq(raw, ",") {
			n, err := strconv.Atoi(part)
			if err != nil {
				return sales.Offer{}, customers.ValidationError{"selection": "Ungültige Auswahl."}
			}
			selection = append(selection, n)
		}
	}
	return sales.GetOffer(c.ctx, c.tx, c.actor, id, selection)
}

func offerPDF(c call) (result, error) {
	o, err := offerFromRequest(c)
	if err != nil {
		return result{}, err
	}
	if revision := c.req.URL.Query().Get("revision"); revision != "" {
		wanted, err := strconv.Atoi(revision)
		if err != nil || wanted < 1 {
			return result{}, fail(http.StatusBadRequest, "invalid_revision")
		}
		if wanted != o.Revision {
			return result{}, sales.ErrRevision
		}
	}
	pdf, err := renderOffer(c, o)
	if err != nil {
		return result{}, err
	}
	number := "Entwurf"
	if o.Number != nil {
		number = *o.Number
	}
	filename := fmt.Sprintf("Angebot-%s-Fassung-%d.pdf", number, o.Revision)
	if c.req.URL.Query().Get("inline") == "1" {
		return pdfResult(c, filename, pdf), nil
	}
	return fileResult(collab.File{Name: filename, Mime: "application/pdf", Content: pdf}, true), nil
}

func getRule(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	if _, err := customers.Get(c.ctx, c.tx, c.actor, id); err != nil {
		return result{}, err
	}
	r, err := sales.GetRule(c.ctx, c.tx, c.actor, id)
	return result{status: http.StatusOK, etag: etag(r.Version), body: r}, err
}

func setRule(c call) (result, error) {
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	var in sales.Rule
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	r, err := sales.SetRule(c.ctx, c.tx, c.actor, version, in)
	return result{status: http.StatusOK, etag: etag(r.Version), body: r}, err
}

func prepareWithdrawal(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in sales.WithdrawalPrepareInput
	if len(c.body) > 0 {
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
	}
	w, err := sales.PrepareWithdrawal(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusCreated, body: w}, err
}

func withdrawalReceiptPDF(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	name, pdf, err := sales.WithdrawalReceiptPDF(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return fileResult(collab.File{Name: name, Mime: "application/pdf", Content: pdf}, true), nil
}

func listDelegations(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	if _, err := customers.Get(c.ctx, c.tx, c.actor, id); err != nil {
		return result{}, err
	}
	items, err := sales.ListDelegations(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, nil
}

func createDelegation(c call) (result, error) {
	var in sales.DelegationInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	d, err := sales.CreateDelegation(c.ctx, c.tx, c.actor, in)
	return result{status: http.StatusCreated, body: d}, err
}
