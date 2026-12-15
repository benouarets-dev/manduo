package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pricing"
)

type CustomerMonthMetric struct {
	Month             int    `json:"month"`
	Label             string `json:"label"`
	RevenueNetCents   int64  `json:"revenueNetCents"`
	RevenueGrossCents int64  `json:"revenueGrossCents"`
	PaidGrossCents    int64  `json:"paidGrossCents"`
}

type CustomerInvoiceSummary struct {
	ID          uuid.UUID `json:"id"`
	Number      string    `json:"number"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Date        string    `json:"date"`
	DueDate     *string   `json:"dueDate"`
	NetCents    int64     `json:"netCents"`
	GrossCents  int64     `json:"grossCents"`
	PaidCents   int64     `json:"paidCents"`
	OpenCents   int64     `json:"openCents"`
	Status      string    `json:"status"`
	Overdue     bool      `json:"overdue"`
	OverdueDays int       `json:"overdueDays"`
}

type CustomerQuoteSummary struct {
	ID         uuid.UUID `json:"id"`
	Number     string    `json:"number"`
	Title      string    `json:"title"`
	Status     string    `json:"status"`
	ValidUntil string    `json:"validUntil"`
	NetCents   int64     `json:"netCents"`
	GrossCents int64     `json:"grossCents"`
	CreatedAt  time.Time `json:"createdAt"`
}

type CustomerOrderSummary struct {
	ID         uuid.UUID `json:"id"`
	Number     string    `json:"number"`
	Title      string    `json:"title"`
	NetCents   int64     `json:"netCents"`
	GrossCents int64     `json:"grossCents"`
	AcceptedAt time.Time `json:"acceptedAt"`
}

type CustomerLetterSummary struct {
	ID        uuid.UUID `json:"id"`
	Number    string    `json:"number"`
	Subject   string    `json:"subject"`
	Status    string    `json:"status"`
	Date      string    `json:"date"`
	CreatedAt time.Time `json:"createdAt"`
}

type CustomerTimelineEntry struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	ActorName   string     `json:"actorName"`
	Summary     string     `json:"summary"`
	Subject     string     `json:"subject,omitempty"`
	ContactID   *uuid.UUID `json:"contactId,omitempty"`
	ContactName string     `json:"contactName,omitempty"`
	OccurredAt  *time.Time `json:"occurredAt,omitempty"`
	NoteID      string     `json:"noteId,omitempty"`
	ObjectID    string     `json:"objectId,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// CustomerAnalytics bündelt alle Umsatz-, Forderungs-, Beleg- und Verlaufsanalysen eines Kunden.
type CustomerAnalytics struct {
	CustomerID               uuid.UUID                `json:"customerId"`
	Year                     int                      `json:"year"`
	AvailableYears           []int                    `json:"availableYears"`
	TotalRevenueNetCents     int64                    `json:"totalRevenueNetCents"`
	TotalRevenueGrossCents   int64                    `json:"totalRevenueGrossCents"`
	YearRevenueNetCents      int64                    `json:"yearRevenueNetCents"`
	YearRevenueGrossCents    int64                    `json:"yearRevenueGrossCents"`
	PriorYearRevenueNetCents int64                    `json:"priorYearRevenueNetCents"`
	PaidGrossCents           int64                    `json:"paidGrossCents"`
	OpenGrossCents           int64                    `json:"openGrossCents"`
	OpenCount                int                      `json:"openCount"`
	OverdueGrossCents        int64                    `json:"overdueGrossCents"`
	OverdueCount             int                      `json:"overdueCount"`
	OpenOnlyGrossCents       int64                    `json:"openOnlyGrossCents"`
	OpenOnlyCount            int                      `json:"openOnlyCount"`
	PartialGrossCents        int64                    `json:"partialGrossCents"`
	PartialCount             int                      `json:"partialCount"`
	AvgPaymentDays           *int                     `json:"avgPaymentDays"`
	InvoiceCount             int                      `json:"invoiceCount"`
	CreditNoteCount          int                      `json:"creditNoteCount"`
	QuoteCount               int                      `json:"quoteCount"`
	OrderCount               int                      `json:"orderCount"`
	ExpenseCount             int                      `json:"expenseCount"`
	LetterCount              int                      `json:"letterCount"`
	Months                   []CustomerMonthMetric    `json:"months"`
	Invoices                 []CustomerInvoiceSummary `json:"invoices"`
	CreditNotes              []CustomerInvoiceSummary `json:"creditNotes"`
	Quotes                   []CustomerQuoteSummary   `json:"quotes"`
	Orders                   []CustomerOrderSummary   `json:"orders"`
	Expenses                 []Expense                `json:"expenses"`
	Letters                  []CustomerLetterSummary  `json:"letters"`
	TopArticles              []DashboardProductMetric `json:"topArticles"`
	Timeline                 []CustomerTimelineEntry  `json:"timeline"`
	NotesCursor              *uuid.UUID               `json:"notesCursor,omitempty"`
}

// GetCustomerAnalytics berechnet Umsatz, offene Posten, Zahlungsmoral, Belege und Verlauf eines Kunden.
func GetCustomerAnalytics(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, year int) (CustomerAnalytics, error) {
	cust, err := customers.Get(ctx, tx, a, customerID)
	if err != nil {
		return CustomerAnalytics{}, err
	}
	nowBerlin := time.Now().In(berlinTZ)
	if year < 2000 || year > 2200 {
		year = nowBerlin.Year()
	}
	priorYear := year - 1
	today := time.Date(nowBerlin.Year(), nowBerlin.Month(), nowBerlin.Day(), 0, 0, 0, 0, time.UTC)

	out := CustomerAnalytics{
		CustomerID:  customerID,
		Year:        year,
		Months:      make([]CustomerMonthMetric, 12),
		Invoices:    []CustomerInvoiceSummary{},
		CreditNotes: []CustomerInvoiceSummary{},
		Quotes:      []CustomerQuoteSummary{},
		Orders:      []CustomerOrderSummary{},
		Expenses:    []Expense{},
		Letters:     []CustomerLetterSummary{},
		TopArticles: []DashboardProductMetric{},
		Timeline:    []CustomerTimelineEntry{},
	}
	for i := range 12 {
		out.Months[i] = CustomerMonthMetric{Month: i + 1, Label: germanMonthLabels[i]}
	}

	yearSet := map[int]struct{}{year: {}, nowBerlin.Year(): {}}

	// 1) Rechnungen & Gutschriften des Kunden auswerten.
	type prodAgg struct {
		sales int
		net   int64
	}
	prodMap := map[string]*prodAgg{}
	var paymentDaySum int64
	var paymentDayCount int64

	invRows, err := tx.Query(ctx, `
SELECT id, number, type, title, invoice_date, due_date,
       net_cents - COALESCE((final_settlement->>'deductedNetCents')::bigint, 0),
       gross_cents - COALESCE((final_settlement->>'deductedGrossCents')::bigint, 0),
       gross_cents, paid_cents, status, synced_at, COALESCE(items, '[]'::jsonb)
FROM invoices
WHERE tenant_id = $1 AND customer_id = $2 AND kind = 'invoice' AND removed_at IS NULL
ORDER BY invoice_date DESC, id DESC`, a.TenantID, customerID)
	if err != nil {
		return CustomerAnalytics{}, err
	}
	for invRows.Next() {
		var (
			id              uuid.UUID
			number, invType string
			title, status   string
			invDate         time.Time
			dueDate         *time.Time
			effNet, effGr   int64
			gross, paid     int64
			syncedAt        time.Time
			itemsRaw        []byte
		)
		if err := invRows.Scan(&id, &number, &invType, &title, &invDate, &dueDate, &effNet, &effGr, &gross, &paid, &status, &syncedAt, &itemsRaw); err != nil {
			invRows.Close()
			return CustomerAnalytics{}, err
		}
		y := invDate.Year()
		yearSet[y] = struct{}{}
		openCents := gross - paid
		if openCents < 0 {
			openCents = 0
		}
		if status == "paid" || status == "cancelled" || status == "draft" {
			openCents = 0
		}
		var dueStr *string
		overdue := false
		overdueDays := 0
		if dueDate != nil {
			s := dueDate.Format("2006-01-02")
			dueStr = &s
			if openCents > 0 && dueDate.Before(today) {
				overdue = true
				overdueDays = int(today.Sub(*dueDate).Hours() / 24)
			}
		}

		summary := CustomerInvoiceSummary{
			ID:          id,
			Number:      number,
			Type:        invType,
			Title:       title,
			Date:        invDate.Format("2006-01-02"),
			DueDate:     dueStr,
			NetCents:    effNet,
			GrossCents:  gross,
			PaidCents:   paid,
			OpenCents:   openCents,
			Status:      status,
			Overdue:     overdue,
			OverdueDays: overdueDays,
		}

		isCredit := invType == "credit_note" || invType == "cancellation"
		if isCredit {
			out.CreditNotes = append(out.CreditNotes, summary)
		} else {
			out.Invoices = append(out.Invoices, summary)
		}

		if status == "draft" || status == "cancelled" {
			continue
		}

		sign := int64(1)
		if isCredit && effNet > 0 {
			sign = -1
		}
		signedNet := sign * effNet
		signedGross := sign * effGr
		out.TotalRevenueNetCents += signedNet
		out.TotalRevenueGrossCents += signedGross
		if y == year {
			out.YearRevenueNetCents += signedNet
			out.YearRevenueGrossCents += signedGross
			mIdx := int(invDate.Month()) - 1
			if mIdx >= 0 && mIdx < 12 {
				out.Months[mIdx].RevenueNetCents += signedNet
				out.Months[mIdx].RevenueGrossCents += signedGross
				if !isCredit {
					out.Months[mIdx].PaidGrossCents += paid
				}
			}
		} else if y == priorYear {
			out.PriorYearRevenueNetCents += signedNet
		}

		if !isCredit {
			out.PaidGrossCents += paid
			if openCents > 0 {
				out.OpenGrossCents += openCents
				out.OpenCount++
				if paid > 0 {
					out.PartialGrossCents += openCents
					out.PartialCount++
				} else if overdue {
					out.OverdueGrossCents += openCents
					out.OverdueCount++
				} else {
					out.OpenOnlyGrossCents += openCents
					out.OpenOnlyCount++
				}
			}
			if status == "paid" {
				days := int64(syncedAt.Sub(invDate).Hours() / 24)
				if days < 0 {
					days = 0
				}
				paymentDaySum += days
				paymentDayCount++
			}
			if len(itemsRaw) > 0 {
				var parsed []struct {
					Name     string `json:"name"`
					Desc     string `json:"description"`
					NetCents int64  `json:"netCents"`
					Optional bool   `json:"optional"`
				}
				if json.Unmarshal(itemsRaw, &parsed) == nil {
					for _, it := range parsed {
						if it.Optional {
							continue
						}
						label := strings.TrimSpace(it.Name)
						if label == "" {
							label = strings.TrimSpace(it.Desc)
						}
						if label == "" {
							continue
						}
						agg, ok := prodMap[label]
						if !ok {
							agg = &prodAgg{}
							prodMap[label] = agg
						}
						agg.sales++
						agg.net += it.NetCents
					}
				}
			}
		}
	}
	invRows.Close()
	if err := invRows.Err(); err != nil {
		return CustomerAnalytics{}, err
	}
	out.InvoiceCount = len(out.Invoices)
	out.CreditNoteCount = len(out.CreditNotes)
	if paymentDayCount > 0 {
		avg := int(paymentDaySum / paymentDayCount)
		out.AvgPaymentDays = &avg
	}

	for name, agg := range prodMap {
		out.TopArticles = append(out.TopArticles, DashboardProductMetric{
			Name:       name,
			SalesCount: agg.sales,
			NetCents:   agg.net,
		})
	}
	sort.Slice(out.TopArticles, func(i, j int) bool {
		if out.TopArticles[i].NetCents != out.TopArticles[j].NetCents {
			return out.TopArticles[i].NetCents > out.TopArticles[j].NetCents
		}
		return out.TopArticles[i].Name < out.TopArticles[j].Name
	})
	if len(out.TopArticles) > 8 {
		out.TopArticles = out.TopArticles[:8]
	}

	// 2) Angebote des Kunden.
	qRows, err := tx.Query(ctx, `
SELECT q.id, coalesce(q.number, ''), v.title, q.status, to_char(v.valid_until, 'YYYY-MM-DD'), v.items, v.discount_cents, q.created_at
FROM quotes q
JOIN quote_revisions v ON v.tenant_id = q.tenant_id AND v.quote_id = q.id AND v.revision = q.revision
WHERE q.tenant_id = $1 AND q.customer_id = $2
ORDER BY q.created_at DESC
LIMIT 100`, a.TenantID, customerID)
	if err == nil {

		for qRows.Next() {
			var qs CustomerQuoteSummary
			var items []pricing.QuoteLine
			var discount int64
			if scanErr := qRows.Scan(&qs.ID, &qs.Number, &qs.Title, &qs.Status, &qs.ValidUntil, &items, &discount, &qs.CreatedAt); scanErr == nil {
				netSum, taxSum := pricing.QuoteTotals(items, nil, discount)
				qs.NetCents = netSum
				qs.GrossCents = netSum + taxSum
				out.Quotes = append(out.Quotes, qs)
			}
		}
		qRows.Close()
	}
	out.QuoteCount = len(out.Quotes)

	// 3) Aufträge des Kunden.
	oRows, err := tx.Query(ctx, `
SELECT o.id, o.number, v.title, o.net_cents, o.gross_cents, o.accepted_at
FROM orders o
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision
WHERE o.tenant_id = $1 AND o.customer_id = $2
ORDER BY o.accepted_at DESC
LIMIT 100`, a.TenantID, customerID)
	if err == nil {
		for oRows.Next() {
			var os CustomerOrderSummary
			if scanErr := oRows.Scan(&os.ID, &os.Number, &os.Title, &os.NetCents, &os.GrossCents, &os.AcceptedAt); scanErr == nil {
				out.Orders = append(out.Orders, os)
			}
		}
		oRows.Close()
	}
	out.OrderCount = len(out.Orders)

	// 4) Geschäftsbriefe des Kunden.
	lRows, err := tx.Query(ctx, `
SELECT id, number, subject, coalesce(status, 'sent'), to_char(letter_date, 'YYYY-MM-DD'), created_at
FROM business_letters
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY created_at DESC
LIMIT 100`, a.TenantID, customerID)
	if err == nil {
		for lRows.Next() {
			var ls CustomerLetterSummary
			if scanErr := lRows.Scan(&ls.ID, &ls.Number, &ls.Subject, &ls.Status, &ls.Date, &ls.CreatedAt); scanErr == nil {
				out.Letters = append(out.Letters, ls)
			}
		}
		lRows.Close()
	}
	out.LetterCount = len(out.Letters)

	// 5) Belege / Ausgaben, die diesem Kunden/Lieferanten zugeordnet sind (per Name).
	if strings.TrimSpace(cust.DisplayName) != "" {
		expRows, err := tx.Query(ctx, selectExpense+` AND lower(e.vendor) = lower($2) ORDER BY e.expense_date DESC LIMIT 100`, a.TenantID, cust.DisplayName)
		if err == nil {
			if items, collectErr := pgx.CollectRows(expRows, scanExpense); collectErr == nil && items != nil {
				out.Expenses = items
			}
		}
	}
	out.ExpenseCount = len(out.Expenses)

	// 6) Einheitlicher Verlauf (Notizen + Rechnungen/Angebote/Aufträge/Briefe/Audit-Events des Kunden).
	notes, err := customers.ListCustomerNotes(ctx, tx, a, customerID, customers.CustomerNotesTimelineLimit+1, nil)
	if err != nil {
		return out, err
	}
	if len(notes) > customers.CustomerNotesTimelineLimit {
		notes = notes[:customers.CustomerNotesTimelineLimit]
		last := notes[len(notes)-1].ID
		out.NotesCursor = &last
	}
	for _, n := range notes {
		date := n.CreatedAt
		if n.OccurredAt != nil {
			date = *n.OccurredAt
		}
		out.Timeline = append(out.Timeline, CustomerTimelineEntry{
			ID: n.ID, Kind: n.Kind, ActorName: n.AuthorName, Summary: n.Body,
			Subject: n.Subject, ContactID: n.ContactID, ContactName: n.ContactName,
			NoteID: n.ID.String(), OccurredAt: n.OccurredAt, CreatedAt: date,
		})
	}

	aRows, err := tx.Query(ctx, `
SELECT ae.id, coalesce(u.display_name, 'System'), ae.action, ae.object_type, ae.object_id, ae.created_at
FROM audit_events ae
LEFT JOIN users u ON u.id = ae.actor_user_id
WHERE ae.tenant_id = $1 AND ae.object_type = 'customer' AND ae.object_id = $2
ORDER BY ae.created_at DESC
LIMIT 50`, a.TenantID, customerID)
	if err == nil {
		for aRows.Next() {
			var id, objID uuid.UUID
			var actorName, action, objType string
			var ts time.Time
			if scanErr := aRows.Scan(&id, &actorName, &action, &objType, &objID, &ts); scanErr == nil {
				if action == "customer.note_created" {
					continue
				}
				out.Timeline = append(out.Timeline, CustomerTimelineEntry{
					ID:        id,
					Kind:      "customer",
					ActorName: actorName,
					Summary:   formatAuditSummary(action, objType),
					ObjectID:  objID.String(),
					CreatedAt: ts,
				})
			}
		}
		aRows.Close()
	}

	for _, inv := range out.Invoices {
		ts, _ := time.Parse("2006-01-02", inv.Date)
		out.Timeline = append(out.Timeline, CustomerTimelineEntry{
			ID:        inv.ID,
			Kind:      "invoice",
			ActorName: "Rechnungswesen",
			Summary:   fmt.Sprintf("Rechnung %s (%s) über %.2f € erstellt.", inv.Number, inv.Title, float64(inv.GrossCents)/100),
			ObjectID:  inv.ID.String(),
			CreatedAt: ts,
		})
	}
	for _, q := range out.Quotes {
		num := q.Number
		if num == "" {
			num = "Entwurf"
		}
		label := "Angebot " + num
		if q.Title != "" {
			label += " (" + q.Title + ")"
		}
		out.Timeline = append(out.Timeline, CustomerTimelineEntry{
			ID:        q.ID,
			Kind:      "quote",
			ActorName: "Vertrieb",
			Summary:   label + " erstellt.",
			ObjectID:  q.ID.String(),
			CreatedAt: q.CreatedAt,
		})
	}
	for _, o := range out.Orders {
		label := "Auftrag " + o.Number
		if o.Title != "" {
			label += " (" + o.Title + ")"
		}
		out.Timeline = append(out.Timeline, CustomerTimelineEntry{
			ID:        o.ID,
			Kind:      "order",
			ActorName: "Vertrieb",
			Summary:   label + " angenommen.",
			ObjectID:  o.ID.String(),
			CreatedAt: o.AcceptedAt,
		})
	}
	for _, l := range out.Letters {
		out.Timeline = append(out.Timeline, CustomerTimelineEntry{
			ID:        l.ID,
			Kind:      "letter",
			ActorName: "Korrespondenz",
			Summary:   fmt.Sprintf("Geschäftsbrief %s (%s) erstellt.", l.Number, l.Subject),
			ObjectID:  l.ID.String(),
			CreatedAt: l.CreatedAt,
		})
	}

	sort.Slice(out.Timeline, func(i, j int) bool {
		left, right := out.Timeline[i], out.Timeline[j]
		if left.CreatedAt.Equal(right.CreatedAt) {
			if left.Kind == right.Kind {
				return left.ID.String() > right.ID.String()
			}
			return left.Kind < right.Kind
		}
		return left.CreatedAt.After(right.CreatedAt)
	})

	years := make([]int, 0, len(yearSet))
	for y := range yearSet {
		years = append(years, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))
	out.AvailableYears = years

	return out, nil
}
