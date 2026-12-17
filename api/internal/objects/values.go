package objects

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Values sind die Werte der eigenen Felder eines Datensatzes.
type Values map[string]any

var phone = regexp.MustCompile(`^[0-9+()/ .\-]{3,40}$`)

// recordExists prüft den Datensatz in der Fachtabelle; die Zeilensicherheit begrenzt auf den Mandanten.
func recordExists(ctx context.Context, tx pgx.Tx, a database.Actor, s Standard, id uuid.UUID) (bool, error) {
	var ok bool
	// Der Tabellenname stammt aus dem festen Katalog, nie aus der Anfrage.
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+s.table+` WHERE tenant_id = $1 AND id = $2)`, a.TenantID, id).Scan(&ok)
	return ok, err
}

// GetValues liefert die Werte; Felder, die es nicht mehr gibt, fallen weg.
func GetValues(ctx context.Context, tx pgx.Tx, a database.Actor, object string, id uuid.UUID) (Values, error) {
	s, ok := StandardObject(object)
	if !ok {
		return nil, customers.ErrNotFound
	}
	if ok, err := recordExists(ctx, tx, a, s, id); err != nil || !ok {
		if err == nil {
			err = customers.ErrNotFound
		}
		return nil, err
	}
	fields, err := Fields(ctx, tx, a, object)
	if err != nil {
		return nil, err
	}
	stored := Values{}
	err = tx.QueryRow(ctx, `SELECT values FROM object_values WHERE tenant_id = $1 AND object = $2 AND record_id = $3`,
		a.TenantID, object, id).Scan(&stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	out := Values{}
	for _, f := range fields {
		if v, ok := stored[f.Key]; ok {
			out[f.Key] = v
		}
	}
	return out, nil
}

// SetValues führt Werte zusammen; null leert ein Feld.
func SetValues(ctx context.Context, tx pgx.Tx, a database.Actor, object string, id uuid.UUID, patch map[string]json.RawMessage) (Values, error) {
	s, ok := StandardObject(object)
	if !ok {
		return nil, customers.ErrNotFound
	}
	if ok, err := recordExists(ctx, tx, a, s, id); err != nil || !ok {
		if err == nil {
			err = customers.ErrNotFound
		}
		return nil, err
	}
	fields, err := Fields(ctx, tx, a, object)
	if err != nil {
		return nil, err
	}
	byKey := map[string]Field{}
	for _, f := range fields {
		byKey[f.Key] = f
	}
	current := Values{}
	err = tx.QueryRow(ctx, `SELECT values FROM object_values WHERE tenant_id = $1 AND object = $2 AND record_id = $3 FOR UPDATE`,
		a.TenantID, object, id).Scan(&current)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for key, raw := range patch {
		f, ok := byKey[key]
		if !ok {
			return nil, invalid(key, "Dieses Feld gibt es nicht.")
		}
		if string(raw) == "null" {
			if f.Required {
				return nil, invalid(key, "„%s“ ist ein Pflichtfeld.", f.Name)
			}
			delete(current, key)
			continue
		}
		v, err := parseValue(ctx, tx, a, f, raw)
		if err != nil {
			return nil, err
		}
		current[key] = v
	}
	body, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO object_values (tenant_id, object, record_id, values) VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, object, record_id) DO UPDATE SET values = excluded.values, updated_at = now()`,
		a.TenantID, object, id, body); err != nil {
		return nil, err
	}
	if err := database.Audit(ctx, tx, a, "object.values_updated", object, id); err != nil {
		return nil, err
	}
	return GetValues(ctx, tx, a, object, id)
}

func parseValue(ctx context.Context, tx pgx.Tx, a database.Actor, f Field, raw json.RawMessage) (any, error) {
	bad := func(msg string) error { return invalid(f.Key, "%s: %s", f.Name, msg) }
	text := func(max int) (string, error) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", bad("Text erwartet.")
		}
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) > max {
			return "", bad("zu lang.")
		}
		if s == "" && f.Required {
			return "", bad("Pflichtfeld.")
		}
		return s, nil
	}
	switch f.Type {
	case "text":
		return text(2000)
	case "long_text":
		return text(20000)
	case "number":
		var n float64
		if err := json.Unmarshal(raw, &n); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, bad("Zahl erwartet.")
		}
		return n, nil
	case "currency":
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, bad("Betrag in Cent erwartet.")
		}
		return n, nil
	case "boolean":
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, bad("Ja oder Nein erwartet.")
		}
		return b, nil
	case "date":
		s, err := text(10)
		if err != nil {
			return nil, err
		}
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return nil, bad("Datum im Format JJJJ-MM-TT erwartet.")
		}
		return s, nil
	case "select":
		s, err := text(120)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(f.Options, s) {
			return nil, bad("Diese Option gibt es nicht.")
		}
		return s, nil
	case "multi_select":
		var list []string
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, bad("Liste von Optionen erwartet.")
		}
		seen := map[string]bool{}
		out := []string{}
		for _, o := range list {
			if !slices.Contains(f.Options, o) {
				return nil, bad("Die Option „" + o + "“ gibt es nicht.")
			}
			if !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
		return out, nil
	case "email":
		s, err := text(254)
		if err != nil {
			return nil, err
		}
		if addr, err := mail.ParseAddress(s); err != nil || addr.Address != s {
			return nil, bad("gültige E-Mail-Adresse erwartet.")
		}
		return s, nil
	case "url":
		s, err := text(2000)
		if err != nil {
			return nil, err
		}
		if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, bad("Adresse mit http:// oder https:// erwartet.")
		}
		return s, nil
	case "phone":
		s, err := text(40)
		if err != nil {
			return nil, err
		}
		if !phone.MatchString(s) {
			return nil, bad("Telefonnummer erwartet.")
		}
		return s, nil
	case "relation":
		s, err := text(36)
		if err != nil {
			return nil, err
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, bad("Verweis erwartet.")
		}
		var ok bool
		if target, standard := StandardObject(f.Target); standard {
			ok, err = recordExists(ctx, tx, a, target, id)
		} else {
			err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM crm_records WHERE tenant_id = $1 AND table_key = $2 AND id = $3)`,
				a.TenantID, f.Target, id).Scan(&ok)
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, bad("Der verknüpfte Datensatz existiert nicht.")
		}
		return id.String(), nil
	}
	return nil, bad("Unbekannter Feldtyp.")
}
