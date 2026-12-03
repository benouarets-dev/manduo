package analytics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Monitor ist der Überwachungsstand einer Website samt Einstellungen für den Wochenbericht.
type Monitor struct {
	SiteID uuid.UUID `json:"siteId"`
	MonitorInput
	Status       string     `json:"status"` // unknown, up, down
	HTTPStatus   *int       `json:"httpStatus"`
	ResponseMS   *int       `json:"responseMs"`
	Error        string     `json:"error"`
	SSLExpiresAt *time.Time `json:"sslExpiresAt"`
	CheckedAt    *time.Time `json:"checkedAt"`
	ChangedAt    *time.Time `json:"changedAt"`
}

type MonitorInput struct {
	Enabled          bool     `json:"enabled"`
	WeeklyReport     bool     `json:"weeklyReport"`
	ReportRecipients []string `json:"reportRecipients"`
}

// downAfter Fehlversuche in Folge gelten als Ausfall; ein einzelner Aussetzer meldet nichts.
const downAfter = 2

// sslWarnDays: So viele Tage vor Ablauf des Zertifikats wird gewarnt.
const sslWarnDays = 14

const selectMonitors = `
SELECT s.id, coalesce(m.enabled, true), coalesce(m.weekly_report, false), coalesce(m.report_recipients, '{}'),
       coalesce(m.status, 'unknown'), m.http_status, m.response_ms, coalesce(m.error, ''), m.ssl_expires_at, m.checked_at, m.changed_at
FROM analytics_sites s
LEFT JOIN website_monitors m ON m.tenant_id = s.tenant_id AND m.site_id = s.id
WHERE s.tenant_id = $1`

func scanMonitor(r pgx.CollectableRow) (m Monitor, err error) {
	err = r.Scan(&m.SiteID, &m.Enabled, &m.WeeklyReport, &m.ReportRecipients, &m.Status, &m.HTTPStatus, &m.ResponseMS,
		&m.Error, &m.SSLExpiresAt, &m.CheckedAt, &m.ChangedAt)
	return m, err
}

// ListMonitors liefert den Stand aller Websites des Mandanten.
func ListMonitors(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Monitor, error) {
	rows, err := tx.Query(ctx, selectMonitors+` ORDER BY s.name`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanMonitor)
	if items == nil {
		items = []Monitor{}
	}
	return items, err
}

func GetMonitor(ctx context.Context, tx pgx.Tx, a database.Actor, site uuid.UUID) (Monitor, error) {
	rows, err := tx.Query(ctx, selectMonitors+` AND s.id = $2`, a.TenantID, site)
	if err != nil {
		return Monitor{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, scanMonitor)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, customers.ErrNotFound
	}
	return m, err
}

// SaveMonitor ändert Überwachung und Wochenbericht einer Website.
func SaveMonitor(ctx context.Context, tx pgx.Tx, a database.Actor, site uuid.UUID, in MonitorInput) (Monitor, error) {
	if _, err := GetMonitor(ctx, tx, a, site); err != nil {
		return Monitor{}, err
	}
	var recipients []string
	for _, r := range in.ReportRecipients {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		addr, err := mail.ParseAddress(r)
		if err != nil || addr.Address != r {
			return Monitor{}, customers.ValidationError{"reportRecipients": "Ungültige E-Mail-Adresse: " + r}
		}
		recipients = append(recipients, strings.ToLower(r))
	}
	if len(recipients) > 10 {
		return Monitor{}, customers.ValidationError{"reportRecipients": "Höchstens 10 Empfänger."}
	}
	if in.WeeklyReport && len(recipients) == 0 {
		return Monitor{}, customers.ValidationError{"reportRecipients": "Für den Wochenbericht mindestens einen Empfänger angeben."}
	}
	if recipients == nil {
		recipients = []string{}
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO website_monitors (tenant_id, site_id, enabled, weekly_report, report_recipients)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, site_id) DO UPDATE
SET enabled = EXCLUDED.enabled, weekly_report = EXCLUDED.weekly_report, report_recipients = EXCLUDED.report_recipients,
    status = CASE WHEN EXCLUDED.enabled THEN website_monitors.status ELSE 'unknown' END,
    failures = CASE WHEN EXCLUDED.enabled THEN website_monitors.failures ELSE 0 END`,
		a.TenantID, site, in.Enabled, in.WeeklyReport, recipients); err != nil {
		return Monitor{}, err
	}
	if !in.Enabled {
		if _, err := database.ClearNotificationMark(ctx, tx, a.TenantID, "website.down:"+site.String()); err != nil {
			return Monitor{}, err
		}
	}
	_ = database.Audit(ctx, tx, a, "website.monitor_saved", "analytics_site", site)
	return GetMonitor(ctx, tx, a, site)
}

type probe struct {
	status     int
	responseMS int
	err        string
	sslExpires *time.Time
}

// URLFor bildet die geprüfte Adresse; Tests ersetzen sie durch einen lokalen Server.
var URLFor = func(domain string) string { return "https://" + domain + "/" }

func check(ctx context.Context, client *http.Client, domain string) probe {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, URLFor(domain), nil)
	if err != nil {
		return probe{err: "Ungültige Adresse."}
	}
	req.Header.Set("User-Agent", "Manduo-Uptime/1.0")
	start := time.Now()
	res, err := client.Do(req)
	elapsed := int(time.Since(start).Milliseconds())
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "certificate"):
			msg = "SSL-Zertifikat ungültig."
		case strings.Contains(msg, "no such host"):
			msg = "Domain nicht gefunden (DNS)."
		case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "timeout"):
			msg = "Zeitüberschreitung nach 15 Sekunden."
		case strings.Contains(msg, "connection refused"):
			msg = "Verbindung abgelehnt."
		default:
			msg = "Nicht erreichbar."
		}
		return probe{err: msg, responseMS: elapsed}
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	p := probe{status: res.StatusCode, responseMS: elapsed}
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		exp := res.TLS.PeerCertificates[0].NotAfter
		p.sslExpires = &exp
	}
	if res.StatusCode >= 500 {
		p.err = fmt.Sprintf("Serverfehler (HTTP %d).", res.StatusCode)
	}
	return p
}

// CheckWebsites prüft alle überwachten Websites des Mandanten und meldet Ausfälle, die
// Wiederherstellung und bald ablaufende SSL-Zertifikate.
func CheckWebsites(client *http.Client) func(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error {
		rows, err := tx.Query(ctx, `
SELECT s.id, s.name, s.domain, coalesce(m.status, 'unknown'), coalesce(m.failures, 0)
FROM analytics_sites s
LEFT JOIN website_monitors m ON m.tenant_id = s.tenant_id AND m.site_id = s.id
WHERE s.tenant_id = $1 AND coalesce(m.enabled, true) AND s.domain <> ''`, a.TenantID)
		if err != nil {
			return err
		}
		type site struct {
			id                   uuid.UUID
			name, domain, status string
			failures             int
		}
		sites, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (s site, err error) {
			err = r.Scan(&s.id, &s.name, &s.domain, &s.status, &s.failures)
			return s, err
		})
		if err != nil {
			return err
		}
		for _, s := range sites {
			p := check(ctx, client, s.domain)
			failures := 0
			if p.err != "" {
				failures = s.failures + 1
			}
			status := s.status
			switch {
			case p.err == "":
				status = "up"
			case failures >= downAfter:
				status = "down"
			}
			var httpStatus *int
			if p.status > 0 {
				httpStatus = &p.status
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO website_monitors (tenant_id, site_id, status, failures, http_status, response_ms, error, ssl_expires_at, checked_at, changed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
ON CONFLICT (tenant_id, site_id) DO UPDATE
SET status = EXCLUDED.status, failures = EXCLUDED.failures, http_status = EXCLUDED.http_status,
    response_ms = EXCLUDED.response_ms, error = EXCLUDED.error,
    ssl_expires_at = coalesce(EXCLUDED.ssl_expires_at, website_monitors.ssl_expires_at), checked_at = EXCLUDED.checked_at,
    changed_at = CASE WHEN website_monitors.status <> EXCLUDED.status THEN EXCLUDED.checked_at ELSE website_monitors.changed_at END`,
				a.TenantID, s.id, status, failures, httpStatus, p.responseMS, p.err, p.sslExpires, now); err != nil {
				return err
			}
			href := "/websites"
			downKey := "website.down:" + s.id.String()
			if status == "down" {
				if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, downKey, "website.down", "Website nicht erreichbar: "+s.name,
					s.domain+": "+p.err, href); err != nil {
					return err
				}
			} else if status == "up" {
				cleared, err := database.ClearNotificationMark(ctx, tx, a.TenantID, downKey)
				if err != nil {
					return err
				}
				if cleared {
					if err := database.NotifyStaff(ctx, tx, a.TenantID, "website.up", "Website wieder erreichbar: "+s.name,
						s.domain+" antwortet wieder.", href); err != nil {
						return err
					}
				}
			}
			if p.sslExpires != nil {
				days := int(p.sslExpires.Sub(now).Hours() / 24)
				if days <= sslWarnDays {
					if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "website.ssl:"+s.id.String()+":"+p.sslExpires.Format(time.DateOnly),
						"website.ssl_expiring", "SSL-Zertifikat läuft ab: "+s.name,
						fmt.Sprintf("Das Zertifikat von %s läuft am %s ab (in %d Tagen).", s.domain, p.sslExpires.In(berlin()).Format("02.01.2006"), max(days, 0)),
						href); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
}

func berlin() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}

// WeeklyReport ist der Wochenbericht einer Website an ihre Empfänger.
type WeeklyReport struct {
	Recipients    []string
	Subject, Text string
}

// WeeklyReports stellt montags ab 8 Uhr die Wochenberichte zusammen, je Website und Woche einmal.
func WeeklyReports(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) ([]WeeklyReport, error) {
	local := now.In(berlin())
	if local.Weekday() != time.Monday || local.Hour() < 8 {
		return nil, nil
	}
	year, week := local.AddDate(0, 0, -1).ISOWeek()
	rows, err := tx.Query(ctx, `
SELECT s.id, s.name, s.domain, m.report_recipients
FROM analytics_sites s JOIN website_monitors m ON m.tenant_id = s.tenant_id AND m.site_id = s.id
WHERE s.tenant_id = $1 AND m.weekly_report AND cardinality(m.report_recipients) > 0`, a.TenantID)
	if err != nil {
		return nil, err
	}
	type site struct {
		id           uuid.UUID
		name, domain string
		recipients   []string
	}
	sites, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (s site, err error) {
		err = r.Scan(&s.id, &s.name, &s.domain, &s.recipients)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	var out []WeeklyReport
	for _, s := range sites {
		tag, err := tx.Exec(ctx, `INSERT INTO notification_marks (tenant_id, key) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			a.TenantID, fmt.Sprintf("website.report:%s:%d-%02d", s.id, year, week))
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		sum, err := GetSummary(ctx, tx, a, s.id, 7)
		if err != nil {
			return nil, err
		}
		out = append(out, WeeklyReport{
			Recipients: s.recipients,
			Subject:    fmt.Sprintf("Wochenbericht %s – KW %d", s.name, week),
			Text:       ReportText(s.name, s.domain, week, sum),
		})
	}
	return out, nil
}

// ReportText ist der Text des Wochenberichts einer Website.
func ReportText(name, domain string, week int, s Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Guten Tag,\n\nhier ist der Wochenbericht für %s (%s), Kalenderwoche %d.\n\n", name, domain, week)
	fmt.Fprintf(&b, "Besucher: %d\nSeitenaufrufe: %d\nAbsprungrate: %d %%\nDurchschnittliche Verweildauer: %d:%02d Minuten\n",
		s.Visitors, s.Pageviews, s.BounceRatePercent, s.AvgDurationSec/60, s.AvgDurationSec%60)
	list := func(title string, items []MetricBucket) {
		if len(items) == 0 {
			return
		}
		b.WriteString("\n" + title + ":\n")
		for i, it := range items {
			if i == 5 {
				break
			}
			fmt.Fprintf(&b, "%d. %s (%d)\n", i+1, it.Label, it.Count)
		}
	}
	list("Meistbesuchte Seiten", s.TopPages)
	list("Herkunft", s.TopReferrers)
	b.WriteString("\nMit freundlichen Grüßen")
	return b.String()
}
