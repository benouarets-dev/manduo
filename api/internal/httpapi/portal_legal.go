package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/jackc/pgx/v5"
)

type portalLegalText struct {
	Kind          string `json:"kind"`
	Content       string `json:"content"`
	URL           string `json:"url"`
	ShowOnBooking bool   `json:"showOnBooking"`
}

func (s *server) portalLegalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/portal-legal-texts", s.staff(identity.Role.CanManage, listPortalLegalTexts))
	mux.HandleFunc("PUT /v1/portal-legal-texts/{kind}", s.staff(identity.Role.CanManage, savePortalLegalText))
	mux.HandleFunc("GET /v1/portal/legal-texts", s.portal(anyContact, listPortalLegalTexts))
	mux.HandleFunc("GET /v1/public/booking/legal-texts/{slug}", s.public(s.listBookingLegalTexts))
}

func listPortalLegalTexts(c call) (result, error) {
	rows, err := c.tx.Query(c.ctx, `
SELECT kind, content, link_url, show_on_booking FROM portal_legal_texts
WHERE tenant_id=$1 AND (content <> '' OR link_url <> '')
ORDER BY kind`, c.actor.TenantID)
	return collectPortalLegalTexts(rows, err)
}

func (s *server) listBookingLegalTexts(_ http.ResponseWriter, r *http.Request) (result, error) {
	rows, err := s.pool.Query(r.Context(), `
SELECT kind, content, link_url, show_on_booking FROM public_booking_legal_texts($1)
ORDER BY kind`, r.PathValue("slug"))
	return collectPortalLegalTexts(rows, err)
}

func collectPortalLegalTexts(rows pgx.Rows, err error) (result, error) {
	if err != nil {
		return result{}, err
	}
	defer rows.Close()

	items := make([]portalLegalText, 0, 3)
	for rows.Next() {
		var item portalLegalText
		if err := rows.Scan(&item.Kind, &item.Content, &item.URL, &item.ShowOnBooking); err != nil {
			return result{}, err
		}
		items = append(items, item)
	}
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, rows.Err()
}

func savePortalLegalText(c call) (result, error) {
	kind := c.req.PathValue("kind")
	switch kind {
	case "terms", "privacy", "imprint":
	default:
		return result{}, customers.ErrNotFound
	}
	var in struct {
		Content       *string `json:"content"`
		URL           *string `json:"url"`
		ShowOnBooking *bool   `json:"showOnBooking"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if in.Content == nil && in.URL == nil {
		return result{}, customers.ValidationError{"content": "Bitte übermittle einen Rechtstext."}
	}
	item := portalLegalText{Kind: kind}
	if in.Content != nil {
		item.Content = strings.TrimSpace(*in.Content)
	}
	if in.URL != nil {
		item.URL = strings.TrimSpace(*in.URL)
		link, err := url.Parse(item.URL)
		if kind == "imprint" || item.Content != "" || len(item.URL) > 2048 || err != nil ||
			(link.Scheme != "https" && link.Scheme != "http") || link.Hostname() == "" || link.User != nil ||
			strings.ContainsAny(item.URL, "\\ \t\r\n") {
			return result{}, customers.ValidationError{"url": "Bitte verwende für AGB oder Datenschutz eine vollständige HTTP- oder HTTPS-Adresse."}
		}
		item.URL = link.String()
	}
	if utf8.RuneCountInString(item.Content) > 20000 {
		return result{}, customers.ValidationError{"content": "Bitte verwende höchstens 20.000 Zeichen."}
	}
	tag, err := c.tx.Exec(c.ctx, `
INSERT INTO portal_legal_texts (tenant_id, kind, content, link_url, show_on_booking)
VALUES ($1,$2,$3,$4,COALESCE($5::boolean, false))
ON CONFLICT (tenant_id, kind) DO UPDATE
SET content=excluded.content, link_url=excluded.link_url,
    show_on_booking=COALESCE($5, portal_legal_texts.show_on_booking)
WHERE (portal_legal_texts.content, portal_legal_texts.link_url, portal_legal_texts.show_on_booking)
      IS DISTINCT FROM (excluded.content, excluded.link_url, COALESCE($5, portal_legal_texts.show_on_booking))`,
		c.actor.TenantID, kind, item.Content, item.URL, in.ShowOnBooking)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() > 0 {
		if err := database.Audit(c.ctx, c.tx, c.actor, "portal_legal."+kind+"_updated", "tenant", c.actor.TenantID); err != nil {
			return result{}, err
		}
	}
	if err := c.tx.QueryRow(c.ctx, `
SELECT show_on_booking FROM portal_legal_texts WHERE tenant_id=$1 AND kind=$2`,
		c.actor.TenantID, kind).Scan(&item.ShowOnBooking); err != nil {
		return result{}, err
	}
	return result{status: http.StatusOK, body: item}, nil
}
