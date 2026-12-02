// Package forms bildet M17 Dynamischer Formular-Builder & gecachte Public-Schema-API ab.
package forms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("form slug already exists")
)

var (
	formSlugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	fieldKeyRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,49}$`)
)

type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text|email|tel|textarea|select|radio|checkbox|date|number|consent
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder,omitempty"`
	HelpText    string   `json:"helpText,omitempty"`
	Options     []string `json:"options,omitempty"`
	MapTo       string   `json:"mapTo,omitempty"` // ""|name|email|phone|company|subject|message
}

type Form struct {
	ID              uuid.UUID `json:"id"`
	Slug            string    `json:"slug"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	SubmitLabel     string    `json:"submitLabel"`
	SuccessMessage  string    `json:"successMessage"`
	RedirectURL     string    `json:"redirectUrl"`
	CreateRequest   bool      `json:"createRequest"`
	Fields          []Field   `json:"fields"`
	HoneypotField   string    `json:"honeypotField"`
	AllowedOrigins  []string  `json:"allowedOrigins"`
	SchemaVersion   int       `json:"schemaVersion"`
	Active          bool      `json:"active"`
	SubmissionCount int64     `json:"submissionCount"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type FormInput struct {
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	SubmitLabel    string   `json:"submitLabel"`
	SuccessMessage string   `json:"successMessage"`
	RedirectURL    string   `json:"redirectUrl"`
	CreateRequest  *bool    `json:"createRequest"`
	Fields         []Field  `json:"fields"`
	HoneypotField  string   `json:"honeypotField"`
	AllowedOrigins []string `json:"allowedOrigins"`
	Active         *bool    `json:"active"`
}

type Submission struct {
	ID            uuid.UUID      `json:"id"`
	FormID        uuid.UUID      `json:"formId"`
	CustomerID    *uuid.UUID     `json:"customerId,omitempty"`
	CustomerName  string         `json:"customerName,omitempty"`
	RequestID     *uuid.UUID     `json:"requestId,omitempty"`
	SchemaVersion int            `json:"schemaVersion"`
	Data          map[string]any `json:"data"`
	ConsentGiven  bool           `json:"consentGiven"`
	ConsentText   string         `json:"consentText"`
	SourceURL     string         `json:"sourceUrl"`
	Referrer      string         `json:"referrer"`
	Status        string         `json:"status"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type PublicFormSchema struct {
	TenantSlug     string    `json:"tenantSlug"`
	TenantName     string    `json:"tenantName"`
	Accent         string    `json:"accent"`
	FormID         uuid.UUID `json:"formId"`
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	SubmitLabel    string    `json:"submitLabel"`
	SuccessMessage string    `json:"successMessage"`
	RedirectURL    string    `json:"redirectUrl"`
	Fields         []Field   `json:"fields"`
	HoneypotField  string    `json:"honeypotField"`
	SchemaVersion  int       `json:"schemaVersion"`
	ETag           string    `json:"etag"`
	UpdatedAt      time.Time `json:"updatedAt"`
	tenantID       uuid.UUID
	allowedOrigins []string
}

type PublicSubmitInput struct {
	Data      map[string]any `json:"data"`
	SourceURL string         `json:"sourceUrl"`
	Referrer  string         `json:"referrer"`
	Honeypot  string         `json:"_honeypot"`
}

type PublicSubmitResult struct {
	SubmissionID   uuid.UUID  `json:"submissionId"`
	CustomerID     *uuid.UUID `json:"customerId,omitempty"`
	RequestID      *uuid.UUID `json:"requestId,omitempty"`
	SuccessMessage string     `json:"successMessage"`
	RedirectURL    string     `json:"redirectUrl,omitempty"`
}

func validFieldType(t string) bool {
	switch t {
	case "text", "email", "tel", "textarea", "select", "radio", "checkbox", "date", "number", "consent":
		return true
	default:
		return false
	}
}

func validMapTo(m string) bool {
	switch m {
	case "", "name", "email", "phone", "company", "subject", "message":
		return true
	default:
		return false
	}
}

func normalizeFormInput(in *FormInput) (bool, bool, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.SubmitLabel = strings.TrimSpace(in.SubmitLabel)
	in.SuccessMessage = strings.TrimSpace(in.SuccessMessage)
	in.RedirectURL = strings.TrimSpace(in.RedirectURL)
	in.HoneypotField = strings.TrimSpace(in.HoneypotField)
	if in.SubmitLabel == "" {
		in.SubmitLabel = "Anfrage absenden"
	}
	if in.SuccessMessage == "" {
		in.SuccessMessage = "Vielen Dank! Deine Anfrage ist bei uns eingegangen."
	}
	if in.HoneypotField == "" {
		in.HoneypotField = "_website"
	}
	createReq := true
	if in.CreateRequest != nil {
		createReq = *in.CreateRequest
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}

	v := customers.ValidationError{}
	if !formSlugRe.MatchString(in.Slug) {
		v["slug"] = "Ungültiger Formular-Slug (Kleinbuchstaben, Ziffern, Bindestriche)."
	}
	if in.Title == "" {
		v["title"] = "Formulartitel ist erforderlich."
	} else if utf8.RuneCountInString(in.Title) > 120 {
		v["title"] = "Höchstens 120 Zeichen."
	}
	if len(in.Fields) == 0 {
		v["fields"] = "Mindestens ein Formularfeld ist erforderlich."
	}

	seenKeys := map[string]bool{}
	for i := range in.Fields {
		f := &in.Fields[i]
		f.Key = strings.TrimSpace(f.Key)
		f.Label = strings.TrimSpace(f.Label)
		f.Type = strings.ToLower(strings.TrimSpace(f.Type))
		f.MapTo = strings.ToLower(strings.TrimSpace(f.MapTo))
		if !fieldKeyRe.MatchString(f.Key) {
			v["fields"] = fmt.Sprintf("Ungültiger Feldschlüssel an Position %d.", i+1)
			break
		}
		if seenKeys[f.Key] {
			v["fields"] = fmt.Sprintf("Doppelter Feldschlüssel: %s.", f.Key)
			break
		}
		seenKeys[f.Key] = true
		if f.Label == "" {
			v["fields"] = fmt.Sprintf("Feldbezeichnung fehlt für %s.", f.Key)
			break
		}
		if !validFieldType(f.Type) {
			v["fields"] = fmt.Sprintf("Ungültiger Feldtyp %q für %s.", f.Type, f.Key)
			break
		}
		if !validMapTo(f.MapTo) {
			v["fields"] = fmt.Sprintf("Ungültige Zuordnung %q für %s.", f.MapTo, f.Key)
			break
		}
	}
	if in.AllowedOrigins == nil {
		in.AllowedOrigins = []string{}
	}
	if len(v) > 0 {
		return false, false, v
	}
	return createReq, active, nil
}

func scanForm(row pgx.Row) (Form, error) {
	var f Form
	var fieldsRaw []byte
	err := row.Scan(
		&f.ID, &f.Slug, &f.Title, &f.Description, &f.SubmitLabel, &f.SuccessMessage,
		&f.RedirectURL, &f.CreateRequest, &fieldsRaw, &f.HoneypotField,
		&f.AllowedOrigins, &f.SchemaVersion, &f.Active, &f.SubmissionCount,
		&f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return Form{}, err
	}
	f.Fields = []Field{}
	if len(fieldsRaw) > 0 {
		_ = json.Unmarshal(fieldsRaw, &f.Fields)
	}
	if f.AllowedOrigins == nil {
		f.AllowedOrigins = []string{}
	}
	return f, nil
}

const formSelectCols = `
f.id, f.slug, f.title, f.description, f.submit_label, f.success_message,
f.redirect_url, f.create_request, f.fields, f.honeypot_field,
f.allowed_origins, f.schema_version, f.active,
(SELECT COUNT(*) FROM web_form_submissions s WHERE s.tenant_id = f.tenant_id AND s.form_id = f.id AND s.status <> 'spam'),
f.created_at, f.updated_at`

func List(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Form, error) {
	rows, err := tx.Query(ctx, `SELECT `+formSelectCols+` FROM web_forms f WHERE f.tenant_id = $1 ORDER BY f.created_at DESC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Form{}
	for rows.Next() {
		item, err := scanForm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func Create(ctx context.Context, tx pgx.Tx, a database.Actor, in FormInput) (Form, error) {
	createReq, active, err := normalizeFormInput(&in)
	if err != nil {
		return Form{}, err
	}
	fieldsJSON, _ := json.Marshal(in.Fields)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO web_forms (
  tenant_id, slug, title, description, submit_label, success_message,
  redirect_url, create_request, fields, honeypot_field, allowed_origins, active
)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12)
RETURNING id`,
		a.TenantID, in.Slug, in.Title, in.Description, in.SubmitLabel, in.SuccessMessage,
		in.RedirectURL, createReq, fieldsJSON, in.HoneypotField, in.AllowedOrigins, active).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Form{}, ErrDuplicate
		}
		return Form{}, err
	}
	if err := database.Audit(ctx, tx, a, "web_form.created", "web_form", id); err != nil {
		return Form{}, err
	}
	return Get(ctx, tx, a, id)
}

func Get(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Form, error) {
	item, err := scanForm(tx.QueryRow(ctx, `SELECT `+formSelectCols+` FROM web_forms f WHERE f.tenant_id = $1 AND f.id = $2`, a.TenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Form{}, ErrNotFound
	}
	return item, err
}

func Update(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in FormInput) (Form, error) {
	createReq, active, err := normalizeFormInput(&in)
	if err != nil {
		return Form{}, err
	}
	fieldsJSON, _ := json.Marshal(in.Fields)
	tag, err := tx.Exec(ctx, `
UPDATE web_forms
SET slug = $3, title = $4, description = $5, submit_label = $6, success_message = $7,
    redirect_url = $8, create_request = $9, fields = $10::jsonb, honeypot_field = $11,
    allowed_origins = $12, active = $13, schema_version = schema_version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Slug, in.Title, in.Description, in.SubmitLabel, in.SuccessMessage,
		in.RedirectURL, createReq, fieldsJSON, in.HoneypotField, in.AllowedOrigins, active)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Form{}, ErrDuplicate
		}
		return Form{}, err
	}
	if tag.RowsAffected() == 0 {
		return Form{}, ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "web_form.updated", "web_form", id); err != nil {
		return Form{}, err
	}
	return Get(ctx, tx, a, id)
}

func Delete(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM web_forms WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "web_form.deleted", "web_form", id)
}

func ListSubmissions(ctx context.Context, tx pgx.Tx, a database.Actor, formID uuid.UUID) ([]Submission, error) {
	rows, err := tx.Query(ctx, `
SELECT s.id, s.form_id, s.customer_id, COALESCE(c.display_name, ''), s.request_id,
       s.schema_version, s.data, s.consent_given, s.consent_text, s.source_url,
       s.referrer, s.status, s.created_at
FROM web_form_submissions s
LEFT JOIN customers c ON c.tenant_id = s.tenant_id AND c.id = s.customer_id
WHERE s.tenant_id = $1 AND s.form_id = $2
ORDER BY s.created_at DESC
LIMIT 200`, a.TenantID, formID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Submission{}
	for rows.Next() {
		var s Submission
		var dataRaw []byte
		if err := rows.Scan(
			&s.ID, &s.FormID, &s.CustomerID, &s.CustomerName, &s.RequestID,
			&s.SchemaVersion, &dataRaw, &s.ConsentGiven, &s.ConsentText,
			&s.SourceURL, &s.Referrer, &s.Status, &s.CreatedAt,
		); err != nil {
			return nil, err
		}
		s.Data = map[string]any{}
		if len(dataRaw) > 0 {
			_ = json.Unmarshal(dataRaw, &s.Data)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetPublicSchema lädt die öffentliche Formular-Definition inkl. starkem ETag für SDK-Caching.
func GetPublicSchema(ctx context.Context, pool *pgxpool.Pool, tenantSlug, formSlug string) (PublicFormSchema, error) {
	var out PublicFormSchema
	var fieldsRaw []byte
	err := pool.QueryRow(ctx, `SELECT * FROM public_get_form($1, $2)`, tenantSlug, formSlug).Scan(
		&out.tenantID, &out.TenantSlug, &out.TenantName, &out.Accent,
		&out.FormID, &out.Slug, &out.Title, &out.Description,
		&out.SubmitLabel, &out.SuccessMessage, &out.RedirectURL,
		&fieldsRaw, &out.HoneypotField, &out.allowedOrigins,
		&out.SchemaVersion, &out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicFormSchema{}, ErrNotFound
	}
	if err != nil {
		return PublicFormSchema{}, err
	}
	out.Fields = []Field{}
	if len(fieldsRaw) > 0 {
		_ = json.Unmarshal(fieldsRaw, &out.Fields)
	}
	out.ETag = fmt.Sprintf(`"form-%s-v%d"`, out.FormID.String()[:8], out.SchemaVersion)
	return out, nil
}

// SubmitPublic validiert alle dynamischen Felder, prüft den Honeypot und erzeugt optional Kunde + Manduo-Anfrage.
func SubmitPublic(ctx context.Context, pool *pgxpool.Pool, tenantSlug, formSlug string, in PublicSubmitInput) (PublicSubmitResult, error) {
	schema, err := GetPublicSchema(ctx, pool, tenantSlug, formSlug)
	if err != nil {
		return PublicSubmitResult{}, err
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}

	// Honeypot-Prüfung (sowohl dediziertes _honeypot-Feld als auch konfiguriertes Feld in data).
	isSpam := strings.TrimSpace(in.Honeypot) != ""
	if !isSpam && schema.HoneypotField != "" {
		if raw, ok := in.Data[schema.HoneypotField]; ok && strings.TrimSpace(fmt.Sprint(raw)) != "" {
			isSpam = true
		}
		delete(in.Data, schema.HoneypotField)
	}

	v := customers.ValidationError{}
	mapped := map[string]string{}
	consentGiven := false
	consentText := ""

	if !isSpam {
		for _, f := range schema.Fields {
			raw, exists := in.Data[f.Key]
			strVal := ""
			boolVal := false
			if exists && raw != nil {
				switch val := raw.(type) {
				case bool:
					boolVal = val
					if val {
						strVal = "true"
					}
				default:
					strVal = strings.TrimSpace(fmt.Sprint(val))
					boolVal = strVal == "true" || strVal == "on" || strVal == "1"
				}
			}

			if f.Type == "consent" || f.Type == "checkbox" {
				if f.Required && !boolVal {
					v[f.Key] = "Dieses Feld muss bestätigt werden."
				}
				if f.Type == "consent" {
					consentGiven = boolVal
					consentText = f.Label
				}
				continue
			}

			if f.Required && strVal == "" {
				v[f.Key] = "Pflichtfeld."
				continue
			}
			if strVal != "" && f.Type == "email" {
				if addr, err := mail.ParseAddress(strVal); err != nil || addr.Address != strVal {
					v[f.Key] = "Keine gültige E-Mail-Adresse."
					continue
				}
			}
			if strVal != "" && f.MapTo != "" {
				mapped[f.MapTo] = strVal
			}
		}
	}
	if len(v) > 0 {
		return PublicSubmitResult{}, v
	}

	dataJSON, _ := json.Marshal(in.Data)
	tx, err := pool.Begin(ctx)
	if err != nil {
		return PublicSubmitResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var out PublicSubmitResult
	var status string
	err = tx.QueryRow(ctx, `
SELECT submission_id, customer_id, request_id, status
FROM public_submit_form($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		schema.tenantID, schema.FormID, schema.SchemaVersion, dataJSON, isSpam,
		consentGiven, consentText, strings.TrimSpace(in.SourceURL), strings.TrimSpace(in.Referrer),
		mapped["name"], mapped["email"], mapped["phone"], mapped["company"],
		mapped["subject"], mapped["message"]).
		Scan(&out.SubmissionID, &out.CustomerID, &out.RequestID, &status)
	if err != nil {
		return PublicSubmitResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PublicSubmitResult{}, err
	}

	out.SuccessMessage = schema.SuccessMessage
	out.RedirectURL = schema.RedirectURL
	return out, nil
}
