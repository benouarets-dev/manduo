// Package reporting stellt eigene Dashboards und eine feste Liste auswertbarer Kennzahlen bereit.
// Nutzer wählen nur Kennzahl und Zeitraum aus; SQL entsteht ausschließlich hier.
package reporting

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrUnknownMetric = errors.New("unknown metric")
	ErrInvalidRange  = errors.New("invalid range")
	ErrInvalid       = errors.New("invalid dashboard")
)

// Kind beschreibt die Form des Ergebnisses: Zeitreihe, Kategorien oder Einzelwert.
type Kind string

const (
	KindSeries     Kind = "series"
	KindCategories Kind = "categories"
	KindValue      Kind = "value"
)

// Unit bestimmt die Darstellung der Werte in der Oberfläche.
type Unit string

const (
	UnitCents   Unit = "cents"
	UnitCount   Unit = "count"
	UnitMinutes Unit = "minutes"
)

// Metric ist eine auswählbare Kennzahl der festen Liste.
type Metric struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
	Kind        Kind   `json:"kind"`
	Unit        Unit   `json:"unit"`
	// TimeBound ist false bei Stichtagswerten wie offenen Forderungen.
	TimeBound bool `json:"timeBound"`
	query     func(ctx context.Context, tx pgx.Tx, a database.Actor, w window) ([]Point, error)
}

// Point ist ein Wert einer Zeitreihe (Key = ISO-Datum des Abschnitts) oder einer Kategorie.
type Point struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value int64  `json:"value"`
}

// Result ist die Antwort einer Abfrage.
type Result struct {
	Metric      string  `json:"metric"`
	Kind        Kind    `json:"kind"`
	Unit        Unit    `json:"unit"`
	Range       string  `json:"range"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Granularity string  `json:"granularity"`
	Points      []Point `json:"points"`
	Total       int64   `json:"total"`
}

// Ranges sind die erlaubten Zeiträume.
var Ranges = []string{"7d", "30d", "90d", "6m", "12m", "ytd", "last_year"}

type window struct {
	from, to time.Time // Kalendertage in Europe/Berlin, beide inklusive
	bucket   string    // day, week oder month
}

var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}()

func resolveRange(r string, now time.Time) (window, error) {
	n := now.In(berlin)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, berlin)
	month := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, berlin)
	switch r {
	case "7d":
		return window{today.AddDate(0, 0, -6), today, "day"}, nil
	case "30d":
		return window{today.AddDate(0, 0, -29), today, "day"}, nil
	case "90d":
		return window{today.AddDate(0, 0, -89), today, "week"}, nil
	case "6m":
		return window{month.AddDate(0, -5, 0), today, "month"}, nil
	case "12m":
		return window{month.AddDate(0, -11, 0), today, "month"}, nil
	case "ytd":
		return window{time.Date(n.Year(), 1, 1, 0, 0, 0, 0, berlin), today, "month"}, nil
	case "last_year":
		return window{time.Date(n.Year()-1, 1, 1, 0, 0, 0, 0, berlin), time.Date(n.Year()-1, 12, 31, 0, 0, 0, 0, berlin), "month"}, nil
	}
	return window{}, ErrInvalidRange
}

// ValidRange meldet, ob r ein erlaubter Zeitraum ist.
func ValidRange(r string) bool {
	_, err := resolveRange(r, time.Now())
	return err == nil
}

func truncate(t time.Time, bucket string) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, berlin)
	switch bucket {
	case "month":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, berlin)
	case "week": // ISO-Woche beginnt am Montag, wie date_trunc('week').
		offset := (int(t.Weekday()) + 6) % 7
		return t.AddDate(0, 0, -offset)
	}
	return t
}

func (w window) buckets() []time.Time {
	var out []time.Time
	for cur := truncate(w.from, w.bucket); !cur.After(w.to); {
		out = append(out, cur)
		switch w.bucket {
		case "month":
			cur = cur.AddDate(0, 1, 0)
		case "week":
			cur = cur.AddDate(0, 0, 7)
		default:
			cur = cur.AddDate(0, 0, 1)
		}
	}
	return out
}

func (w window) args(a database.Actor) []any {
	return []any{a.TenantID, w.from.Format(time.DateOnly), w.to.Format(time.DateOnly), w.bucket}
}

// series füllt alle Abschnitte des Zeitraums, auch solche ohne Werte.
// Die Abfrage liefert (Abschnitt date, Wert bigint) mit $1 Mandant, $2 von, $3 bis, $4 Abschnittsgröße.
func series(sql string) func(context.Context, pgx.Tx, database.Actor, window) ([]Point, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, w window) ([]Point, error) {
		rows, err := tx.Query(ctx, sql, w.args(a)...)
		if err != nil {
			return nil, err
		}
		values := map[string]int64{}
		for rows.Next() {
			var bucket time.Time
			var v int64
			if err := rows.Scan(&bucket, &v); err != nil {
				rows.Close()
				return nil, err
			}
			values[bucket.Format(time.DateOnly)] += v
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		points := []Point{}
		for _, b := range w.buckets() {
			key := b.Format(time.DateOnly)
			points = append(points, Point{Key: key, Label: key, Value: values[key]})
		}
		return points, nil
	}
}

// categories liefert (Schlüssel text, Bezeichnung text, Wert bigint) in der Reihenfolge der Abfrage.
func categories(sql string, labels map[string]string) func(context.Context, pgx.Tx, database.Actor, window) ([]Point, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, w window) ([]Point, error) {
		rows, err := tx.Query(ctx, sql, w.args(a)...)
		if err != nil {
			return nil, err
		}
		points := []Point{}
		for rows.Next() {
			var p Point
			if err := rows.Scan(&p.Key, &p.Label, &p.Value); err != nil {
				rows.Close()
				return nil, err
			}
			if l, ok := labels[p.Key]; ok {
				p.Label = l
			}
			points = append(points, p)
		}
		return points, rows.Err()
	}
}

// value liefert genau einen Wert.
func value(sql, label string) func(context.Context, pgx.Tx, database.Actor, window) ([]Point, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, w window) ([]Point, error) {
		var v int64
		if err := tx.QueryRow(ctx, sql, w.args(a)...).Scan(&v); err != nil {
			return nil, err
		}
		return []Point{{Key: "value", Label: label, Value: v}}, nil
	}
}

// Rechnungen, die als Umsatz zählen; entspricht dem Finanz-Dashboard.
const revenueInvoices = `
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status NOT IN ('draft', 'cancelled')
  AND i.type <> 'cancellation'
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date`

const revenueNet = `(i.net_cents - COALESCE((i.final_settlement->>'deductedNetCents')::bigint, 0))`

const bookedExpenses = `
FROM expenses e
WHERE e.tenant_id = $1
  AND e.status <> 'draft'
  AND e.expense_date BETWEEN $2::date AND $3::date`

const openInvoices = `
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status IN ('open', 'partially_paid')
  AND i.type NOT IN ('cancellation', 'credit_note')
  AND i.gross_cents > i.paid_cents
  AND (c.source = 'sevdesk' OR NOT app_managed())`

// Dauer eines abgeschlossenen Zeiteintrags in Minuten.
const bookedMinutes = `GREATEST(0, EXTRACT(EPOCH FROM (t.ended_at - t.started_at)) / 60)::bigint`

var metrics = []Metric{
	{
		ID: "revenue_by_period", Label: "Umsatz (netto)", Group: "Finanzen", Kind: KindSeries, Unit: UnitCents, TimeBound: true,
		Description: "Netto-Umsatz aus gestellten Rechnungen je Zeitabschnitt.",
		query:       series(`SELECT date_trunc($4::text, i.invoice_date::timestamp)::date, COALESCE(SUM(` + revenueNet + `), 0)::bigint` + revenueInvoices + ` GROUP BY 1`),
	},
	{
		ID: "expenses_by_period", Label: "Ausgaben (netto)", Group: "Finanzen", Kind: KindSeries, Unit: UnitCents, TimeBound: true,
		Description: "Netto-Ausgaben aus erfassten Belegen je Zeitabschnitt.",
		query:       series(`SELECT date_trunc($4::text, e.expense_date::timestamp)::date, COALESCE(SUM(e.net_cents), 0)::bigint` + bookedExpenses + ` AND e.voucher_type = 'expense' GROUP BY 1`),
	},
	{
		ID: "profit_by_period", Label: "Ergebnis (netto)", Group: "Finanzen", Kind: KindSeries, Unit: UnitCents, TimeBound: true,
		Description: "Umsatz abzüglich Ausgaben je Zeitabschnitt.",
		query: series(`
SELECT date_trunc($4::text, i.invoice_date::timestamp)::date, COALESCE(SUM(` + revenueNet + `), 0)::bigint` + revenueInvoices + ` GROUP BY 1
UNION ALL
SELECT date_trunc($4::text, e.expense_date::timestamp)::date,
       COALESCE(SUM(CASE WHEN e.voucher_type = 'income' THEN e.net_cents ELSE -e.net_cents END), 0)::bigint` + bookedExpenses + ` GROUP BY 1`),
	},
	{
		ID: "revenue_total", Label: "Umsatz gesamt (netto)", Group: "Finanzen", Kind: KindValue, Unit: UnitCents, TimeBound: true,
		Description: "Summe des Netto-Umsatzes im Zeitraum.",
		query:       value(`SELECT COALESCE(SUM(`+revenueNet+`), 0)::bigint`+revenueInvoices+` AND $4::text IS NOT NULL`, "Umsatz"),
	},
	{
		ID: "expenses_total", Label: "Ausgaben gesamt (netto)", Group: "Finanzen", Kind: KindValue, Unit: UnitCents, TimeBound: true,
		Description: "Summe der Netto-Ausgaben im Zeitraum.",
		query:       value(`SELECT COALESCE(SUM(e.net_cents), 0)::bigint`+bookedExpenses+` AND e.voucher_type = 'expense' AND $4::text IS NOT NULL`, "Ausgaben"),
	},
	{
		ID: "open_receivables", Label: "Offene Forderungen", Group: "Finanzen", Kind: KindValue, Unit: UnitCents,
		Description: "Ausstehender Bruttobetrag aller offenen Rechnungen (Stichtag heute).",
		query:       value(`SELECT COALESCE(SUM(i.gross_cents - i.paid_cents), 0)::bigint`+openInvoices+` AND $2::date IS NOT NULL AND $3::date IS NOT NULL AND $4::text IS NOT NULL`, "Offen"),
	},
	{
		ID: "overdue_receivables", Label: "Überfällige Forderungen", Group: "Finanzen", Kind: KindValue, Unit: UnitCents,
		Description: "Ausstehender Bruttobetrag überfälliger Rechnungen (Stichtag heute).",
		query: value(`SELECT COALESCE(SUM(i.gross_cents - i.paid_cents), 0)::bigint`+openInvoices+`
  AND i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date
  AND $2::date IS NOT NULL AND $3::date IS NOT NULL AND $4::text IS NOT NULL`, "Überfällig"),
	},
	{
		ID: "receivables_by_age", Label: "Forderungen nach Fälligkeit", Group: "Finanzen", Kind: KindCategories, Unit: UnitCents,
		Description: "Offene Forderungen gruppiert nach Tagen über Fälligkeit (Stichtag heute).",
		query: categories(`
SELECT bucket, bucket, COALESCE(SUM(amount), 0)::bigint FROM (
  SELECT i.gross_cents - i.paid_cents AS amount,
         CASE
           WHEN i.due_date IS NULL OR i.due_date >= (now() AT TIME ZONE 'Europe/Berlin')::date THEN '0_not_due'
           WHEN (now() AT TIME ZONE 'Europe/Berlin')::date - i.due_date <= 30 THEN '1_30'
           WHEN (now() AT TIME ZONE 'Europe/Berlin')::date - i.due_date <= 60 THEN '2_60'
           ELSE '3_more'
         END AS bucket`+openInvoices+`
    AND $2::date IS NOT NULL AND $3::date IS NOT NULL AND $4::text IS NOT NULL
) t GROUP BY 1 ORDER BY 1`, map[string]string{
			"0_not_due": "Nicht fällig", "1_30": "1–30 Tage", "2_60": "31–60 Tage", "3_more": "Über 60 Tage",
		}),
	},
	{
		ID: "invoices_by_status", Label: "Rechnungen nach Status", Group: "Finanzen", Kind: KindCategories, Unit: UnitCount, TimeBound: true,
		Description: "Anzahl der Rechnungen im Zeitraum je Status.",
		query: categories(`
SELECT CASE WHEN i.status IN ('open', 'partially_paid') AND i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date THEN 'overdue' ELSE i.status END,
       '', COUNT(*)::bigint
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1 AND i.kind = 'invoice' AND i.removed_at IS NULL
  AND (c.source = 'sevdesk' OR NOT app_managed())
  AND i.invoice_date BETWEEN $2::date AND $3::date AND $4::text IS NOT NULL
GROUP BY 1 ORDER BY 3 DESC`, map[string]string{
			"draft": "Entwurf", "open": "Offen", "partially_paid": "Teilweise bezahlt", "paid": "Bezahlt", "cancelled": "Storniert", "overdue": "Überfällig",
		}),
	},
	{
		ID: "top_customers", Label: "Top-Kunden nach Umsatz", Group: "Finanzen", Kind: KindCategories, Unit: UnitCents, TimeBound: true,
		Description: "Die zehn umsatzstärksten Kunden im Zeitraum (netto).",
		query: categories(`
SELECT i.customer_id::text, c.display_name, COALESCE(SUM(`+revenueNet+`), 0)::bigint`+revenueInvoices+` AND $4::text IS NOT NULL
GROUP BY 1, 2 HAVING SUM(`+revenueNet+`) > 0 ORDER BY 3 DESC LIMIT 10`, nil),
	},
	{
		ID: "expenses_by_category", Label: "Ausgaben nach Kategorie", Group: "Finanzen", Kind: KindCategories, Unit: UnitCents, TimeBound: true,
		Description: "Netto-Ausgaben im Zeitraum je Kategorie.",
		query: categories(`
SELECT e.category, e.category, COALESCE(SUM(e.net_cents), 0)::bigint`+bookedExpenses+` AND e.voucher_type = 'expense' AND $4::text IS NOT NULL
GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 12`, nil),
	},
	{
		ID: "quotes_by_status", Label: "Angebote nach Status", Group: "Vertrieb", Kind: KindCategories, Unit: UnitCount, TimeBound: true,
		Description: "Im Zeitraum angelegte Angebote je Status.",
		query: categories(`
SELECT q.status, '', COUNT(*)::bigint FROM quotes q
WHERE q.tenant_id = $1 AND (q.created_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date AND $4::text IS NOT NULL
GROUP BY 1 ORDER BY 3 DESC`, map[string]string{
			"draft": "Entwurf", "sent": "Versendet", "accepted": "Angenommen", "declined": "Abgelehnt", "withdrawn": "Zurückgezogen",
		}),
	},
	{
		ID: "new_customers_by_period", Label: "Neue Kontakte", Group: "Vertrieb", Kind: KindSeries, Unit: UnitCount, TimeBound: true,
		Description: "Neu angelegte Kontakte je Zeitabschnitt.",
		query: series(`
SELECT date_trunc($4::text, c.created_at AT TIME ZONE 'Europe/Berlin')::date, COUNT(*)::bigint FROM customers c
WHERE c.tenant_id = $1 AND (c.created_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date
GROUP BY 1`),
	},
	{
		ID: "bookings_by_period", Label: "Terminbuchungen", Group: "Termine", Kind: KindSeries, Unit: UnitCount, TimeBound: true,
		Description: "Bestätigte und angefragte Termine je Zeitabschnitt (nach Termindatum).",
		query: series(`
SELECT date_trunc($4::text, b.starts_at AT TIME ZONE 'Europe/Berlin')::date, COUNT(*)::bigint FROM bookings b
WHERE b.tenant_id = $1 AND b.status <> 'cancelled'
  AND (b.starts_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date
GROUP BY 1`),
	},
	{
		ID: "time_by_period", Label: "Erfasste Zeit", Group: "Projekte", Kind: KindSeries, Unit: UnitMinutes, TimeBound: true,
		Description: "Erfasste Arbeitszeit je Zeitabschnitt.",
		query: series(`
SELECT date_trunc($4::text, t.started_at AT TIME ZONE 'Europe/Berlin')::date, COALESCE(SUM(` + bookedMinutes + `), 0)::bigint FROM time_entries t
WHERE t.tenant_id = $1 AND t.deleted_at IS NULL AND t.ended_at IS NOT NULL
  AND (t.started_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date
GROUP BY 1`),
	},
	{
		ID: "time_by_project", Label: "Zeit nach Projekt", Group: "Projekte", Kind: KindCategories, Unit: UnitMinutes, TimeBound: true,
		Description: "Erfasste Arbeitszeit im Zeitraum je Projekt (Top 10).",
		query: categories(`
SELECT p.id::text, p.title, COALESCE(SUM(`+bookedMinutes+`), 0)::bigint FROM time_entries t
JOIN projects p ON p.tenant_id = t.tenant_id AND p.id = t.project_id
WHERE t.tenant_id = $1 AND t.deleted_at IS NULL AND t.ended_at IS NOT NULL
  AND (t.started_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date AND $4::text IS NOT NULL
GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 10`, nil),
	},
	{
		ID: "tickets_by_status", Label: "Tickets nach Status", Group: "Support", Kind: KindCategories, Unit: UnitCount, TimeBound: true,
		Description: "Im Zeitraum eröffnete Tickets je Status.",
		query: categories(`
SELECT t.status, '', COUNT(*)::bigint FROM tickets t
WHERE t.tenant_id = $1 AND (t.created_at AT TIME ZONE 'Europe/Berlin')::date BETWEEN $2::date AND $3::date AND $4::text IS NOT NULL
GROUP BY 1 ORDER BY 3 DESC`, map[string]string{
			"open": "Offen", "in_progress": "In Bearbeitung", "waiting": "Wartend", "closed": "Geschlossen",
		}),
	},
}

// Metrics liefert die Liste aller auswählbaren Kennzahlen.
func Metrics() []Metric { return metrics }

func findMetric(id string) (Metric, bool) {
	for _, m := range metrics {
		if m.ID == id {
			return m, true
		}
	}
	return Metric{}, false
}

// Query wertet eine Kennzahl der festen Liste für einen Zeitraum aus.
func Query(ctx context.Context, tx pgx.Tx, a database.Actor, metricID, rangeID string) (Result, error) {
	m, ok := findMetric(metricID)
	if !ok {
		return Result{}, ErrUnknownMetric
	}
	w, err := resolveRange(rangeID, time.Now())
	if err != nil {
		return Result{}, err
	}
	points, err := m.query(ctx, tx, a, w)
	if err != nil {
		return Result{}, err
	}
	var total int64
	for _, p := range points {
		total += p.Value
	}
	return Result{
		Metric:      m.ID,
		Kind:        m.Kind,
		Unit:        m.Unit,
		Range:       rangeID,
		From:        w.from.Format(time.DateOnly),
		To:          w.to.Format(time.DateOnly),
		Granularity: w.bucket,
		Points:      points,
		Total:       total,
	}, nil
}
