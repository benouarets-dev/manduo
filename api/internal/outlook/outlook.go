// Package outlook bindet Outlook-Kalender (Microsoft 365) an die Terminbuchung an.
//
// Manduo arbeitet mit delegierten Berechtigungen und zwei mandantenfähigen Apps in Entra ID:
// Für Gruppenkalender meldet sich ein Dienstkonto an, das Zugriff auf die Shared Mailboxes hat;
// persönliche Kalender verbindet jeder Mitarbeiter mit seinem eigenen Konto. Manduo hält die
// Tokens verschlüsselt und erneuert sie per Refresh-Token (offline_access). Eine Terminart
// nutzt einen der Kalender für den Verfügbarkeitsabgleich und legt dort Termine mit
// Teams-Besprechung an.
package outlook

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/booking"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

var (
	ErrForbidden     = errors.New("outlook: forbidden")
	ErrNotConfigured = errors.New("outlook: not connected")
	// ErrUnavailable meldet, dass auf diesem Server keine Entra-App hinterlegt ist.
	ErrUnavailable = errors.New("outlook: platform app missing")

	graphMu  sync.RWMutex
	graph    = msgraph.New()
	platform = PlatformFromEnv()
)

// authTTL begrenzt, wie lange eine begonnene Anmeldung bei Microsoft abgeschlossen werden kann.
const authTTL = 15 * time.Minute

// AppShared und AppPersonal benennen die beiden Entra-Apps; sie entsprechen der Kalenderart.
// Die Mail-Anbindungen nutzen dieselben Apps mit eigener Anmeldung und eigenen Berechtigungen.
const (
	AppShared       = "shared"
	AppPersonal     = "personal"
	AppMailShared   = "mail_shared"
	AppMailPersonal = "mail_personal"
)

func validApp(app string) bool {
	return app == AppShared || app == AppPersonal || app == AppMailShared || app == AppMailPersonal
}

func isMail(app string) bool { return app == AppMailShared || app == AppMailPersonal }

// scopes sind die delegierten Berechtigungen je App. openid liefert das Verzeichnis (tid) im
// ID-Token, User.Read das angemeldete Konto (/me).
func scopes(app string) []string {
	switch app {
	case AppMailShared:
		return []string{"offline_access", "openid", "profile", "https://graph.microsoft.com/User.Read",
			"https://graph.microsoft.com/Mail.Send.Shared",
			// Eingang mitlesen: Antworten im Protokoll und bei Tickets.
			"https://graph.microsoft.com/Mail.Read.Shared",
			"https://graph.microsoft.com/User.ReadBasic.All"}
	case AppMailPersonal:
		return []string{"offline_access", "openid", "profile", "https://graph.microsoft.com/User.Read",
			"https://graph.microsoft.com/Mail.Send"}
	}
	if app == AppShared {
		return []string{"offline_access", "openid", "profile", "https://graph.microsoft.com/User.Read",
			"https://graph.microsoft.com/Calendars.ReadWrite.Shared",
			"https://graph.microsoft.com/User.ReadBasic.All"}
	}
	return []string{"offline_access", "openid", "profile", "https://graph.microsoft.com/User.Read",
		"https://graph.microsoft.com/Calendars.ReadWrite"}
}

// Platform ist eine zentrale, mandantenfähige App von Manduo in Entra ID.
type Platform struct {
	ClientID     string
	ClientSecret string
}

func (p Platform) available() bool { return p.ClientID != "" && p.ClientSecret != "" }

func (p Platform) app() msgraph.App {
	return msgraph.App{ClientID: p.ClientID, ClientSecret: p.ClientSecret}
}

// Platforms sind die Apps für Gruppen- und persönliche Kalender sowie für den Mailversand
// über Shared Mailboxes und persönliche Postfächer.
type Platforms struct {
	Shared       Platform
	Personal     Platform
	MailShared   Platform
	MailPersonal Platform
}

func (p Platforms) get(app string) Platform {
	switch app {
	case AppPersonal:
		return p.Personal
	case AppMailShared:
		return p.MailShared
	case AppMailPersonal:
		return p.MailPersonal
	}
	return p.Shared
}

// PlatformFromEnv liest die Apps aus MANDUO_MS_SHARED_CLIENT_ID/_SECRET,
// MANDUO_MS_PERSONAL_CLIENT_ID/_SECRET, MANDUO_MS_MAIL_SHARED_CLIENT_ID/_SECRET und
// MANDUO_MS_MAIL_PERSONAL_CLIENT_ID/_SECRET.
func PlatformFromEnv() Platforms {
	env := func(name string) string { return strings.TrimSpace(os.Getenv(name)) }
	return Platforms{
		Shared:       Platform{ClientID: env("MANDUO_MS_SHARED_CLIENT_ID"), ClientSecret: env("MANDUO_MS_SHARED_CLIENT_SECRET")},
		Personal:     Platform{ClientID: env("MANDUO_MS_PERSONAL_CLIENT_ID"), ClientSecret: env("MANDUO_MS_PERSONAL_CLIENT_SECRET")},
		MailShared:   Platform{ClientID: env("MANDUO_MS_MAIL_SHARED_CLIENT_ID"), ClientSecret: env("MANDUO_MS_MAIL_SHARED_CLIENT_SECRET")},
		MailPersonal: Platform{ClientID: env("MANDUO_MS_MAIL_PERSONAL_CLIENT_ID"), ClientSecret: env("MANDUO_MS_MAIL_PERSONAL_CLIENT_SECRET")},
	}
}

// UsePlatform ersetzt die Entra-Apps, etwa in Tests; die Rückgabe stellt die vorherigen wieder her.
func UsePlatform(p Platforms) (restore func()) {
	graphMu.Lock()
	prev := platform
	platform = p
	graphMu.Unlock()
	return func() {
		graphMu.Lock()
		platform = prev
		graphMu.Unlock()
	}
}

func currentPlatform(app string) Platform {
	graphMu.RLock()
	defer graphMu.RUnlock()
	return platform.get(app)
}

// UseGraph ersetzt den Graph-Client, etwa in Tests; die Rückgabe stellt den vorherigen wieder her.
func UseGraph(c *msgraph.Client) (restore func()) {
	graphMu.Lock()
	prev := graph
	graph = c
	graphMu.Unlock()
	return func() {
		graphMu.Lock()
		graph = prev
		graphMu.Unlock()
	}
}

func client() *msgraph.Client {
	graphMu.RLock()
	defer graphMu.RUnlock()
	return graph
}

func tokenContext(tenant uuid.UUID, kind string, id uuid.UUID) string {
	return "outlook:" + tenant.String() + ":" + kind + ":" + id.String()
}

// App ist der Stand einer der beiden Integrationen. Für Gruppenkalender beschreibt sie das
// angemeldete Dienstkonto; für persönliche Kalender nur, ob die App auf dem Server bereitsteht.
type App struct {
	// Available ist falsch, solange auf dem Server keine Entra-App hinterlegt ist.
	Available bool `json:"available"`
	// Configured: Das Dienstkonto ist angemeldet (nur Gruppenkalender).
	Configured    bool       `json:"configured"`
	AccountEmail  string     `json:"accountEmail"`
	AccountName   string     `json:"accountName"`
	ConnectedAt   *time.Time `json:"connectedAt,omitempty"`
	LastTestedAt  *time.Time `json:"lastTestedAt,omitempty"`
	LastTestError string     `json:"lastTestError"`
}

type Calendar struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"` // shared | personal
	Mailbox       string     `json:"mailbox"`
	DisplayName   string     `json:"displayName"`
	UserID        *uuid.UUID `json:"userId,omitempty"`
	OwnerName     string     `json:"ownerName"`
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty"`
	LastError     string     `json:"lastError"`
}

// Apps fasst den Stand beider Integrationen zusammen.
type Apps struct {
	Shared   App `json:"shared"`
	Personal App `json:"personal"`
}

// CalendarInput wählt eine Shared Mailbox aus der Postfachsuche.
type CalendarInput struct {
	Mailbox     string `json:"mailbox"`
	DisplayName string `json:"displayName"`
	GraphID     string `json:"graphId"`
}

// Overview ist der Stand der Integration aus Sicht des angemeldeten Mitarbeiters.
type Overview struct {
	Apps      Apps       `json:"apps"`
	Calendars []Calendar `json:"calendars"`
	// Personal ist der persönliche Kalender des angemeldeten Mitarbeiters.
	Personal  *Calendar `json:"personal,omitempty"`
	CanManage bool      `json:"canManage"`
}

func GetOverview(ctx context.Context, tx pgx.Tx, a database.Actor) (Overview, error) {
	out := Overview{Calendars: []Calendar{}, CanManage: a.Role.CanManage()}
	out.Apps.Shared.Available = currentPlatform(AppShared).available()
	out.Apps.Personal.Available = currentPlatform(AppPersonal).available()
	err := tx.QueryRow(ctx, `
SELECT account_email, account_name, connected_at, last_tested_at, last_test_error
FROM outlook_app_registrations WHERE tenant_id = $1 AND app = 'shared'`, a.TenantID).
		Scan(&out.Apps.Shared.AccountEmail, &out.Apps.Shared.AccountName, &out.Apps.Shared.ConnectedAt,
			&out.Apps.Shared.LastTestedAt, &out.Apps.Shared.LastTestError)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Overview{}, err
	default:
		out.Apps.Shared.Configured = true
	}
	rows, err := tx.Query(ctx, `
SELECT c.id, c.kind, c.mailbox, c.display_name, c.user_id, COALESCE(u.display_name, ''),
       c.last_checked_at, c.last_error
FROM outlook_calendars c
LEFT JOIN users u ON u.id = c.user_id
WHERE c.tenant_id = $1
ORDER BY c.kind DESC, lower(c.display_name), c.id`, a.TenantID)
	if err != nil {
		return Overview{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Calendar
		if err := rows.Scan(&c.ID, &c.Kind, &c.Mailbox, &c.DisplayName, &c.UserID, &c.OwnerName, &c.LastCheckedAt, &c.LastError); err != nil {
			return Overview{}, err
		}
		out.Calendars = append(out.Calendars, c)
		if c.UserID != nil && *c.UserID == a.UserID {
			own := c
			out.Personal = &own
		}
	}
	return out, rows.Err()
}

// ConnectInput startet die Anmeldung bei Microsoft.
type ConnectInput struct {
	// RedirectURI ist die Rückleitung in die Weboberfläche; sie muss in der Entra-App eingetragen sein.
	RedirectURI string `json:"redirectUri"`
	// App ist "shared" (Dienstkonto, nur Admins) oder "personal" (eigenes Konto).
	App string `json:"app"`
}

type ConnectStart struct {
	URL string `json:"url"`
}

func mayConnect(a database.Actor, app string) bool {
	if app == AppShared || app == AppMailShared {
		return a.Role.CanManage()
	}
	return a.Role.CanTrack()
}

// StartConnect merkt sich Zufallswert und PKCE-Prüfwert und liefert die Anmeldeseite.
func StartConnect(ctx context.Context, tx pgx.Tx, a database.Actor, in ConnectInput) (ConnectStart, error) {
	if !validApp(in.App) {
		return ConnectStart{}, customers.ValidationError{"app": "Unbekannte Integration."}
	}
	if !mayConnect(a, in.App) {
		return ConnectStart{}, ErrForbidden
	}
	p := currentPlatform(in.App)
	if !p.available() {
		return ConnectStart{}, ErrUnavailable
	}
	redirect, err := url.Parse(strings.TrimSpace(in.RedirectURI))
	if err != nil || redirect.Host == "" || redirect.RawQuery != "" || redirect.Fragment != "" ||
		(redirect.Scheme != "https" && !(redirect.Scheme == "http" && isLocalHost(redirect.Hostname()))) {
		return ConnectStart{}, customers.ValidationError{"redirectUri": "Ungültige Rückleitungsadresse."}
	}
	random := make([]byte, 64)
	if _, err := rand.Read(random); err != nil {
		return ConnectStart{}, err
	}
	state := base64.RawURLEncoding.EncodeToString(random[:24])
	verifier, challenge := msgraph.PKCE(random[24:])
	if _, err := tx.Exec(ctx, `DELETE FROM outlook_auth_states WHERE tenant_id = $1 AND expires_at < now()`, a.TenantID); err != nil {
		return ConnectStart{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO outlook_auth_states (state, tenant_id, user_id, app, code_verifier, redirect_uri, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval)`,
		state, a.TenantID, a.UserID, in.App, verifier, redirect.String(), authTTL.String()); err != nil {
		return ConnectStart{}, err
	}
	return ConnectStart{URL: client().AuthorizeURL(p.app(), redirect.String(), state, challenge, scopes(in.App))}, nil
}

func isLocalHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "127.0.0.1"
}

// CallbackInput ist die Rückleitung von Microsoft nach der Anmeldung.
type CallbackInput struct {
	State            string `json:"state"`
	Code             string `json:"code"`
	Error            string `json:"error"`
	ErrorDescription string `json:"errorDescription"`
}

type ConnectOutcome struct {
	// App ist die Integration, mit der angemeldet wurde: "shared", "personal", "mail_shared" oder "mail_personal".
	App      string       `json:"app"`
	Shared   *App         `json:"shared,omitempty"`
	Personal *Calendar    `json:"personal,omitempty"`
	Mail     *MailAccount `json:"mail,omitempty"`
}

var errExpired = customers.ValidationError{"connect": "Die Anmeldung ist abgelaufen. Bitte erneut verbinden."}

// CompleteConnect löst den Autorisierungscode ein, liest das angemeldete Konto und speichert
// die Tokens verschlüsselt: beim Gruppenkalender als Dienstkonto des Mandanten, sonst als
// persönlichen Kalender des Mitarbeiters.
func CompleteConnect(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, in CallbackInput) (ConnectOutcome, error) {
	if in.State == "" {
		return ConnectOutcome{}, errExpired
	}
	var app, verifier, redirect string
	err := database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		var expires time.Time
		err := tx.QueryRow(ctx, `
DELETE FROM outlook_auth_states WHERE tenant_id = $1 AND state = $2 AND user_id = $3
RETURNING app, code_verifier, redirect_uri, expires_at`, a.TenantID, in.State, a.UserID).
			Scan(&app, &verifier, &redirect, &expires)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && time.Now().After(expires) {
			return errExpired
		}
		return err
	})
	if err != nil {
		return ConnectOutcome{}, err
	}
	if !mayConnect(a, app) {
		return ConnectOutcome{}, ErrForbidden
	}
	if in.Error != "" || in.Code == "" {
		msg := "Microsoft hat die Anmeldung nicht bestätigt."
		if in.Error == "access_denied" || in.Error == "consent_required" {
			msg = "Die Berechtigungen wurden nicht erteilt. Möglicherweise muss ein Administrator des Microsoft-365-Verzeichnisses zuerst zustimmen."
		}
		return ConnectOutcome{}, customers.ValidationError{"connect": msg}
	}
	p := currentPlatform(app)
	if !p.available() {
		return ConnectOutcome{}, ErrUnavailable
	}
	set, err := client().ExchangeCode(ctx, p.app(), in.Code, redirect, verifier, scopes(app))
	if err != nil {
		return ConnectOutcome{}, customers.ValidationError{"connect": "Anmeldung bei Microsoft fehlgeschlagen: " + describe(err)}
	}
	if set.TenantID == "" || set.RefreshToken == "" {
		return ConnectOutcome{}, customers.ValidationError{"connect": "Microsoft hat keine dauerhafte Anmeldung übermittelt (offline_access fehlt)."}
	}
	account, err := client().Me(ctx, msgraph.StaticToken(set.AccessToken))
	if err != nil {
		return ConnectOutcome{}, customers.ValidationError{"connect": "Konto konnte nicht gelesen werden: " + describe(err)}
	}
	out := ConnectOutcome{App: app}
	err = database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		if isMail(app) {
			acc, err := saveMailAccount(ctx, tx, box, a, app, set, account)
			out.Mail = &acc
			return err
		}
		if app == AppShared {
			st := App{Available: true, Configured: true, AccountEmail: account.Mail, AccountName: account.DisplayName}
			id := uuid.Nil
			err := tx.QueryRow(ctx, `
INSERT INTO outlook_app_registrations (tenant_id, app, ms_tenant_id, account_email, account_name,
  refresh_token_encrypted, access_token_encrypted, access_expires_at, connected_at, connected_by)
VALUES ($1, 'shared', $2, $3, $4, $5, $6, $7, now(), $8)
ON CONFLICT (tenant_id, app) DO UPDATE
SET ms_tenant_id = EXCLUDED.ms_tenant_id, account_email = EXCLUDED.account_email,
    account_name = EXCLUDED.account_name, refresh_token_encrypted = EXCLUDED.refresh_token_encrypted,
    access_token_encrypted = EXCLUDED.access_token_encrypted, access_expires_at = EXCLUDED.access_expires_at,
    connected_at = now(), connected_by = EXCLUDED.connected_by,
    last_tested_at = now(), last_test_error = '', updated_at = now()
RETURNING connected_at`,
				a.TenantID, set.TenantID, account.Mail, account.DisplayName,
				box.Seal(set.RefreshToken, tokenContext(a.TenantID, AppShared, id)+":refresh"),
				box.Seal(set.AccessToken, tokenContext(a.TenantID, AppShared, id)+":access"),
				set.Expires, a.UserID).Scan(&st.ConnectedAt)
			if err != nil {
				return err
			}
			out.Shared = &st
			return database.Audit(ctx, tx, a, "outlook.shared_connected", "tenant", a.TenantID)
		}
		var name string
		if err := tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&name); err != nil {
			return err
		}
		// Die Kalender-ID ist Teil des Verschlüsselungskontexts; deshalb erst anlegen, dann versiegeln.
		c, err := scanCalendar(tx.QueryRow(ctx, `
INSERT INTO outlook_calendars (tenant_id, kind, mailbox, display_name, user_id, graph_user_id, ms_tenant_id, refresh_token_encrypted)
VALUES ($1, 'personal', $2, $3, $4, $5, $6, ''::bytea)
ON CONFLICT (tenant_id, user_id) WHERE kind = 'personal' DO UPDATE
SET mailbox = EXCLUDED.mailbox, display_name = EXCLUDED.display_name, graph_user_id = EXCLUDED.graph_user_id,
    ms_tenant_id = EXCLUDED.ms_tenant_id, last_checked_at = now(), last_error = '', updated_at = now()
RETURNING `+calendarColumns, a.TenantID, account.Mail, name, a.UserID, account.ID, set.TenantID))
		if err != nil {
			return calendarWriteError(err)
		}
		if _, err := tx.Exec(ctx, `
UPDATE outlook_calendars SET refresh_token_encrypted = $3, access_token_encrypted = $4, access_expires_at = $5
WHERE tenant_id = $1 AND id = $2`, a.TenantID, c.ID,
			box.Seal(set.RefreshToken, tokenContext(a.TenantID, AppPersonal, c.ID)+":refresh"),
			box.Seal(set.AccessToken, tokenContext(a.TenantID, AppPersonal, c.ID)+":access"), set.Expires); err != nil {
			return err
		}
		c.OwnerName = name
		out.Personal = &c
		return database.Audit(ctx, tx, a, "outlook.personal_connected", "outlook_calendar", c.ID)
	})
	return out, err
}

// DeleteApp trennt eine Integration: beim Gruppenkalender das Dienstkonto samt aller
// Gruppenkalender, beim persönlichen Kalender alle persönlichen Kalender des Mandanten.
func DeleteApp(ctx context.Context, tx pgx.Tx, a database.Actor, app string) error {
	if !a.Role.CanManage() {
		return ErrForbidden
	}
	var (
		tag pgconn.CommandTag
		err error
	)
	switch app {
	case AppShared:
		tag, err = tx.Exec(ctx, `DELETE FROM outlook_app_registrations WHERE tenant_id = $1 AND app = 'shared'`, a.TenantID)
	case AppPersonal:
		tag, err = tx.Exec(ctx, `DELETE FROM outlook_calendars WHERE tenant_id = $1 AND kind = 'personal'`, a.TenantID)
	default:
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "outlook.disconnected."+app, "tenant", a.TenantID)
}

func calendarWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return customers.ValidationError{"mailbox": "Dieses Postfach ist bereits angebunden."}
		case "23503":
			return customers.ValidationError{"mailbox": "Zuerst das Dienstkonto für Gruppenkalender verbinden."}
		}
	}
	return err
}

func scanCalendar(row pgx.Row) (Calendar, error) {
	var c Calendar
	err := row.Scan(&c.ID, &c.Kind, &c.Mailbox, &c.DisplayName, &c.UserID, &c.LastCheckedAt, &c.LastError)
	return c, err
}

const calendarColumns = `id, kind, mailbox, display_name, user_id, last_checked_at, last_error`

// AddSharedCalendar bindet eine Shared Mailbox aus der Postfachsuche an; nur für Admins.
func AddSharedCalendar(ctx context.Context, tx pgx.Tx, a database.Actor, in CalendarInput) (Calendar, error) {
	if !a.Role.CanManage() {
		return Calendar{}, ErrForbidden
	}
	in.Mailbox = strings.TrimSpace(in.Mailbox)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.GraphID = strings.TrimSpace(in.GraphID)
	v := customers.ValidationError{}
	if addr, err := mail.ParseAddress(in.Mailbox); err != nil || addr.Address != in.Mailbox {
		v["mailbox"] = "Gültige E-Mail-Adresse des Postfachs angeben."
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Mailbox
	}
	if utf8.RuneCountInString(in.DisplayName) > 120 {
		v["displayName"] = "Höchstens 120 Zeichen."
	}
	if utf8.RuneCountInString(in.GraphID) > 100 {
		v["graphId"] = "Ungültiges Postfach."
	}
	if len(v) > 0 {
		return Calendar{}, v
	}
	c, err := scanCalendar(tx.QueryRow(ctx, `
INSERT INTO outlook_calendars (tenant_id, kind, mailbox, display_name, graph_user_id)
VALUES ($1, 'shared', $2, $3, $4)
RETURNING `+calendarColumns, a.TenantID, in.Mailbox, in.DisplayName, in.GraphID))
	if err != nil {
		return Calendar{}, calendarWriteError(err)
	}
	return c, database.Audit(ctx, tx, a, "outlook.calendar_added", "outlook_calendar", c.ID)
}

// DeleteCalendar trennt einen Kalender; persönliche darf der Besitzer selbst trennen.
func DeleteCalendar(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	if err := mayEdit(ctx, tx, a, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM outlook_calendars WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "outlook.calendar_removed", "outlook_calendar", id)
}

func mayEdit(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var owner *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT user_id FROM outlook_calendars WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if a.Role.CanManage() || owner != nil && *owner == a.UserID {
		return nil
	}
	return ErrForbidden
}

// tokens hält die Anmeldungen und erneuert abgelaufene Zugriffstokens per Refresh-Token.
type tokens struct {
	pool *pgxpool.Pool
	box  *secrets.Box
}

// target ist ein Kalender samt der Anmeldung, mit der Graph darauf zugreift.
type target struct {
	id      uuid.UUID
	kind    string
	mailbox string // Graph-Objekt-ID oder Adresse
}

// loadTarget liest einen Kalender und prüft, dass seine Anmeldung vorliegt.
func loadTarget(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID) (target, error) {
	t := target{id: id}
	var connected bool
	err := tx.QueryRow(ctx, `
SELECT c.kind, COALESCE(NULLIF(c.graph_user_id, ''), c.mailbox),
       CASE WHEN c.kind = 'personal' THEN c.refresh_token_encrypted IS NOT NULL
            ELSE EXISTS (SELECT 1 FROM outlook_app_registrations r WHERE r.tenant_id = c.tenant_id AND r.app = 'shared') END
FROM outlook_calendars c WHERE c.tenant_id = $1 AND c.id = $2`, tenant, id).Scan(&t.kind, &t.mailbox, &connected)
	if err != nil {
		return t, err
	}
	if !connected {
		return t, ErrNotConfigured
	}
	return t, nil
}

// credentials liefert Zugriffstokens für einen Kalender: beim Gruppenkalender die des
// Dienstkontos, sonst die des Mitarbeiters.
func (t tokens) credentials(tenant uuid.UUID, kind string, calendarID uuid.UUID) msgraph.Credentials {
	return msgraph.Credentials{Token: func(ctx context.Context) (string, error) { return t.token(ctx, tenant, kind, calendarID) }}
}

func (t tokens) token(ctx context.Context, tenant uuid.UUID, kind string, calendarID uuid.UUID) (string, error) {
	p := currentPlatform(kind)
	if !p.available() {
		return "", ErrUnavailable
	}
	owner := uuid.Nil
	query := `
SELECT ms_tenant_id, refresh_token_encrypted, access_token_encrypted, access_expires_at
FROM outlook_app_registrations WHERE tenant_id = $1 AND app = 'shared' AND $2::uuid IS NOT NULL`
	update := `
UPDATE outlook_app_registrations
SET refresh_token_encrypted = $3, access_token_encrypted = $4, access_expires_at = $5, updated_at = now()
WHERE tenant_id = $1 AND app = 'shared' AND $2::uuid IS NOT NULL`
	if kind == AppPersonal {
		owner = calendarID
		query = `
SELECT ms_tenant_id, refresh_token_encrypted, access_token_encrypted, access_expires_at
FROM outlook_calendars WHERE tenant_id = $1 AND id = $2 AND kind = 'personal'`
		update = `
UPDATE outlook_calendars
SET refresh_token_encrypted = $3, access_token_encrypted = $4, access_expires_at = $5, updated_at = now()
WHERE tenant_id = $1 AND id = $2`
	}
	ctxName := tokenContext(tenant, kind, owner)
	var (
		msTenant        string
		refresh, access []byte
		expires         *time.Time
	)
	err := database.WithWorkerTenant(ctx, t.pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, query, tenant, calendarID).Scan(&msTenant, &refresh, &access, &expires)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotConfigured
	}
	if err != nil {
		return "", err
	}
	if access != nil && expires != nil && time.Now().Before(*expires) {
		if tok, err := t.box.Open(access, ctxName+":access"); err == nil {
			return tok, nil
		}
	}
	rt, err := t.box.Open(refresh, ctxName+":refresh")
	if err != nil {
		return "", err
	}
	set, err := client().Refresh(ctx, p.app(), msTenant, rt, scopes(kind))
	if err != nil {
		return "", err
	}
	// Auch bei abgebrochener Anfrage den neuen Refresh-Token sichern.
	saveCtx := context.WithoutCancel(ctx)
	err = database.WithWorkerTenant(saveCtx, t.pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(saveCtx, update, tenant, calendarID,
			t.box.Seal(set.RefreshToken, ctxName+":refresh"), t.box.Seal(set.AccessToken, ctxName+":access"), set.Expires)
		return err
	})
	return set.AccessToken, err
}

// TestResult ist das Ergebnis eines Verbindungstests.
type TestResult struct {
	OK        bool      `json:"ok"`
	Error     string    `json:"error"`
	CheckedAt time.Time `json:"checkedAt"`
}

// describe übersetzt Graph-Fehler in Hinweise für die Einrichtung.
func describe(err error) string {
	var gErr *msgraph.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotConfigured):
		return "Outlook ist noch nicht verbunden."
	case errors.Is(err, msgraph.ErrReauthenticate):
		return "Die Anmeldung bei Microsoft ist abgelaufen oder wurde widerrufen. Bitte erneut verbinden."
	case errors.Is(err, ErrUnavailable):
		return "Outlook ist auf diesem Server nicht eingerichtet."
	case errors.Is(err, msgraph.ErrNotFound):
		return "Postfach nicht gefunden. Prüfe die Adresse und ob das Postfach in Exchange Online liegt."
	case errors.As(err, &gErr) && (gErr.Code == "invalid_client" || gErr.Code == "unauthorized_client"):
		return "Microsoft hat die App von Manduo abgelehnt. Bitte den Betreiber kontaktieren."
	case errors.As(err, &gErr) && (gErr.Status == 401 || gErr.Status == 403):
		return "Zugriff verweigert: Das angemeldete Konto hat keine Berechtigung auf diesen Kalender. Für Shared Mailboxes braucht das Dienstkonto in Exchange Vollzugriff oder Bearbeitungsrechte auf den Kalender."
	case errors.As(err, &gErr):
		msg := gErr.Error()
		if utf8.RuneCountInString(msg) > 300 {
			msg = string([]rune(msg)[:300])
		}
		return msg
	default:
		return "Microsoft Graph ist nicht erreichbar."
	}
}

// TestApp prüft die Anmeldung des Dienstkontos für Gruppenkalender.
func TestApp(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, app string) (TestResult, error) {
	if !a.Role.CanManage() {
		return TestResult{}, ErrForbidden
	}
	if app != AppShared {
		return TestResult{}, customers.ErrNotFound
	}
	res := TestResult{CheckedAt: time.Now().UTC()}
	_, err := client().Me(ctx, tokens{pool, box}.credentials(a.TenantID, AppShared, uuid.Nil))
	if errors.Is(err, ErrNotConfigured) {
		return TestResult{}, customers.ErrNotFound
	}
	res.OK, res.Error = err == nil, describe(err)
	return res, database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(ctx, `
UPDATE outlook_app_registrations SET last_tested_at = $2, last_test_error = $3 WHERE tenant_id = $1 AND app = 'shared'`,
			a.TenantID, res.CheckedAt, res.Error)
		return err
	})
}

// Mailboxes listet Postfächer im Verzeichnis des Dienstkontos zur Auswahl eines Gruppenkalenders.
func Mailboxes(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, query string) ([]msgraph.Mailbox, error) {
	if !a.Role.CanManage() {
		return nil, ErrForbidden
	}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > 100 {
		query = string([]rune(query)[:100])
	}
	out, err := client().Mailboxes(ctx, tokens{pool, box}.credentials(a.TenantID, AppShared, uuid.Nil), query)
	if errors.Is(err, ErrNotConfigured) || errors.Is(err, ErrUnavailable) {
		return nil, err
	}
	if err != nil {
		return nil, customers.ValidationError{"mailbox": describe(err)}
	}
	return out, nil
}

// TestCalendar liest die nächsten 24 Stunden des Kalenders und hält das Ergebnis fest.
func TestCalendar(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, id uuid.UUID) (TestResult, error) {
	var t target
	err := database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) (err error) {
		if err := mayEdit(ctx, tx, a, id); err != nil {
			return err
		}
		t, err = loadTarget(ctx, tx, a.TenantID, id)
		if errors.Is(err, ErrNotConfigured) {
			return nil
		}
		return err
	})
	if err != nil {
		return TestResult{}, err
	}
	res := TestResult{CheckedAt: time.Now().UTC()}
	_, err = client().BusyTimes(ctx, tokens{pool, box}.credentials(a.TenantID, t.kind, id), t.mailbox, res.CheckedAt, res.CheckedAt.Add(24*time.Hour))
	res.OK, res.Error = err == nil, describe(err)
	return res, recordCalendarCheck(ctx, pool, a.TenantID, id, res.CheckedAt, res.Error)
}

func recordCalendarCheck(ctx context.Context, pool *pgxpool.Pool, tenant, id uuid.UUID, at time.Time, msg string) error {
	return database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(ctx, `
UPDATE outlook_calendars SET last_checked_at = $3, last_error = $4 WHERE tenant_id = $1 AND id = $2`,
			tenant, id, at, msg)
		return err
	})
}

// Calendars verbindet die Terminbuchung mit Outlook und erfüllt booking.ExternalCalendar.
type Calendars struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
}

var _ booking.ExternalCalendar = Calendars{}

// Busy liest belegte Zeiten aus dem Outlook-Kalender der Terminart. Ohne zugeordneten
// Kalender gibt es nichts abzugleichen. Fehler werden am Kalender vermerkt und an den
// Aufrufer gegeben, der dann keine Zeiten anbietet.
func (c Calendars) Busy(ctx context.Context, tenantID, eventTypeID uuid.UUID, from, to time.Time, exclude uuid.UUID) ([]booking.Interval, error) {
	var (
		calendarID *uuid.UUID
		t          target
		excludeID  string
	)
	err := database.WithWorkerTenant(ctx, c.Pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		err := tx.QueryRow(ctx, `SELECT outlook_calendar_id FROM booking_event_types WHERE tenant_id = $1 AND id = $2`,
			tenantID, eventTypeID).Scan(&calendarID)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && calendarID == nil {
			calendarID = nil
			return nil
		}
		if err != nil {
			return err
		}
		if exclude != uuid.Nil {
			if err := tx.QueryRow(ctx, `SELECT outlook_event_id FROM bookings WHERE tenant_id = $1 AND id = $2`,
				tenantID, exclude).Scan(&excludeID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		t, err = loadTarget(ctx, tx, tenantID, *calendarID)
		return err
	})
	if err != nil || calendarID == nil {
		return nil, err
	}
	return c.busyIn(ctx, tenantID, t, from, to, excludeID)
}

// HostBusy liest belegte Zeiten aus dem persönlichen Kalender eines Mitarbeiters. Ohne
// verbundenen Kalender gibt es nichts abzugleichen.
func (c Calendars) HostBusy(ctx context.Context, tenantID, userID uuid.UUID, from, to time.Time, exclude uuid.UUID) ([]booking.Interval, error) {
	var (
		calendarID *uuid.UUID
		t          target
		excludeID  string
	)
	err := database.WithWorkerTenant(ctx, c.Pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		err := tx.QueryRow(ctx, `SELECT id FROM outlook_calendars WHERE tenant_id = $1 AND user_id = $2 AND kind = 'personal'`,
			tenantID, userID).Scan(&calendarID)
		if errors.Is(err, pgx.ErrNoRows) {
			calendarID = nil
			return nil
		}
		if err != nil {
			return err
		}
		if exclude != uuid.Nil {
			if err := tx.QueryRow(ctx, `SELECT outlook_event_id FROM bookings WHERE tenant_id = $1 AND id = $2`,
				tenantID, exclude).Scan(&excludeID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		t, err = loadTarget(ctx, tx, tenantID, *calendarID)
		return err
	})
	if err != nil || calendarID == nil {
		return nil, err
	}
	return c.busyIn(ctx, tenantID, t, from, to, excludeID)
}

// busyIn liest belegte Zeiten eines Kalenders und vermerkt Fehler am Kalender.
func (c Calendars) busyIn(ctx context.Context, tenantID uuid.UUID, t target, from, to time.Time, excludeID string) ([]booking.Interval, error) {
	events, err := client().BusyTimes(ctx, tokens{c.Pool, c.Box}.credentials(tenantID, t.kind, t.id), t.mailbox, from, to)
	if err != nil {
		_ = recordCalendarCheck(context.WithoutCancel(ctx), c.Pool, tenantID, t.id, time.Now().UTC(), describe(err))
		return nil, err
	}
	out := make([]booking.Interval, 0, len(events))
	for _, e := range events {
		if excludeID != "" && e.ID == excludeID {
			continue
		}
		out = append(out, booking.Interval{Start: e.Start, End: e.End})
	}
	return out, nil
}

type syncState struct {
	status, eventTitle, number, notes          string
	guestName, guestEmail, guestCompany, phone string
	location, reason, eventID, joinURL         string
	startsAt, endsAt                           time.Time
	calendarID                                 *uuid.UUID
	mailbox                                    string
	teams                                      bool
	// desired ist der Kalender, in den der Termin gehört: der persönliche des zugewiesenen
	// Mitarbeiters, sonst der Kalender der Terminart.
	desired             *uuid.UUID
	hostEmail, hostName string
	hostCalendar        *uuid.UUID
}

// SyncResult ist der Stand einer Buchung im Outlook-Kalender nach dem Abgleich.
type SyncResult struct {
	Status   string `json:"status"` // none | synced | failed
	Error    string `json:"error"`
	JoinURL  string `json:"teamsJoinUrl"`
	Location string `json:"location"`
}

// SyncBooking überträgt eine Buchung in den Outlook-Kalender: bestätigte Buchungen werden
// angelegt bzw. verschoben, abgesagte abgesagt. Schlägt Graph fehl, bleibt die Buchung
// bestehen und wird als „failed“ markiert, damit sie in der Terminliste erneut übertragen
// werden kann.
func (c Calendars) SyncBooking(ctx context.Context, tenantID, bookingID uuid.UUID) (SyncResult, error) {
	var (
		st syncState
		t  target
	)
	err := database.WithWorkerTenant(ctx, c.Pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		err := tx.QueryRow(ctx, `
SELECT b.status, e.title, b.number, b.notes, b.guest_name, b.guest_email, b.guest_company, b.guest_phone,
       b.location, b.cancellation_reason, b.outlook_event_id, b.teams_join_url, b.starts_at, b.ends_at,
       b.outlook_calendar_id, COALESCE(hc.id, e.outlook_calendar_id), hc.id,
       COALESCE(hu.email, ''), COALESCE(hu.display_name, ''), e.teams_meeting
FROM bookings b
JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
LEFT JOIN users hu ON hu.id = b.host_user_id
LEFT JOIN outlook_calendars hc ON hc.tenant_id = b.tenant_id AND hc.user_id = b.host_user_id AND hc.kind = 'personal'
WHERE b.tenant_id = $1 AND b.id = $2`, tenantID, bookingID).Scan(
			&st.status, &st.eventTitle, &st.number, &st.notes, &st.guestName, &st.guestEmail, &st.guestCompany, &st.phone,
			&st.location, &st.reason, &st.eventID, &st.joinURL, &st.startsAt, &st.endsAt,
			&st.calendarID, &st.desired, &st.hostCalendar, &st.hostEmail, &st.hostName, &st.teams)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		if st.eventID == "" || st.calendarID == nil {
			st.calendarID = st.desired
		}
		if st.calendarID == nil {
			return nil
		}
		t, err = loadTarget(ctx, tx, tenantID, *st.calendarID)
		st.mailbox = t.mailbox
		return err
	})
	if err != nil && !errors.Is(err, ErrNotConfigured) {
		return SyncResult{}, err
	}
	res := SyncResult{Status: "none", JoinURL: st.joinURL, Location: st.location}
	if st.calendarID == nil || errors.Is(err, ErrNotConfigured) {
		return res, nil
	}
	g := client()
	cred := tokens{c.Pool, c.Box}.credentials(tenantID, t.kind, t.id)
	var gErr error
	// Hat die Buchung beim Verschieben einen anderen Mitarbeiter bekommen, zieht der Termin in
	// dessen Kalender um: im bisherigen absagen, im neuen anlegen.
	if st.eventID != "" && st.status != "cancelled" && st.desired != nil && *st.desired != *st.calendarID {
		if gErr = g.CancelEvent(ctx, cred, st.mailbox, st.eventID, "Termin wurde einem anderen Mitarbeiter zugewiesen."); gErr == nil {
			saveCtx := context.WithoutCancel(ctx)
			err := database.WithWorkerTenant(saveCtx, c.Pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
				var err error
				t, err = loadTarget(saveCtx, tx, tenantID, *st.desired)
				return err
			})
			if err != nil {
				return SyncResult{}, err
			}
			st.calendarID, st.mailbox, st.eventID, st.joinURL = st.desired, t.mailbox, "", ""
			cred = tokens{c.Pool, c.Box}.credentials(tenantID, t.kind, t.id)
		}
	}
	attendees := []msgraph.Attendee{{Name: st.guestName, Email: st.guestEmail}}
	// Liegt der Termin nicht im eigenen Kalender des Mitarbeiters, wird er eingeladen.
	if st.hostEmail != "" && (st.hostCalendar == nil || *st.hostCalendar != *st.calendarID) {
		attendees = append(attendees, msgraph.Attendee{Name: st.hostName, Email: st.hostEmail})
	}
	switch {
	case gErr != nil:
	case st.status == "cancelled" && st.eventID != "":
		gErr = g.CancelEvent(ctx, cred, st.mailbox, st.eventID, st.reason)
	case st.status == "cancelled", st.status == "pending":
		// Nichts anzulegen: abgesagt ohne Termin oder noch nicht bestätigt.
		return res, nil
	case st.eventID != "":
		_, gErr = g.RescheduleEvent(ctx, cred, st.mailbox, st.eventID, st.startsAt, st.endsAt)
	default:
		var ev msgraph.Event
		ev, gErr = g.CreateEvent(ctx, cred, st.mailbox, msgraph.EventInput{
			TransactionID: bookingID.String(),
			Subject:       st.eventTitle + " · " + st.guestName,
			Body:          eventBody(st),
			Start:         st.startsAt,
			End:           st.endsAt,
			Location:      st.location,
			Attendees:     attendees,
			TeamsMeeting:  st.teams,
		})
		if gErr == nil {
			st.eventID = ev.ID
			if st.teams && ev.JoinURL != "" {
				st.joinURL = ev.JoinURL
				st.location = ev.JoinURL
			}
		}
	}
	res = SyncResult{Status: "synced", JoinURL: st.joinURL, Location: st.location}
	if gErr != nil {
		res.Status, res.Error = "failed", describe(gErr)
	} else if st.teams && st.joinURL == "" && st.status != "cancelled" {
		// Exchange legt den Termin auch ohne Teams-Lizenz des Postfachs an, nur ohne Besprechung.
		res.Error = "Termin angelegt, aber ohne Teams-Besprechung: Das Postfach braucht eine Teams-Lizenz."
	}
	// Auch bei abgebrochener Anfrage festhalten, was in Outlook bereits angelegt wurde.
	saveCtx := context.WithoutCancel(ctx)
	err = database.WithWorkerTenant(saveCtx, c.Pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(saveCtx, `
UPDATE bookings
SET outlook_calendar_id = $3, outlook_event_id = $4, teams_join_url = $5, location = $6,
    outlook_sync_status = $7, outlook_sync_error = $8, updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
			tenantID, bookingID, *st.calendarID, st.eventID, st.joinURL, st.location, res.Status, res.Error)
		return err
	})
	if err != nil {
		return res, err
	}
	if gErr != nil {
		return res, fmt.Errorf("outlook sync booking %s: %w", bookingID, gErr)
	}
	return res, nil
}

func eventBody(st syncState) string {
	lines := []string{"Buchung " + st.number + " über Manduo", "", "Gast: " + st.guestName + " <" + st.guestEmail + ">"}
	if st.guestCompany != "" {
		lines = append(lines, "Firma: "+st.guestCompany)
	}
	if st.phone != "" {
		lines = append(lines, "Telefon: "+st.phone)
	}
	if st.notes != "" {
		lines = append(lines, "", st.notes)
	}
	return strings.Join(lines, "\n")
}
