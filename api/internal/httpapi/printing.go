package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/printing"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

// printingRoutes bedient den Managed Service Druckservice: Einstellungen, Porto und Preisberechnung.
func (s *server) printingRoutes(mux *http.ServeMux) {
	// Monatsauswertung je Kunde, als JSON oder mit format=csv als Datei.
	mux.HandleFunc("GET /v1/print/reports", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		month := c.req.URL.Query().Get("month")
		if month == "" {
			month = time.Now().Format("2006-01")
		}
		report, err := printing.Report(c.ctx, c.tx, c.actor, month)
		if err != nil || c.req.URL.Query().Get("format") != "csv" {
			return result{status: http.StatusOK, body: report}, err
		}
		data := printing.ReportCSV(report)
		return result{status: http.StatusOK, body: data, header: map[string]string{
			"Content-Type":           "text/csv; charset=utf-8",
			"Content-Length":         strconv.Itoa(len(data)),
			"Content-Disposition":    mime.FormatMediaType("attachment", map[string]string{"filename": "briefversand-" + month + ".csv"}),
			"X-Content-Type-Options": "nosniff",
		}}, nil
	}))
	mux.HandleFunc("GET /v1/print/settings", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		settings, err := printing.GetSettings(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: settings}, err
	}))
	mux.HandleFunc("PUT /v1/print/settings", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in printing.SettingsInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		settings, err := printing.UpdateSettings(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: settings}, err
	}))
	mux.HandleFunc("PUT /v1/print/postage-rates", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Items []printing.PostageRate `json:"items"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		items, err := printing.ReplacePostageRates(c.ctx, c.tx, c.actor, in.Items)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	quote := func(c call) (result, error) {
		var in printing.QuoteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		q, err := printing.QuotePrint(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: q}, err
	}
	mux.HandleFunc("POST /v1/print/quote", s.staff(identity.Role.CanTrack, quote))
	mux.HandleFunc("POST /v1/portal/print/quote", s.portal(anyContact, quote))

	// Guthaben (Pay-as-you-go): Pakete in der Verwaltung, Kauf auf dem Marktplatz im Portal.
	mux.HandleFunc("GET /v1/print/credit-packs", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		items, err := printing.ListCreditPacks(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/print/credit-packs", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in printing.CreditPackInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		p, err := printing.CreateCreditPack(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: p}, err
	}))
	mux.HandleFunc("PUT /v1/print/credit-packs/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in printing.CreditPackInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		p, err := printing.UpdateCreditPack(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: p}, err
	}))
	mux.HandleFunc("GET /v1/customers/{id}/print-credit", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		account, err := printing.GetCreditAccount(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: account}, err
	}))
	mux.HandleFunc("POST /v1/customers/{id}/print-credit/adjustments", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in printing.CreditAdjustmentInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		account, err := printing.AdjustCredit(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: account}, err
	}))
	mux.HandleFunc("GET /v1/portal/print/credit", s.portal(anyContact, func(c call) (result, error) {
		account, err := printing.GetCreditAccount(c.ctx, c.tx, c.actor, c.actor.CustomerID)
		return result{status: http.StatusOK, body: account}, err
	}))
	mux.HandleFunc("GET /v1/portal/print/credit/offers", s.portal(adminContact, func(c call) (result, error) {
		items, err := printing.ListCreditOffers(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, mapPrintError(err)
	}))
	mux.HandleFunc("POST /v1/portal/print/credit/preview", s.portal(adminContact, func(c call) (result, error) {
		var in struct {
			PackID uuid.UUID `json:"packId"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		offer, err := printing.PreviewCreditPack(c.ctx, c.tx, c.actor, in.PackID)
		return result{status: http.StatusOK, body: offer}, mapPrintError(err)
	}))
	// Druckaufträge: Warteschlange in der Verwaltung, Aufgabe und Storno im Portal.
	jobID := func(c call) (uuid.UUID, error) { return pathID(c, "id") }
	mux.HandleFunc("GET /v1/print/jobs", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := printing.ListJobs(c.ctx, c.tx, c.actor, c.req.URL.Query().Get("status"))
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("GET /v1/print/jobs/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		job, err := printing.GetJob(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: job}, err
	}))
	mux.HandleFunc("GET /v1/print/jobs/{id}/file", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		f, err := printing.JobFile(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return fileResult(f, true), nil
	}))
	mux.HandleFunc("POST /v1/print/jobs/batch-status", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in printing.BatchStatusInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		items, err := printing.SetJobsStatus(c.ctx, c.tx, c.actor, in)
		tenant := c.actor.TenantID
		return result{status: http.StatusOK, body: map[string]any{"items": items}, afterCommit: func() { s.printHub.notify(tenant) }}, mapPrintError(err)
	}))
	mux.HandleFunc("GET /v1/print/batch-file", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		ids, err := queryIDs(c, "id")
		if err != nil {
			return result{}, err
		}
		f, err := printing.BatchPrintFile(c.ctx, c.tx, c.actor, ids)
		if err != nil {
			return result{}, err
		}
		return fileResult(f, true), nil
	}))
	mux.HandleFunc("GET /v1/print/batch-file-link", s.staff(identity.Role.CanTrack, s.printBatchFileLink))
	mux.HandleFunc("GET /v1/print/jobs/{id}/file-link", s.staff(identity.Role.CanTrack, s.printJobFileLink))
	mux.HandleFunc("GET /v1/print/jobs/{id}/print-file-link", s.staff(identity.Role.CanTrack, s.printJobPrintFileLink))
	mux.HandleFunc("GET /v1/print/jobs/{id}/print-file", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		f, err := printing.JobPrintFile(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return fileResult(f, true), nil
	}))
	mux.HandleFunc("GET /v1/portal/print/jobs/{id}/file-link", s.portal(anyContact, s.printJobFileLink))
	mux.HandleFunc("POST /v1/print/jobs/{id}/status", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		var in printing.JobStatusInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		job, err := printing.SetJobStatus(c.ctx, c.tx, c.actor, id, in, "staff")
		tenant := c.actor.TenantID
		return result{status: http.StatusOK, body: job, afterCommit: func() { s.printHub.notify(tenant) }}, mapPrintError(err)
	}))
	cancelJob := func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		job, err := printing.CancelJob(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: job}, mapPrintError(err)
	}
	mux.HandleFunc("POST /v1/print/jobs/{id}/cancel", s.staff(identity.Role.CanTrack, cancelJob))
	mux.HandleFunc("POST /v1/portal/print/jobs/{id}/cancel", s.portal(sales.CanOrder, cancelJob))
	mux.HandleFunc("POST /v1/portal/print/jobs/{id}/decision", s.portal(anyContact, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		var in printing.DecisionInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		job, err := printing.DecideJob(c.ctx, c.tx, c.actor, id, in)
		tenant := c.actor.TenantID
		return result{status: http.StatusOK, body: job, afterCommit: func() { s.printHub.notify(tenant) }}, mapPrintError(err)
	}))
	mux.HandleFunc("GET /v1/portal/print/jobs", s.portal(anyContact, func(c call) (result, error) {
		items, err := printing.ListJobs(c.ctx, c.tx, c.actor, "")
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("GET /v1/portal/print/jobs/{id}", s.portal(anyContact, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		job, err := printing.GetJob(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: job}, err
	}))
	mux.HandleFunc("GET /v1/portal/print/jobs/{id}/file", s.portal(anyContact, func(c call) (result, error) {
		id, err := jobID(c)
		if err != nil {
			return result{}, err
		}
		f, err := printing.JobFile(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		return fileResult(f, true), nil
	}))
	mux.HandleFunc("POST /v1/portal/print/jobs", s.portal(sales.CanOrder, func(c call) (result, error) {
		var in printing.JobInput
		filename, err := upload(c, &in)
		if err != nil {
			return result{}, err
		}
		job, err := printing.CreateJob(c.ctx, c.tx, c.actor, in, filename, c.body)
		tenant := c.actor.TenantID
		return result{status: http.StatusCreated, body: job, afterCommit: func() { s.printHub.notify(tenant) }}, mapPrintError(err)
	}))

	mux.HandleFunc("POST /v1/portal/print/credit/purchase", s.portal(adminContact, func(c call) (result, error) {
		var in printing.CreditOffer
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		order, err := printing.PurchaseCreditPack(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: order}, mapPrintError(err)
	}))
}

func mapPrintError(err error) error {
	switch {
	case errors.Is(err, printing.ErrJobLocked):
		return fail(http.StatusConflict, "print_job_locked")
	case errors.Is(err, printing.ErrJobTransition):
		return fail(http.StatusConflict, "status_conflict")
	case errors.Is(err, printing.ErrJobPriceChanged):
		return fail(http.StatusConflict, "print_checkout_changed")
	case errors.Is(err, printing.ErrCreditCheckoutChanged):
		return fail(http.StatusConflict, "print_checkout_changed")
	case errors.Is(err, printing.ErrInsufficientCredit):
		return fail(http.StatusConflict, "insufficient_credit")
	}
	return err
}
