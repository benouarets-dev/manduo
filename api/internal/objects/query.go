package objects

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// sysProp ist eine Systemeigenschaft eines Standardobjekts: Metadaten für die Oberfläche und der
// SQL-Ausdruck für Abfrage, Filter und Sortierung. Ausdrücke stammen nur aus diesem Code.
type sysProp struct {
	Field
	expr string
}

// source beschreibt, wie ein Standardobjekt als Datenbank-Ansicht abgefragt wird.
type source struct {
	from  string // FROM und JOINs; $1 ist der Mandant
	where string // feste Bedingungen
	id    string
	title string
	href  string
	// hrefSQL ersetzt href + ID, wenn ein Objekt keine eigene Detailseite hat.
	hrefSQL string
	props   []sysProp
}

func sel(key, name, expr string, options []string, labels map[string]string) sysProp {
	return sysProp{Field: Field{Key: key, Name: name, Type: "select", Options: options, Labels: labels}, expr: expr}
}

func prop(key, name, typ, expr string) sysProp {
	return sysProp{Field: Field{Key: key, Name: name, Type: typ}, expr: expr}
}

func day(expr string) string { return "to_char(" + expr + ", 'YYYY-MM-DD')" }

var sources = map[string]source{
	"customers": {
		from:  "customers c",
		where: "c.tenant_id = $1 AND c.archived_at IS NULL AND c.gdpr_erased_at IS NULL",
		id:    "c.id", title: "c.display_name", href: "/customers/",
		props: []sysProp{
			sel("kind", "Art", "c.kind", []string{"organization", "person"}, map[string]string{"organization": "Firma", "person": "Privatperson"}),
			sel("relation", "Beziehung", customers.TypeSQL, []string{"customer", "supplier", "both", "lead"},
				map[string]string{"customer": "Kunde", "supplier": "Lieferant", "both": "Kunde & Lieferant", "lead": "Interessent"}),
			prop("number", "Nummer", "text", "c.number"),
			prop("email", "E-Mail", "email", "nullif(c.email, '')"),
			prop("phone", "Telefon", "phone", "nullif(c.phone, '')"),
			prop("city", "Ort", "text", "nullif(c.city, '')"),
			prop("created", "Angelegt", "date", day("(c.created_at AT TIME ZONE 'Europe/Berlin')")),
		},
	},
	"quotes": {
		from: `quotes q
JOIN quote_revisions v ON v.tenant_id = q.tenant_id AND v.quote_id = q.id AND v.revision = q.revision
JOIN customers c ON c.tenant_id = q.tenant_id AND c.id = q.customer_id`,
		where: "q.tenant_id = $1 AND NOT app_managed()",
		id:    "q.id", title: "coalesce(nullif(v.title, ''), q.number, 'Angebot')", href: "/quotes/",
		props: []sysProp{
			sel("status", "Status", "q.status", []string{"draft", "sent", "accepted", "declined", "withdrawn"},
				map[string]string{"draft": "Entwurf", "sent": "Versendet", "accepted": "Angenommen", "declined": "Abgelehnt", "withdrawn": "Zurückgezogen"}),
			prop("customer", "Kunde", "text", "c.display_name"),
			prop("number", "Nummer", "text", "q.number"),
			sel("billing", "Abrechnung", "v.billing", []string{"fixed", "hourly"}, map[string]string{"fixed": "Festpreis", "hourly": "Nach Aufwand"}),
			prop("date", "Datum", "date", day("coalesce(v.document_date, ((coalesce(v.sent_at, q.created_at)) AT TIME ZONE 'Europe/Berlin')::date)")),
			prop("validUntil", "Gültig bis", "date", day("v.valid_until")),
		},
	},
	"invoices": {
		from:  "invoices i JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id",
		where: "i.tenant_id = $1 AND i.kind = 'invoice' AND i.removed_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed())",
		id:    "i.id", title: "coalesce(nullif(i.title, ''), nullif(i.number, ''), 'Rechnung')", href: "/invoices/",
		props: []sysProp{
			sel("status", "Status", "i.status", []string{"draft", "open", "partially_paid", "paid", "cancelled"},
				map[string]string{"draft": "Entwurf", "open": "Offen", "partially_paid": "Teilbezahlt", "paid": "Bezahlt", "cancelled": "Storniert"}),
			sel("due", "Fälligkeit", `CASE WHEN i.status IN ('open', 'partially_paid') AND i.due_date < (now() AT TIME ZONE 'Europe/Berlin')::date THEN 'overdue'
  WHEN i.status IN ('open', 'partially_paid') THEN 'pending' ELSE NULL END`, []string{"overdue", "pending"},
				map[string]string{"overdue": "Überfällig", "pending": "Noch nicht fällig"}),
			prop("customer", "Kunde", "text", "c.display_name"),
			prop("number", "Nummer", "text", "nullif(i.number, '')"),
			prop("net", "Netto", "currency", "i.net_cents"),
			prop("gross", "Brutto", "currency", "i.gross_cents"),
			prop("date", "Rechnungsdatum", "date", day("i.invoice_date")),
			prop("dueDate", "Fällig am", "date", day("i.due_date")),
		},
	},
	"orders": {
		from: `orders o
JOIN customers c ON c.tenant_id = o.tenant_id AND c.id = o.customer_id
JOIN quote_revisions v ON v.tenant_id = o.tenant_id AND v.quote_id = o.quote_id AND v.revision = o.revision`,
		where: "o.tenant_id = $1 AND NOT app_managed()",
		id:    "o.id", title: "coalesce(nullif(v.title, ''), o.number)", href: "/orders/",
		props: []sysProp{
			sel("status", "Status", "CASE WHEN o.withdrawn_at IS NOT NULL THEN 'withdrawn' ELSE o.status END",
				[]string{"active", "completed", "cancelled", "withdrawn"},
				map[string]string{"active": "Aktiv", "completed": "Abgeschlossen", "cancelled": "Storniert", "withdrawn": "Widerrufen"}),
			prop("customer", "Kunde", "text", "c.display_name"),
			prop("number", "Nummer", "text", "o.number"),
			prop("net", "Netto", "currency", "o.net_cents"),
			prop("gross", "Brutto", "currency", "o.gross_cents"),
			prop("accepted", "Angenommen am", "date", day("(o.accepted_at AT TIME ZONE 'Europe/Berlin')")),
		},
	},
	"articles": {
		from:  "articles a LEFT JOIN article_categories k ON k.tenant_id = a.tenant_id AND k.id = a.category_id",
		where: "a.tenant_id = $1 AND a.archived_at IS NULL",
		id:    "a.id", title: "a.name", href: "/articles",
		hrefSQL: "'/articles?q=' || coalesce(nullif(a.number, ''), a.name)",
		props: []sysProp{
			prop("number", "Nummer", "text", "nullif(a.number, '')"),
			// Kategorien sind je Mandant frei; die Spalten eines Boards ergeben sich aus den Daten.
			sel("category", "Kategorie", "k.name", nil, nil),
			prop("unit", "Einheit", "text", "nullif(a.unit, '')"),
			prop("price", "Preis netto", "currency", "a.price_cents"),
			prop("purchase", "Einkaufspreis", "currency", "a.purchase_price_cents"),
			sel("tax", "Umsatzsteuer", "a.tax_rate::text", []string{"1900", "700", "0"}, map[string]string{"1900": "19 %", "700": "7 %", "0": "0 %"}),
		},
	},
	"projects": {
		from:  "projects p JOIN customers c ON c.tenant_id = p.tenant_id AND c.id = p.customer_id",
		where: "p.tenant_id = $1 AND p.archived_at IS NULL",
		id:    "p.id", title: "p.title", href: "/projects/",
		props: []sysProp{
			sel("status", "Status", "p.status", []string{"open", "completed"}, map[string]string{"open": "Offen", "completed": "Abgeschlossen"}),
			prop("customer", "Kunde", "text", "c.display_name"),
			prop("number", "Nummer", "text", "p.number"),
			sel("billing", "Abrechnung", "p.billing", []string{"fixed", "hourly"}, map[string]string{"fixed": "Festpreis", "hourly": "Nach Aufwand"}),
			prop("budget", "Budget", "currency", "p.budget_cents"),
			prop("created", "Angelegt", "date", day("(p.created_at AT TIME ZONE 'Europe/Berlin')")),
		},
	},
	"tickets": {
		from: `tickets t JOIN customers c ON c.tenant_id = t.tenant_id AND c.id = t.customer_id
LEFT JOIN users u ON u.id = t.assignee_id`,
		where: "t.tenant_id = $1 AND t.archived_at IS NULL",
		id:    "t.id", title: "t.subject", href: "/tickets/",
		props: []sysProp{
			sel("status", "Status", "t.status", []string{"open", "in_progress", "waiting", "closed"},
				map[string]string{"open": "Offen", "in_progress": "In Bearbeitung", "waiting": "Wartet auf Kunden", "closed": "Erledigt"}),
			sel("priority", "Priorität", "t.priority", []string{"high", "medium", "low"}, map[string]string{"high": "Hoch", "medium": "Mittel", "low": "Niedrig"}),
			sel("type", "Art", "t.type", []string{"support", "bug", "message", "billing"},
				map[string]string{"support": "Support", "bug": "Fehler", "message": "Nachricht", "billing": "Abrechnung"}),
			prop("customer", "Kunde", "text", "c.display_name"),
			prop("assignee", "Bearbeitung", "text", "u.display_name"),
			prop("number", "Nummer", "text", "'#' || t.number"),
			prop("created", "Eingang", "date", day("(t.created_at AT TIME ZONE 'Europe/Berlin')")),
		},
	},
}

// SystemFields liefert die Systemeigenschaften eines Objekts (ohne SQL).
func SystemFields(object string) []Field {
	src, ok := sources[object]
	if !ok {
		return []Field{}
	}
	out := make([]Field, len(src.props))
	for i, p := range src.props {
		out[i] = p.Field
	}
	return out
}

// Query ist eine Abfrage für eine Datenbank-Ansicht.
type Query struct {
	Search  string        `json:"search"`
	Filters []QueryFilter `json:"filters"`
	Sorts   []QuerySort   `json:"sorts"`
	Limit   int           `json:"limit"`
	Offset  int           `json:"offset"`
}

type QueryFilter struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type QuerySort struct {
	Field string `json:"field"`
	Dir   string `json:"dir"`
}

// Record ist ein Datensatz in einer Ansicht; eigene Felder tragen das Präfix „custom.“.
type Row struct {
	ID    uuid.UUID      `json:"id"`
	Title string         `json:"title"`
	Href  string         `json:"href"`
	Props map[string]any `json:"props"`
}

// RecordPage ist das Ergebnis einer Abfrage.
type RecordPage struct {
	Items []Row `json:"items"`
	Total int   `json:"total"`
}

// QueryRecords sucht, filtert und sortiert in SQL, auch über eigene Felder.
func QueryRecords(ctx context.Context, tx pgx.Tx, a database.Actor, object string, q Query) (RecordPage, error) {
	src, ok := sources[object]
	if !ok {
		return RecordPage{}, customers.ErrNotFound
	}
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 200
	}
	if q.Offset < 0 || q.Offset > 10000 || len(q.Filters) > 20 || len(q.Sorts) > 5 || len(q.Search) > 200 {
		return RecordPage{}, invalid("query", "Die Abfrage ist zu groß.")
	}
	fields, err := Fields(ctx, tx, a, object)
	if err != nil {
		return RecordPage{}, err
	}
	custom := map[string]Field{}
	for _, f := range fields {
		custom[f.Key] = f
	}
	system := map[string]sysProp{}
	for _, p := range src.props {
		system[p.Key] = p
	}
	args := []any{a.TenantID, object}
	param := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	// expr liefert den Ausdruck eines Feldes; unbekannte Felder sind ein Fehler.
	expr := func(field string) (string, string, error) {
		if field == "title" {
			return src.title, "text", nil
		}
		if p, ok := system[field]; ok {
			return p.expr, p.Type, nil
		}
		if key, ok := strings.CutPrefix(field, "custom."); ok {
			if f, ok := custom[key]; ok {
				return "(cv.values -> " + param(key) + ")", f.Type, nil
			}
		}
		return "", "", invalid("query", "Unbekanntes Feld „%s“.", field)
	}
	text := func(e, typ string) string {
		if strings.HasPrefix(e, "(cv.values") {
			if typ == "multi_select" {
				return "(" + e + ")::text"
			}
			return "(" + strings.Replace(e, " -> ", " ->> ", 1) + ")"
		}
		return "(" + e + ")::text"
	}

	conds := []string{src.where}
	if s := strings.TrimSpace(q.Search); s != "" {
		parts := []string{src.title}
		for _, p := range src.props {
			parts = append(parts, "coalesce(("+p.expr+")::text, '')")
		}
		parts = append(parts, "coalesce(cv.values::text, '')")
		conds = append(conds, fmt.Sprintf("strpos(lower(concat_ws(' ', %s)), lower(%s)) > 0", strings.Join(parts, ", "), param(s)))
	}
	for _, f := range q.Filters {
		e, typ, err := expr(f.Field)
		if err != nil {
			return RecordPage{}, err
		}
		t := text(e, typ)
		switch f.Op {
		case "empty":
			conds = append(conds, fmt.Sprintf("(%s IS NULL OR %s IN ('', '[]', 'null'))", t, t))
		case "not_empty":
			conds = append(conds, fmt.Sprintf("(%s IS NOT NULL AND %s NOT IN ('', '[]', 'null'))", t, t))
		case "is", "is_not":
			var c string
			if typ == "multi_select" {
				c = fmt.Sprintf("coalesce((%s) ? %s, false)", e, param(f.Value))
			} else {
				c = fmt.Sprintf("coalesce(%s = %s, false)", t, param(f.Value))
			}
			if f.Op == "is_not" {
				c = "NOT " + c
			}
			conds = append(conds, c)
		case "contains":
			conds = append(conds, fmt.Sprintf("strpos(lower(coalesce(%s, '')), lower(%s)) > 0", t, param(f.Value)))
		default:
			return RecordPage{}, invalid("query", "Unbekannte Bedingung.")
		}
	}
	// Die Zählung nutzt nur die Parameter der Bedingungen, nicht die der Sortierung.
	whereArgs := len(args)
	order := []string{}
	for _, s := range q.Sorts {
		e, typ, err := expr(s.Field)
		if err != nil {
			return RecordPage{}, err
		}
		key := e
		if strings.HasPrefix(e, "(cv.values") {
			key = text(e, typ)
			if typ == "number" || typ == "currency" {
				key = "(" + key + ")::numeric"
			}
		}
		dir := "ASC"
		if s.Dir == "desc" {
			dir = "DESC"
		}
		order = append(order, key+" "+dir+" NULLS LAST")
	}
	order = append(order, src.id+" DESC")

	from := src.from + "\nLEFT JOIN object_values cv ON cv.tenant_id = $1 AND cv.object = $2 AND cv.record_id = " + src.id
	where := strings.Join(conds, " AND ")
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+from+" WHERE "+where, args[:whereArgs]...).Scan(&total); err != nil {
		return RecordPage{}, err
	}
	pairs := []string{}
	for _, p := range src.props {
		pairs = append(pairs, "'"+p.Key+"', "+p.expr)
	}
	href := "''::text"
	if src.hrefSQL != "" {
		href = src.hrefSQL
	}
	sql := fmt.Sprintf("SELECT %s, %s, jsonb_build_object(%s), cv.values, %s FROM %s WHERE %s ORDER BY %s LIMIT %d OFFSET %d",
		src.id, src.title, strings.Join(pairs, ", "), href, from, where, strings.Join(order, ", "), q.Limit, q.Offset)
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return RecordPage{}, err
	}
	defer rows.Close()
	out := RecordPage{Items: []Row{}, Total: total}
	for rows.Next() {
		var r Row
		var props map[string]any
		var values []byte
		var href string
		if err := rows.Scan(&r.ID, &r.Title, &props, &values, &href); err != nil {
			return RecordPage{}, err
		}
		r.Href = src.href + r.ID.String()
		if src.hrefSQL != "" {
			r.Href = href
		}
		r.Props = map[string]any{}
		for k, v := range props {
			if v != nil {
				r.Props[k] = v
			}
		}
		if len(values) > 0 {
			var stored map[string]any
			if json.Unmarshal(values, &stored) == nil {
				for k, v := range stored {
					if _, ok := custom[k]; ok {
						r.Props["custom."+k] = v
					}
				}
			}
		}
		out.Items = append(out.Items, r)
	}
	return out, rows.Err()
}

// queryable: Objekte mit Datenbank-Ansicht.
func Queryable(object string) bool {
	_, ok := sources[object]
	return ok && slices.ContainsFunc(standards, func(s Standard) bool { return s.Key == object })
}
