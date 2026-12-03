package printing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// CustomerMonth ist die Auswertung eines Kunden für einen Monat: gedruckte Aufträge mit Seiten,
// Porto und Gesamtpreis sowie das Guthaben.
type CustomerMonth struct {
	CustomerID   uuid.UUID `json:"customerId"`
	Customer     string    `json:"customer"`
	Jobs         int       `json:"jobs"`
	Pages        int       `json:"pages"`
	Sheets       int       `json:"sheets"`
	PostageCents int64     `json:"postageCents"`
	TotalCents   int64     `json:"totalCents"`
	// ChargedCents ist das im Monat abgebuchte Guthaben (Aufträge abzüglich Erstattungen).
	ChargedCents int64 `json:"chargedCents"`
	BalanceCents int64 `json:"balanceCents"`
}

type MonthReport struct {
	Month  string          `json:"month"`
	Items  []CustomerMonth `json:"items"`
	Totals CustomerMonth   `json:"totals"`
}

// Report wertet einen Monat (YYYY-MM, Berliner Zeit) je Kunde aus. Gezählt werden Aufträge, die
// im Monat gedruckt wurden.
func Report(ctx context.Context, tx pgx.Tx, a database.Actor, month string) (MonthReport, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return MonthReport{}, customers.ValidationError{"month": "Monat im Format JJJJ-MM angeben."}
	}
	from, to := start.Format(time.DateOnly), start.AddDate(0, 1, 0).Format(time.DateOnly)
	rows, err := tx.Query(ctx, `
WITH jobs AS (
  SELECT j.customer_id, count(*) AS jobs, sum(j.pages) AS pages, sum(j.sheets) AS sheets, sum(j.total_cents) AS total,
         coalesce(sum((SELECT sum((l->>'totalCents')::bigint) FROM jsonb_array_elements(j.quote->'lines') l
                       WHERE l->>'kind' IN ('postage', 'service'))), 0) AS postage
  FROM print_jobs j
  WHERE j.tenant_id = $1 AND j.printed_at >= ($2::date AT TIME ZONE 'Europe/Berlin') AND j.printed_at < ($3::date AT TIME ZONE 'Europe/Berlin')
  GROUP BY j.customer_id
), charged AS (
  SELECT customer_id, -sum(amount_cents) AS charged
  FROM print_credit_ledger
  WHERE tenant_id = $1 AND kind IN ('job', 'refund')
    AND created_at >= ($2::date AT TIME ZONE 'Europe/Berlin') AND created_at < ($3::date AT TIME ZONE 'Europe/Berlin')
  GROUP BY customer_id
)
SELECT c.id, c.display_name, coalesce(j.jobs, 0), coalesce(j.pages, 0), coalesce(j.sheets, 0), coalesce(j.postage, 0),
       coalesce(j.total, 0), coalesce(ch.charged, 0), coalesce(b.balance_cents, 0)
FROM customers c
LEFT JOIN jobs j ON j.customer_id = c.id
LEFT JOIN charged ch ON ch.customer_id = c.id
LEFT JOIN print_credit_balances b ON b.tenant_id = c.tenant_id AND b.customer_id = c.id
WHERE c.tenant_id = $1 AND (j.jobs IS NOT NULL OR ch.charged IS NOT NULL)
ORDER BY coalesce(j.total, 0) DESC, c.display_name`, a.TenantID, from, to)
	if err != nil {
		return MonthReport{}, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (m CustomerMonth, err error) {
		err = r.Scan(&m.CustomerID, &m.Customer, &m.Jobs, &m.Pages, &m.Sheets, &m.PostageCents, &m.TotalCents, &m.ChargedCents, &m.BalanceCents)
		return m, err
	})
	if err != nil {
		return MonthReport{}, err
	}
	out := MonthReport{Month: month, Items: items, Totals: CustomerMonth{Customer: "Summe"}}
	if out.Items == nil {
		out.Items = []CustomerMonth{}
	}
	for _, m := range items {
		out.Totals.Jobs += m.Jobs
		out.Totals.Pages += m.Pages
		out.Totals.Sheets += m.Sheets
		out.Totals.PostageCents += m.PostageCents
		out.Totals.TotalCents += m.TotalCents
		out.Totals.ChargedCents += m.ChargedCents
		out.Totals.BalanceCents += m.BalanceCents
	}
	return out, nil
}

// ReportCSV ist die Auswertung als CSV (Semikolon, deutsche Beträge) für Excel.
func ReportCSV(r MonthReport) []byte {
	var b strings.Builder
	b.WriteString("\ufeffKunde;Aufträge;Seiten;Blätter;Porto (EUR);Gesamt (EUR);Abgebucht (EUR);Guthaben (EUR)\n")
	eur := func(c int64) string { return strings.Replace(fmt.Sprintf("%.2f", float64(c)/100), ".", ",", 1) }
	row := func(m CustomerMonth) {
		name := strings.ReplaceAll(m.Customer, `"`, `""`)
		fmt.Fprintf(&b, "\"%s\";%d;%d;%d;%s;%s;%s;%s\n", name, m.Jobs, m.Pages, m.Sheets,
			eur(m.PostageCents), eur(m.TotalCents), eur(m.ChargedCents), eur(m.BalanceCents))
	}
	for _, m := range r.Items {
		row(m)
	}
	row(r.Totals)
	return []byte(b.String())
}
