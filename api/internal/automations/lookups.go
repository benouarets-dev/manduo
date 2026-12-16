package automations

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// LookupItem ist ein Eintrag für Auswahllisten im Flow-Editor.
type LookupItem struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Sublabel string `json:"sublabel,omitempty"`
}

// ErrUnknownLookup meldet eine Liste, die Manduo nicht kennt.
var ErrUnknownLookup = errors.New("unknown lookup")

const lookupLimit = 25

// Lookups nennt die Listen, auf die ParamSpec.Lookup verweisen darf.
var lookups = map[string]string{
	"customers": `SELECT c.id::text, c.display_name, concat_ws(' · ', nullif(c.email, ''), nullif(c.city, ''))
FROM customers c
WHERE c.tenant_id = $1 AND (cardinality($3::text[]) > 0 OR c.archived_at IS NULL)
  AND (cardinality($3::text[]) = 0 OR c.id::text = ANY($3))
  AND ($2 = '' OR c.display_name ILIKE '%' || $2 || '%' OR c.email ILIKE '%' || $2 || '%')
ORDER BY c.display_name, c.id LIMIT $4`,
	"projects": `SELECT p.id::text, p.number || ' · ' || p.title, c.display_name
FROM projects p JOIN customers c ON c.tenant_id = p.tenant_id AND c.id = p.customer_id
WHERE p.tenant_id = $1 AND (cardinality($3::text[]) > 0 OR p.status = 'open')
  AND (cardinality($3::text[]) = 0 OR p.id::text = ANY($3))
  AND ($2 = '' OR p.title ILIKE '%' || $2 || '%' OR p.number ILIKE '%' || $2 || '%' OR c.display_name ILIKE '%' || $2 || '%')
ORDER BY p.created_at DESC, p.id LIMIT $4`,
	"tickets": `SELECT t.id::text, t.number || ' · ' || t.subject, c.display_name
FROM tickets t JOIN customers c ON c.tenant_id = t.tenant_id AND c.id = t.customer_id
WHERE t.tenant_id = $1 AND (cardinality($3::text[]) > 0 OR (t.archived_at IS NULL AND t.status <> 'closed'))
  AND (cardinality($3::text[]) = 0 OR t.id::text = ANY($3))
  AND ($2 = '' OR t.subject ILIKE '%' || $2 || '%' OR t.number ILIKE '%' || $2 || '%' OR c.display_name ILIKE '%' || $2 || '%')
ORDER BY t.created_at DESC, t.id LIMIT $4`,
	"crm_tables": `SELECT t.key, coalesce(nullif(t.definition->>'name', ''), t.key), t.package_key
FROM crm_tables t
WHERE t.tenant_id = $1 AND t.key NOT IN ('customers', 'quotes', 'orders', 'invoices')
  AND (cardinality($3::text[]) = 0 OR t.key = ANY($3))
  AND ($2 = '' OR t.key ILIKE '%' || $2 || '%' OR t.definition->>'name' ILIKE '%' || $2 || '%')
ORDER BY 2, 1 LIMIT $4`,
}

// Lookup sucht Einträge einer Liste oder löst mit ids gespeicherte Werte in Namen auf.
// Sichtbarkeit regeln die RLS-Policies der jeweiligen Tabellen.
func Lookup(ctx context.Context, tx pgx.Tx, a database.Actor, kind, search string, ids []string) ([]LookupItem, error) {
	query, ok := lookups[kind]
	if !ok {
		return nil, ErrUnknownLookup
	}
	search = strings.TrimSpace(search)
	if len([]rune(search)) > 100 {
		search = string([]rune(search)[:100])
	}
	// Platzhalter aus der Eingabe gelten wörtlich.
	search = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !strings.Contains(id, "{{") {
			clean = append(clean, id)
		}
	}
	if len(ids) > 0 && len(clean) == 0 {
		return []LookupItem{}, nil
	}
	if len(clean) > lookupLimit {
		clean = clean[:lookupLimit]
	}
	rows, err := tx.Query(ctx, query, a.TenantID, search, clean, lookupLimit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (LookupItem, error) {
		var item LookupItem
		return item, row.Scan(&item.ID, &item.Label, &item.Sublabel)
	})
	if items == nil {
		items = []LookupItem{}
	}
	return items, err
}
