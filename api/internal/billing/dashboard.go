package billing

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pricing"
)

// FinanceDashboardMonth enthält die monatlichen Kennzahlen für das EÜR-Diagramm.
type FinanceDashboardMonth struct {
	Month                   int    `json:"month"`
	Year                    int    `json:"year"`
	Label                   string `json:"label"`
	RevenueNetCents         int64  `json:"revenueNetCents"`
	RevenueGrossCents       int64  `json:"revenueGrossCents"`
	ExpensesNetCents        int64  `json:"expensesNetCents"`
	ExpensesGrossCents      int64  `json:"expensesGrossCents"`
	ProfitNetCents          int64  `json:"profitNetCents"`
	ProfitGrossCents        int64  `json:"profitGrossCents"`
	EstimatedProfitTaxCents int64  `json:"estimatedProfitTaxCents"`
}

// DashboardOpenInvoice beschreibt eine offene oder überfällige Rechnung auf dem Dashboard.
type DashboardOpenInvoice struct {
	ID          uuid.UUID `json:"id"`
	CustomerID  uuid.UUID `json:"customerId"`
	Customer    string    `json:"customer"`
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	Date        string    `json:"date"`
	DueDate     *string   `json:"dueDate"`
	OpenCents   int64     `json:"openCents"`
	GrossCents  int64     `json:"grossCents"`
	Overdue     bool      `json:"overdue"`
	OverdueDays int       `json:"overdueDays"`
}

type DashboardTopCustomer struct {
	CustomerID uuid.UUID `json:"customerId"`
	Name       string    `json:"name"`
	NetCents   int64     `json:"netCents"`
	GrossCents int64     `json:"grossCents"`
}

type DashboardTopCategory struct {
	Category   string `json:"category"`
	NetCents   int64  `json:"netCents"`
	GrossCents int64  `json:"grossCents"`
}

type DashboardProductMetric struct {
	Name       string `json:"name"`
	SalesCount int    `json:"salesCount"`
	NetCents   int64  `json:"netCents"`
}

type DashboardActivity struct {
	ID         uuid.UUID `json:"id"`
	ActorName  string    `json:"actorName"`
	Action     string    `json:"action"`
	Summary    string    `json:"summary"`
	ObjectType string    `json:"objectType"`
	ObjectID   uuid.UUID `json:"objectId"`
	CreatedAt  time.Time `json:"createdAt"`
}

// FinanceDashboard bündelt alle sevDesk-typischen Finanz- und Betriebskennzahlen.
type FinanceDashboard struct {
	Year               int    `json:"year"`
	PriorYear          int    `json:"priorYear"`
	Period             string `json:"period"`      // year | 12m
	WidgetRange        string `json:"widgetRange"` // 3m | year
	AvailableYears     []int  `json:"availableYears"`
	InvoiceCount       int    `json:"invoiceCount"`
	ExpenseCount       int    `json:"expenseCount"`
	RevenueNetCents    int64  `json:"revenueNetCents"`
	RevenueTaxCents    int64  `json:"revenueTaxCents"`
	RevenueGrossCents  int64  `json:"revenueGrossCents"`
	PriorRevNetCents   int64  `json:"priorYearRevenueNetCents"`
	PriorRevGrossCents int64  `json:"priorYearRevenueGrossCents"`
	CurrentMonthNet    int64  `json:"currentMonthRevenueNetCents"`
	CurrentMonthGross  int64  `json:"currentMonthRevenueGrossCents"`

	DirectExpensesNetCents   int64 `json:"directExpensesNetCents"`
	DirectExpensesTaxCents   int64 `json:"directExpensesTaxCents"`
	DirectExpensesGrossCents int64 `json:"directExpensesGrossCents"`
	CogsNetCents             int64 `json:"cogsNetCents"`
	ExpensesNetCents         int64 `json:"expensesNetCents"`
	ExpensesGrossCents       int64 `json:"expensesGrossCents"`
	PriorExpNetCents         int64 `json:"priorYearExpensesNetCents"`
	PriorExpGrossCents       int64 `json:"priorYearExpensesGrossCents"`

	ProfitNetCents          int64 `json:"profitNetCents"`
	ProfitGrossCents        int64 `json:"profitGrossCents"`
	PriorProfitNetCents     int64 `json:"priorYearProfitNetCents"`
	PriorProfitGrossCents   int64 `json:"priorYearProfitGrossCents"`
	EstimatedProfitTaxBps   int64 `json:"estimatedProfitTaxBps"`
	EstimatedProfitTaxCents int64 `json:"estimatedProfitTaxCents"`

	PaidGrossCents    int64 `json:"paidGrossCents"`
	VatBalanceCents   int64 `json:"vatBalanceCents"`
	OpenGrossCents    int64 `json:"openGrossCents"`
	OpenCount         int   `json:"openCount"`
	OverdueGrossCents int64 `json:"overdueGrossCents"`
	OverdueCount      int   `json:"overdueCount"`
	OpenOnlyGross     int64 `json:"openOnlyGrossCents"`
	OpenOnlyCount     int   `json:"openOnlyCount"`
	PartialGrossCents int64 `json:"partialGrossCents"`
	PartialCount      int   `json:"partialCount"`

	OpenQuotesCount      int   `json:"openQuotesCount"`
	OpenQuotesNetCents   int64 `json:"openQuotesNetCents"`
	OpenQuotesGrossCents int64 `json:"openQuotesGrossCents"`

	ActiveProjectsCount int `json:"activeProjectsCount"`
	OpenTicketsCount    int `json:"openTicketsCount"`

	BankTotalBalanceCents      int64             `json:"bankTotalBalanceCents"`
	BankAccounts               []PaymentAccount  `json:"bankAccounts"`
	RecentTransactions         []BankTransaction `json:"recentTransactions"`
	AccountingScorePercent     int               `json:"accountingScorePercent"`
	UnmatchedTransactionsCount int               `json:"unmatchedTransactionsCount"`
	TotalTransactionsCount     int               `json:"totalTransactionsCount"`

	TopCustomers         []DashboardTopCustomer   `json:"topCustomers"`
	TopExpenseCategories []DashboardTopCategory   `json:"topExpenseCategories"`
	TopProducts          []DashboardProductMetric `json:"topProducts"`
	LowestProducts       []DashboardProductMetric `json:"lowestProducts"`
	Activities           []DashboardActivity      `json:"activities"`
	ActivitiesTotal      int                      `json:"activitiesTotal"`

	TaxRegime           string                  `json:"taxRegime"`
	SmallBusinessStatus SmallBusinessStatus     `json:"smallBusinessStatus"`
	Months              []FinanceDashboardMonth `json:"months"`
	OpenInvoices        []DashboardOpenInvoice  `json:"openInvoices"`
	RecentExpenses      []Expense               `json:"recentExpenses"`
}

var germanMonthLabels = [12]string{
	"Jan", "Feb", "Mär", "Apr", "Mai", "Jun",
	"Jul", "Aug", "Sep", "Okt", "Nov", "Dez",
}

// GetFinanceDashboard berechnet alle sevDesk-Kennzahlen (Umsatz, Ausgaben, Gewinn, Bank,
// Buchhaltungsscore, Top-5-Kunden, Top-5-Ausgaben, Produkte & Verlauf) aus realen Daten.
func GetFinanceDashboard(ctx context.Context, tx pgx.Tx, a database.Actor, year int, period string, widgetRange string) (FinanceDashboard, error) {
	nowBerlin := time.Now().In(berlinTZ)
	if year < 2000 || year > 2200 {
		year = nowBerlin.Year()
	}
	priorYear := year - 1
	if period != "12m" {
		period = "year"
	}
	if widgetRange != "year" {
		widgetRange = "3m"
	}

	out := FinanceDashboard{
		Year:                 year,
		PriorYear:            priorYear,
		Period:               period,
		WidgetRange:          widgetRange,
		Months:               make([]FinanceDashboardMonth, 12),
		OpenInvoices:         []DashboardOpenInvoice{},
		RecentExpenses:       []Expense{},
		BankAccounts:         []PaymentAccount{},
		RecentTransactions:   []BankTransaction{},
		TopCustomers:         []DashboardTopCustomer{},
		TopExpenseCategories: []DashboardTopCategory{},
		TopProducts:          []DashboardProductMetric{},
		LowestProducts:       []DashboardProductMetric{},
		Activities:           []DashboardActivity{},
	}

	// Monats-Slots initialisieren (entweder Jan..Dez des Jahres ODER rollierende letzte 12 Monate).
	type ymKey struct{ y, m int }
	slotIndex := map[ymKey]int{}
	var chartStart, chartEnd time.Time
	if period == "12m" {
		endMonth := time.Date(nowBerlin.Year(), nowBerlin.Month(), 1, 0, 0, 0, 0, berlinTZ)
		startMonth := endMonth.AddDate(0, -11, 0)
		chartStart = startMonth
		chartEnd = endMonth.AddDate(0, 1, -1)
		for i := 0; i < 12; i++ {
			cur := startMonth.AddDate(0, i, 0)
			out.Months[i] = FinanceDashboardMonth{
				Month: int(cur.Month()),
				Year:  cur.Year(),
				Label: fmt.Sprintf("%s %02d", germanMonthLabels[cur.Month()-1], cur.Year()%100),
			}
			slotIndex[ymKey{cur.Year(), int(cur.Month())}] = i
		}
	} else {
		chartStart = time.Date(year, 1, 1, 0, 0, 0, 0, berlinTZ)
		chartEnd = time.Date(year, 12, 31, 0, 0, 0, 0, berlinTZ)
		for i := 0; i < 12; i++ {
			out.Months[i] = FinanceDashboardMonth{
				Month: i + 1,
				Year:  year,
				Label: germanMonthLabels[i],
			}
			slotIndex[ymKey{year, i + 1}] = i
		}
	}

	// Widget-Zeitraum (letzte 3 Monate vs. gewähltes Geschäftsjahr).
	var widgetStart, widgetEnd string
	if widgetRange == "3m" {
		widgetStart = nowBerlin.AddDate(0, -3, 0).Format(time.DateOnly)
		widgetEnd = nowBerlin.Format(time.DateOnly)
	} else {
		widgetStart = fmt.Sprintf("%04d-01-01", year)
		widgetEnd = fmt.Sprintf("%04d-12-31", year)
	}

	// 1. Verfügbare Jahre sammeln.
	yearSet := map[int]bool{nowBerlin.Year(): true, nowBerlin.Year() - 1: true, year: true}
	yrRows, err := tx.Query(ctx, `
SELECT DISTINCT yr FROM (
  SELECT EXTRACT(YEAR FROM invoice_date)::int AS yr
  FROM invoices
  WHERE tenant_id = $1 AND kind = 'invoice' AND removed_at IS NULL AND status NOT IN ('draft', 'cancelled')
  UNION
  SELECT EXTRACT(YEAR FROM expense_date)::int AS yr
  FROM expenses
  WHERE tenant_id = $1 AND status <> 'draft'
) t WHERE yr IS NOT NULL`, a.TenantID)
	if err != nil {
		return out, err
	}
	for yrRows.Next() {
		var y int
		if err := yrRows.Scan(&y); err == nil && y >= 2000 && y <= 2200 {
			yearSet[y] = true
		}
	}
	yrRows.Close()
	for y := range yearSet {
		out.AvailableYears = append(out.AvailableYears, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out.AvailableYears)))

	// 2. Umsätze je Jahr & Monat (Rechnungen + sonstige Einnahmen-Belege, ohne Entwürfe/Stornos).
	queryStart := time.Date(priorYear, 1, 1, 0, 0, 0, 0, berlinTZ)
	if chartStart.Before(queryStart) {
		queryStart = chartStart
	}
	queryEnd := time.Date(year, 12, 31, 0, 0, 0, 0, berlinTZ)
	if chartEnd.After(queryEnd) {
		queryEnd = chartEnd
	}

	revRows, err := tx.Query(ctx, `
SELECT EXTRACT(YEAR FROM i.invoice_date)::int AS yr,
       EXTRACT(MONTH FROM i.invoice_date)::int AS mo,
       COUNT(*)::int,
       COALESCE(SUM(i.net_cents - COALESCE((i.final_settlement->>'deductedNetCents')::bigint, 0)), 0)::bigint,
       COALESCE(SUM(i.tax_cents - COALESCE((i.final_settlement->>'deductedTaxCents')::bigint, 0)), 0)::bigint,
       COALESCE(SUM(i.gross_cents - COALESCE((i.final_settlement->>'deductedGrossCents')::bigint, 0)), 0)::bigint,
       COALESCE(SUM(CASE WHEN i.type <> 'credit_note' THEN i.paid_cents ELSE 0 END), 0)::bigint
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status NOT IN ('draft', 'cancelled')
  AND i.type <> 'cancellation'
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date
GROUP BY 1, 2`, a.TenantID, queryStart.Format(time.DateOnly), queryEnd.Format(time.DateOnly))
	if err != nil {
		return out, err
	}
	for revRows.Next() {
		var yr, mo, cnt int
		var netC, taxC, grossC, paidC int64
		if err := revRows.Scan(&yr, &mo, &cnt, &netC, &taxC, &grossC, &paidC); err != nil {
			revRows.Close()
			return out, err
		}
		if idx, ok := slotIndex[ymKey{yr, mo}]; ok {
			out.Months[idx].RevenueNetCents += netC
			out.Months[idx].RevenueGrossCents += grossC
			if period == "12m" {
				out.InvoiceCount += cnt
				out.RevenueNetCents += netC
				out.RevenueTaxCents += taxC
				out.RevenueGrossCents += grossC
				out.PaidGrossCents += paidC
			}
		}
		if period == "year" {
			if yr == year {
				out.InvoiceCount += cnt
				out.RevenueNetCents += netC
				out.RevenueTaxCents += taxC
				out.RevenueGrossCents += grossC
				out.PaidGrossCents += paidC
			} else if yr == priorYear {
				out.PriorRevNetCents += netC
				out.PriorRevGrossCents += grossC
			}
		}
		if yr == nowBerlin.Year() && mo == int(nowBerlin.Month()) {
			out.CurrentMonthNet += netC
			out.CurrentMonthGross += grossC
		}
	}
	revRows.Close()

	// 3. Direkte Belege (Ausgaben & sonstige Einnahmen, ohne Entwürfe).
	expRows, err := tx.Query(ctx, `
SELECT voucher_type,
       EXTRACT(YEAR FROM expense_date)::int AS yr,
       EXTRACT(MONTH FROM expense_date)::int AS mo,
       COUNT(*)::int,
       COALESCE(SUM(net_cents), 0)::bigint,
       COALESCE(SUM(tax_cents), 0)::bigint,
       COALESCE(SUM(gross_cents), 0)::bigint
FROM expenses
WHERE tenant_id = $1
  AND status <> 'draft'
  AND expense_date BETWEEN $2::date AND $3::date
GROUP BY 1, 2, 3`, a.TenantID, queryStart.Format(time.DateOnly), queryEnd.Format(time.DateOnly))
	if err != nil {
		return out, err
	}
	for expRows.Next() {
		var vType string
		var yr, mo, cnt int
		var netC, taxC, grossC int64
		if err := expRows.Scan(&vType, &yr, &mo, &cnt, &netC, &taxC, &grossC); err != nil {
			expRows.Close()
			return out, err
		}
		if vType == "income" {
			if idx, ok := slotIndex[ymKey{yr, mo}]; ok {
				out.Months[idx].RevenueNetCents += netC
				out.Months[idx].RevenueGrossCents += grossC
				if period == "12m" {
					out.RevenueNetCents += netC
					out.RevenueTaxCents += taxC
					out.RevenueGrossCents += grossC
				}
			}
			if period == "year" {
				if yr == year {
					out.RevenueNetCents += netC
					out.RevenueTaxCents += taxC
					out.RevenueGrossCents += grossC
				} else if yr == priorYear {
					out.PriorRevNetCents += netC
					out.PriorRevGrossCents += grossC
				}
			}
			continue
		}
		if idx, ok := slotIndex[ymKey{yr, mo}]; ok {
			out.Months[idx].ExpensesNetCents += netC
			out.Months[idx].ExpensesGrossCents += grossC
			if period == "12m" {
				out.ExpenseCount += cnt
				out.DirectExpensesNetCents += netC
				out.DirectExpensesTaxCents += taxC
				out.DirectExpensesGrossCents += grossC
			}
		}
		if period == "year" {
			if yr == year {
				out.ExpenseCount += cnt
				out.DirectExpensesNetCents += netC
				out.DirectExpensesTaxCents += taxC
				out.DirectExpensesGrossCents += grossC
			} else if yr == priorYear {
				out.PriorExpNetCents += netC
				out.PriorExpGrossCents += grossC
			}
		}
	}
	expRows.Close()

	// 4. Wareneinsatz (EK) aus verknüpften Inventar-Artikeln fakturierter Rechnungspositionen.
	cogsRows, err := tx.Query(ctx, `
SELECT EXTRACT(YEAR FROM i.invoice_date)::int AS yr,
       EXTRACT(MONTH FROM i.invoice_date)::int AS mo,
       COALESCE(SUM(
         CASE
           WHEN i.type = 'credit_note' THEN -((COALESCE((it->>'quantityMilli')::bigint, 0) * a.purchase_price_cents + 500) / 1000)
           ELSE ((COALESCE((it->>'quantityMilli')::bigint, 0) * a.purchase_price_cents + 500) / 1000)
         END
       ), 0)::bigint
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
CROSS JOIN LATERAL jsonb_array_elements(COALESCE(i.items, '[]'::jsonb)) AS it
JOIN articles a ON a.tenant_id = i.tenant_id
  AND (it->>'articleId') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
  AND a.id = (it->>'articleId')::uuid
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status NOT IN ('draft', 'cancelled')
  AND i.type <> 'cancellation'
  AND COALESCE((it->>'optional')::boolean, false) = false
  AND a.purchase_price_cents > 0
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date
GROUP BY 1, 2`, a.TenantID, queryStart.Format(time.DateOnly), queryEnd.Format(time.DateOnly))
	if err != nil {
		return out, err
	}
	for cogsRows.Next() {
		var yr, mo int
		var cogsNet int64
		if err := cogsRows.Scan(&yr, &mo, &cogsNet); err != nil {
			cogsRows.Close()
			return out, err
		}
		if cogsNet == 0 {
			continue
		}
		if idx, ok := slotIndex[ymKey{yr, mo}]; ok {
			out.Months[idx].ExpensesNetCents += cogsNet
			out.Months[idx].ExpensesGrossCents += cogsNet
			if period == "12m" {
				out.CogsNetCents += cogsNet
			}
		}
		if period == "year" {
			if yr == year {
				out.CogsNetCents += cogsNet
			} else if yr == priorYear {
				out.PriorExpNetCents += cogsNet
				out.PriorExpGrossCents += cogsNet
			}
		}
	}
	cogsRows.Close()

	// Gesamtausgaben, Gewinn & USt-Saldo berechnen.
	out.ExpensesNetCents = out.DirectExpensesNetCents + out.CogsNetCents
	out.ExpensesGrossCents = out.DirectExpensesGrossCents + out.CogsNetCents
	out.ProfitNetCents = out.RevenueNetCents - out.ExpensesNetCents
	out.ProfitGrossCents = out.RevenueGrossCents - out.ExpensesGrossCents
	out.PriorProfitNetCents = out.PriorRevNetCents - out.PriorExpNetCents
	out.PriorProfitGrossCents = out.PriorRevGrossCents - out.PriorExpGrossCents
	out.VatBalanceCents = out.RevenueTaxCents - out.DirectExpensesTaxCents

	profile, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil {
		return out, err
	}
	if profile != nil && profile.EstimatedProfitTaxBps != nil {
		out.EstimatedProfitTaxBps = int64(*profile.EstimatedProfitTaxBps)
	}
	out.EstimatedProfitTaxCents = taxOn(max(0, out.ProfitNetCents), out.EstimatedProfitTaxBps)
	for i := range out.Months {
		month := &out.Months[i]
		month.ProfitNetCents = month.RevenueNetCents - month.ExpensesNetCents
		month.ProfitGrossCents = month.RevenueGrossCents - month.ExpensesGrossCents
		month.EstimatedProfitTaxCents = taxOn(max(0, month.ProfitNetCents), out.EstimatedProfitTaxBps)
	}

	// 5. Ausstehende Rechnungen (Fällig / Offen / Teilbezahlt).
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*)::int,
       COALESCE(SUM(GREATEST(i.gross_cents - i.paid_cents, 0)), 0)::bigint,
       COUNT(*) FILTER (WHERE i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date)::int,
       COALESCE(SUM(GREATEST(i.gross_cents - i.paid_cents, 0)) FILTER (WHERE i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date), 0)::bigint,
       COUNT(*) FILTER (WHERE i.status = 'open' AND (i.due_date IS NULL OR i.due_date >= (now() AT TIME ZONE 'Europe/Berlin')::date))::int,
       COALESCE(SUM(GREATEST(i.gross_cents - i.paid_cents, 0)) FILTER (WHERE i.status = 'open' AND (i.due_date IS NULL OR i.due_date >= (now() AT TIME ZONE 'Europe/Berlin')::date)), 0)::bigint,
       COUNT(*) FILTER (WHERE i.status = 'partially_paid' AND (i.due_date IS NULL OR i.due_date >= (now() AT TIME ZONE 'Europe/Berlin')::date))::int,
       COALESCE(SUM(GREATEST(i.gross_cents - i.paid_cents, 0)) FILTER (WHERE i.status = 'partially_paid' AND (i.due_date IS NULL OR i.due_date >= (now() AT TIME ZONE 'Europe/Berlin')::date)), 0)::bigint
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status IN ('open', 'partially_paid')
  AND i.type NOT IN ('cancellation', 'credit_note')
  AND i.gross_cents > i.paid_cents
  AND (c.source = 'sevdesk' OR NOT app_managed())`, a.TenantID).
		Scan(
			&out.OpenCount, &out.OpenGrossCents,
			&out.OverdueCount, &out.OverdueGrossCents,
			&out.OpenOnlyCount, &out.OpenOnlyGross,
			&out.PartialCount, &out.PartialGrossCents,
		); err != nil {
		return out, err
	}

	openRows, err := tx.Query(ctx, `
SELECT i.id, i.customer_id, c.display_name, i.number, i.title,
       to_char(i.invoice_date, 'YYYY-MM-DD'),
       to_char(i.due_date, 'YYYY-MM-DD'),
       GREATEST(i.gross_cents - i.paid_cents, 0)::bigint,
       i.gross_cents,
       coalesce(i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date, false),
       GREATEST(0, coalesce(((now() AT TIME ZONE 'Europe/Berlin')::date - i.due_date), 0))::int
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status IN ('open', 'partially_paid')
  AND i.type NOT IN ('cancellation', 'credit_note')
  AND i.gross_cents > i.paid_cents
  AND (c.source = 'sevdesk' OR NOT app_managed())
ORDER BY (i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date) DESC, i.due_date ASC NULLS LAST, i.invoice_date ASC
LIMIT 6`, a.TenantID)
	if err != nil {
		return out, err
	}
	for openRows.Next() {
		var item DashboardOpenInvoice
		if err := openRows.Scan(
			&item.ID, &item.CustomerID, &item.Customer, &item.Number, &item.Title,
			&item.Date, &item.DueDate, &item.OpenCents, &item.GrossCents,
			&item.Overdue, &item.OverdueDays,
		); err != nil {
			openRows.Close()
			return out, err
		}
		out.OpenInvoices = append(out.OpenInvoices, item)
	}
	openRows.Close()

	// 6. Bankkonten, Gesamtsaldo, letzte Umsätze & Buchhaltungsscore.
	if accounts, err := ListPaymentAccounts(ctx, tx, a); err == nil {
		out.BankAccounts = accounts
		for _, acc := range accounts {
			out.BankTotalBalanceCents += acc.BalanceCents
		}
	}
	if txns, err := ListBankTransactions(ctx, tx, a, nil, false, 5); err == nil {
		out.RecentTransactions = txns
	}
	var totalTx, unmatchedTx int
	_ = tx.QueryRow(ctx, `
SELECT COUNT(*)::int,
       COUNT(*) FILTER (WHERE matched_invoice_id IS NULL AND matched_expense_id IS NULL AND kind = 'regular')::int
FROM bank_transactions
WHERE tenant_id = $1
  AND booking_date BETWEEN $2::date AND $3::date`, a.TenantID, widgetStart, widgetEnd).Scan(&totalTx, &unmatchedTx)
	out.TotalTransactionsCount = totalTx
	out.UnmatchedTransactionsCount = unmatchedTx
	if totalTx == 0 {
		out.AccountingScorePercent = 100
	} else {
		out.AccountingScorePercent = ((totalTx - unmatchedTx) * 100) / totalTx
	}

	// 7. Top 5 Kunden (Donut Chart).
	topCustRows, err := tx.Query(ctx, `
SELECT i.customer_id, c.display_name,
       COALESCE(SUM(i.net_cents - COALESCE((i.final_settlement->>'deductedNetCents')::bigint, 0)), 0)::bigint,
       COALESCE(SUM(i.gross_cents - COALESCE((i.final_settlement->>'deductedGrossCents')::bigint, 0)), 0)::bigint
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status NOT IN ('draft', 'cancelled')
  AND i.type <> 'cancellation'
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date
GROUP BY 1, 2
HAVING SUM(i.net_cents - COALESCE((i.final_settlement->>'deductedNetCents')::bigint, 0)) > 0
ORDER BY 3 DESC
LIMIT 5`, a.TenantID, widgetStart, widgetEnd)
	if err == nil {
		for topCustRows.Next() {
			var tc DashboardTopCustomer
			if err := topCustRows.Scan(&tc.CustomerID, &tc.Name, &tc.NetCents, &tc.GrossCents); err == nil {
				out.TopCustomers = append(out.TopCustomers, tc)
			}
		}
		topCustRows.Close()
	}

	// 8. Top 5 Ausgaben nach Kategorie (Donut Chart).
	topExpRows, err := tx.Query(ctx, `
SELECT category, COALESCE(SUM(net_cents), 0)::bigint, COALESCE(SUM(gross_cents), 0)::bigint
FROM expenses
WHERE tenant_id = $1
  AND voucher_type = 'expense'
  AND status <> 'draft'
  AND expense_date BETWEEN $2::date AND $3::date
GROUP BY 1
HAVING SUM(net_cents) > 0
ORDER BY 2 DESC
LIMIT 5`, a.TenantID, widgetStart, widgetEnd)
	if err == nil {
		for topExpRows.Next() {
			var te DashboardTopCategory
			if err := topExpRows.Scan(&te.Category, &te.NetCents, &te.GrossCents); err == nil {
				out.TopExpenseCategories = append(out.TopExpenseCategories, te)
			}
		}
		topExpRows.Close()
	}

	// 9. Produkte & Dienstleistungen (Höchste & geringste Umsätze netto).
	prodRows, err := tx.Query(ctx, `
SELECT trim(coalesce(it->>'name', '')) AS prod_name,
       COUNT(*)::int AS sales_count,
       COALESCE(SUM(COALESCE((it->>'netCents')::bigint, 0)), 0)::bigint AS net_sum
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
CROSS JOIN LATERAL jsonb_array_elements(COALESCE(i.items, '[]'::jsonb)) AS it
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status NOT IN ('draft', 'cancelled')
  AND i.type NOT IN ('cancellation', 'credit_note')
  AND COALESCE((it->>'optional')::boolean, false) = false
  AND trim(coalesce(it->>'name', '')) <> ''
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date
GROUP BY 1
ORDER BY 3 DESC, 2 DESC`, a.TenantID, widgetStart, widgetEnd)
	if err == nil {
		var allProds []DashboardProductMetric
		for prodRows.Next() {
			var pm DashboardProductMetric
			if err := prodRows.Scan(&pm.Name, &pm.SalesCount, &pm.NetCents); err == nil {
				allProds = append(allProds, pm)
			}
		}
		prodRows.Close()
		if len(allProds) > 0 {
			topN := min(3, len(allProds))
			out.TopProducts = append(out.TopProducts, allProds[:topN]...)
			if len(allProds) > 1 {
				// Geringste Umsätze (von hinten, ohne Duplikat wenn <= 3 Produkte).
				startLow := max(topN, len(allProds)-2)
				if startLow < len(allProds) {
					for i := len(allProds) - 1; i >= startLow; i-- {
						out.LowestProducts = append(out.LowestProducts, allProds[i])
					}
				} else {
					out.LowestProducts = append(out.LowestProducts, allProds[len(allProds)-1])
				}
			}
		}
	}

	// 10. Verlauf (Audit-Log der letzten Vorgänge im Mandanten).
	_ = tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM audit_events WHERE tenant_id = $1`, a.TenantID).Scan(&out.ActivitiesTotal)
	actRows, err := tx.Query(ctx, `
SELECT ae.id, coalesce(u.display_name, 'System'), ae.action, ae.object_type, ae.object_id, ae.created_at
FROM audit_events ae
LEFT JOIN users u ON u.id = ae.actor_user_id
WHERE ae.tenant_id = $1
ORDER BY ae.created_at DESC, ae.id DESC
LIMIT 25`, a.TenantID)
	if err == nil {
		for actRows.Next() {
			var act DashboardActivity
			if err := actRows.Scan(&act.ID, &act.ActorName, &act.Action, &act.ObjectType, &act.ObjectID, &act.CreatedAt); err == nil {
				act.Summary = formatAuditSummary(act.Action, act.ObjectType)
				out.Activities = append(out.Activities, act)
			}
		}
		actRows.Close()
	}

	// 11. Offene Angebote.
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return out, err
	}
	if managed {
		_ = tx.QueryRow(ctx, `
SELECT COUNT(*)::int, COALESCE(SUM(net_cents), 0)::bigint, COALESCE(SUM(gross_cents), 0)::bigint
FROM invoices
WHERE tenant_id = $1 AND kind = 'quote' AND removed_at IS NULL AND status = 'open'`, a.TenantID).
			Scan(&out.OpenQuotesCount, &out.OpenQuotesNetCents, &out.OpenQuotesGrossCents)
	} else {
		qRows, qErr := tx.Query(ctx, `
SELECT v.items, v.discount_cents
FROM quotes q
JOIN quote_revisions v ON v.tenant_id = q.tenant_id AND v.quote_id = q.id AND v.revision = q.revision
WHERE q.tenant_id = $1 AND q.status = 'sent'`, a.TenantID)
		if qErr == nil {

			for qRows.Next() {
				var items []pricing.QuoteLine
				var discount int64
				if err := qRows.Scan(&items, &discount); err == nil {
					out.OpenQuotesCount++
					netSum, taxSum := pricing.QuoteTotals(items, nil, discount)
					out.OpenQuotesNetCents += netSum
					out.OpenQuotesGrossCents += netSum + taxSum
				}
			}
			qRows.Close()
		}
	}

	// 12. Aktive Projekte & offene Tickets.
	_ = tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM projects WHERE tenant_id = $1 AND status = 'active'`, a.TenantID).Scan(&out.ActiveProjectsCount)
	_ = tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM tickets WHERE tenant_id = $1 AND status IN ('open', 'in_progress')`, a.TenantID).Scan(&out.OpenTicketsCount)

	// 13. Zentrale Steuereinstellung & § 19 UStG-Status.
	if ts, err := GetTaxSettings(ctx, tx, a); err == nil {
		out.TaxRegime = ts.TaxRegime
		if year == ts.SmallBusinessStatus.Year {
			out.SmallBusinessStatus = ts.SmallBusinessStatus
		} else if sb, sbErr := EvaluateSmallBusinessStatus(ctx, tx, a.TenantID, ts.Profile, year, 0); sbErr == nil {
			out.SmallBusinessStatus = sb
		}
	}

	// 14. Neueste erfasste Ausgaben.
	recentExp, err := ListExpenses(ctx, tx, a, year, 8)
	if err != nil {
		return out, err
	}
	out.RecentExpenses = recentExp

	return out, nil
}

func formatAuditSummary(action, objectType string) string {
	switch action {
	case "invoice.created":
		return "hat eine neue Rechnung erstellt."
	case "invoice.draft_created":
		return "hat einen Rechnungsentwurf angelegt."
	case "invoice.draft_updated":
		return "hat einen Rechnungsentwurf bearbeitet."
	case "invoice.sent":
		return "hat eine Rechnung verbindlich ausgestellt."
	case "invoice.payment_recorded":
		return "hat einen Zahlungseingang auf eine Rechnung verbucht."
	case "invoice.cancelled":
		return "hat eine Rechnung storniert."
	case "invoice.credit_note_created":
		return "hat eine Gutschrift erstellt."
	case "invoice.final_created":
		return "hat eine Schlussrechnung erstellt."
	case "recurring_invoice.created":
		return "hat eine wiederkehrende Rechnung eingerichtet."
	case "recurring_invoice.updated":
		return "hat eine wiederkehrende Rechnung aktualisiert."
	case "expense.created":
		return "hat einen neuen Beleg / eine Ausgabe erfasst."
	case "expense.updated":
		return "hat einen Beleg aktualisiert."
	case "expense.deleted":
		return "hat eine Ausgabe gelöscht."
	case "bank_transaction.created":
		return "hat eine Bank-Transaktion erfasst."
	case "bank_transaction.matched":
		return "hat eine Zahlung einem Beleg zugeordnet."
	case "quote.created":
		return "hat ein neues Angebot erstellt."
	case "quote.updated":
		return "hat ein Angebot bearbeitet."
	case "quote.sent":
		return "hat ein Angebot versendet."
	case "customer.created":
		return "hat einen neuen Kunden angelegt."
	case "customer.updated":
		return "hat Kundendaten aktualisiert."
	case "customer.profile_updated":
		return "hat das Kundenprofil bearbeitet."
	case "customer.payment_method_updated":
		return "hat die bevorzugte Zahlungsmethode geändert."
	case "customer.price_updated":
		return "hat einen Kundenpreis geändert."
	case "customer.archived":
		return "hat den Kunden archiviert."
	case "customer.restored":
		return "hat den Kunden wiederhergestellt."
	case "customer.imported":
		return "hat den Kunden importiert."
	case "contact.created":
		return "hat einen neuen Ansprechpartner hinzugefügt."
	case "article.created":
		return "hat einen neuen Artikel im Inventar erstellt."
	case "article.updated":
		return "hat einen Artikel bearbeitet."
	case "project.created":
		return "hat ein neues Projekt angelegt."
	case "document.uploaded":
		return "hat ein Dokument hochgeladen."
	case "letter.created":
		return "hat einen Geschäftsbrief erstellt."
	case "quote.draft_deleted":
		return "hat einen Angebotsentwurf gelöscht."
	case "customer.note_created":
		return "hat einen Eintrag in der Kontakthistorie angelegt."
	default:
		// Ohne eigenen Text: das Objekt auf Deutsch nennen, nie interne Kennungen zeigen.
		if noun, ok := activityNouns[objectType]; ok {
			return fmt.Sprintf("hat %s geändert.", noun)
		}
		return "hat einen Eintrag geändert."
	}
}

var activityNouns = map[string]string{
	"invoice":           "eine Rechnung",
	"recurring_invoice": "eine wiederkehrende Rechnung",
	"quote":             "ein Angebot",
	"customer":          "einen Kunden",
	"contact":           "einen Ansprechpartner",
	"expense":           "einen Beleg",
	"bank_transaction":  "eine Zahlung",
	"article":           "einen Artikel",
	"project":           "ein Projekt",
	"ticket":            "ein Ticket",
	"document":          "ein Dokument",
	"letter":            "einen Geschäftsbrief",
	"order":             "einen Auftrag",
	"request":           "eine Anfrage",
}
