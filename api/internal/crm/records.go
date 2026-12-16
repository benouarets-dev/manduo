package crm

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrConflict = errors.New("crm record version conflict")
var ErrReferenced = errors.New("crm record still referenced")

type Choice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type Record struct {
	ID        uuid.UUID         `json:"id"`
	Name      string            `json:"name"`
	Version   int               `json:"version"`
	Values    map[string]any    `json:"values"`
	Relations map[string]Choice `json:"relations"`
}

type RecordInput struct {
	Name    string         `json:"name"`
	Version int            `json:"version"`
	Values  map[string]any `json:"values"`
}

type RelatedRecord struct {
	Choice
	TableKey  string `json:"tableKey"`
	TableName string `json:"tableName"`
}

const recordSelect = `
SELECT r.id, r.name, r.version, r.values,
  coalesce((
    SELECT jsonb_object_agg(l.field_key, jsonb_build_object(
      'id', coalesce(c.id, target.id, quote.id, sale.id, invoice.id),
      'name', coalesce(c.display_name, target.name,
        CASE WHEN quote.id IS NOT NULL THEN concat_ws(' · ', nullif(quote.number, ''), qv.title) END,
        CASE WHEN sale.id IS NOT NULL THEN concat_ws(' · ', sale.number, sv.title) END,
        CASE WHEN invoice.id IS NOT NULL THEN concat_ws(' · ', nullif(invoice.number, ''), invoice.title) END)))
    FROM crm_record_relations l
    LEFT JOIN customers c ON c.tenant_id = l.tenant_id AND c.id = l.customer_id
      AND (c.source = 'sevdesk' OR NOT app_managed())
    LEFT JOIN crm_records target ON target.tenant_id = l.tenant_id
      AND target.table_key = l.target_table AND target.id = l.target_id
    LEFT JOIN quotes quote ON (quote.tenant_id, quote.id) = (l.tenant_id, l.quote_id) AND NOT app_managed()
    LEFT JOIN quote_revisions qv ON (qv.tenant_id, qv.quote_id, qv.revision) = (quote.tenant_id, quote.id, quote.revision)
    LEFT JOIN orders sale ON (sale.tenant_id, sale.id) = (l.tenant_id, l.order_id) AND NOT app_managed()
    LEFT JOIN quote_revisions sv ON (sv.tenant_id, sv.quote_id, sv.revision) = (sale.tenant_id, sale.quote_id, sale.revision)
    LEFT JOIN invoices invoice ON (invoice.tenant_id, invoice.id) = (l.tenant_id, l.invoice_id)
      AND (invoice.kind = 'quote' OR $3::boolean) AND invoice.removed_at IS NULL
      AND (NOT app_managed() OR EXISTS (
        SELECT 1 FROM customers billed WHERE (billed.tenant_id, billed.id) = (invoice.tenant_id, invoice.customer_id)
          AND billed.source = 'sevdesk'
      ))
    WHERE l.tenant_id = r.tenant_id AND l.table_key = r.table_key AND l.record_id = r.id
      AND coalesce(c.id, target.id, quote.id, sale.id, invoice.id) IS NOT NULL
  ), '{}'::jsonb)
FROM crm_records r WHERE r.tenant_id = $1 AND r.table_key = $2`

func scanRecord(row pgx.Row) (out Record, err error) {
	err = row.Scan(&out.ID, &out.Name, &out.Version, &out.Values, &out.Relations)
	return out, err
}

func ListRecords(ctx context.Context, tx pgx.Tx, a database.Actor, key string, p database.Paging) (database.List[Record], error) {
	if _, err := GetTable(ctx, tx, a, key); err != nil {
		return database.List[Record]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: recordSelect, After: "r.id < $%d", Order: "r.id DESC",
		Search: []string{"r.name", "r.values::text", "r.id::text"},
	}, []any{a.TenantID, key, canSeeInvoices(a)}, func(row pgx.CollectableRow) (Record, error) {
		return scanRecord(row)
	}, func(r Record) uuid.UUID { return r.ID })
}

func RelatedToCustomer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) ([]RelatedRecord, error) {
	if _, err := customers.Get(ctx, tx, a, id); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT DISTINCT r.id, r.name, t.key, t.definition->>'name'
FROM crm_record_relations l
JOIN crm_records r ON (r.tenant_id, r.table_key, r.id) = (l.tenant_id, l.table_key, l.record_id)
JOIN crm_tables t ON (t.tenant_id, t.key) = (r.tenant_id, r.table_key)
WHERE l.tenant_id = $1 AND l.customer_id = $2
ORDER BY r.id DESC
LIMIT 100`, a.TenantID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (out RelatedRecord, err error) {
		err = row.Scan(&out.ID, &out.Name, &out.TableKey, &out.TableName)
		return out, err
	})
}

func Choices(ctx context.Context, tx pgx.Tx, a database.Actor, key string, p database.Paging) ([]Choice, error) {
	out := []Choice{}
	if key == customerTable {
		items, err := customers.List(ctx, tx, a, p)
		for _, customer := range items.Items {
			out = append(out, Choice{ID: customer.ID, Name: customer.DisplayName})
		}
		return out, err
	}
	if _, ok := documentTargets[key]; ok {
		return documentChoices(ctx, tx, a, key, p)
	}
	if _, err := GetTable(ctx, tx, a, key); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT id, name FROM crm_records
WHERE tenant_id = $1 AND table_key = $2 AND strpos(lower(name), lower($3)) > 0
ORDER BY id DESC LIMIT $4`, a.TenantID, key, strings.TrimSpace(p.Search), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (out Choice, err error) {
		err = row.Scan(&out.ID, &out.Name)
		return out, err
	})
}

func fieldsForRecord(table Table, in RecordInput, showInvoices bool) (map[string]any, map[string]uuid.UUID, error) {
	values := make(map[string]any)
	relations := make(map[string]uuid.UUID)
	known := make(map[string]bool)
	for _, field := range table.Fields {
		known[field.Key] = true
		value := in.Values[field.Key]
		if field.Type == "relation" && field.Target == invoiceTable && !showInvoices {
			if value != nil && value != "" {
				return nil, nil, invalid("Keine Berechtigung für das Rechnungsfeld %q.", field.Name)
			}
			continue
		}
		if value == nil || value == "" {
			if field.Required {
				return nil, nil, invalid("Das Feld %q ist erforderlich.", field.Name)
			}
			continue
		}
		if field.Type == "relation" {
			raw, ok := value.(string)
			id, err := uuid.Parse(raw)
			if !ok || err != nil || id == uuid.Nil {
				return nil, nil, invalid("Ungültige Relation in %q.", field.Name)
			}
			relations[field.Key] = id
		} else {
			if !validValue(field, value) {
				return nil, nil, invalid("Ungültiger Wert für %q.", field.Name)
			}
			values[field.Key] = value
		}
	}
	for field := range in.Values {
		if !known[field] {
			return nil, nil, invalid("Unbekanntes Feld %q.", field)
		}
	}
	return values, relations, nil
}

func validValue(field Field, value any) bool {
	switch field.Type {
	case "text":
		v, ok := value.(string)
		return ok && validLabel(v, 5000)
	case "number":
		_, ok := value.(float64)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "select":
		v, ok := value.(string)
		return ok && slices.Contains(field.Options, v)
	case "date":
		v, ok := value.(string)
		date, err := time.Parse(time.DateOnly, v)
		return ok && err == nil && date.Year() >= 1 && date.Year() <= 9999
	default:
		return false
	}
}

func SaveRecord(ctx context.Context, tx pgx.Tx, a database.Actor, key string, id uuid.UUID, in RecordInput) (Record, error) {
	table, err := GetTable(ctx, tx, a, key)
	if err != nil {
		return Record{}, err
	}
	if !validLabel(in.Name, 200) {
		return Record{}, invalid("Ein Name mit höchstens 200 Zeichen ist erforderlich.")
	}
	showInvoices := canSeeInvoices(a)
	if id == uuid.Nil && !showInvoices && slices.ContainsFunc(table.Fields, func(field Field) bool {
		return field.Type == "relation" && field.Target == invoiceTable && field.Required
	}) {
		return Record{}, invalid("Für diese Tabelle muss eine Rechnung ausgewählt werden.")
	}
	values, relations, err := fieldsForRecord(table, in, showInvoices)
	if err != nil {
		return Record{}, err
	}
	body, err := json.Marshal(values)
	if err != nil {
		return Record{}, err
	}

	created := id == uuid.Nil
	if created {
		err = tx.QueryRow(ctx, `
INSERT INTO crm_records (tenant_id, table_key, name, values) VALUES ($1, $2, $3, $4::jsonb) RETURNING id`,
			a.TenantID, key, strings.TrimSpace(in.Name), body).Scan(&id)
	} else {
		var currentVersion int
		err = tx.QueryRow(ctx, `
SELECT version FROM crm_records WHERE tenant_id = $1 AND table_key = $2 AND id = $3 FOR UPDATE`,
			a.TenantID, key, id).Scan(&currentVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return Record{}, customers.ErrNotFound
		}
		if err != nil {
			return Record{}, err
		}
		if currentVersion != in.Version {
			return Record{}, ErrConflict
		}
		_, err = tx.Exec(ctx, `
UPDATE crm_records SET name = $4, values = $5::jsonb, version = version + 1
WHERE tenant_id = $1 AND table_key = $2 AND id = $3`, a.TenantID, key, id, strings.TrimSpace(in.Name), body)
		if err == nil {
			_, err = tx.Exec(ctx, `
DELETE FROM crm_record_relations l WHERE tenant_id = $1 AND table_key = $2 AND record_id = $3
AND ($4::boolean OR NOT EXISTS (
  SELECT 1 FROM invoices i
  WHERE (i.tenant_id, i.id) = (l.tenant_id, l.invoice_id) AND i.kind = 'invoice'
))`, a.TenantID, key, id, showInvoices)
		}
	}
	if err != nil {
		return Record{}, err
	}

	for _, field := range table.Fields {
		target, ok := relations[field.Key]
		if !ok {
			continue
		}
		if err := writeRelation(ctx, tx, a, table.Key, id, field, target); err != nil {
			return Record{}, err
		}
	}
	action := "crm.record_updated"
	if created {
		action = "crm.record_created"
	}
	if a.UserID != uuid.Nil {
		if err := database.Audit(ctx, tx, a, action, "crm_record", id); err != nil {
			return Record{}, err
		}
	}
	return scanRecord(tx.QueryRow(ctx, recordSelect+` AND r.id = $4`, a.TenantID, key, showInvoices, id))
}

// GetRecordByID liest einen Datensatz ohne bekannte Tabelle, etwa für Automatisierungen.
func GetRecordByID(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (RelatedRecord, Record, error) {
	var related RelatedRecord
	err := tx.QueryRow(ctx, `
SELECT r.table_key, coalesce(t.definition->>'name', r.table_key)
FROM crm_records r JOIN crm_tables t ON (t.tenant_id, t.key) = (r.tenant_id, r.table_key)
WHERE r.tenant_id = $1 AND r.id = $2`, a.TenantID, id).Scan(&related.TableKey, &related.TableName)
	if errors.Is(err, pgx.ErrNoRows) {
		return related, Record{}, customers.ErrNotFound
	}
	if err != nil {
		return related, Record{}, err
	}
	rec, err := scanRecord(tx.QueryRow(ctx, recordSelect+` AND r.id = $4`, a.TenantID, related.TableKey, canSeeInvoices(a), id))
	related.ID, related.Name = rec.ID, rec.Name
	return related, rec, err
}

func writeRelation(ctx context.Context, tx pgx.Tx, a database.Actor, table string, record uuid.UUID, field Field, target uuid.UUID) error {
	if _, ok := documentTargets[field.Target]; ok {
		return writeDocumentRelation(ctx, tx, a, table, record, field, target)
	}
	var found uuid.UUID
	var err error
	if field.Target == customerTable {
		err = tx.QueryRow(ctx, `
SELECT id FROM customers WHERE tenant_id = $1 AND id = $2
  AND (source = 'sevdesk' OR NOT app_managed()) FOR KEY SHARE`, a.TenantID, target).Scan(&found)
	} else {
		err = tx.QueryRow(ctx, `
SELECT id FROM crm_records WHERE tenant_id = $1 AND table_key = $2 AND id = $3 FOR KEY SHARE`, a.TenantID, field.Target, target).Scan(&found)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid("Das Ziel für %q ist nicht vorhanden.", field.Name)
	}
	if err != nil {
		return err
	}
	if field.Target == customerTable {
		_, err = tx.Exec(ctx, `
INSERT INTO crm_record_relations (tenant_id, table_key, record_id, field_key, customer_id)
VALUES ($1, $2, $3, $4, $5)`, a.TenantID, table, record, field.Key, target)
	} else {
		_, err = tx.Exec(ctx, `
INSERT INTO crm_record_relations (tenant_id, table_key, record_id, field_key, target_table, target_id)
VALUES ($1, $2, $3, $4, $5, $6)`, a.TenantID, table, record, field.Key, field.Target, target)
	}
	return err
}

func DeleteRecord(ctx context.Context, tx pgx.Tx, a database.Actor, key string, id uuid.UUID) error {
	var locked uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT id FROM crm_records WHERE tenant_id = $1 AND table_key = $2 AND id = $3 FOR UPDATE`, a.TenantID, key, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	var referenced bool
	err = tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM crm_record_relations
  WHERE tenant_id = $1 AND target_table = $2 AND target_id = $3
    AND (table_key, record_id) <> ($2, $3)
)`, a.TenantID, key, id).Scan(&referenced)
	if err != nil {
		return err
	}
	if referenced {
		return ErrReferenced
	}
	_, err = tx.Exec(ctx, `DELETE FROM crm_records WHERE tenant_id = $1 AND table_key = $2 AND id = $3`, a.TenantID, key, id)
	return err
}
