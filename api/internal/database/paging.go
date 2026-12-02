package database

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Paging wählt eine Seite: über einen Cursor (stabil bei Änderungen) oder einen Versatz.
type Paging struct {
	Cursor *uuid.UUID
	Offset int
	Limit  int
	// Search und Filter wirken nur, soweit die Liste sie kennt.
	Search string
	Filter map[string]string
}

type List[T any] struct {
	Items      []T        `json:"items"`
	NextCursor *uuid.UUID `json:"nextCursor"`
	Total      int        `json:"total"`
}

// PageQuery beschreibt eine Liste. In After steht %d für den Parameter des Cursors.
type PageQuery struct {
	Select string
	After  string
	Order  string
	// Search sind die durchsuchten Ausdrücke, Filters je Name ein Ausdruck, der einen Text liefert.
	Search  []string
	Filters map[string]string
	// SearchPredicate ergänzt die Suche um eine Bedingung. %d bezeichnet den Suchparameter.
	SearchPredicate string
	// Defaults gelten, wenn ein Filter fehlt; "all" hebt sie auf.
	Defaults map[string]string
}

// conditions ergänzt Suche und Filter. Ausdrücke stammen aus dem Code, Werte sind immer Parameter.
func conditions(p Paging, q PageQuery, args []any) (string, []any) {
	sql := q.Select
	if p.Search != "" && (len(q.Search) > 0 || q.SearchPredicate != "") {
		args = append(args, p.Search)
		parts := make([]string, len(q.Search))
		for i, expr := range q.Search {
			parts[i] = fmt.Sprintf("strpos(lower(%s), lower($%d)) > 0", expr, len(args))
		}
		if q.SearchPredicate != "" {
			parts = append(parts, fmt.Sprintf(q.SearchPredicate, len(args)))
		}
		sql += " AND (" + strings.Join(parts, " OR ") + ")"
	}
	for _, name := range slices.Sorted(maps.Keys(q.Filters)) {
		value := p.Filter[name]
		if value == "" {
			value = q.Defaults[name]
		}
		if value == "" || value == "all" {
			continue
		}
		args = append(args, strings.Split(value, ","))
		sql += fmt.Sprintf(" AND (%s) = ANY($%d::text[])", q.Filters[name], len(args))
	}
	return sql, args
}

// SelectPage liest eine Seite und die Gesamtzahl. ID liefert den Cursor eines Eintrags.
func SelectPage[T any](ctx context.Context, tx pgx.Tx, p Paging, q PageQuery, args []any, scan pgx.RowToFunc[T], id func(T) uuid.UUID) (List[T], error) {
	var list List[T]
	q.Select, args = conditions(p, q, args)
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (`+q.Select+`) s`, args...).Scan(&list.Total); err != nil {
		return list, err
	}
	sql := q.Select
	if p.Cursor != nil {
		args = append(args, *p.Cursor)
		sql += " AND " + fmt.Sprintf(q.After, len(args))
	}
	args = append(args, p.Limit+1, p.Offset)
	sql += fmt.Sprintf(" ORDER BY %s LIMIT $%d OFFSET $%d", q.Order, len(args)-1, len(args))
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return list, err
	}
	if list.Items, err = pgx.CollectRows(rows, scan); err != nil {
		return list, err
	}
	if len(list.Items) > p.Limit {
		list.Items = list.Items[:p.Limit]
		if q.After != "" {
			next := id(list.Items[p.Limit-1])
			list.NextCursor = &next
		}
	}
	return list, nil
}
