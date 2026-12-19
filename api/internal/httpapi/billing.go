package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/projects"
	"github.com/benouarets-dev/manduo/api/internal/syncer"
)

func (s *server) billingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/billing-profile", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		profile, err := billing.GetProfile(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: profile}, err
	}))
	mux.HandleFunc("PUT /v1/billing-profile", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in billing.Profile
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		profile, err := billing.SetProfile(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: profile}, err
	}))
	mux.HandleFunc("PUT /v1/billing-profile/profit-tax", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Bps *int `json:"estimatedProfitTaxBps"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, billing.SetEstimatedProfitTax(c.ctx, c.tx, c.actor, in.Bps)
	}))
	mux.HandleFunc("GET /v1/tax-settings", s.staff(nobody, func(c call) (result, error) {
		r := c.actor.Role
		if !r.CanManage() && !r.CanBill() && !r.CanWriteSales() && !r.CanSeeInvoices() && !c.actor.BillingRead {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		settings, err := billing.GetTaxSettings(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: settings}, err
	}))
	mux.HandleFunc("GET /v1/dashboard/finance", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		year := 0
		if raw := strings.TrimSpace(c.req.URL.Query().Get("year")); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 2000 || parsed > 2200 {
				return result{}, fail(http.StatusBadRequest, "invalid_year")
			}
			year = parsed
		}
		period := strings.TrimSpace(c.req.URL.Query().Get("period"))
		widgetRange := strings.TrimSpace(c.req.URL.Query().Get("widgetRange"))
		dash, err := billing.GetFinanceDashboard(c.ctx, c.tx, c.actor, year, period, widgetRange)
		return result{status: http.StatusOK, body: dash}, err
	})))
	mux.HandleFunc("GET /v1/expenses", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		year := 0
		if raw := strings.TrimSpace(c.req.URL.Query().Get("year")); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 2000 || parsed > 2200 {
				return result{}, fail(http.StatusBadRequest, "invalid_year")
			}
			year = parsed
		}
		limit := 50
		if raw := strings.TrimSpace(c.req.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		status := strings.TrimSpace(c.req.URL.Query().Get("status"))
		if status != "" && status != "draft" && status != "open" && status != "paid" {
			return result{}, fail(http.StatusBadRequest, "invalid_status")
		}
		items, err := billing.ListExpensesFiltered(c.ctx, c.tx, c.actor, year, status, limit)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("GET /v1/expenses/{id}", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		exp, err := billing.GetExpense(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: exp}, err
	})))
	mux.HandleFunc("POST /v1/expenses", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.ExpenseInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		exp, err := billing.CreateExpense(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: exp}, err
	}))
	// Ohne Transaktion: Mistral Document AI kann einige Sekunden brauchen.
	mux.HandleFunc("POST /v1/expenses/scan", s.staffExternal(identity.Role.CanBill, func(ctx context.Context, _ database.Actor, body []byte, r *http.Request) (result, error) {
		filename, mimeType, data, err := readUploadedFile(call{ctx: ctx, req: r, body: body})
		if err != nil {
			return result{}, err
		}
		res := billing.ScanReceiptWithAI(ctx, filename, mimeType, data)
		return result{status: http.StatusOK, body: res}, nil
	}))
	mux.HandleFunc("PUT /v1/expenses/{id}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.ExpenseInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		exp, err := billing.UpdateExpense(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: exp}, err
	}))
	mux.HandleFunc("PUT /v1/expenses/{id}/receipt", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		filename, mimeType, data, err := readUploadedFile(c)
		if err != nil {
			return result{}, err
		}
		exp, err := billing.UploadExpenseReceipt(c.ctx, c.tx, c.actor, id, filename, mimeType, data)
		return result{status: http.StatusOK, body: exp}, err
	}))
	mux.HandleFunc("GET /v1/expenses/{id}/receipt", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		filename, mimeType, data, err := billing.GetExpenseReceipt(c.ctx, c.tx, c.actor, id)
		if err != nil {
			return result{}, err
		}
		dispType := "inline"
		if c.req.URL.Query().Get("download") == "1" {
			dispType = "attachment"
		}
		return result{
			status: http.StatusOK,
			body:   data,
			header: map[string]string{
				"Content-Type":            mimeType,
				"Content-Length":          strconv.Itoa(len(data)),
				"Content-Disposition":     mime.FormatMediaType(dispType, map[string]string{"filename": filename}),
				"X-Content-Type-Options":  "nosniff",
				"Content-Security-Policy": "default-src 'none'; img-src 'self' data:; frame-ancestors 'self'; object-src 'self'",
			},
		}, nil
	})))
	mux.HandleFunc("DELETE /v1/expenses/{id}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeleteExpense(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))

	// Eingegangene Mahnungen zu Ausgaben: passende Ausgabe finden, zuordnen, Datei, entfernen.
	mux.HandleFunc("GET /v1/expenses/dunning-candidates", s.staff(identity.Role.CanBill, readable(func(c call) (result, error) {
		q := c.req.URL.Query()
		amount, _ := strconv.ParseInt(q.Get("amountCents"), 10, 64)
		fee, _ := strconv.ParseInt(q.Get("feeCents"), 10, 64)
		items, err := billing.FindDunningCandidates(c.ctx, c.tx, c.actor, q.Get("reference"), q.Get("vendor"), amount, fee)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("GET /v1/expenses/{id}/dunnings", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := billing.ListDunnings(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/expenses/{id}/dunnings", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.DunningInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		d, err := billing.RecordDunning(c.ctx, c.tx, c.actor, id, in, "", "", nil)
		return result{status: http.StatusCreated, body: d}, err
	}))
	mux.HandleFunc("PUT /v1/expenses/{id}/dunnings/{dunning}/file", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		dunning, err := pathID(c, "dunning")
		if err != nil {
			return result{}, err
		}
		filename, mimeType, data, err := readUploadedFile(c)
		if err != nil {
			return result{}, err
		}
		d, err := billing.SetDunningFile(c.ctx, c.tx, c.actor, id, dunning, filename, mimeType, data)
		return result{status: http.StatusOK, body: d}, err
	}))
	mux.HandleFunc("GET /v1/expenses/{id}/dunnings/{dunning}/file", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		dunning, err := pathID(c, "dunning")
		if err != nil {
			return result{}, err
		}
		filename, mimeType, data, err := billing.GetDunningFile(c.ctx, c.tx, c.actor, id, dunning)
		if err != nil {
			return result{}, err
		}
		dispType := "inline"
		if c.req.URL.Query().Get("download") == "1" {
			dispType = "attachment"
		}
		return result{
			status: http.StatusOK,
			body:   data,
			header: map[string]string{
				"Content-Type":            mimeType,
				"Content-Length":          strconv.Itoa(len(data)),
				"Content-Disposition":     mime.FormatMediaType(dispType, map[string]string{"filename": filename}),
				"X-Content-Type-Options":  "nosniff",
				"Content-Security-Policy": "default-src 'none'; img-src 'self' data:; frame-ancestors 'self'; object-src 'self'",
			},
		}, nil
	})))
	mux.HandleFunc("DELETE /v1/expenses/{id}/dunnings/{dunning}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		dunning, err := pathID(c, "dunning")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeleteDunning(c.ctx, c.tx, c.actor, id, dunning); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))

	// Buchhaltungs-Stammdaten: Zahlungskonten, Zahlungsmethoden, Kostenstellen, Debitoren/Kreditoren, Bank-Transaktionen.
	mux.HandleFunc("GET /v1/payment-accounts", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		items, err := billing.ListPaymentAccounts(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/payment-accounts", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in billing.PaymentAccountInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.CreatePaymentAccount(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("PUT /v1/payment-accounts/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.PaymentAccountInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.UpdatePaymentAccount(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("POST /v1/payment-accounts/{id}/default", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		item, err := billing.SetDefaultPaymentAccount(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/payment-accounts/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeletePaymentAccount(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))

	mux.HandleFunc("GET /v1/payment-methods", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		items, err := billing.ListPaymentMethods(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/payment-methods", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in billing.PaymentMethodInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.CreatePaymentMethod(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("POST /v1/payment-methods/{id}/default", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		item, err := billing.SetDefaultPaymentMethod(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/payment-methods/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeletePaymentMethod(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))

	mux.HandleFunc("GET /v1/cost-centers", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		items, err := billing.ListCostCenters(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/cost-centers", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in billing.CostCenterInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.CreateCostCenter(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("PUT /v1/cost-centers/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.CostCenterInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.UpdateCostCenter(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/cost-centers/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeleteCostCenter(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))

	mux.HandleFunc("GET /v1/accounting/parties", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		q := c.req.URL.Query()
		items, err := billing.ListAccountingParties(c.ctx, c.tx, c.actor, q.Get("search"), q.Get("debtor"), q.Get("creditor"))
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("PUT /v1/accounting/parties/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.AccountingPartyInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.UpdateAccountingParty(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))

	mux.HandleFunc("GET /v1/bank-transactions", s.staff(identity.Role.CanTrack, readable(func(c call) (result, error) {
		q := c.req.URL.Query()
		var accountID *uuid.UUID
		if raw := strings.TrimSpace(q.Get("accountId")); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			accountID = &parsed
		}
		unmatched := q.Get("unmatched") == "1" || q.Get("unmatched") == "true"
		limit := 100
		if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		items, err := billing.ListBankTransactions(c.ctx, c.tx, c.actor, accountID, unmatched, limit)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/bank-transactions", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.BankTransactionInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.CreateBankTransaction(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("POST /v1/bank-transactions/transfer", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.TransferInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		items, err := billing.CreateTransfer(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: map[string]any{"items": items}}, err
	}))
	// Kontoauszug als CAMT-Datei; der Rohinhalt kommt als Upload (X-Manduo-Filename).
	mux.HandleFunc("POST /v1/bank-transactions/import", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.BankImportInput
		if raw := c.req.URL.Query().Get("data"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &in); err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_json")
			}
		} else if id, err := uuid.Parse(c.req.URL.Query().Get("accountId")); err == nil {
			in.PaymentAccountID = id
		}
		in.Content = string(c.body)
		res, err := billing.ImportBankStatement(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: res}, err
	}))
	mux.HandleFunc("POST /v1/bank-transactions/auto-match", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		n, err := billing.AutoMatchBankTransactions(c.ctx, c.tx, c.actor, nil)
		return result{status: http.StatusOK, body: map[string]any{"matched": n}}, err
	}))
	mux.HandleFunc("PUT /v1/bank-transactions/{id}/kind", s.staff(identity.Role.CanBill, choose(billing.SetBankTransactionKind)))
	mux.HandleFunc("POST /v1/bank-transactions/{id}/match", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.BankTransactionMatchInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.MatchBankTransaction(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("DELETE /v1/bank-transactions/{id}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := billing.DeleteBankTransaction(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, nil
	}))
	mux.HandleFunc("GET /v1/invoices", s.staff(nobody, readable(list(billing.ListInvoices))))
	mux.HandleFunc("GET /v1/billing/work-projects", s.staff(nobody, readable(list(projects.ListBillingWork))))
	mux.HandleFunc("GET /v1/invoices/{id}", s.staff(nobody, readable(act(billing.GetInvoice))))
	mux.HandleFunc("GET /v1/signed-agreements", s.staff(nobody, readable(func(c call) (result, error) {
		var customerID *uuid.UUID
		if raw := strings.TrimSpace(c.req.URL.Query().Get("customerId")); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				return result{}, fail(http.StatusBadRequest, "invalid_id")
			}
			customerID = &parsed
		}
		items, err := billing.ListSignedAgreements(c.ctx, c.tx, c.actor, customerID)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("GET /v1/invoice-installment-drafts", s.staff(nobody, readable(list(projects.ListOpenInstallments))))
	mux.HandleFunc("GET /v1/invoice-installment-drafts/{id}", s.staff(nobody, readable(act(projects.GetInstallment))))
	mux.HandleFunc("POST /v1/invoice-installment-drafts/{id}/issue", s.staff(identity.Role.CanBill, createIn(projects.IssueInstallment)))
	mux.HandleFunc("POST /v1/invoice-installment-drafts/{id}/match", s.staff(identity.Role.CanBill, choose(projects.MatchInstallment)))
	mux.HandleFunc("POST /v1/invoices", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.NativeInvoiceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		inv, err := billing.CreateNativeInvoice(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: inv}, err
	}))
	mux.HandleFunc("PUT /v1/invoices/{id}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.NativeInvoiceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		inv, err := billing.UpdateNativeInvoice(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: inv}, err
	}))
	mux.HandleFunc("POST /v1/invoices/{id}/send", s.staff(identity.Role.CanBill, act(billing.SendNativeInvoice)))
	mux.HandleFunc("POST /v1/invoices/final", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.FinalInvoiceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		inv, err := billing.CreateFinalInvoice(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: inv}, err
	}))
	mux.HandleFunc("POST /v1/credit-notes", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.CreditNoteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		inv, err := billing.CreateCreditNote(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: inv}, err
	}))
	mux.HandleFunc("POST /v1/invoices/{id}/cancel", s.staff(identity.Role.CanBill, act(billing.CancelInvoice)))
	mux.HandleFunc("POST /v1/invoices/{id}/payment", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in billing.PaymentInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		inv, err := billing.RecordPayment(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: inv}, err
	}))
	// Zahlungsbuch einer Rechnung (Grundlage der EÜR) und Korrektur eines Zahlungsdatums.
	mux.HandleFunc("GET /v1/invoices/{id}/payments", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := billing.ListInvoicePayments(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("PATCH /v1/invoices/{id}/payments/{payment}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		payment, err := pathID(c, "payment")
		if err != nil {
			return result{}, err
		}
		var in struct {
			PaidOn string `json:"paidOn"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		p, err := billing.SetInvoicePaymentDate(c.ctx, c.tx, c.actor, id, payment, in.PaidOn)
		return result{status: http.StatusOK, body: p}, err
	}))
	mux.HandleFunc("GET /v1/invoices/{id}/pdf", s.staff(nobody, readable(documentPDF("invoice"))))
	mux.HandleFunc("GET /v1/invoices/{id}/xrechnung", s.staff(nobody, readable(invoiceXRechnung)))
	mux.HandleFunc("GET /v1/invoices/{id}/zugferd", s.staff(nobody, readable(invoiceZUGFeRD)))
	mux.HandleFunc("GET /v1/invoices/{id}/reminders", s.staff(nobody, readable(listReminders)))
	mux.HandleFunc("POST /v1/invoices/{id}/reminders", s.staff(identity.Role.CanBill, createReminder))
	mux.HandleFunc("GET /v1/invoices/{id}/reminders/{reminderId}/pdf", s.staff(nobody, readable(reminderPDF)))
	mux.HandleFunc("GET /v1/gobd/export", s.staff(nobody, gobdExport))
	mux.HandleFunc("GET /v1/exports/datev", s.staff(nobody, datevExport))
	mux.HandleFunc("POST /v1/exports/sepa-direct-debit", s.staff(identity.Role.CanBill, sepaDirectDebitExport))
	mux.HandleFunc("PUT /v1/customers/{id}/sepa-mandate", s.staff(identity.Role.CanBill, setCustomerSEPAMandate))

	// M14: Wiederkehrende Rechnungen & native Lieferscheine.
	mux.HandleFunc("GET /v1/recurring-invoices", s.staff(nobody, readable(func(c call) (result, error) {
		items, err := billing.ListRecurringInvoices(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/recurring-invoices", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.RecurringInvoiceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.CreateRecurringInvoice(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: item}, err
	}))
	mux.HandleFunc("POST /v1/recurring-invoices/{id}/toggle", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Active bool `json:"active"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		item, err := billing.ToggleRecurringInvoice(c.ctx, c.tx, c.actor, id, in.Active)
		return result{status: http.StatusOK, body: item}, err
	}))
	mux.HandleFunc("POST /v1/recurring-invoices/{id}/run", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		inv, err := billing.RunRecurringInvoice(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusCreated, body: inv}, err
	}))
	mux.HandleFunc("DELETE /v1/recurring-invoices/{id}", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, billing.DeleteRecurringInvoice(c.ctx, c.tx, c.actor, id)
	}))
	mux.HandleFunc("GET /v1/delivery-notes", s.staff(nobody, list(billing.ListDeliveryNotes)))
	mux.HandleFunc("POST /v1/delivery-notes", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.DeliveryNoteInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		dn, err := billing.CreateDeliveryNote(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: dn}, err
	}))
	mux.HandleFunc("GET /v1/delivery-notes/{id}/pdf", s.staff(nobody, deliveryNotePDF))

	mux.HandleFunc("GET /v1/portal/payment-method", s.portal(billing.CanSee, portalPaymentMethod))
	mux.HandleFunc("GET /v1/portal/invoices", s.portal(billing.CanSee, list(billing.ListInvoices)))
	mux.HandleFunc("GET /v1/portal/invoices/{id}/pdf", s.portal(billing.CanSee, documentPDF("invoice")))
	mux.HandleFunc("GET /v1/portal/invoices/{id}/xrechnung", s.portal(billing.CanSee, invoiceXRechnung))
	mux.HandleFunc("GET /v1/portal/invoices/{id}/zugferd", s.portal(billing.CanSee, invoiceZUGFeRD))
	mux.HandleFunc("GET /v1/portal/invoices/{id}/reminders", s.portal(billing.CanSee, listReminders))
	mux.HandleFunc("GET /v1/portal/invoices/{id}/reminders/{reminderId}/pdf", s.portal(billing.CanSee, reminderPDF))
	mux.HandleFunc("GET /v1/portal/delivery-notes", s.portal(anyContact, list(billing.ListDeliveryNotes)))
	mux.HandleFunc("GET /v1/portal/delivery-notes/{id}/pdf", s.portal(anyContact, deliveryNotePDF))

	// Angebote sowie Auftragsbestätigungen (AB) und Lieferscheine (LI) aus sevDesk.
	mux.HandleFunc("GET /v1/external-quotes", s.staff(nobody, list(billing.ListQuotes)))
	mux.HandleFunc("GET /v1/external-quotes/{id}/pdf", s.staff(nobody, documentPDF("quote")))
	mux.HandleFunc("GET /v1/portal/external-quotes", s.portal(anyContact, list(billing.ListQuotes)))
	mux.HandleFunc("GET /v1/portal/external-quotes/{id}/pdf", s.portal(anyContact, documentPDF("quote")))
	mux.HandleFunc("GET /v1/external-documents", s.staff(nobody, list(billing.ListExternalDocuments)))
	mux.HandleFunc("GET /v1/external-documents/{id}/pdf", s.staff(nobody, externalDocumentPDF))
	mux.HandleFunc("GET /v1/portal/external-documents", s.portal(anyContact, list(billing.ListExternalDocuments)))
	mux.HandleFunc("GET /v1/portal/external-documents/{id}/pdf", s.portal(anyContact, externalDocumentPDF))

	// M6: sevDesk-Beauftragung für Rechnung/Storno über die Outbox.
	mux.HandleFunc("GET /v1/integrations/sevdesk/commands", s.staff(nobody, readable(func(c call) (result, error) {
		items, err := billing.ListSevdeskCommands(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	})))
	mux.HandleFunc("POST /v1/integrations/sevdesk/invoices", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		var in billing.NativeInvoiceInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		cmd, err := billing.QueueSevdeskInvoice(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusAccepted, body: cmd}, err
	}))
	mux.HandleFunc("POST /v1/integrations/sevdesk/invoices/{id}/cancel", s.staff(identity.Role.CanBill, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		cmd, err := billing.QueueSevdeskCancel(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusAccepted, body: cmd}, err
	}))

	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}
	manage("GET /v1/integrations/sevdesk", func(c call) (result, error) {
		i, err := billing.GetIntegration(c.ctx, c.tx, c.actor)
		i.Disabled = !SevdeskEnabled()
		return result{status: http.StatusOK, body: i}, err
	})
	manage("GET /v1/integrations/sevdesk/impact", func(c call) (result, error) {
		i, err := billing.GetImpact(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: i}, err
	})
	manage("GET /v1/integrations/sevdesk/runs", list(billing.ListRuns))
	manage("PUT /v1/integrations/sevdesk", func(c call) (result, error) {
		var in struct {
			Token   string `json:"token"`
			Confirm string `json:"confirm"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		i, err := billing.Connect(c.ctx, c.tx, c.actor, s.box, in.Token, in.Confirm)
		return result{status: http.StatusOK, body: i}, err
	})
	manage("DELETE /v1/integrations/sevdesk", func(c call) (result, error) {
		i, err := billing.Disconnect(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: i}, err
	})
	manage("POST /v1/integrations/sevdesk/sync", func(c call) (result, error) {
		i, err := billing.SyncNow(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: i}, err
	})
	manage("GET /v1/integrations/sevdesk/cutover", func(c call) (result, error) {
		st, err := billing.GetCutoverStatus(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: st}, err
	})
	manage("POST /v1/integrations/sevdesk/cutover", func(c call) (result, error) {
		var in billing.CutoverInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		st, err := billing.ExecuteCutover(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusOK, body: st}, err
	})
	mux.HandleFunc("POST /v1/integrations/sevdesk/migrate", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, body []byte, _ *http.Request) (result, error) {
		var in syncer.MigrationInput
		if len(body) > 0 {
			if err := decode(call{body: body}, &in); err != nil {
				return result{}, err
			}
		}
		var connected bool
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := database.Enter(ctx, tx, actor); err != nil {
				return err
			}
			integ, err := billing.GetIntegration(ctx, tx, actor)
			if err != nil {
				return err
			}
			connected = integ.Connected
			return nil
		}); err != nil {
			return result{}, err
		}
		if connected && strings.TrimSpace(in.Token) == "" {
			var out billing.CutoverStatus
			err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
				if err := database.Enter(ctx, tx, actor); err != nil {
					return err
				}
				var err error
				out, err = billing.ExecuteCutover(ctx, tx, actor, s.box, billing.CutoverInput{
					TargetMaster: "manduo",
					CutoverDate:  in.CutoverDate,
					NumberPrefix: in.NumberPrefix,
				})
				return err
			})
			return result{status: http.StatusOK, body: out}, err
		}
		out, err := syncer.MigrateOnce(ctx, s.pool, actor, in, nil)
		return result{status: http.StatusOK, body: out}, err
	}))
}

func nobody(identity.Role) bool { return false }

func readable(fn func(call) (result, error)) func(call) (result, error) {
	return func(c call) (result, error) {
		if !c.actor.Role.CanSeeInvoices() && !(c.req.Method == http.MethodGet && c.actor.BillingRead) {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		return fn(c)
	}
}

func invoiceXRechnung(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	name, data, err := billing.GenerateXRechnungXML(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":        "application/xml; charset=utf-8",
			"Content-Disposition": mime.FormatMediaType("attachment", map[string]string{"filename": name}),
		},
	}, nil
}

func pdfResult(c call, filename string, data []byte) result {
	dispType := "attachment"
	csp := "sandbox; default-src 'none'"
	if c.req.URL.Query().Get("inline") == "1" {
		dispType = "inline"
		csp = "default-src 'none'; frame-ancestors 'self'; object-src 'self'"
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":            "application/pdf",
			"Content-Length":          strconv.Itoa(len(data)),
			"Content-Disposition":     mime.FormatMediaType(dispType, map[string]string{"filename": filename}),
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": csp,
		},
	}
}

func invoiceZUGFeRD(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	name, data, err := billing.GenerateZUGFeRDPDF(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, name, data), nil
}

func gobdExport(c call) (result, error) {
	if !c.actor.Role.CanBill() {
		return result{}, fail(http.StatusForbidden, "forbidden")
	}
	q := c.req.URL.Query()
	name, data, err := billing.ExportGoBD(c.ctx, c.tx, c.actor, q.Get("from"), q.Get("to"))
	if err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":            "application/zip",
			"Content-Length":          strconv.Itoa(len(data)),
			"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": name}),
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": "sandbox; default-src 'none'",
		},
	}, nil
}

func externalDocumentPDF(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	number, content, err := billing.ExternalDocumentPDF(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, number+".pdf", content), nil
}

func documentPDF(kind string) func(call) (result, error) {
	return func(c call) (result, error) { return document(c, kind) }
}

func document(c call, kind string) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	number, content, err := billing.Document(c.ctx, c.tx, c.actor, kind, id)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, number+".pdf", content), nil
}

func listReminders(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	items, err := billing.ListReminders(c.ctx, c.tx, c.actor, id)
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
}

func createReminder(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in billing.ReminderInput
	if len(c.body) > 0 {
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
	}
	rem, err := billing.CreateReminder(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusCreated, body: rem}, err
}

func reminderPDF(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	remID, err := pathID(c, "reminderId")
	if err != nil {
		return result{}, err
	}
	name, content, err := billing.ReminderPDF(c.ctx, c.tx, c.actor, id, remID)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, name, content), nil
}

func deliveryNotePDF(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	name, content, err := billing.DeliveryNotePDF(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, name, content), nil
}

func datevExport(c call) (result, error) {
	if !c.actor.Role.CanBill() {
		return result{}, fail(http.StatusForbidden, "forbidden")
	}
	q := c.req.URL.Query()
	name, data, err := billing.ExportDATEV(
		c.ctx, c.tx, c.actor,
		q.Get("from"), q.Get("to"), q.Get("chart"), q.Get("consultant"), q.Get("client"),
	)
	if err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":            "text/csv; charset=utf-8",
			"Content-Length":          strconv.Itoa(len(data)),
			"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": name}),
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": "sandbox; default-src 'none'",
		},
	}, nil
}

func sepaDirectDebitExport(c call) (result, error) {
	var in billing.SEPADebitInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	name, data, err := billing.ExportSEPADirectDebit(c.ctx, c.tx, c.actor, in)
	if err != nil {
		return result{}, err
	}
	return result{
		status: http.StatusOK,
		body:   data,
		header: map[string]string{
			"Content-Type":            "application/xml; charset=utf-8",
			"Content-Length":          strconv.Itoa(len(data)),
			"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": name}),
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": "sandbox; default-src 'none'",
		},
	}, nil
}

func setCustomerSEPAMandate(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in billing.SEPAMandate
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	m, err := billing.SetCustomerSEPAMandate(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusOK, body: m}, err
}

const maxReceiptUploadBytes = 10 << 20 // 10 MiB

// readUploadedFile liest eine hochgeladene Belegdatei aus multipart/form-data (Feld "file")
// oder direkt aus dem Request-Body (mit X-Manduo-Filename / X-Filename).
func readUploadedFile(c call) (filename, mimeType string, data []byte, err error) {
	ct := c.req.Header.Get("Content-Type")
	if mediaType, params, parseErr := mime.ParseMediaType(ct); parseErr == nil && strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", "", nil, fail(http.StatusBadRequest, "invalid_multipart")
		}
		mr := multipart.NewReader(bytes.NewReader(c.body), boundary)
		for {
			part, nextErr := mr.NextPart()
			if nextErr == io.EOF {
				break
			}
			if nextErr != nil {
				return "", "", nil, fail(http.StatusBadRequest, "invalid_multipart")
			}
			if part.FileName() == "" && part.FormName() != "file" {
				_ = part.Close()
				continue
			}
			raw, readErr := io.ReadAll(io.LimitReader(part, maxReceiptUploadBytes+1))
			_ = part.Close()
			if readErr != nil {
				return "", "", nil, fail(http.StatusBadRequest, "file_unreadable")
			}
			if len(raw) == 0 {
				return "", "", nil, fail(http.StatusBadRequest, "file_empty")
			}
			if len(raw) > maxReceiptUploadBytes {
				return "", "", nil, fail(http.StatusRequestEntityTooLarge, "file_too_large")
			}
			name := strings.TrimSpace(part.FileName())
			if name == "" {
				name = "beleg"
			}
			mt := strings.TrimSpace(part.Header.Get("Content-Type"))
			if mt == "" || mt == "application/octet-stream" {
				mt = http.DetectContentType(raw)
			}
			return name, mt, raw, nil
		}
		return "", "", nil, fail(http.StatusBadRequest, "file_required")
	}

	if len(c.body) == 0 {
		return "", "", nil, fail(http.StatusBadRequest, "file_empty")
	}
	if len(c.body) > maxReceiptUploadBytes {
		return "", "", nil, fail(http.StatusRequestEntityTooLarge, "file_too_large")
	}
	rawName := c.req.Header.Get("X-Manduo-Filename")
	if rawName == "" {
		rawName = c.req.Header.Get("X-Filename")
	}
	if rawName != "" {
		if decoded, decErr := new(mime.WordDecoder).DecodeHeader(rawName); decErr == nil {
			filename = strings.TrimSpace(decoded)
		} else {
			filename = strings.TrimSpace(rawName)
		}
	}
	if filename == "" {
		filename = "beleg"
	}
	mimeType = strings.TrimSpace(strings.Split(ct, ";")[0])
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = http.DetectContentType(c.body)
	}
	return filename, mimeType, c.body, nil
}
