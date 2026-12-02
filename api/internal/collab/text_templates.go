package collab

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// TextTemplate speichert wiederverwendbare Kopf-, Fuß-, Brief- und E-Mail-Textvorlagen je Mandant.
type TextTemplate struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	DocType   string    `json:"docType"`
	Body      string    `json:"body"`
	IsDefault bool      `json:"isDefault"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TextTemplateInput erstellt oder bearbeitet eine Textvorlage.
type TextTemplateInput struct {
	Name      string `json:"name"`
	DocType   string `json:"docType"`
	Body      string `json:"body"`
	IsDefault bool   `json:"isDefault"`
}

var validTextTemplateTypes = map[string]bool{
	"quote_header":               true,
	"quote_footer":               true,
	"invoice_header":             true,
	"invoice_footer":             true,
	"reminder_header":            true,
	"reminder_footer":            true,
	"delivery_note_header":       true,
	"delivery_note_footer":       true,
	"letter_body":                true,
	"email_all":                  true,
	"email_quote":                true,
	"email_invoice":              true,
	"email_invoice_signature":    true,
	"email_payment_confirmation": true,
}

var builtinDefaultTemplates = []TextTemplateInput{
	{
		Name:      "Standard",
		DocType:   "email_all",
		Body:      "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihren Auftrag. Im Anhang erhalten Sie Ihr aktuelles Dokument [%DOKUMENTNUMMER%].",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "quote_header",
		Body:      "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihre Anfrage. Gerne unterbreiten wir Ihnen folgendes Angebot:",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "quote_footer",
		Body:      "Für Rückfragen stehen wir Ihnen jederzeit gerne zur Verfügung. Wir bedanken uns für Ihr Vertrauen und freuen uns auf eine erfolgreiche Zusammenarbeit.",
		IsDefault: true,
	},
	{
		Name:      "Angebot",
		DocType:   "email_quote",
		Body:      "[%ANREDE%]\n\nanbei erhalten Sie unser Angebot [%DOKUMENTNUMMER%]. Bei Fragen stehen wir Ihnen jederzeit gerne zur Verfügung.",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "invoice_header",
		Body:      "Sehr geehrte Damen und Herren,\n\nvielen Dank für Ihren Auftrag und das damit verbundene Vertrauen!\nHiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "invoice_footer",
		Body:      "Bitte überweisen Sie den Rechnungsbetrag unter Angabe der Rechnungsnummer [%DOKUMENTNUMMER%] auf das unten angegebene Konto.\nDer Rechnungsbetrag ist bis zum [%ZAHLUNGSZIEL%] fällig.",
		IsDefault: true,
	},
	{
		Name:      "SEPA Lastschrift",
		DocType:   "invoice_footer",
		Body:      "Zahlungsbedingungen: Der Gesamtbetrag von [%BETRAG%] wird am [%ZAHLUNGSZIEL%] per SEPA-Basislastschrift von Ihrem hinterlegten Konto eingezogen.",
		IsDefault: false,
	},
	{
		Name:      "Standard-Rechnung",
		DocType:   "email_invoice",
		Body:      "[%ANREDE%]\n\nvielen Dank für Ihren Auftrag. Im Anhang senden wir Ihnen unsere Rechnung [%DOKUMENTNUMMER%] über [%BETRAG%].",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "email_invoice_signature",
		Body:      "Mit freundlichen Grüßen\n[%KONTAKTPERSON%]",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "email_payment_confirmation",
		Body:      "[%ANREDE%]\n\nhiermit bestätigen wir Ihnen, dass wir am [%ZAHLDATUM%] den Zahlungseingang zu Rechnung [%DOKUMENTNUMMER%] erhalten haben. Vielen Dank!",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "reminder_header",
		Body:      "Sehr geehrte Damen und Herren,\n\nsicherlich haben Sie unsere Rechnung [%DOKUMENTNUMMER%] im Tagesgeschäft übersehen. Wir bitten freundlich um Ausgleich bis zum [%ZAHLUNGSZIEL%].",
		IsDefault: true,
	},
	{
		Name:      "Standard",
		DocType:   "reminder_footer",
		Body:      "Sofern Sie zwischenzeitlich die Zahlung veranlasst haben, bitten wir Sie, dieses Schreiben als gegenstandslos zu betrachten.",
		IsDefault: true,
	},
}

func seedDefaultTextTemplatesIfEmpty(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM text_templates WHERE tenant_id = $1`, a.TenantID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	for _, tpl := range builtinDefaultTemplates {
		if _, err := tx.Exec(ctx, `
INSERT INTO text_templates (tenant_id, name, doc_type, body, is_default)
VALUES ($1, $2, $3, $4, $5)`, a.TenantID, tpl.Name, tpl.DocType, tpl.Body, tpl.IsDefault); err != nil {
			return err
		}
	}
	return nil
}

// ListTextTemplates liefert alle Textvorlagen des Mandanten (legt beim ersten Aufruf Standardvorlagen an).
func ListTextTemplates(ctx context.Context, tx pgx.Tx, a database.Actor, docType string) ([]TextTemplate, error) {
	if err := seedDefaultTextTemplatesIfEmpty(ctx, tx, a); err != nil {
		return nil, err
	}
	query := `
SELECT id, name, doc_type, body, is_default, created_at, updated_at
FROM text_templates
WHERE tenant_id = $1`
	args := []any{a.TenantID}
	if strings.TrimSpace(docType) != "" {
		query += ` AND doc_type = $2`
		args = append(args, strings.TrimSpace(docType))
	}
	query += ` ORDER BY doc_type ASC, is_default DESC, name ASC`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t TextTemplate, err error) {
		err = row.Scan(&t.ID, &t.Name, &t.DocType, &t.Body, &t.IsDefault, &t.CreatedAt, &t.UpdatedAt)
		return t, err
	})
	if items == nil {
		items = []TextTemplate{}
	}
	return items, err
}

func validateTextTemplateInput(in *TextTemplateInput) error {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	in.DocType = strings.TrimSpace(in.DocType)
	in.Body = strings.TrimSpace(in.Body)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Name erforderlich (max. 120 Zeichen)."
	}
	if !validTextTemplateTypes[in.DocType] {
		v["docType"] = "Unbekannter Vorlagentyp."
	}
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 10000 {
		v["body"] = "Vorlagentext erforderlich (max. 10.000 Zeichen)."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

func CreateTextTemplate(ctx context.Context, tx pgx.Tx, a database.Actor, in TextTemplateInput) (TextTemplate, error) {
	if err := validateTextTemplateInput(&in); err != nil {
		return TextTemplate{}, err
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE text_templates SET is_default = false, updated_at = now() WHERE tenant_id = $1 AND doc_type = $2 AND is_default = true`,
			a.TenantID, in.DocType); err != nil {
			return TextTemplate{}, err
		}
	}
	var out TextTemplate
	err := tx.QueryRow(ctx, `
INSERT INTO text_templates (tenant_id, name, doc_type, body, is_default)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, doc_type, body, is_default, created_at, updated_at`,
		a.TenantID, in.Name, in.DocType, in.Body, in.IsDefault).
		Scan(&out.ID, &out.Name, &out.DocType, &out.Body, &out.IsDefault, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return TextTemplate{}, err
	}
	if err := database.Audit(ctx, tx, a, "text_template.created", "text_template", out.ID); err != nil {
		return TextTemplate{}, err
	}
	return out, nil
}

func UpdateTextTemplate(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in TextTemplateInput) (TextTemplate, error) {
	if err := validateTextTemplateInput(&in); err != nil {
		return TextTemplate{}, err
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE text_templates SET is_default = false, updated_at = now() WHERE tenant_id = $1 AND doc_type = $2 AND is_default = true AND id <> $3`,
			a.TenantID, in.DocType, id); err != nil {
			return TextTemplate{}, err
		}
	}
	var out TextTemplate
	err := tx.QueryRow(ctx, `
UPDATE text_templates
SET name = $3, doc_type = $4, body = $5, is_default = $6, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, doc_type, body, is_default, created_at, updated_at`,
		a.TenantID, id, in.Name, in.DocType, in.Body, in.IsDefault).
		Scan(&out.ID, &out.Name, &out.DocType, &out.Body, &out.IsDefault, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return TextTemplate{}, customers.ErrNotFound
	}
	if err != nil {
		return TextTemplate{}, err
	}
	if err := database.Audit(ctx, tx, a, "text_template.updated", "text_template", out.ID); err != nil {
		return TextTemplate{}, err
	}
	return out, nil
}

func DeleteTextTemplate(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM text_templates WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "text_template.deleted", "text_template", id)
}
