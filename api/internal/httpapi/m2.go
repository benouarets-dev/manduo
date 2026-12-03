package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

type brandingPayload struct {
	Accent             string `json:"accent"`
	Secondary          string `json:"secondary"`
	LogoURL            string `json:"logoUrl"`
	HasUploadedLogo    bool   `json:"hasUploadedLogo"`
	LogoMIME           string `json:"logoMime"`
	Website            string `json:"website"`
	BankName           string `json:"bankName"`
	BIC                string `json:"bic"`
	LegalForm          string `json:"legalForm"`
	OwnerLabel         string `json:"ownerLabel"`
	OwnerName          string `json:"ownerName"`
	CommercialRegister string `json:"commercialRegister"`
	RegisterCourt      string `json:"registerCourt"`
	SenderLine         string `json:"senderLine"`
	ShowFoldMarks      *bool  `json:"showFoldMarks,omitempty"`
}

type notification struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Href      string     `json:"href"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

func (s *server) m2Routes(mux *http.ServeMux) {
	// USt-IdNr.-Prüfung (EU + CH Format).
	mux.HandleFunc("GET /v1/vat/validate", s.staff(nobody, func(c call) (result, error) {
		raw := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(c.req.URL.Query().Get("vatId")), " ", ""))
		country := ""
		if len(raw) >= 2 {
			country = raw[:2]
		}
		return result{
			status: http.StatusOK,
			body: map[string]any{
				"valid":      customers.ValidVATID(raw),
				"normalized": raw,
				"country":    country,
			},
		}, nil
	}))

	// Zusätzliche Kundenadressen.
	mux.HandleFunc("GET /v1/customers/{id}/addresses", s.handle(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := customers.ListAddresses(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/customers/{id}/addresses", s.handle(func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in customers.AddressInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := customers.CreateAddress(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("DELETE /v1/customers/{id}/addresses/{item}", s.handle(func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		out, err := customers.DeleteAddress(c.ctx, c.tx, c.actor, id, item)
		return result{status: http.StatusOK, body: out}, err
	}))

	// Branding & Geschäftspapier (DIN 5008) je Mandant.
	mux.HandleFunc("GET /v1/branding", s.staff(identity.Role.CanTrack, getBranding))
	mux.HandleFunc("PUT /v1/branding", s.staff(identity.Role.CanManage, updateBranding))
	mux.HandleFunc("POST /v1/branding/logo", s.staff(identity.Role.CanManage, uploadBrandingLogo))
	mux.HandleFunc("GET /v1/branding/logo", s.staff(identity.Role.CanTrack, getBrandingLogo))
	mux.HandleFunc("DELETE /v1/branding/logo", s.staff(identity.Role.CanManage, deleteBrandingLogo))
	mux.HandleFunc("GET /v1/portal/branding/logo", s.portal(anyContact, getBrandingLogo))

	// Textvorlagen je Mandant (Kopf-/Fußtexte, E-Mails, Briefvorlagen).
	mux.HandleFunc("GET /v1/text-templates", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := collab.ListTextTemplates(c.ctx, c.tx, c.actor, c.req.URL.Query().Get("docType"))
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/text-templates", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in collab.TextTemplateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.CreateTextTemplate(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/text-templates/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in collab.TextTemplateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.UpdateTextTemplate(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("DELETE /v1/text-templates/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := collab.DeleteTextTemplate(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, nil
	}))

	// CSV-Import mit Dublettenprüfung.
	mux.HandleFunc("POST /v1/customers/import", s.handle(importCustomersCSV))

	// Beidseitig bestätigte Endkunde↔Mandant-Verknüpfung (ohne Datenzugriff).
	mux.HandleFunc("GET /v1/customers/{id}/tenant-link", s.staff(nobody, getCustomerTenantLink))
	mux.HandleFunc("POST /v1/customers/{id}/tenant-link", s.staff(identity.Role.CanManage, requestCustomerTenantLink))
	mux.HandleFunc("DELETE /v1/customers/{id}/tenant-link", s.staff(identity.Role.CanManage, revokeCustomerTenantLink))
	mux.HandleFunc("GET /v1/tenant-links/incoming", s.staff(identity.Role.CanManage, listIncomingTenantLinks))
	mux.HandleFunc("POST /v1/tenant-links/{id}/confirm", s.staff(identity.Role.CanManage, decideIncomingTenantLink(true)))
	mux.HandleFunc("POST /v1/tenant-links/{id}/reject", s.staff(identity.Role.CanManage, decideIncomingTenantLink(false)))

	// Onboarding-Assistent.
	mux.HandleFunc("GET /v1/onboarding", s.staff(identity.Role.CanTrack, getOnboarding))
	mux.HandleFunc("POST /v1/onboarding/dismiss", s.staff(identity.Role.CanManage, dismissOnboarding))

	// In-App-Benachrichtigungen (Verwaltung und Portal).
	mux.HandleFunc("GET /v1/notifications", s.staff(identity.Role.CanTrack, listNotifications))
	mux.HandleFunc("POST /v1/notifications/{id}/read", s.staff(identity.Role.CanTrack, markNotificationRead))
	mux.HandleFunc("POST /v1/notifications/read-all", s.staff(identity.Role.CanTrack, markAllNotificationsRead))
	mux.HandleFunc("DELETE /v1/notifications/{id}", s.staff(identity.Role.CanTrack, deleteNotification))
	mux.HandleFunc("DELETE /v1/notifications", s.staff(identity.Role.CanTrack, deleteAllNotifications))
	mux.HandleFunc("GET /v1/notifications/preferences", s.staff(identity.Role.CanTrack, listNotificationPreferences))
	mux.HandleFunc("PUT /v1/notifications/preferences", s.staff(identity.Role.CanTrack, saveNotificationPreferences))
	mux.HandleFunc("GET /v1/notifications/events", s.notificationEvents)
	mux.HandleFunc("GET /v1/portal/notifications", s.portal(anyContact, listNotifications))
	mux.HandleFunc("POST /v1/portal/notifications/{id}/read", s.portal(anyContact, markNotificationRead))
	mux.HandleFunc("POST /v1/portal/notifications/read-all", s.portal(anyContact, markAllNotificationsRead))
	mux.HandleFunc("DELETE /v1/portal/notifications/{id}", s.portal(anyContact, deleteNotification))
	mux.HandleFunc("DELETE /v1/portal/notifications", s.portal(anyContact, deleteAllNotifications))
}

func loadBranding(c call) (brandingPayload, error) {
	var (
		out       brandingPayload
		showMarks bool
	)
	err := c.tx.QueryRow(c.ctx, `
SELECT brand_accent, brand_secondary, brand_logo_url, (brand_logo_data IS NOT NULL), brand_logo_mime,
       brand_website, brand_bank_name, brand_bic, brand_legal_form, brand_owner_label, brand_owner_name,
       brand_commercial_register, brand_register_court, brand_sender_line, brand_show_fold_marks
FROM tenants
WHERE id = $1`, c.actor.TenantID).
		Scan(&out.Accent, &out.Secondary, &out.LogoURL, &out.HasUploadedLogo, &out.LogoMIME,
			&out.Website, &out.BankName, &out.BIC, &out.LegalForm, &out.OwnerLabel, &out.OwnerName,
			&out.CommercialRegister, &out.RegisterCourt, &out.SenderLine, &showMarks)
	out.ShowFoldMarks = &showMarks
	return out, err
}

func getBranding(c call) (result, error) {
	out, err := loadBranding(c)
	return result{status: http.StatusOK, body: out}, err
}

func updateBranding(c call) (result, error) {
	var in brandingPayload
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	cur, err := loadBranding(c)
	if err != nil {
		return result{}, err
	}
	in.Accent = strings.TrimSpace(in.Accent)
	in.Secondary = strings.TrimSpace(in.Secondary)
	in.LogoURL = strings.TrimSpace(in.LogoURL)
	in.Website = strings.TrimSpace(in.Website)
	in.BankName = strings.TrimSpace(in.BankName)
	in.BIC = strings.ToUpper(strings.TrimSpace(in.BIC))
	in.LegalForm = strings.ToLower(strings.TrimSpace(in.LegalForm))
	in.OwnerLabel = strings.TrimSpace(in.OwnerLabel)
	in.OwnerName = strings.TrimSpace(in.OwnerName)
	in.CommercialRegister = strings.TrimSpace(in.CommercialRegister)
	in.RegisterCourt = strings.TrimSpace(in.RegisterCourt)
	in.SenderLine = strings.TrimSpace(in.SenderLine)

	if in.Secondary == "" {
		in.Secondary = cur.Secondary
	}
	if in.LegalForm == "" {
		in.LegalForm = cur.LegalForm
	}
	if in.OwnerLabel == "" {
		in.OwnerLabel = pdfstyle.OwnerLabelForLegalForm(in.LegalForm)
	}
	// Wenn nur Teilfelder gesendet werden (z. B. Branding-Tab ohne Unternehmensdaten), bleiben Website, Bank/BIC & Inhaber erhalten.
	if in.Website == "" && in.BankName == "" && in.BIC == "" && in.OwnerName == "" && in.CommercialRegister == "" && in.RegisterCourt == "" && in.LegalForm == cur.LegalForm {
		in.Website = cur.Website
		in.BankName = cur.BankName
		in.BIC = cur.BIC
		in.OwnerName = cur.OwnerName
		in.CommercialRegister = cur.CommercialRegister
		in.RegisterCourt = cur.RegisterCourt
	}
	showMarks := true
	if cur.ShowFoldMarks != nil {
		showMarks = *cur.ShowFoldMarks
	}
	if in.ShowFoldMarks != nil {
		showMarks = *in.ShowFoldMarks
	}

	v := customers.ValidationError{}
	if in.Accent != "" && !hexColor.MatchString(in.Accent) {
		v["accent"] = "Bitte eine Hex-Farbe wie #0052CC angeben."
	}
	if in.Secondary != "" && !hexColor.MatchString(in.Secondary) {
		v["secondary"] = "Bitte eine Hex-Farbe wie #111827 angeben."
	}
	if in.LogoURL != "" && !strings.HasPrefix(in.LogoURL, "https://") {
		v["logoUrl"] = "Bitte eine Adresse mit https:// angeben."
	}
	if in.Website != "" && !strings.HasPrefix(in.Website, "https://") && !strings.HasPrefix(in.Website, "http://") {
		in.Website = "https://" + in.Website
	}
	if len(in.BIC) > 20 {
		v["bic"] = "BIC zu lang."
	}
	if len(v) > 0 {
		return result{}, v
	}
	if _, err := c.tx.Exec(c.ctx, `
UPDATE tenants
SET brand_accent = $2,
    brand_secondary = $3,
    brand_logo_url = $4,
    brand_website = $5,
    brand_bank_name = $6,
    brand_bic = $7,
    brand_legal_form = $8,
    brand_owner_label = $9,
    brand_owner_name = $10,
    brand_commercial_register = $11,
    brand_register_court = $12,
    brand_sender_line = $13,
    brand_show_fold_marks = $14
WHERE id = $1`,
		c.actor.TenantID, in.Accent, in.Secondary, in.LogoURL, in.Website,
		in.BankName, in.BIC, in.LegalForm, in.OwnerLabel, in.OwnerName,
		in.CommercialRegister, in.RegisterCourt, in.SenderLine, showMarks); err != nil {
		return result{}, err
	}
	if err := database.Audit(c.ctx, c.tx, c.actor, "branding.updated", "tenant", c.actor.TenantID); err != nil {
		return result{}, err
	}
	out, err := loadBranding(c)
	return result{status: http.StatusOK, body: out}, err
}

func uploadBrandingLogo(c call) (result, error) {
	if len(c.body) == 0 || len(c.body) > 2<<20 {
		return result{}, customers.ValidationError{"file": "Logo muss zwischen 1 Byte und 2 MB groß sein."}
	}
	mimeType := http.DetectContentType(c.body)
	mimeType, _, _ = strings.Cut(mimeType, ";")
	trimmed := strings.TrimSpace(string(c.body[:min(len(c.body), 256)]))
	if strings.HasPrefix(mimeType, "text/") && (strings.Contains(trimmed, "<svg") || strings.Contains(trimmed, "<?xml")) {
		mimeType = "image/svg+xml"
	}
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp", "image/svg+xml":
	default:
		return result{}, customers.ValidationError{"file": "Erlaubt sind PNG, JPEG, WebP oder SVG (für PDF-Einbettung empfohlen: PNG oder JPEG)."}
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE tenants SET brand_logo_data = $2, brand_logo_mime = $3 WHERE id = $1`,
		c.actor.TenantID, c.body, mimeType); err != nil {
		return result{}, err
	}
	if err := database.Audit(c.ctx, c.tx, c.actor, "branding.logo_uploaded", "tenant", c.actor.TenantID); err != nil {
		return result{}, err
	}
	out, err := loadBranding(c)
	return result{status: http.StatusOK, body: out}, err
}

func getBrandingLogo(c call) (result, error) {
	var (
		data     []byte
		mimeType string
	)
	err := c.tx.QueryRow(c.ctx, `SELECT brand_logo_data, brand_logo_mime FROM tenants WHERE id = $1`, c.actor.TenantID).
		Scan(&data, &mimeType)
	if err != nil {
		return result{}, err
	}
	if len(data) == 0 {
		return result{}, customers.ErrNotFound
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	headers := map[string]string{
		"Content-Type":           mimeType,
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "private, max-age=300",
	}
	if mimeType == "image/svg+xml" {
		headers["Content-Security-Policy"] = "sandbox; default-src 'none'; style-src 'unsafe-inline'"
	}
	return result{status: http.StatusOK, body: data, header: headers}, nil
}

func deleteBrandingLogo(c call) (result, error) {
	if _, err := c.tx.Exec(c.ctx, `UPDATE tenants SET brand_logo_data = NULL, brand_logo_mime = '' WHERE id = $1`, c.actor.TenantID); err != nil {
		return result{}, err
	}
	if err := database.Audit(c.ctx, c.tx, c.actor, "branding.logo_deleted", "tenant", c.actor.TenantID); err != nil {
		return result{}, err
	}
	out, err := loadBranding(c)
	return result{status: http.StatusOK, body: out}, err
}

func listNotifications(c call) (result, error) {
	rows, err := c.tx.Query(c.ctx, `
SELECT id, kind, title, body, href, read_at, created_at
FROM notifications
WHERE tenant_id = $1 AND user_id = $2 AND NOT hidden
ORDER BY created_at DESC, id DESC
LIMIT 50`, c.actor.TenantID, c.actor.UserID)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (n notification, err error) {
		err = row.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Href, &n.ReadAt, &n.CreatedAt)
		return n, err
	})
	if err != nil {
		return result{}, err
	}
	unread := 0
	for _, n := range items {
		if n.ReadAt == nil {
			unread++
		}
	}
	if items == nil {
		items = []notification{}
	}
	return result{status: http.StatusOK, body: map[string]any{"items": items, "unread": unread}}, nil
}

func markNotificationRead(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var n notification
	err = c.tx.QueryRow(c.ctx, `
UPDATE notifications
SET read_at = coalesce(read_at, now())
WHERE tenant_id = $1 AND user_id = $2 AND id = $3
RETURNING id, kind, title, body, href, read_at, created_at`, c.actor.TenantID, c.actor.UserID, id).
		Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Href, &n.ReadAt, &n.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, customers.ErrNotFound
	}
	return result{status: http.StatusOK, body: n}, err
}

func markAllNotificationsRead(c call) (result, error) {
	_, err := c.tx.Exec(c.ctx, `UPDATE notifications SET read_at = now() WHERE tenant_id = $1 AND user_id = $2 AND read_at IS NULL`,
		c.actor.TenantID, c.actor.UserID)
	return result{status: http.StatusOK, body: map[string]any{"ok": true}}, err
}

type notificationPreference struct {
	Category string `json:"category"`
	InApp    bool   `json:"inApp"`
	Email    bool   `json:"email"`
}

// listNotificationPreferences liefert alle Kategorien; ohne gespeicherte Einstellung gilt
// "in der Glocke, keine E-Mail".
func listNotificationPreferences(c call) (result, error) {
	rows, err := c.tx.Query(c.ctx, `
SELECT k.category, coalesce(p.in_app, true), coalesce(p.email, false)
FROM unnest($3::text[]) WITH ORDINALITY AS k(category, pos)
LEFT JOIN notification_preferences p ON p.tenant_id = $1 AND p.user_id = $2 AND p.category = k.category
ORDER BY k.pos`, c.actor.TenantID, c.actor.UserID, database.NotificationCategories)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p notificationPreference, err error) {
		err = row.Scan(&p.Category, &p.InApp, &p.Email)
		return p, err
	})
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
}

func saveNotificationPreferences(c call) (result, error) {
	var in struct {
		Items []notificationPreference `json:"items"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	for _, p := range in.Items {
		if !slices.Contains(database.NotificationCategories, p.Category) {
			return result{}, customers.ValidationError{"category": "Unbekannte Kategorie."}
		}
		if _, err := c.tx.Exec(c.ctx, `
INSERT INTO notification_preferences (tenant_id, user_id, category, in_app, email)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, user_id, category) DO UPDATE SET in_app = EXCLUDED.in_app, email = EXCLUDED.email`,
			c.actor.TenantID, c.actor.UserID, p.Category, p.InApp, p.Email); err != nil {
			return result{}, err
		}
	}
	return listNotificationPreferences(c)
}

func deleteNotification(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	tag, err := c.tx.Exec(c.ctx, `DELETE FROM notifications WHERE tenant_id = $1 AND user_id = $2 AND id = $3`,
		c.actor.TenantID, c.actor.UserID, id)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() == 0 {
		return result{}, customers.ErrNotFound
	}
	return result{status: http.StatusNoContent}, nil
}

func deleteAllNotifications(c call) (result, error) {
	_, err := c.tx.Exec(c.ctx, `DELETE FROM notifications WHERE tenant_id = $1 AND user_id = $2`, c.actor.TenantID, c.actor.UserID)
	return result{status: http.StatusNoContent}, err
}

func importCustomersCSV(c call) (result, error) {
	var in customers.CSVImportInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	out, err := customers.ImportCSV(c.ctx, c.tx, c.actor, in)
	if err != nil {
		return result{}, err
	}
	if !out.DryRun && (out.ErrorRows > 0 || (out.DuplicateRows > 0 && !in.SkipDuplicates)) {
		return result{status: http.StatusUnprocessableEntity, body: out}, nil
	}
	status := http.StatusOK
	if !out.DryRun && out.ImportedCount > 0 {
		status = http.StatusCreated
	}
	return result{status: status, body: out}, nil
}

func getCustomerTenantLink(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	link, err := customers.GetTenantLink(c.ctx, c.tx, c.actor, id)
	return result{status: http.StatusOK, body: map[string]any{"link": link}}, err
}

func requestCustomerTenantLink(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in customers.TenantLinkInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	link, err := customers.RequestTenantLink(c.ctx, c.tx, c.actor, id, in)
	return result{status: http.StatusCreated, body: link}, err
}

func revokeCustomerTenantLink(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	link, err := customers.RevokeTenantLink(c.ctx, c.tx, c.actor, id)
	return result{status: http.StatusOK, body: link}, err
}

func listIncomingTenantLinks(c call) (result, error) {
	items, err := customers.ListIncomingTenantLinks(c.ctx, c.tx, c.actor)
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
}

func decideIncomingTenantLink(confirm bool) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		link, err := customers.DecideIncomingTenantLink(c.ctx, c.tx, c.actor, id, confirm)
		return result{status: http.StatusOK, body: link}, err
	}
}

type onboardingStep struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Done        bool   `json:"done"`
	Href        string `json:"href"`
}

func getOnboarding(c call) (result, error) {
	var dismissed, hasBranding, hasBilling, hasCustomer, hasInvite, hasQuote bool
	err := c.tx.QueryRow(c.ctx, `
SELECT
  (SELECT onboarding_dismissed_at IS NOT NULL FROM tenants WHERE id = $1),
  (SELECT brand_accent <> '' OR brand_logo_url <> '' FROM tenants WHERE id = $1),
  (EXISTS (SELECT 1 FROM integrations WHERE tenant_id = $1 AND secret IS NOT NULL)
   OR EXISTS (SELECT 1 FROM invoices WHERE tenant_id = $1 AND kind = 'invoice' AND removed_at IS NULL)
   OR EXISTS (SELECT 1 FROM articles WHERE tenant_id = $1 AND archived_at IS NULL)),
  EXISTS (SELECT 1 FROM customers WHERE tenant_id = $1 AND archived_at IS NULL AND (source = 'sevdesk' OR NOT app_managed())),
  EXISTS (SELECT 1 FROM contacts WHERE tenant_id = $1 AND status IN ('invited', 'active')),
  (EXISTS (SELECT 1 FROM quotes WHERE tenant_id = $1)
   OR EXISTS (SELECT 1 FROM invoices WHERE tenant_id = $1 AND kind = 'quote' AND removed_at IS NULL))`,
		c.actor.TenantID).Scan(&dismissed, &hasBranding, &hasBilling, &hasCustomer, &hasInvite, &hasQuote)
	if err != nil {
		return result{}, err
	}
	steps := []onboardingStep{
		{ID: "branding", Title: "Design & White-Label festlegen", Description: "Akzentfarbe oder Logo für Verwaltung und Kundenportal hinterlegen.", Done: hasBranding, Href: "/settings"},
		{ID: "billing", Title: "Abrechnung oder Artikelstamm einrichten", Description: "sevDesk verbinden oder erste Artikel bzw. native Rechnungen anlegen.", Done: hasBilling, Href: "/integrations"},
		{ID: "customer", Title: "Ersten Kunden anlegen oder importieren", Description: "Organisation oder Privatkunden im Kundenstamm erfassen.", Done: hasCustomer, Href: "/customers?new=1"},
		{ID: "portal_invite", Title: "Ersten Ansprechpartner ins Portal einladen", Description: "Einem Kontakt einen Einladungslink für das Kundenportal erstellen.", Done: hasInvite, Href: "/customers"},
		{ID: "first_quote", Title: "Erstes Angebot erstellen", Description: "Ein Angebot anlegen, versenden und im Portal prüfen lassen.", Done: hasQuote, Href: "/quotes"},
	}
	completed := 0
	for _, s := range steps {
		if s.Done {
			completed++
		}
	}
	percent := 0
	if len(steps) > 0 {
		percent = (completed * 100) / len(steps)
	}
	return result{
		status: http.StatusOK,
		body: map[string]any{
			"dismissed":      dismissed,
			"completedCount": completed,
			"totalCount":     len(steps),
			"percent":        percent,
			"steps":          steps,
		},
	}, nil
}

func dismissOnboarding(c call) (result, error) {
	in := struct {
		Dismiss *bool `json:"dismiss"`
	}{}
	if len(c.body) > 0 {
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
	}
	dismiss := true
	if in.Dismiss != nil {
		dismiss = *in.Dismiss
	}
	if dismiss {
		_, err := c.tx.Exec(c.ctx, `UPDATE tenants SET onboarding_dismissed_at = now() WHERE id = $1`, c.actor.TenantID)
		if err != nil {
			return result{}, err
		}
	} else {
		_, err := c.tx.Exec(c.ctx, `UPDATE tenants SET onboarding_dismissed_at = NULL WHERE id = $1`, c.actor.TenantID)
		if err != nil {
			return result{}, err
		}
	}
	if err := database.Audit(c.ctx, c.tx, c.actor, "onboarding.updated", "tenant", c.actor.TenantID); err != nil {
		return result{}, err
	}
	return getOnboarding(c)
}
