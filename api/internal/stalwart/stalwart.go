// Package stalwart integriert den Stalwart Mail-Server (Verbindung, Artikel-Pakete, Kunden-Kontingente & Postfächer).
package stalwart

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/netguard"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

const secretContext = "stalwart"

// ErrUnreadableSecret: Der gespeicherte Zugang passt nicht zum Schlüssel des Servers, etwa nach
// einem Schlüsselwechsel. Der Mandant muss ihn unter Integrationen neu hinterlegen.
var ErrUnreadableSecret = errors.New("Der gespeicherte Stalwart-Zugang lässt sich nicht lesen. Bitte die Zugangsdaten neu hinterlegen.")

type Config struct {
	Connected     bool       `json:"connected"`
	BaseURL       string     `json:"baseUrl"`
	AuthMode      string     `json:"authMode"` // bearer | basic
	Username      string     `json:"username"`
	HasSecret     bool       `json:"hasSecret"`
	DefaultDomain string     `json:"defaultDomain"`
	WebmailURL    string     `json:"webmailUrl"`
	IMAPHost      string     `json:"imapHost"`
	SMTPHost      string     `json:"smtpHost"`
	LastTestedAt  *time.Time `json:"lastTestedAt"`
	LastError     string     `json:"lastError"`
	LastSyncedAt  *time.Time `json:"lastSyncedAt"`
	LastSyncError string     `json:"lastSyncError"`
}

type ConfigInput struct {
	BaseURL       string `json:"baseUrl"`
	AuthMode      string `json:"authMode"`
	Username      string `json:"username"`
	Secret        string `json:"secret"`
	DefaultDomain string `json:"defaultDomain"`
	WebmailURL    string `json:"webmailUrl"`
	IMAPHost      string `json:"imapHost"`
	SMTPHost      string `json:"smtpHost"`
}

type TestResult struct {
	OK         bool      `json:"ok"`
	StatusCode int       `json:"statusCode"`
	Message    string    `json:"message"`
	TestedAt   time.Time `json:"testedAt"`
}

// Package verknüpft ein Stalwart-Kontingent (Postfach oder Speichererweiterung) mit einem Manduo-Artikel.
type Package struct {
	ID            uuid.UUID  `json:"id"`
	FamilyID      *uuid.UUID `json:"familyId,omitempty"`
	ArticleUnit   string     `json:"articleUnit,omitempty"`
	ArticleID     *uuid.UUID `json:"articleId"`
	ArticleNumber string     `json:"articleNumber,omitempty"`
	ArticleName   string     `json:"articleName,omitempty"`
	ArticlePrice  *int64     `json:"articlePriceCents,omitempty"`
	Name          string     `json:"name"`
	Service       string     `json:"service"`
	Kind          string     `json:"kind"` // mailbox | storage_addon | domain_addon
	MailboxCount  int        `json:"mailboxCount"`
	QuotaMB       int64      `json:"quotaMb"`
	BillingCycle  string     `json:"billingCycle"` // monthly | yearly | one_time
	Description   string     `json:"description"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type PackageInput struct {
	TariffArticleIDs map[string]*uuid.UUID `json:"tariffArticleIds"`
	ArticleID        *uuid.UUID            `json:"articleId"`
	Name             string                `json:"name"`
	Service          string                `json:"service"`
	Kind             string                `json:"kind"`
	MailboxCount     int                   `json:"mailboxCount"`
	QuotaMB          int64                 `json:"quotaMb"`
	BillingCycle     string                `json:"billingCycle"`
	Description      string                `json:"description"`
}

type CustomerSubscription struct {
	PackageFamilyID *uuid.UUID `json:"packageFamilyId,omitempty"`
	ID              uuid.UUID  `json:"id"`
	CustomerID      uuid.UUID  `json:"customerId"`
	PackageID       uuid.UUID  `json:"packageId"`
	PackageName     string     `json:"packageName"`
	PackageKind     string     `json:"packageKind"`
	Service         string     `json:"service"`
	CancelledAt     *time.Time `json:"cancelledAt"`
	ArticleID       *uuid.UUID `json:"articleId"`
	ArticleNumber   string     `json:"articleNumber,omitempty"`
	ArticleName     string     `json:"articleName,omitempty"`
	MailboxCount    int        `json:"mailboxCount"`
	QuotaMB         int64      `json:"quotaMb"`
	BillingCycle    string     `json:"billingCycle"`
	NextPaymentOn   *string    `json:"nextPaymentOn,omitempty"`
	Quantity        int        `json:"quantity"`
	Status          string     `json:"status"` // active | suspended | cancelled
	Note            string     `json:"note"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type CustomerSubscriptionInput struct {
	PackageID uuid.UUID `json:"packageId"`
	Quantity  int       `json:"quantity"`
	Status    string    `json:"status"`
	Note      string    `json:"note"`
}

type Mailbox struct {
	ID            uuid.UUID       `json:"id"`
	CustomerID    *uuid.UUID      `json:"customerId"`
	CustomerName  string          `json:"customerName,omitempty"`
	Domain        string          `json:"domain,omitempty"`
	PrincipalName string          `json:"principalName"`
	SelfService   bool            `json:"selfService,omitempty"`
	ExportUntil   *time.Time      `json:"exportUntil,omitempty"`
	Email         string          `json:"email"`
	DisplayName   string          `json:"displayName"`
	Aliases       []string        `json:"aliases"`
	QuotaMB       int64           `json:"quotaMb"`
	UsedMB        int64           `json:"usedMb"`
	Status        string          `json:"status"` // active | suspended
	LastSyncedAt  *time.Time      `json:"lastSyncedAt"`
	CreatedAt     time.Time       `json:"createdAt"`
	Package       *MailboxPackage `json:"package,omitempty"`
}

type MailboxInput struct {
	CustomerID  *uuid.UUID `json:"customerId,omitempty"`
	Email       string     `json:"email"`
	DisplayName string     `json:"displayName"`
	Password    string     `json:"password,omitempty"`
	Aliases     []string   `json:"aliases"`
	QuotaMB     int64      `json:"quotaMb"`
	Status      string     `json:"status"`
}

type CustomerOverview struct {
	Configured         bool                              `json:"configured"`
	WebmailURL         string                            `json:"webmailUrl"`
	IMAPHost           string                            `json:"imapHost"`
	SMTPHost           string                            `json:"smtpHost"`
	TotalMailboxQuota  int                               `json:"totalMailboxQuota"`
	UsedMailboxes      int                               `json:"usedMailboxes"`
	RemainingMailboxes int                               `json:"remainingMailboxes"`
	TotalStorageMB     int64                             `json:"totalStorageMb"`
	AllocatedStorageMB int64                             `json:"allocatedStorageMb"`
	UsedStorageMB      int64                             `json:"usedStorageMb"`
	RemainingStorageMB int64                             `json:"remainingStorageMb"`
	MailboxLicenses    *PortalMailboxLicenseAvailability `json:"mailboxLicenses,omitempty"`
	Subscriptions      []CustomerSubscription            `json:"subscriptions"`
	Domains            []Domain                          `json:"domains"`
	Mailboxes          []Mailbox                         `json:"mailboxes"`
}

// --- Mandanten-Konfiguration ---

func GetConfig(ctx context.Context, tx pgx.Tx, a database.Actor) (Config, error) {
	var cfg Config
	var secretLen int
	err := tx.QueryRow(ctx, `
SELECT connected, base_url, auth_mode, username, octet_length(secret_encrypted),
       default_domain, webmail_url, imap_host, smtp_host, last_tested_at, last_error, last_synced_at, last_sync_error
FROM stalwart_configs
WHERE tenant_id = $1`, a.TenantID).Scan(
		&cfg.Connected, &cfg.BaseURL, &cfg.AuthMode, &cfg.Username, &secretLen,
		&cfg.DefaultDomain, &cfg.WebmailURL, &cfg.IMAPHost, &cfg.SMTPHost, &cfg.LastTestedAt, &cfg.LastError, &cfg.LastSyncedAt, &cfg.LastSyncError)
	if errors.Is(err, pgx.ErrNoRows) {
		return Config{AuthMode: "bearer"}, nil
	}
	if err != nil {
		return Config{}, err
	}
	cfg.HasSecret = secretLen > 0
	return cfg, nil
}

func Configure(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in ConfigInput) (Config, error) {
	v := customers.ValidationError{}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	if in.BaseURL == "" {
		v["baseUrl"] = "Bitte die Stalwart Server-URL angeben (z. B. https://mail.beispiel.de)."
	} else if normalized, err := serverBaseURL(in.BaseURL); err != nil {
		v["baseUrl"] = err.Error()
	} else {
		in.BaseURL = normalized
	}
	in.AuthMode = strings.TrimSpace(in.AuthMode)
	if in.AuthMode == "" {
		in.AuthMode = "bearer"
	}
	if in.AuthMode != "bearer" && in.AuthMode != "basic" {
		v["authMode"] = "Erlaubt sind bearer oder basic."
	}
	in.Username = strings.TrimSpace(in.Username)
	in.Secret = strings.TrimSpace(in.Secret)
	in.DefaultDomain = strings.ToLower(strings.TrimSpace(in.DefaultDomain))
	in.WebmailURL = strings.TrimSpace(in.WebmailURL)
	in.IMAPHost = strings.TrimSpace(in.IMAPHost)
	in.SMTPHost = strings.TrimSpace(in.SMTPHost)

	var existingSecret []byte
	_ = tx.QueryRow(ctx, `SELECT secret_encrypted FROM stalwart_configs WHERE tenant_id = $1`, a.TenantID).Scan(&existingSecret)
	if in.Secret == "" && len(existingSecret) == 0 {
		v["secret"] = "Bitte API-Token oder Admin-Passwort angeben."
	}
	if len(v) > 0 {
		return Config{}, v
	}

	sealed := existingSecret
	if in.Secret != "" {
		sealed = box.Seal(in.Secret, a.TenantID.String()+":"+secretContext)
	}

	_, err := tx.Exec(ctx, `
INSERT INTO stalwart_configs (tenant_id, base_url, auth_mode, username, secret_encrypted, default_domain, webmail_url, imap_host, smtp_host, connected, last_error, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true, '', now())
ON CONFLICT (tenant_id) DO UPDATE
SET base_url = EXCLUDED.base_url,
    auth_mode = EXCLUDED.auth_mode,
    username = EXCLUDED.username,
    secret_encrypted = EXCLUDED.secret_encrypted,
    default_domain = EXCLUDED.default_domain,
    webmail_url = EXCLUDED.webmail_url,
    imap_host = EXCLUDED.imap_host,
    smtp_host = EXCLUDED.smtp_host,
    connected = true,
    last_error = '',
    last_sync_attempt_at = NULL,
    last_sync_error = '',
    last_synced_at = CASE WHEN
      (stalwart_configs.base_url, stalwart_configs.auth_mode, stalwart_configs.username, stalwart_configs.secret_encrypted) =
      (EXCLUDED.base_url, EXCLUDED.auth_mode, EXCLUDED.username, EXCLUDED.secret_encrypted)
      THEN stalwart_configs.last_synced_at END,
    updated_at = now()`,
		a.TenantID, in.BaseURL, in.AuthMode, in.Username, sealed, in.DefaultDomain, in.WebmailURL, in.IMAPHost, in.SMTPHost)
	if err != nil {
		return Config{}, err
	}
	_ = database.Audit(ctx, tx, a, "stalwart.configured", "tenant", a.TenantID)
	return GetConfig(ctx, tx, a)
}

func Disconnect(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	_, err := tx.Exec(ctx, `DELETE FROM stalwart_configs WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "stalwart.disconnected", "tenant", a.TenantID)
}

type apiClient struct {
	baseURL  string
	jmapPath string
	authMode string
	username string
	secret   string
	http     *http.Client
}

func serverBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("Gib die Stalwart-Server-URL ohne Zugangsdaten, Parameter oder Fragment an.")
	}
	path := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/.well-known/jmap", "/jmap/session", "/api/principal", "/admin/login", "/admin", "/jmap"} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			break
		}
	}
	if path != u.Path {
		u.Path, u.RawPath = path, ""
	}
	return u.String(), nil
}

func loadClient(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (*apiClient, error) {
	var baseURL, authMode, username string
	var sealed []byte
	var connected bool
	err := tx.QueryRow(ctx, `
SELECT base_url, auth_mode, username, secret_encrypted, connected
FROM stalwart_configs WHERE tenant_id = $1`, a.TenantID).Scan(&baseURL, &authMode, &username, &sealed, &connected)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !connected {
		return nil, nil
	}
	plain, err := box.Open(sealed, a.TenantID.String()+":"+secretContext)
	if err != nil {
		return nil, ErrUnreadableSecret
	}
	baseURL, err = serverBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	// Die Server-URL trägt der Mandant ein: nur öffentliche oder ausdrücklich freigegebene Hosts.
	client := netguard.Client(8 * time.Second)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && (req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host || req.Method != via[0].Method) {
			return http.ErrUseLastResponse
		}
		if len(via) >= 5 {
			return errors.New("zu viele Stalwart-Weiterleitungen")
		}
		return nil
	}
	return &apiClient{
		baseURL:  baseURL,
		authMode: authMode,
		username: username,
		secret:   plain,
		http:     client,
	}, nil
}

func (c *apiClient) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	c.authorize(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, nil
}

func (c *apiClient) authorize(req *http.Request) {
	if c.authMode == "basic" {
		token := base64.StdEncoding.EncodeToString([]byte(c.username + ":" + c.secret))
		req.Header.Set("Authorization", "Basic "+token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
}

func TestConnection(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (TestResult, error) {
	now := time.Now().UTC()
	cli, err := loadClient(ctx, tx, a, box)
	if err != nil {
		return TestResult{OK: false, Message: err.Error(), TestedAt: now}, nil
	}
	if cli == nil {
		return TestResult{OK: false, Message: "Stalwart ist noch nicht konfiguriert.", TestedAt: now}, nil
	}

	// 1. Moderner Stalwart v0.16+ / v1.0+ JMAP Management-Endpunkt (/jmap/)
	jmapStatus, jmapErr := cli.testJMAP(ctx)
	if jmapErr == nil {
		_, _ = tx.Exec(ctx, `UPDATE stalwart_configs SET last_tested_at = $2, last_error = '' WHERE tenant_id = $1`, a.TenantID, now)
		return TestResult{OK: true, StatusCode: jmapStatus, Message: "Verbindung zum Stalwart Mail-Server (JMAP Management API) erfolgreich.", TestedAt: now}, nil
	}

	// 2. Fallback auf ältere Stalwart-Versionen (<= v0.15 REST /api/principal), falls /jmap/ 404 liefert
	if errors.Is(jmapErr, errJMAPNotSupported) {
		status, _, reqErr := cli.do(ctx, http.MethodGet, "/api/principal?limit=1", nil)
		if reqErr == nil && status >= 200 && status < 300 {
			_, _ = tx.Exec(ctx, `UPDATE stalwart_configs SET last_tested_at = $2, last_error = '' WHERE tenant_id = $1`, a.TenantID, now)
			return TestResult{OK: true, StatusCode: status, Message: "Verbindung zum Stalwart Mail-Server (Legacy REST API) erfolgreich.", TestedAt: now}, nil
		}
		if reqErr != nil {
			msg := connectionMessage(reqErr)
			_, _ = tx.Exec(ctx, `UPDATE stalwart_configs SET last_tested_at = $2, last_error = $3 WHERE tenant_id = $1`, a.TenantID, now, msg)
			return TestResult{OK: false, StatusCode: 0, Message: msg, TestedAt: now}, nil
		}
		msg := fmt.Sprintf("Stalwart antwortete mit HTTP %d (weder /jmap/ noch /api/principal erreichbar).", status)
		_, _ = tx.Exec(ctx, `UPDATE stalwart_configs SET last_tested_at = $2, last_error = $3 WHERE tenant_id = $1`, a.TenantID, now, msg)
		return TestResult{OK: false, StatusCode: status, Message: msg, TestedAt: now}, nil
	}

	msg := connectionMessage(jmapErr)
	if jmapStatus == http.StatusUnauthorized || jmapStatus == http.StatusForbidden {
		msg = fmt.Sprintf("Authentifizierung fehlgeschlagen (HTTP %d) – bitte API-Token bzw. Zugangsdaten und Admin-Rechte prüfen.", jmapStatus)
	}
	_, _ = tx.Exec(ctx, `UPDATE stalwart_configs SET last_tested_at = $2, last_error = $3 WHERE tenant_id = $1`, a.TenantID, now, msg)
	return TestResult{OK: false, StatusCode: jmapStatus, Message: msg, TestedAt: now}, nil
}

// connectionMessage gibt eigene Fehlermeldungen weiter, Netzwerkfehler aber nur allgemein: Deren
// Text („dial tcp 10.0.0.5:6379: connection refused“) würde interne Hosts und Ports verraten.
func connectionMessage(err error) string {
	var netErr *url.Error
	if errors.As(err, &netErr) {
		return "Der Stalwart-Server ist nicht erreichbar. Bitte URL und Erreichbarkeit prüfen."
	}
	return err.Error()
}

// --- Stalwart-Pakete (verknüpft mit Artikeln) ---

func ListPackages(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Package, error) {
	rows, err := tx.Query(ctx, `
SELECT p.id, p.article_id, coalesce(ar.number, ''), coalesce(ar.name, ''), ar.price_cents,
       p.name, p.service, p.kind, p.mailbox_count, p.quota_mb, p.billing_cycle, p.description, p.created_at, p.family_id, coalesce(ar.unit, '')
FROM stalwart_packages p
LEFT JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE p.tenant_id = $1
ORDER BY p.kind ASC, p.name ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Package, err error) {
		err = row.Scan(&p.ID, &p.ArticleID, &p.ArticleNumber, &p.ArticleName, &p.ArticlePrice,
			&p.Name, &p.Service, &p.Kind, &p.MailboxCount, &p.QuotaMB, &p.BillingCycle, &p.Description, &p.CreatedAt, &p.FamilyID, &p.ArticleUnit)
		return p, err
	})
	if items == nil {
		items = []Package{}
	}
	return items, err
}

func validatePackage(in *PackageInput) error {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 160 {
		v["name"] = "Paketname erforderlich (max. 160 Zeichen)."
	}
	in.Service = strings.TrimSpace(in.Service)
	if utf8.RuneCountInString(in.Service) > 80 {
		v["service"] = "Der Dienst darf höchstens 80 Zeichen lang sein."
	}
	if strings.EqualFold(in.Service, "E-Mail") {
		in.Service = "E-Mail"
	}
	in.Kind = strings.TrimSpace(in.Kind)
	if in.Kind == "" {
		in.Kind = "mailbox"
	}
	if in.Kind != "mailbox" && in.Kind != "storage_addon" && in.Kind != "domain_addon" {
		v["kind"] = "Erlaubt sind mailbox, storage_addon oder domain_addon."
	}
	if in.MailboxCount < 0 {
		v["mailboxCount"] = "Postfach-Anzahl darf nicht negativ sein."
	}
	if in.QuotaMB < 0 {
		v["quotaMb"] = "Speicher-Kontingent darf nicht negativ sein."
	}
	in.BillingCycle = strings.TrimSpace(in.BillingCycle)
	if in.BillingCycle == "" {
		in.BillingCycle = "monthly"
	}
	if in.BillingCycle != "monthly" && in.BillingCycle != "yearly" && in.BillingCycle != "one_time" {
		v["billingCycle"] = "Erlaubt sind monthly, yearly oder one_time."
	}
	in.Description = strings.TrimSpace(in.Description)
	if len(v) > 0 {
		return v
	}
	return nil
}

func getPackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Package, error) {
	var p Package
	err := tx.QueryRow(ctx, `
SELECT p.id, p.article_id, coalesce(ar.number, ''), coalesce(ar.name, ''), ar.price_cents,
       p.name, p.service, p.kind, p.mailbox_count, p.quota_mb, p.billing_cycle, p.description, p.created_at, p.family_id, coalesce(ar.unit, '')
FROM stalwart_packages p
LEFT JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE p.tenant_id = $1 AND p.id = $2`, a.TenantID, id).Scan(
		&p.ID, &p.ArticleID, &p.ArticleNumber, &p.ArticleName, &p.ArticlePrice,
		&p.Name, &p.Service, &p.Kind, &p.MailboxCount, &p.QuotaMB, &p.BillingCycle, &p.Description, &p.CreatedAt, &p.FamilyID, &p.ArticleUnit)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, customers.ErrNotFound
	}
	return p, err
}

func CreatePackage(ctx context.Context, tx pgx.Tx, a database.Actor, in PackageInput) (Package, error) {
	if err := validatePackage(&in); err != nil {
		return Package{}, err
	}
	if in.TariffArticleIDs != nil {
		if err := validateTariffArticles(ctx, tx, a, in.TariffArticleIDs); err != nil {
			return Package{}, err
		}
		for _, cycle := range packageCycles {
			if article := in.TariffArticleIDs[cycle]; article != nil {
				in.BillingCycle = cycle
				break
			}
		}
		in.ArticleID = in.TariffArticleIDs[in.BillingCycle]
	}
	id, err := insertPackage(ctx, tx, a, in, nil)
	if err != nil {
		return Package{}, err
	}
	if in.TariffArticleIDs != nil {
		if err := savePackageTariffs(ctx, tx, a, id, in); err != nil {
			return Package{}, err
		}
	}
	_ = database.Audit(ctx, tx, a, "stalwart.package_created", "stalwart_package", id)
	return getPackage(ctx, tx, a, id)
}

func insertPackage(ctx context.Context, tx pgx.Tx, a database.Actor, in PackageInput, family *uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO stalwart_packages (tenant_id, article_id, name, kind, mailbox_count, quota_mb, billing_cycle, description, service, family_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, coalesce(nullif($9,''), 'E-Mail'), $10) RETURNING id`,
		a.TenantID, in.ArticleID, in.Name, in.Kind, in.MailboxCount, in.QuotaMB, in.BillingCycle, in.Description, in.Service, family).Scan(&id)
	return id, err
}

func UpdatePackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in PackageInput) (Package, error) {
	if err := validatePackage(&in); err != nil {
		return Package{}, err
	}
	root, err := lockPackageFamily(ctx, tx, a, id)
	if err != nil {
		return Package{}, err
	}
	if in.TariffArticleIDs != nil {
		if err := validateTariffArticles(ctx, tx, a, in.TariffArticleIDs); err != nil {
			return Package{}, err
		}
		if err := savePackageTariffs(ctx, tx, a, root, in); err != nil {
			return Package{}, err
		}
		return getPackage(ctx, tx, a, root)
	}
	if root != id {
		return Package{}, customers.ValidationError{"billingCycle": "Bearbeite die Tarife gemeinsam im zugehörigen Paket."}
	}
	var hasVariants bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stalwart_packages WHERE tenant_id=$1 AND family_id=$2)`,
		a.TenantID, root).Scan(&hasVariants); err != nil {
		return Package{}, err
	}
	if hasVariants {
		return Package{}, customers.ValidationError{"billingCycle": "Bearbeite die Tarife gemeinsam im zugehörigen Paket."}
	}
	return updatePackageRow(ctx, tx, a, id, in)
}

func updatePackageRow(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in PackageInput) (Package, error) {
	var oldService string
	err := tx.QueryRow(ctx, `SELECT service FROM stalwart_packages WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, id).Scan(&oldService)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, customers.ErrNotFound
	}
	if err != nil {
		return Package{}, err
	}
	if in.Service == "" {
		in.Service = oldService
	}
	if oldService == "E-Mail" && in.Service != "E-Mail" {
		var assigned bool
		err := tx.QueryRow(ctx, `
SELECT EXISTS (
 SELECT 1 FROM stalwart_mailbox_packages x
 JOIN customer_stalwart_subscriptions s ON s.tenant_id=x.tenant_id AND s.id=x.subscription_id
 WHERE s.tenant_id=$1 AND s.package_id=$2
)`, a.TenantID, id).Scan(&assigned)
		if err != nil {
			return Package{}, err
		}
		if assigned {
			return Package{}, customers.ValidationError{"service": "Löse zuerst die Postfachzuordnungen des Pakets."}
		}
	}
	tag, err := tx.Exec(ctx, `
UPDATE stalwart_packages
SET article_id = $3, name = $4, kind = $5, mailbox_count = $6, quota_mb = $7, billing_cycle = $8, description = $9, service = $10, updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.ArticleID, in.Name, in.Kind, in.MailboxCount, in.QuotaMB, in.BillingCycle, in.Description, in.Service)
	if err != nil {
		return Package{}, err
	}
	if tag.RowsAffected() == 0 {
		return Package{}, customers.ErrNotFound
	}
	return getPackage(ctx, tx, a, id)
}

func DeletePackage(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	root, err := lockPackageFamily(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM stalwart_packages WHERE tenant_id=$1 AND family_id=$2 ORDER BY id FOR UPDATE`, a.TenantID, root); err != nil {
		return err
	}
	if err := ensureUnbookedPackage(ctx, tx, a, root, true); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM stalwart_packages WHERE tenant_id = $1 AND (id = $2 OR family_id = $2)`, a.TenantID, root)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

// --- Kunden-Übersicht (Admin & Kundenportal) ---

func GetCustomerOverview(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (CustomerOverview, error) {
	if a.IsPortal() {
		customerID = a.CustomerID
	}
	cfg, err := GetConfig(ctx, tx, a)
	if err != nil {
		return CustomerOverview{}, err
	}
	out := CustomerOverview{
		Configured:    cfg.Connected,
		WebmailURL:    cfg.WebmailURL,
		IMAPHost:      cfg.IMAPHost,
		SMTPHost:      cfg.SMTPHost,
		Subscriptions: []CustomerSubscription{},
		Domains:       []Domain{},
		Mailboxes:     []Mailbox{},
	}
	if domains, err := listDomainsForQuery(ctx, tx, a.TenantID, &customerID); err == nil {
		out.Domains = domains
	}

	subRows, err := tx.Query(ctx, `
SELECT s.id, s.customer_id, s.package_id, p.name, p.kind, p.service, s.cancelled_at,
       p.article_id, coalesce(ar.number, ''), coalesce(ar.name, ''),
       p.mailbox_count, p.quota_mb, p.billing_cycle, s.quantity,
       CASE WHEN s.status='active' AND EXISTS (
         SELECT 1 FROM mail_storage_orders o WHERE o.tenant_id=s.tenant_id AND o.subscription_id=s.id
         AND o.status IN ('payment','applying')
       ) THEN 'suspended' ELSE s.status END, s.note, s.created_at,
       (SELECT to_char(min(due_on), 'YYYY-MM-DD') FROM subscription_next_payment(s.id)), p.family_id
FROM customer_stalwart_subscriptions s
JOIN stalwart_packages p ON p.tenant_id = s.tenant_id AND p.id = s.package_id
LEFT JOIN articles ar ON ar.tenant_id = p.tenant_id AND ar.id = p.article_id
WHERE s.tenant_id = $1 AND s.customer_id = $2
ORDER BY s.created_at DESC`, a.TenantID, customerID)
	if err != nil {
		return CustomerOverview{}, err
	}
	subs, err := pgx.CollectRows(subRows, func(row pgx.CollectableRow) (s CustomerSubscription, err error) {
		err = row.Scan(&s.ID, &s.CustomerID, &s.PackageID, &s.PackageName, &s.PackageKind, &s.Service, &s.CancelledAt,
			&s.ArticleID, &s.ArticleNumber, &s.ArticleName,
			&s.MailboxCount, &s.QuotaMB, &s.BillingCycle, &s.Quantity, &s.Status, &s.Note, &s.CreatedAt, &s.NextPaymentOn, &s.PackageFamilyID)
		return s, err
	})
	if err != nil {
		return CustomerOverview{}, err
	}
	if subs != nil {
		out.Subscriptions = subs
	}
	for _, s := range out.Subscriptions {
		if s.Status != "active" || s.Service != "E-Mail" {
			continue
		}
		if s.PackageKind == "mailbox" {
			out.TotalMailboxQuota += s.MailboxCount * s.Quantity
		}
		out.TotalStorageMB += s.QuotaMB * int64(s.Quantity)
	}

	mbRows, err := tx.Query(ctx, `
SELECT id, customer_id, principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at, created_at,
       CASE WHEN license_export_customer_id=customer_id AND license_export_principal=principal_name
                 AND license_suspended AND license_export_until>clock_timestamp() THEN license_export_until END
FROM customer_stalwart_mailboxes
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY email ASC`, a.TenantID, customerID)
	if err != nil {
		return CustomerOverview{}, err
	}
	mbs, err := pgx.CollectRows(mbRows, func(row pgx.CollectableRow) (m Mailbox, err error) {
		err = row.Scan(&m.ID, &m.CustomerID, &m.PrincipalName, &m.Email, &m.DisplayName, &m.Aliases,
			&m.QuotaMB, &m.UsedMB, &m.Status, &m.LastSyncedAt, &m.CreatedAt, &m.ExportUntil)
		if m.Aliases == nil {
			m.Aliases = []string{}
		}
		m.Domain = extractEmailDomain(m.Email)
		return m, err
	})
	if err != nil {
		return CustomerOverview{}, err
	}
	if mbs != nil {
		out.Mailboxes = mbs
	}
	if err := attachMailboxPackages(ctx, tx, a, out.Mailboxes); err != nil {
		return CustomerOverview{}, err
	}
	for _, m := range out.Mailboxes {
		if m.Status == "active" {
			out.UsedMailboxes++
		}
		out.AllocatedStorageMB += m.QuotaMB
		out.UsedStorageMB += m.UsedMB
	}
	out.RemainingMailboxes = max(0, out.TotalMailboxQuota-out.UsedMailboxes)
	out.RemainingStorageMB = max(0, out.TotalStorageMB-out.AllocatedStorageMB)
	return out, nil
}

func AddSubscription(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in CustomerSubscriptionInput) (CustomerSubscription, error) {
	if in.PackageID == uuid.Nil {
		return CustomerSubscription{}, customers.ValidationError{"packageId": "Bitte ein Stalwart-Paket auswählen."}
	}
	if in.Quantity <= 0 {
		in.Quantity = 1
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "suspended" && in.Status != "cancelled" {
		return CustomerSubscription{}, customers.ValidationError{"status": "Ungültiger Status."}
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO customer_stalwart_subscriptions (tenant_id, customer_id, package_id, quantity, status, note)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		a.TenantID, customerID, in.PackageID, in.Quantity, in.Status, strings.TrimSpace(in.Note)).Scan(&id)
	if err != nil {
		return CustomerSubscription{}, err
	}
	if in.Status == "active" {
		if err := createSubscriptionBilling(ctx, tx, a, customerID, id, in.PackageID, in.Quantity, "", nil); err != nil {
			return CustomerSubscription{}, err
		}
	}
	_ = database.Audit(ctx, tx, a, "stalwart.subscription_added", "customer", customerID)
	ov, err := GetCustomerOverview(ctx, tx, a, customerID)
	if err != nil {
		return CustomerSubscription{}, err
	}
	for _, s := range ov.Subscriptions {
		if s.ID == id {
			return s, nil
		}
	}
	return CustomerSubscription{}, customers.ErrNotFound
}

func DeleteSubscription(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, subID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM customer_stalwart_subscriptions WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`,
		a.TenantID, customerID, subID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

func CancelSubscription(ctx context.Context, tx pgx.Tx, a database.Actor, subID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
UPDATE customer_stalwart_subscriptions
SET status = 'cancelled', cancelled_at = now()
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status <> 'cancelled'`,
		a.TenantID, a.CustomerID, subID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM customer_stalwart_subscriptions
 WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status = 'cancelled')`,
			a.TenantID, a.CustomerID, subID).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return nil
		}
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "subscription.cancelled", "customer_subscription", subID)
}

func cleanAliases(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, s := range raw {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func CreateMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, customerID uuid.UUID, in MailboxInput) (Mailbox, error) {
	var cid *uuid.UUID
	if customerID != uuid.Nil {
		cid = &customerID
	} else if in.CustomerID != nil && *in.CustomerID != uuid.Nil {
		cid = in.CustomerID
	}
	return CreateDirectoryMailbox(ctx, tx, a, box, cid, in)
}

func CreateDirectoryMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, customerID *uuid.UUID, in MailboxInput) (Mailbox, error) {
	v := customers.ValidationError{}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" {
		v["email"] = "E-Mail-Adresse erforderlich."
	} else if parsed, err := mail.ParseAddress(in.Email); err != nil || parsed.Address != in.Email {
		v["email"] = "Ungültige E-Mail-Adresse."
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" {
		in.DisplayName = in.Email
	}
	if in.QuotaMB <= 0 {
		in.QuotaMB = 10240
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "suspended" {
		v["status"] = "Erlaubt sind active oder suspended."
	}
	if len(v) > 0 {
		return Mailbox{}, v
	}
	if err := validateCustomerExists(ctx, tx, a.TenantID, customerID); err != nil {
		return Mailbox{}, err
	}
	aliases := cleanAliases(in.Aliases)

	// Domain automatisch in stalwart_domains mitführen (ggf. mit Kundenzuordnung).
	if emailDomain := extractEmailDomain(in.Email); emailDomain != "" && domainPattern.MatchString(emailDomain) {
		_, _ = tx.Exec(ctx, `
INSERT INTO stalwart_domains (tenant_id, customer_id, name, status)
VALUES ($1, $2, $3, 'active')
ON CONFLICT (tenant_id, lower(name)) DO NOTHING`, a.TenantID, customerID, emailDomain)
	}

	// Optional live auf Stalwart provisionieren (JMAP v0.16+ mit Fallback auf Legacy REST).
	var syncedAt *time.Time
	principalName := in.Email
	if cli, err := loadClient(ctx, tx, a, box); err == nil && cli != nil {
		if jmapID, jErr := cli.createMailboxJMAP(ctx, in.Email, in.DisplayName, in.Password, in.QuotaMB, in.Status == "active"); jErr == nil {
			if jmapID != "" {
				principalName = jmapID
			}
			now := time.Now().UTC()
			syncedAt = &now
		} else if errors.Is(jErr, errJMAPNotSupported) {
			emails := append([]string{in.Email}, aliases...)
			payload := map[string]any{
				"type":        "individual",
				"name":        in.Email,
				"description": in.DisplayName,
				"emails":      emails,
				"quota":       in.QuotaMB * 1024 * 1024,
				"enabledPermissions": []string{
					"authenticate", "imap-authenticate", "jmap-authenticate", "smtp-authenticate",
				},
			}
			if strings.TrimSpace(in.Password) != "" {
				payload["secrets"] = []string{in.Password}
			}
			if status, _, reqErr := cli.do(ctx, http.MethodPost, "/api/principal", payload); reqErr == nil && status >= 200 && status < 300 {
				now := time.Now().UTC()
				syncedAt = &now
			}
		}
	}

	var mb Mailbox
	err := tx.QueryRow(ctx, `
INSERT INTO customer_stalwart_mailboxes (tenant_id, customer_id, principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, 0, $8, $9)
RETURNING id, customer_id,
          coalesce((SELECT c.display_name FROM customers c WHERE c.tenant_id = $1 AND c.id = customer_stalwart_mailboxes.customer_id), ''),
          principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at, created_at`,
		a.TenantID, customerID, principalName, in.Email, in.DisplayName, aliases, in.QuotaMB, in.Status, syncedAt).Scan(
		&mb.ID, &mb.CustomerID, &mb.CustomerName, &mb.PrincipalName, &mb.Email, &mb.DisplayName, &mb.Aliases,
		&mb.QuotaMB, &mb.UsedMB, &mb.Status, &mb.LastSyncedAt, &mb.CreatedAt)
	if err != nil {
		return Mailbox{}, err
	}
	if mb.Aliases == nil {
		mb.Aliases = []string{}
	}
	mb.Domain = extractEmailDomain(mb.Email)
	auditObj := a.TenantID
	auditType := "tenant"
	if customerID != nil {
		auditObj = *customerID
		auditType = "customer"
	}
	_ = database.Audit(ctx, tx, a, "stalwart.mailbox_created", auditType, auditObj)
	return mb, nil
}

func UpdateMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, customerID, mailboxID uuid.UUID, in MailboxInput) (Mailbox, error) {
	if in.QuotaMB < 0 {
		return Mailbox{}, customers.ValidationError{"quotaMb": "Kontingent darf nicht negativ sein."}
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "suspended" {
		return Mailbox{}, customers.ValidationError{"status": "Erlaubt sind active oder suspended."}
	}
	aliases := cleanAliases(in.Aliases)

	var existing Mailbox
	err := tx.QueryRow(ctx, `
SELECT id, customer_id, principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at, created_at
FROM customer_stalwart_mailboxes
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`, a.TenantID, customerID, mailboxID).Scan(
		&existing.ID, &existing.CustomerID, &existing.PrincipalName, &existing.Email, &existing.DisplayName, &existing.Aliases,
		&existing.QuotaMB, &existing.UsedMB, &existing.Status, &existing.LastSyncedAt, &existing.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Mailbox{}, customers.ErrNotFound
	}
	if err != nil {
		return Mailbox{}, err
	}

	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = existing.DisplayName
	}
	quotaMB := in.QuotaMB
	if quotaMB == 0 {
		quotaMB = existing.QuotaMB
	}

	// Optional in Stalwart aktualisieren (JMAP v0.16+ mit Fallback auf Legacy REST).
	syncedAt := existing.LastSyncedAt
	if cli, err := loadClient(ctx, tx, a, box); err == nil && cli != nil {
		if jErr := cli.updateMailboxJMAP(ctx, existing.PrincipalName, displayName, quotaMB, in.Status == "active"); jErr == nil {
			now := time.Now().UTC()
			syncedAt = &now
		} else if errors.Is(jErr, errJMAPNotSupported) {
			emails := append([]string{existing.Email}, aliases...)
			patches := []map[string]any{
				{"action": "set", "field": "description", "value": displayName},
				{"action": "set", "field": "emails", "value": emails},
				{"action": "set", "field": "quota", "value": quotaMB * 1024 * 1024},
			}
			if status, _, reqErr := cli.do(ctx, http.MethodPatch, "/api/principal/"+url.PathEscape(existing.PrincipalName), patches); reqErr == nil && status >= 200 && status < 300 {
				now := time.Now().UTC()
				syncedAt = &now
			}
		}
	}

	var mb Mailbox
	err = tx.QueryRow(ctx, `
UPDATE customer_stalwart_mailboxes
SET display_name = $4, aliases = $5, quota_mb = $6, status = $7, last_synced_at = $8
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3
RETURNING id, customer_id, principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at, created_at`,
		a.TenantID, customerID, mailboxID, displayName, aliases, quotaMB, in.Status, syncedAt).Scan(
		&mb.ID, &mb.CustomerID, &mb.PrincipalName, &mb.Email, &mb.DisplayName, &mb.Aliases,
		&mb.QuotaMB, &mb.UsedMB, &mb.Status, &mb.LastSyncedAt, &mb.CreatedAt)
	if err != nil {
		return Mailbox{}, err
	}
	if mb.Aliases == nil {
		mb.Aliases = []string{}
	}
	return mb, nil
}

func DeleteMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, customerID, mailboxID uuid.UUID) error {
	var principalName string
	err := tx.QueryRow(ctx, `
DELETE FROM customer_stalwart_mailboxes
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3
RETURNING principal_name`, a.TenantID, customerID, mailboxID).Scan(&principalName)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if cli, err := loadClient(ctx, tx, a, box); err == nil && cli != nil {
		if jErr := cli.deleteMailboxJMAP(ctx, principalName); errors.Is(jErr, errJMAPNotSupported) {
			_, _, _ = cli.do(ctx, http.MethodDelete, "/api/principal/"+url.PathEscape(principalName), nil)
		}
	}
	return database.Audit(ctx, tx, a, "stalwart.mailbox_deleted", "customer", customerID)
}

// SyncCustomerMailboxes liest Live-Kontingente und Speicherverbrauch für alle Postfächer eines Kunden aus Stalwart.
// Zero denotes a quota that the server did not report. Round small explicit quotas up to 1 MB.
func mailboxQuotaMB(bytes int64) int64 {
	if bytes <= 0 {
		return 0
	}
	return max(1, bytes/(1024*1024))
}

func SyncCustomerMailboxes(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, customerID uuid.UUID) (CustomerOverview, error) {
	cli, err := loadClient(ctx, tx, a, box)
	if err != nil {
		return CustomerOverview{}, err
	}
	if cli != nil {
		// 1. Moderner JMAP-Sync über das gesamte Verzeichnis (aktualisiert alle Kontingente/Belegung)
		if jDomains, jAccounts, _, jErr := cli.fetchDirectoryJMAP(ctx); jErr == nil {
			domainByID := map[string]string{}
			for _, d := range jDomains {
				domainByID[d.ID] = strings.ToLower(strings.TrimSpace(d.Name))
			}
			now := time.Now().UTC()
			for _, acc := range jAccounts {
				if !acc.isMailbox() {
					continue
				}
				email := acc.resolveEmail(domainByID)
				if email == "" {
					continue
				}
				quotaMB := mailboxQuotaMB(acc.quotaBytes())
				usedMB := max(int64(0), acc.usedBytes()/(1024*1024))
				_, _ = tx.Exec(ctx, `
UPDATE customer_stalwart_mailboxes
SET principal_name = CASE WHEN $3 <> '' THEN $3 ELSE principal_name END,
    quota_mb = $4,
    used_mb = $5,
    last_synced_at = $6
WHERE tenant_id = $1 AND lower(email) = lower($2) AND customer_id = $7`, a.TenantID, email, acc.ID, quotaMB, usedMB, now, customerID)
			}
			return GetCustomerOverview(ctx, tx, a, customerID)
		} else if errors.Is(jErr, errJMAPNotSupported) {
			// 2. Fallback Legacy REST (/api/principal/{name})
			ov, err := GetCustomerOverview(ctx, tx, a, customerID)
			if err != nil {
				return CustomerOverview{}, err
			}
			now := time.Now().UTC()
			for _, mb := range ov.Mailboxes {
				status, raw, reqErr := cli.do(ctx, http.MethodGet, "/api/principal/"+url.PathEscape(mb.PrincipalName), nil)
				if reqErr != nil || status < 200 || status >= 300 {
					continue
				}
				var parsed struct {
					Data struct {
						Quota     int64    `json:"quota"`
						QuotaUsed int64    `json:"quotaUsed"`
						Emails    []string `json:"emails"`
					} `json:"data"`
				}
				if json.Unmarshal(raw, &parsed) == nil {
					quotaMB := mb.QuotaMB
					if parsed.Data.Quota > 0 {
						quotaMB = mailboxQuotaMB(parsed.Data.Quota)
					}
					usedMB := parsed.Data.QuotaUsed / (1024 * 1024)
					_, _ = tx.Exec(ctx, `
UPDATE customer_stalwart_mailboxes
SET quota_mb = $3, used_mb = $4, last_synced_at = $5
WHERE tenant_id = $1 AND id = $2`, a.TenantID, mb.ID, quotaMB, usedMB, now)
				}
			}
		}
	}
	return GetCustomerOverview(ctx, tx, a, customerID)
}
