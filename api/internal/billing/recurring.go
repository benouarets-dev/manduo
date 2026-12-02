package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type RecurringInvoice struct {
	ID             uuid.UUID                `json:"id"`
	CustomerID     uuid.UUID                `json:"customerId"`
	SubscriptionID *uuid.UUID               `json:"subscriptionId"`
	Customer       string                   `json:"customer"`
	Title          string                   `json:"title"`
	Interval       string                   `json:"interval"`
	DueDays        int                      `json:"dueDays"`
	NextRunDate    string                   `json:"nextRunDate"`
	EndDate        *string                  `json:"endDate"`
	LastRunDate    *string                  `json:"lastRunDate"`
	LastInvoiceID  *uuid.UUID               `json:"lastInvoiceId"`
	Active         bool                     `json:"active"`
	Items          []NativeInvoiceItemInput `json:"items"`
	CreatedAt      time.Time                `json:"createdAt"`
}

type RecurringInvoiceInput struct {
	CustomerID     uuid.UUID                `json:"customerId"`
	SubscriptionID *uuid.UUID               `json:"subscriptionId"`
	Title          string                   `json:"title"`
	Interval       string                   `json:"interval"`
	DueDays        int                      `json:"dueDays"`
	NextRunDate    string                   `json:"nextRunDate"`
	EndDate        *string                  `json:"endDate"`
	Items          []NativeInvoiceItemInput `json:"items"`
}

const selectRecurring = `
SELECT r.id, r.customer_id, c.display_name, r.title, r.interval, r.due_days,
       to_char(r.next_run_date, 'YYYY-MM-DD'), to_char(r.end_date, 'YYYY-MM-DD'),
       to_char(r.last_run_date, 'YYYY-MM-DD'), r.last_invoice_id, r.active AND (r.subscription_id IS NULL OR s.status = 'active'), r.items, r.created_at, r.subscription_id
FROM recurring_invoices r
JOIN customers c ON c.tenant_id = r.tenant_id AND c.id = r.customer_id
LEFT JOIN customer_stalwart_subscriptions s ON s.tenant_id = r.tenant_id AND s.id = r.subscription_id
WHERE r.tenant_id = $1 `

func scanRecurring(row pgx.CollectableRow) (r RecurringInvoice, err error) {
	var raw []byte
	err = row.Scan(&r.ID, &r.CustomerID, &r.Customer, &r.Title, &r.Interval, &r.DueDays,
		&r.NextRunDate, &r.EndDate, &r.LastRunDate, &r.LastInvoiceID, &r.Active, &raw, &r.CreatedAt, &r.SubscriptionID)
	if err != nil {
		return r, err
	}
	if len(raw) > 0 {
		err = json.Unmarshal(raw, &r.Items)
	}
	return r, err
}

func ListRecurringInvoices(ctx context.Context, tx pgx.Tx, a database.Actor) ([]RecurringInvoice, error) {
	rows, err := tx.Query(ctx, selectRecurring+`ORDER BY r.active DESC, r.next_run_date ASC, r.id DESC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRecurring)
}

func GetRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (RecurringInvoice, error) {
	rows, err := tx.Query(ctx, selectRecurring+`AND r.id = $2`, a.TenantID, id)
	if err != nil {
		return RecurringInvoice{}, err
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanRecurring)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return r, err
}

func CreateRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in RecurringInvoiceInput) (RecurringInvoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return RecurringInvoice{}, err
	}
	if managed {
		return RecurringInvoice{}, ErrManagedExternally
	}

	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel erforderlich (max. 200 Zeichen)."
	}
	switch in.Interval {
	case "monthly", "quarterly", "semiannual", "yearly":
	default:
		v["interval"] = "Erlaubt sind monthly, quarterly, semiannual und yearly."
	}
	if in.DueDays == 0 {
		in.DueDays = 14
	}
	if in.DueDays < 0 || in.DueDays > 180 {
		v["dueDays"] = "Zahlungsziel muss zwischen 0 und 180 Tagen liegen."
	}
	if in.NextRunDate == "" {
		in.NextRunDate = time.Now().In(berlinTZ).Format(time.DateOnly)
	}
	nextDay, err := time.Parse(time.DateOnly, in.NextRunDate)
	if err != nil || nextDay.Year() == 0 {
		v["nextRunDate"] = "Ungültiges Startdatum."
	}
	if in.EndDate != nil && *in.EndDate != "" {
		endDay, endErr := time.Parse(time.DateOnly, *in.EndDate)
		if endErr != nil || endDay.Year() == 0 || (err == nil && *in.EndDate < in.NextRunDate) {
			v["endDate"] = "Enddatum muss am oder nach dem Startdatum liegen."
		}
	} else {
		in.EndDate = nil
	}
	if _, _, _, _, calcErr := CalculateTotals(TaxStandard, in.Items); calcErr != nil {
		if ve, ok := calcErr.(customers.ValidationError); ok {
			for k, msg := range ve {
				v[k] = msg
			}
		} else {
			return RecurringInvoice{}, calcErr
		}
	}
	if len(v) > 0 {
		return RecurringInvoice{}, v
	}

	cust, err := customers.Get(ctx, tx, a, in.CustomerID)
	if err != nil {
		return RecurringInvoice{}, err
	}
	if cust.ArchivedAt != nil {
		return RecurringInvoice{}, customers.ErrArchived
	}

	if in.SubscriptionID != nil {
		var status string
		err := tx.QueryRow(ctx, `
SELECT status FROM customer_stalwart_subscriptions
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 FOR UPDATE`,
			a.TenantID, in.CustomerID, in.SubscriptionID).Scan(&status)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return RecurringInvoice{}, err
		}
		if status != "active" {
			return RecurringInvoice{}, customers.ValidationError{"subscriptionId": "Wähle ein aktives Abonnement dieses Kunden."}
		}
		var linked bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM recurring_invoices WHERE tenant_id = $1 AND subscription_id = $2
)`, a.TenantID, in.SubscriptionID).Scan(&linked)
		if err != nil {
			return RecurringInvoice{}, err
		}
		if linked {
			return RecurringInvoice{}, customers.ValidationError{"subscriptionId": "Das Abonnement ist bereits mit einer Rechnungsvorlage verknüpft."}
		}
	}

	itemsJSON, err := json.Marshal(in.Items)
	if err != nil {
		return RecurringInvoice{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO recurring_invoices (
  tenant_id, customer_id, title, interval, due_days, next_run_date, end_date, items, subscription_id
) VALUES ($1, $2, $3, $4, $5, $6::date, $7::text::date, $8, $9)
RETURNING id`,
		a.TenantID, in.CustomerID, in.Title, in.Interval, in.DueDays, in.NextRunDate, in.EndDate, itemsJSON, in.SubscriptionID).Scan(&id)
	if err != nil {
		return RecurringInvoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "recurring_invoice.created", "recurring_invoice", id); err != nil {
		return RecurringInvoice{}, err
	}
	return GetRecurringInvoice(ctx, tx, a, id)
}

func ToggleRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, active bool) (RecurringInvoice, error) {
	tag, err := tx.Exec(ctx, `
UPDATE recurring_invoices SET active = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, active)
	if err != nil {
		return RecurringInvoice{}, err
	}
	if tag.RowsAffected() == 0 {
		return RecurringInvoice{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "recurring_invoice.updated", "recurring_invoice", id); err != nil {
		return RecurringInvoice{}, err
	}
	return GetRecurringInvoice(ctx, tx, a, id)
}

func DeleteRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM recurring_invoices WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "recurring_invoice.deleted", "recurring_invoice", id)
}

func advanceInterval(d time.Time, interval string) time.Time {
	switch interval {
	case "monthly":
		return d.AddDate(0, 1, 0)
	case "quarterly":
		return d.AddDate(0, 3, 0)
	case "semiannual":
		return d.AddDate(0, 6, 0)
	case "yearly":
		return d.AddDate(1, 0, 0)
	default:
		return d.AddDate(0, 1, 0)
	}
}

// Subscription periods follow the calendar. Yearly packages renew at the start
// of the next year, with the first period priced against the current calendar year.
func subscriptionPeriod(start time.Time, interval string) (next time.Time, fullDays int64) {
	if interval == "yearly" {
		first := time.Date(start.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		next = first.AddDate(1, 0, 0)
		return next, int64(next.Sub(first) / (24 * time.Hour))
	}
	first := start.AddDate(0, 0, 1-start.Day())
	end := advanceInterval(first, interval)
	next = end
	if start.Day() != 1 {
		next = first.AddDate(0, 1, 0)
	}
	return next, int64(end.Sub(first) / (24 * time.Hour))
}

func prorateRecurringItems(items []NativeInvoiceItemInput, start, end time.Time, fullDays int64) ([]NativeInvoiceItemInput, error) {
	days := int64(end.Sub(start) / (24 * time.Hour))
	if days == fullDays {
		return items, nil
	}
	lines, _, _, _, err := CalculateTotals(TaxStandard, items)
	if err != nil {
		return nil, err
	}
	prorated := append([]NativeInvoiceItemInput(nil), items...)
	for i, line := range lines {
		// Divide before multiplying to avoid exceeding the range for large positions.
		cents := line.NetCents/fullDays*days + (line.NetCents%fullDays*days+fullDays/2)/fullDays
		prorated[i].DiscountCents = line.NetCents + line.DiscountCents - cents
		prorated[i].DiscountPercent = 0
		prorated[i].Text = strings.TrimSpace(prorated[i].Text + "\n" +
			fmt.Sprintf("Anteilig %s bis %s (%d von %d Tagen)", start.Format("02.01.2006"), end.AddDate(0, 0, -1).Format("02.01.2006"), days, fullDays))
	}
	return prorated, nil
}

// RunRecurringInvoice erzeugt genau eine native Rechnung für den aktuellen Fälligkeitstermin
// der Vorlage (respektiert zentrales Rechnungsprofil & § 19 UStG) und schreitet das Intervall fort.
func RunRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	return runRecurringInvoice(ctx, tx, a, id, nil)
}

func RunSubscriptionCheckoutInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, dueDays int) (Invoice, error) {
	return runRecurringInvoice(ctx, tx, a, id, &dueDays)
}

func runRecurringInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, checkoutDueDays *int) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}

	var subscriptionID *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT subscription_id FROM recurring_invoices WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&subscriptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, customers.ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	if subscriptionID != nil {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM customer_stalwart_subscriptions
WHERE tenant_id = $1 AND id = $2 FOR SHARE`, a.TenantID, subscriptionID).Scan(&status)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Invoice{}, err
		}
		if status != "active" {
			return Invoice{}, ErrInvalidInvoiceState
		}
	}
	// Zeile sperren gegen parallele Ausführung (Worker + manueller Auslöser).
	if _, err := tx.Exec(ctx, `SELECT 1 FROM recurring_invoices WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return Invoice{}, err
	}
	rec, err := GetRecurringInvoice(ctx, tx, a, id)
	if err != nil {
		return Invoice{}, err
	}
	if !rec.Active {
		return Invoice{}, ErrInvalidInvoiceState
	}

	runDate := rec.NextRunDate
	runTime, err := time.Parse(time.DateOnly, runDate)
	if err != nil {
		return Invoice{}, err
	}
	nextTime := advanceInterval(runTime, rec.Interval)
	items := rec.Items
	if rec.SubscriptionID != nil {
		var pendingStorage bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mail_storage_orders
WHERE tenant_id=$1 AND subscription_id=$2 AND status IN ('payment','applying'))`, a.TenantID, rec.SubscriptionID).Scan(&pendingStorage); err != nil {
			return Invoice{}, err
		}
		if pendingStorage {
			return Invoice{}, ErrInvalidInvoiceState
		}
		if runDate > time.Now().In(berlinTZ).Format(time.DateOnly) {
			return Invoice{}, ErrInvalidInvoiceState
		}
		var fullDays int64
		nextTime, fullDays = subscriptionPeriod(runTime, rec.Interval)
		end := nextTime
		if rec.EndDate != nil {
			lastDay, err := time.Parse(time.DateOnly, *rec.EndDate)
			if err != nil {
				return Invoice{}, err
			}
			if lastDay.Before(runTime) {
				return Invoice{}, ErrInvalidInvoiceState
			}
			if exclusive := lastDay.AddDate(0, 0, 1); exclusive.Before(end) {
				end = exclusive
			}
		}
		items, err = prorateRecurringItems(items, runTime, end, fullDays)
		if err != nil {
			return Invoice{}, err
		}
	}
	dueDays := rec.DueDays
	if checkoutDueDays != nil {
		dueDays = *checkoutDueDays
	} else if rec.SubscriptionID != nil {
		var checkoutSEPA bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT 1 FROM mail_storage_orders o JOIN customers c ON c.tenant_id=o.tenant_id AND c.id=o.customer_id
 WHERE o.tenant_id=$1 AND o.subscription_id=$2 AND c.subscription_sepa_allowed
 AND NOT EXISTS (SELECT 1 FROM customer_payment_cards pc
   JOIN payment_providers p ON p.tenant_id=pc.tenant_id AND p.provider=pc.provider AND p.revision=pc.provider_revision AND p.active
   WHERE pc.tenant_id=c.tenant_id AND pc.customer_id=c.id AND pc.status='active')
)`, a.TenantID, rec.SubscriptionID).Scan(&checkoutSEPA)
		if err != nil {
			return Invoice{}, err
		}
		if checkoutSEPA {
			dueDays = 7
		}
	}
	dueStr := runTime.AddDate(0, 0, dueDays).Format(time.DateOnly)
	svcDate := runDate

	inv, err := CreateNativeInvoice(ctx, tx, a, NativeInvoiceInput{
		CustomerID:          rec.CustomerID,
		Title:               rec.Title,
		Date:                runDate,
		DueDate:             &dueStr,
		ServiceDate:         &svcDate,
		Items:               items,
		subscriptionInvoice: rec.SubscriptionID != nil,
	})
	if err != nil {
		return Invoice{}, err
	}

	if err := queueRecurringCardCharge(ctx, tx, a, inv); err != nil {
		return Invoice{}, err
	}

	nextStr := nextTime.Format(time.DateOnly)
	stillActive := true
	if rec.EndDate != nil && nextStr > *rec.EndDate {
		stillActive = false
	}
	_, err = tx.Exec(ctx, `
UPDATE recurring_invoices
SET last_run_date = $3::date,
    last_invoice_id = $4,
    next_run_date = $5::date,
    active = $6,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, rec.ID, runDate, inv.ID, nextStr, stillActive)
	if err != nil {
		return Invoice{}, err
	}
	return inv, nil
}

// RecurringWorker prüft periodisch fällige wiederkehrende Rechnungsvorlagen je Mandant.
type RecurringWorker struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
}

func (w RecurringWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	w.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Tick(ctx)
		}
	}
}

func (w RecurringWorker) Tick(ctx context.Context) int {
	today := time.Now().In(berlinTZ).Format(time.DateOnly)
	var due []struct {
		TenantID uuid.UUID
		ID       uuid.UUID
	}
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT r.tenant_id, r.id
FROM recurring_invoices r
LEFT JOIN customer_stalwart_subscriptions s ON s.tenant_id = r.tenant_id AND s.id = r.subscription_id
WHERE r.active AND r.next_run_date <= $1::date
  AND (r.subscription_id IS NULL OR s.status = 'active')
  AND NOT EXISTS (SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=r.tenant_id
    AND o.subscription_id=r.subscription_id AND o.status IN ('payment','applying'))
ORDER BY r.next_run_date ASC
LIMIT 50`, today)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item struct {
				TenantID uuid.UUID
				ID       uuid.UUID
			}
			if err := rows.Scan(&item.TenantID, &item.ID); err != nil {
				return err
			}
			due = append(due, item)
		}
		return rows.Err()
	})
	if err != nil {
		if w.Log != nil {
			w.Log.Error("recurring invoice scan failed", "error", err)
		}
		return 0
	}

	generated := 0
	for _, item := range due {
		err := database.WithWorkerTenant(ctx, w.Pool, item.TenantID, func(tx pgx.Tx, a database.Actor) error {
			_, err := RunRecurringInvoice(ctx, tx, a, item.ID)
			return err
		})
		if err != nil {
			if w.Log != nil {
				w.Log.Warn("recurring invoice run skipped", "tenant_id", item.TenantID, "recurring_id", item.ID, "error", err)
			}
			continue
		}
		generated++
	}
	return generated
}

type SubscriptionChargePreview struct {
	NetCents           int64
	GrossCents         int64
	TaxCents           int64
	TaxRegime          string
	NextDate           string
	SwitchedToStandard bool
}

// SubscriptionChargeProjection accounts for earlier invoices in the same cart.
type SubscriptionChargeProjection struct {
	InvoiceYear        int
	NetCents           int64
	SwitchedToStandard bool
}

// PreviewSubscriptionCharge calculates the actual tax and period without changing the tax profile.
func PreviewSubscriptionCharge(ctx context.Context, tx pgx.Tx, a database.Actor, start time.Time, interval string, items []NativeInvoiceItemInput) (SubscriptionChargePreview, error) {
	return PreviewProjectedSubscriptionCharge(ctx, tx, a, start, interval, items, SubscriptionChargeProjection{})
}

func PreviewProjectedSubscriptionCharge(ctx context.Context, tx pgx.Tx, a database.Actor, start time.Time, interval string, items []NativeInvoiceItemInput, projection SubscriptionChargeProjection) (SubscriptionChargePreview, error) {
	var out SubscriptionChargePreview
	if interval != "one_time" {
		end, fullDays := subscriptionPeriod(start, interval)
		var err error
		items, err = prorateRecurringItems(items, start, end, fullDays)
		if err != nil {
			return out, err
		}
		out.NextDate = end.Format(time.DateOnly)
	}
	regime, resolved, switched, err := resolveTaxRegimeForInvoice(ctx, tx, a, "", start.Format(time.DateOnly), items, EstimatePendingNetCents(items), false, projection)
	if err != nil {
		return out, err
	}
	out.TaxRegime = regime
	out.SwitchedToStandard = switched
	_, out.NetCents, out.TaxCents, out.GrossCents, err = CalculateTotals(regime, resolved)
	return out, err
}

// IssueOneTimeSubscriptionCharge uses the same payment policy as a recurring package.
func IssueOneTimeSubscriptionCharge(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, title, startOn string, dueDays int, item NativeInvoiceItemInput) (Invoice, error) {
	start, err := time.Parse(time.DateOnly, startOn)
	if err != nil {
		return Invoice{}, err
	}
	due := start.AddDate(0, 0, dueDays).Format(time.DateOnly)
	invoice, err := CreateNativeInvoice(ctx, tx, a, NativeInvoiceInput{
		CustomerID: customer, Title: title, Date: startOn, DueDate: &due, ServiceDate: &startOn,
		Items: []NativeInvoiceItemInput{item}, subscriptionInvoice: true,
	})
	if err != nil {
		return Invoice{}, err
	}
	return invoice, queueRecurringCardCharge(ctx, tx, a, invoice)
}
