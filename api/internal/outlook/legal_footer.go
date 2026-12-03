package outlook

import (
	"context"
	"errors"
	"html"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// confidentialityNotice ist der Vertraulichkeits- und Umwelthinweis der Standard-Fußzeile.
const confidentialityNotice = "Diese E-Mail enthält vertrauliche und/oder rechtlich geschützte Informationen. " +
	"Wenn Sie nicht der richtige Adressat sind oder diese E-Mail irrtümlich erhalten haben, informieren Sie bitte " +
	"sofort den Absender und vernichten Sie diese E-Mail. Das unerlaubte Kopieren sowie die unbefugte Weitergabe " +
	"dieser E-Mail sind nicht gestattet. Bitte denken Sie an die Umwelt, bevor Sie diese E-Mail ausdrucken."

// legalFooter liefert die rechtliche Fußzeile des Mandanten: die eigene Fassung, sonst die
// Standard-Fußzeile aus den Firmendaten. custom sagt, ob eine eigene Fassung gespeichert ist.
func legalFooter(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (footer string, custom bool, err error) {
	err = tx.QueryRow(ctx, `SELECT legal_footer_html FROM outlook_mail_settings WHERE tenant_id = $1`, tenant).Scan(&footer)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	if strings.TrimSpace(footer) != "" {
		return footer, true, nil
	}
	footer, err = defaultLegalFooter(ctx, tx, tenant)
	return footer, false, err
}

// defaultLegalFooter baut die Fußzeile wie im E-Mail-Design: Inhaber bzw. Geschäftsführung,
// Handelsregister, Links zu Impressum und Datenschutz und der Vertraulichkeitshinweis. Die Links
// kommen aus den Rechtstexten des Kundenportals, sonst von der Website (/impressum, /datenschutz).
func defaultLegalFooter(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (string, error) {
	s := pdfstyle.LoadStationery(ctx, tx, tenant)
	links := map[string]string{}
	rows, err := tx.Query(ctx, `SELECT kind, link_url FROM portal_legal_texts WHERE tenant_id = $1 AND link_url <> ''`, tenant)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var kind, link string
		if err := rows.Scan(&kind, &link); err != nil {
			rows.Close()
			return "", err
		}
		links[kind] = link
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if site := strings.TrimRight(strings.TrimSpace(s.Website), "/"); site != "" {
		if !strings.Contains(site, "://") {
			site = "https://" + site
		}
		for kind, path := range map[string]string{"imprint": "/impressum", "privacy": "/datenschutz"} {
			if links[kind] == "" {
				links[kind] = site + path
			}
		}
	}

	var parts []string
	if name := strings.TrimSpace(s.OwnerName); name != "" {
		parts = append(parts, html.EscapeString(strings.TrimSpace(s.OwnerLabel)+" "+name))
	}
	if reg := strings.TrimSpace(s.CommercialRegister); reg != "" {
		if court := strings.TrimSpace(s.RegisterCourt); court != "" {
			reg = court + " " + reg
		}
		parts = append(parts, html.EscapeString(reg))
	}
	for _, l := range []struct{ kind, label string }{{"imprint", "Impressum"}, {"privacy", "Datenschutz"}} {
		if link := links[l.kind]; link != "" {
			parts = append(parts, `<a href="`+html.EscapeString(link)+`" style="color:#6b7280">`+l.label+`</a>`)
		}
	}
	out := strings.Join(parts, " · ")
	if out != "" {
		out += "<br>"
	}
	return out + `<span style="display:inline-block;max-width:520px;margin-top:8px;font-size:10.5px;line-height:1.55;color:#9ca3af">` +
		confidentialityNotice + `</span>`, nil
}

// withLegalFooter setzt die rechtliche Fußzeile wie im Design klein, grau und zentriert unter die E-Mail.
func withLegalFooter(body, footer string) string {
	footer = strings.TrimSpace(footer)
	if footer == "" {
		return body
	}
	return body + `<div class="manduo-legal" style="margin-top:28px;padding:0 8px;text-align:center;` +
		`font-family:Segoe UI,Arial,sans-serif;font-size:11.5px;line-height:1.6;color:#8a919c">` + footer + `</div>`
}

// SetLegalFooter speichert eine eigene rechtliche Fußzeile für E-Mails an Kunden. Leer oder
// unverändert gegenüber der Standard-Fußzeile gilt wieder der Standard.
func SetLegalFooter(ctx context.Context, tx pgx.Tx, a database.Actor, footer string) (string, error) {
	if !a.Role.CanManage() {
		return "", ErrForbidden
	}
	clean, err := cleanSignature(footer)
	if err != nil {
		return "", err
	}
	standard, err := defaultLegalFooter(ctx, tx, a.TenantID)
	if err != nil {
		return "", err
	}
	stored := clean
	if clean == strings.TrimSpace(SafeHTML.Sanitize(standard)) {
		stored = ""
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO outlook_mail_settings (tenant_id, legal_footer_html, updated_by) VALUES ($1, $2, $3)
ON CONFLICT (tenant_id) DO UPDATE SET legal_footer_html = EXCLUDED.legal_footer_html,
  updated_by = EXCLUDED.updated_by, updated_at = now()`, a.TenantID, stored, a.UserID); err != nil {
		return "", err
	}
	if stored == "" {
		clean = standard
	}
	return clean, database.Audit(ctx, tx, a, "outlook.mail_legal_footer_set", "tenant", a.TenantID)
}
