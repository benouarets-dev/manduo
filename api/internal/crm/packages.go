package crm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/jackc/pgx/v5"
)

const (
	customerTable = "customers"
	quoteTable    = "quotes"
	orderTable    = "orders"
	invoiceTable  = "invoices"
)

func coreTable(key string) bool {
	return key == customerTable || key == quoteTable || key == orderTable || key == invoiceTable
}

type Field struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Target   string   `json:"target,omitempty"`
	Options  []string `json:"options,omitempty"`
}

type Table struct {
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	GroupBy     string  `json:"groupBy,omitempty"`
	Fields      []Field `json:"fields"`
}

type Manifest struct {
	Format  int      `json:"format"`
	Key     string   `json:"key"`
	Version int      `json:"version"`
	Name    string   `json:"name"`
	Tables  []Table  `json:"tables,omitempty"`
	Plugins []string `json:"plugins,omitempty"`
}

type Catalog struct {
	Packages []Manifest `json:"packages"`
	Tables   []Table    `json:"tables"`
	Plugins  []Plugin   `json:"plugins,omitempty"`
}

var validKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)

func validLabel(s string, maxLength int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= maxLength
}

func invalid(details string, args ...any) error {
	return customers.ValidationError{"crm": fmt.Sprintf(details, args...)}
}

func validateManifest(m Manifest) error {
	if m.Format != 1 || m.Version < 1 || !validKey.MatchString(m.Key) || !validLabel(m.Name, 120) {
		return invalid("Das Paket braucht Format 1, einen gültigen Schlüssel, einen Namen und eine Versionsnummer.")
	}
	if len(m.Tables) > 25 || (len(m.Tables) == 0 && len(m.Plugins) == 0) {
		return invalid("Das Paket muss Tabellen oder Plugins enthalten und darf höchstens 25 Tabellen definieren.")
	}
	plugins := make(map[string]bool)
	for _, key := range m.Plugins {
		if !knownPlugin(key) || plugins[key] {
			return invalid("Ungültiges oder doppeltes Plugin %q.", key)
		}
		plugins[key] = true
	}

	tables := make(map[string]bool)
	for _, table := range m.Tables {
		if !validKey.MatchString(table.Key) || coreTable(table.Key) || tables[table.Key] ||
			!validLabel(table.Name, 120) || utf8.RuneCountInString(table.Description) > 500 || len(table.Fields) > 30 {
			return invalid("Ungültige oder doppelte Tabelle %q.", table.Key)
		}
		tables[table.Key] = true
		fields := make(map[string]bool)
		for _, field := range table.Fields {
			if !validKey.MatchString(field.Key) || fields[field.Key] || !validLabel(field.Name, 120) {
				return invalid("Ungültiges oder doppeltes Feld %q in %q.", field.Key, table.Key)
			}
			fields[field.Key] = true
			if err := validateField(field); err != nil {
				return err
			}
		}
		if table.GroupBy != "" && !slices.ContainsFunc(table.Fields, func(field Field) bool {
			return field.Key == table.GroupBy && field.Type == "select"
		}) {
			return invalid("Die Gruppierung in %q braucht ein vorhandenes Auswahlfeld.", table.Key)
		}
	}
	return nil
}

func validateField(field Field) error {
	if (field.Type != "relation" && field.Target != "") || (field.Type != "select" && len(field.Options) != 0) {
		return invalid("Optionen oder Ziel passen nicht zum Typ des Feldes %q.", field.Key)
	}
	switch field.Type {
	case "text", "number", "boolean", "date":
	case "relation":
		if !validKey.MatchString(field.Target) {
			return invalid("Ungültiges Relationsziel für %q.", field.Key)
		}
	case "select":
		if len(field.Options) == 0 || len(field.Options) > 50 {
			return invalid("Auswahlfeld %q benötigt 1 bis 50 Optionen.", field.Key)
		}
		options := make(map[string]bool)
		for _, option := range field.Options {
			if !validLabel(option, 120) || options[option] {
				return invalid("Ungültige oder doppelte Option in %q.", field.Key)
			}
			options[option] = true
		}
	default:
		return invalid("Unbekannter Feldtyp %q.", field.Type)
	}
	return nil
}

func ListCatalog(ctx context.Context, tx pgx.Tx, a database.Actor) (Catalog, error) {
	out := Catalog{}
	rows, err := tx.Query(ctx, `SELECT manifest FROM crm_packages WHERE tenant_id = $1 ORDER BY key`, a.TenantID)
	if err != nil {
		return out, err
	}
	out.Packages, err = pgx.CollectRows(rows, pgx.RowTo[Manifest])
	if err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, `SELECT definition FROM crm_tables WHERE tenant_id = $1 ORDER BY key`, a.TenantID)
	if err != nil {
		return out, err
	}
	out.Tables, err = pgx.CollectRows(rows, pgx.RowTo[Table])
	if err == nil && a.Role.CanManage() {
		out.Plugins, err = ListPlugins(ctx, tx, a)
	}
	return out, err
}

func GetTable(ctx context.Context, tx pgx.Tx, a database.Actor, key string) (Table, error) {
	var table Table
	err := tx.QueryRow(ctx, `SELECT definition FROM crm_tables WHERE tenant_id = $1 AND key = $2`, a.TenantID, key).Scan(&table)
	if errors.Is(err, pgx.ErrNoRows) {
		return table, customers.ErrNotFound
	}
	return table, err
}

func Import(ctx context.Context, tx pgx.Tx, a database.Actor, manifest Manifest) error {
	if len(manifest.Tables) == 0 {
		manifest.Tables = nil
	}
	if len(manifest.Plugins) == 0 {
		manifest.Plugins = nil
	}
	for i := range manifest.Tables {
		if manifest.Tables[i].Fields == nil {
			manifest.Tables[i].Fields = []Field{}
		}
		for j := range manifest.Tables[i].Fields {
			if len(manifest.Tables[i].Fields[j].Options) == 0 {
				manifest.Tables[i].Fields[j].Options = nil
			}
		}
	}
	if err := validateManifest(manifest); err != nil {
		return err
	}

	// Serialize imports for one tenant so relations and table ownership are checked
	// against the same registry version that gets committed.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('manduo.crm.' || $1::text, 0))`, a.TenantID.String()); err != nil {
		return err
	}
	catalog, err := ListCatalog(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, existing := range catalog.Packages {
		if existing.Key != manifest.Key {
			continue
		}
		if reflect.DeepEqual(existing, manifest) {
			return nil
		}
		if err := validateUpgrade(existing, manifest); err != nil {
			return err
		}
	}

	targets := make(map[string]bool)
	for _, table := range catalog.Tables {
		targets[table.Key] = true
	}
	for _, existing := range catalog.Packages {
		if existing.Key == manifest.Key {
			continue
		}
		for _, table := range existing.Tables {
			for _, candidate := range manifest.Tables {
				if table.Key == candidate.Key {
					return invalid("Die Tabelle %q gehört bereits zu einem anderen Paket.", table.Key)
				}
			}
		}
	}
	for _, table := range manifest.Tables {
		targets[table.Key] = true
	}
	for _, table := range manifest.Tables {
		for _, field := range table.Fields {
			if field.Type == "relation" && !targets[field.Target] && !coreTable(field.Target) {
				return invalid("Die Zieltabelle %q ist nicht vorhanden.", field.Target)
			}
		}
	}

	body, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO crm_packages (tenant_id, key, manifest) VALUES ($1, $2, $3::jsonb)
ON CONFLICT (tenant_id, key) DO UPDATE SET manifest = excluded.manifest`, a.TenantID, manifest.Key, body)
	if err != nil {
		return err
	}
	for _, table := range manifest.Tables {
		definition, err := json.Marshal(table)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO crm_tables (tenant_id, key, package_key, definition) VALUES ($1, $2, $3, $4::jsonb)
ON CONFLICT (tenant_id, key) DO UPDATE SET definition = excluded.definition`, a.TenantID, table.Key, manifest.Key, definition); err != nil {
			return err
		}
	}
	for _, key := range manifest.Plugins {
		if err := InstallPlugin(ctx, tx, a, key); err != nil {
			return err
		}
	}
	return database.Audit(ctx, tx, a, "crm.package_imported", "tenant", a.TenantID)
}

func validateUpgrade(previous, next Manifest) error {
	if previous.Version >= next.Version {
		return invalid("Eine geänderte Paketdefinition braucht eine höhere Versionsnummer.")
	}
	tables := make(map[string]Table, len(next.Tables))
	for _, table := range next.Tables {
		tables[table.Key] = table
	}
	for _, before := range previous.Tables {
		after, ok := tables[before.Key]
		if !ok {
			return invalid("Die vorhandene Tabelle %q darf nicht entfernt werden.", before.Key)
		}
		fields := make(map[string]Field, len(after.Fields))
		for _, field := range after.Fields {
			fields[field.Key] = field
		}
		for _, old := range before.Fields {
			newField, ok := fields[old.Key]
			if !ok || newField.Type != old.Type || newField.Target != old.Target || (newField.Required && !old.Required) ||
				slices.ContainsFunc(old.Options, func(option string) bool { return !slices.Contains(newField.Options, option) }) {
				return invalid("Die Änderung am Feld %q in %q ist mit vorhandenen Daten nicht vereinbar.", old.Key, before.Key)
			}
			delete(fields, old.Key)
		}
		for _, field := range fields {
			if field.Required {
				return invalid("Neue Felder in einer vorhandenen Tabelle müssen optional sein.")
			}
		}
	}
	for _, plugin := range previous.Plugins {
		if !slices.Contains(next.Plugins, plugin) {
			return invalid("Ein installiertes Plugin kann nicht über ein Paketupdate entfernt werden.")
		}
	}
	return nil
}
