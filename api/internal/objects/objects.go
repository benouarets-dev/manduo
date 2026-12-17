// Package objects ist das offene Datenmodell: eigene Felder auf Standardobjekten, ihre Werte und
// der Katalog aller Objekte. Plan: docs/architecture/open-data-model.md
package objects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

// Standard ist ein von Manduo geführtes Objekt mit festen Systemfeldern.
type Standard struct {
	Key    string
	Name   string
	Plural string
	App    string
	table  string
	// Read und Write prüfen die Rolle für die Werte eigener Felder.
	Read  func(identity.Role) bool
	Write func(identity.Role) bool
}

var standards = []Standard{
	{Key: "customers", Name: "Kunde", Plural: "Kunden", App: "", table: "customers", Read: identity.Role.CanTrack, Write: identity.Role.CanWriteCustomers},
	{Key: "quotes", Name: "Angebot", Plural: "Angebote", App: "sales", table: "quotes", Read: identity.Role.CanTrack, Write: identity.Role.CanWriteSales},
	{Key: "orders", Name: "Auftrag", Plural: "Aufträge", App: "sales", table: "orders", Read: identity.Role.CanTrack, Write: identity.Role.CanWriteSales},
	{Key: "projects", Name: "Projekt", Plural: "Projekte", App: "sales", table: "projects", Read: identity.Role.CanTrack, Write: identity.Role.CanTrack},
	{Key: "invoices", Name: "Rechnung", Plural: "Rechnungen", App: "finance", table: "invoices", Read: identity.Role.CanSeeInvoices, Write: identity.Role.CanBill},
	{Key: "articles", Name: "Artikel", Plural: "Artikel", App: "articles", table: "articles", Read: identity.Role.CanTrack, Write: identity.Role.CanWriteSales},
	{Key: "tickets", Name: "Ticket", Plural: "Tickets", App: "communication", table: "tickets", Read: identity.Role.CanTrack, Write: identity.Role.CanTrack},
}

// StandardObject liefert ein Standardobjekt.
func StandardObject(key string) (Standard, bool) {
	i := slices.IndexFunc(standards, func(s Standard) bool { return s.Key == key })
	if i < 0 {
		return Standard{}, false
	}
	return standards[i], true
}

// Field ist ein eigenes Feld.
type Field struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Options     []string `json:"options,omitempty"`
	Target      string   `json:"target,omitempty"`
	// Labels: lesbare Namen von Optionswerten, nur bei Systemeigenschaften (etwa „open“ → „Offen“).
	Labels map[string]string `json:"labels,omitempty"`
}

// Object ist ein Eintrag im Katalog.
type Object struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Plural string  `json:"plural"`
	Kind   string  `json:"kind"` // standard oder custom
	App    string  `json:"app,omitempty"`
	Fields []Field `json:"fields"`
	// System sind die festen Eigenschaften eines Standardobjekts (für Ansichten und Filter).
	System []Field `json:"system"`
	// Editable: Felder lassen sich hier verwalten (eigene Objekte heute über CRM-Pakete).
	Editable bool `json:"editable"`
}

var (
	validKey   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
	fieldTypes = []string{"text", "long_text", "number", "currency", "boolean", "date", "select", "multi_select", "email", "url", "phone", "relation"}
)

const maxFields = 50

func invalid(field, msg string, args ...any) error {
	return customers.ValidationError{field: fmt.Sprintf(msg, args...)}
}

func validLabel(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}

func normalize(f *Field) {
	f.Labels = nil
	f.Name = strings.TrimSpace(f.Name)
	f.Description = strings.TrimSpace(f.Description)
	opts := make([]string, 0, len(f.Options))
	for _, o := range f.Options {
		if o = strings.TrimSpace(o); o != "" {
			opts = append(opts, o)
		}
	}
	f.Options = opts
	if len(f.Options) == 0 {
		f.Options = nil
	}
}

func validateField(ctx context.Context, tx pgx.Tx, a database.Actor, f Field) error {
	if !validKey.MatchString(f.Key) {
		return invalid("key", "Der Schlüssel besteht aus Kleinbuchstaben, Ziffern und _ und beginnt mit einem Buchstaben.")
	}
	if !validLabel(f.Name, 120) {
		return invalid("name", "Bitte gib einen Namen mit höchstens 120 Zeichen an.")
	}
	if utf8.RuneCountInString(f.Description) > 500 {
		return invalid("description", "Höchstens 500 Zeichen.")
	}
	if !slices.Contains(fieldTypes, f.Type) {
		return invalid("type", "Unbekannter Feldtyp.")
	}
	choice := f.Type == "select" || f.Type == "multi_select"
	if !choice && len(f.Options) > 0 {
		return invalid("options", "Optionen gibt es nur bei Auswahlfeldern.")
	}
	if choice {
		if len(f.Options) == 0 || len(f.Options) > 100 {
			return invalid("options", "Ein Auswahlfeld braucht 1 bis 100 Optionen.")
		}
		seen := map[string]bool{}
		for _, o := range f.Options {
			if utf8.RuneCountInString(o) > 120 || seen[o] {
				return invalid("options", "Optionen dürfen höchstens 120 Zeichen haben und sich nicht wiederholen.")
			}
			seen[o] = true
		}
	}
	if f.Type != "relation" && f.Target != "" {
		return invalid("target", "Ein Ziel gibt es nur bei Relationen.")
	}
	if f.Type == "relation" {
		ok, err := targetExists(ctx, tx, a, f.Target)
		if err != nil {
			return err
		}
		if !ok {
			return invalid("target", "Das Zielobjekt gibt es nicht.")
		}
	}
	return nil
}

func targetExists(ctx context.Context, tx pgx.Tx, a database.Actor, target string) (bool, error) {
	if _, ok := StandardObject(target); ok {
		return true, nil
	}
	if !validKey.MatchString(target) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM crm_tables WHERE tenant_id = $1 AND key = $2)`, a.TenantID, target).Scan(&ok)
	return ok, err
}

// Fields liefert die eigenen Felder eines Objekts in ihrer Reihenfolge.
func Fields(ctx context.Context, tx pgx.Tx, a database.Actor, object string) ([]Field, error) {
	rows, err := tx.Query(ctx, `SELECT definition FROM object_fields WHERE tenant_id = $1 AND object = $2 ORDER BY position, created_at, key`,
		a.TenantID, object)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[Field])
	if out == nil {
		out = []Field{}
	}
	return out, err
}

// List liefert alle Objekte: Standardobjekte mit ihren eigenen Feldern und die eigenen Objekte.
func List(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Object, error) {
	out := []Object{}
	for _, s := range standards {
		if !s.Read(a.Role) {
			continue
		}
		fields, err := Fields(ctx, tx, a, s.Key)
		if err != nil {
			return nil, err
		}
		out = append(out, Object{Key: s.Key, Name: s.Name, Plural: s.Plural, Kind: "standard", App: s.App, Fields: fields,
			System: SystemFields(s.Key), Editable: true})
	}
	rows, err := tx.Query(ctx, `SELECT definition FROM crm_tables WHERE tenant_id = $1 ORDER BY key`, a.TenantID)
	if err != nil {
		return nil, err
	}
	type crmTable struct {
		Key    string  `json:"key"`
		Name   string  `json:"name"`
		Fields []Field `json:"fields"`
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[crmTable])
	if err != nil {
		return nil, err
	}
	for _, t := range tables {
		if t.Fields == nil {
			t.Fields = []Field{}
		}
		out = append(out, Object{Key: t.Key, Name: t.Name, Plural: t.Name, Kind: "custom", App: "crm", Fields: t.Fields, System: []Field{}})
	}
	return out, nil
}

// CreateField legt ein eigenes Feld auf einem Standardobjekt an.
func CreateField(ctx context.Context, tx pgx.Tx, a database.Actor, object string, f Field) (Field, error) {
	if _, ok := StandardObject(object); !ok {
		return Field{}, customers.ErrNotFound
	}
	normalize(&f)
	if err := validateField(ctx, tx, a, f); err != nil {
		return Field{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM object_fields WHERE tenant_id = $1 AND object = $2`, a.TenantID, object).Scan(&count); err != nil {
		return Field{}, err
	}
	if count >= maxFields {
		return Field{}, invalid("key", "Ein Objekt kann höchstens %d eigene Felder haben.", maxFields)
	}
	body, err := json.Marshal(f)
	if err != nil {
		return Field{}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO object_fields (tenant_id, object, key, definition, position)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, a.TenantID, object, f.Key, body, count)
	if err != nil {
		return Field{}, err
	}
	if tag.RowsAffected() == 0 {
		return Field{}, invalid("key", "Ein Feld mit diesem Schlüssel gibt es schon.")
	}
	return f, database.Audit(ctx, tx, a, "object.field_created", object, a.TenantID)
}

// UpdateField ändert Name, Beschreibung, Pflicht und Optionen; Typ und Ziel bleiben.
// Vorhandene Auswahloptionen bleiben erhalten, damit gespeicherte Werte gültig bleiben.
func UpdateField(ctx context.Context, tx pgx.Tx, a database.Actor, object, key string, f Field) (Field, error) {
	var current Field
	err := tx.QueryRow(ctx, `SELECT definition FROM object_fields WHERE tenant_id = $1 AND object = $2 AND key = $3 FOR UPDATE`,
		a.TenantID, object, key).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return Field{}, customers.ErrNotFound
	}
	if err != nil {
		return Field{}, err
	}
	normalize(&f)
	f.Key, f.Type, f.Target = current.Key, current.Type, current.Target
	for _, o := range current.Options {
		if !slices.Contains(f.Options, o) {
			return Field{}, invalid("options", "Die Option „%s“ wird schon verwendet und bleibt erhalten.", o)
		}
	}
	if err := validateField(ctx, tx, a, f); err != nil {
		return Field{}, err
	}
	body, err := json.Marshal(f)
	if err != nil {
		return Field{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE object_fields SET definition = $4 WHERE tenant_id = $1 AND object = $2 AND key = $3`,
		a.TenantID, object, key, body); err != nil {
		return Field{}, err
	}
	return f, database.Audit(ctx, tx, a, "object.field_updated", object, a.TenantID)
}

// DeleteField löscht ein Feld und seine Werte.
func DeleteField(ctx context.Context, tx pgx.Tx, a database.Actor, object, key string) error {
	tag, err := tx.Exec(ctx, `DELETE FROM object_fields WHERE tenant_id = $1 AND object = $2 AND key = $3`, a.TenantID, object, key)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE object_values SET values = values - $3::text, updated_at = now()
WHERE tenant_id = $1 AND object = $2 AND values ? $3`, a.TenantID, object, key); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "object.field_deleted", object, a.TenantID)
}

// OrderFields legt die Reihenfolge der eigenen Felder fest; nicht genannte Felder folgen danach.
func OrderFields(ctx context.Context, tx pgx.Tx, a database.Actor, object string, keys []string) ([]Field, error) {
	if _, ok := StandardObject(object); !ok {
		return nil, customers.ErrNotFound
	}
	if len(keys) > maxFields {
		return nil, invalid("keys", "Zu viele Felder.")
	}
	seen := map[string]bool{}
	for i, key := range keys {
		if seen[key] {
			return nil, invalid("keys", "Ein Feld darf nur einmal vorkommen.")
		}
		seen[key] = true
		tag, err := tx.Exec(ctx, `UPDATE object_fields SET position = $4 WHERE tenant_id = $1 AND object = $2 AND key = $3`,
			a.TenantID, object, key, i)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, invalid("keys", "Das Feld „%s“ gibt es nicht.", key)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE object_fields SET position = $3 + position WHERE tenant_id = $1 AND object = $2 AND NOT (key = ANY($4))`,
		a.TenantID, object, len(keys), keys); err != nil {
		return nil, err
	}
	if err := database.Audit(ctx, tx, a, "object.fields_ordered", object, a.TenantID); err != nil {
		return nil, err
	}
	return Fields(ctx, tx, a, object)
}
