package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

type Domain struct {
	ID             uuid.UUID  `json:"id"`
	CustomerID     *uuid.UUID `json:"customerId"`
	CustomerName   string     `json:"customerName,omitempty"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	MemberTenantID *string    `json:"memberTenantId"`
	Status         string     `json:"status"` // active | suspended
	MailboxCount   int        `json:"mailboxCount"`
	QuotaStorageMB int64      `json:"quotaStorageMb"`
	UsedStorageMB  int64      `json:"usedStorageMb"`
	LastSyncedAt   *time.Time `json:"lastSyncedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type DomainInput struct {
	CustomerID  *uuid.UUID `json:"customerId"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
}

type AssignDomainInput struct {
	CustomerID            *uuid.UUID `json:"customerId"`
	AssignDomainMailboxes bool       `json:"assignDomainMailboxes"`
}

type AssignMailboxInput struct {
	CustomerID *uuid.UUID `json:"customerId"`
}

type DirectoryStats struct {
	TotalDomains        int   `json:"totalDomains"`
	AssignedDomains     int   `json:"assignedDomains"`
	UnassignedDomains   int   `json:"unassignedDomains"`
	TotalMailboxes      int   `json:"totalMailboxes"`
	AssignedMailboxes   int   `json:"assignedMailboxes"`
	UnassignedMailboxes int   `json:"unassignedMailboxes"`
	TotalQuotaMB        int64 `json:"totalQuotaMb"`
	TotalUsedMB         int64 `json:"totalUsedMb"`
}

type DirectoryOverview struct {
	Configured      bool           `json:"configured"`
	BaseURL         string         `json:"baseUrl"`
	WebmailURL      string         `json:"webmailUrl"`
	IMAPHost        string         `json:"imapHost"`
	SMTPHost        string         `json:"smtpHost"`
	LastError       string         `json:"lastError"`
	LastSyncedAt    *time.Time     `json:"lastSyncedAt"`
	SyncedDomains   int            `json:"syncedDomains,omitempty"`
	SyncedMailboxes int            `json:"syncedMailboxes,omitempty"`
	Stats           DirectoryStats `json:"stats"`
	Domains         []Domain       `json:"domains"`
	Mailboxes       []Mailbox      `json:"mailboxes"`
}

var domainPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

func extractEmailDomain(email string) string {
	_, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if !ok {
		return ""
	}
	return strings.TrimSpace(domain)
}

func validateCustomerExists(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, customerID *uuid.UUID) error {
	if customerID == nil || *customerID == uuid.Nil {
		return nil
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE tenant_id = $1 AND id = $2)`, tenantID, *customerID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return customers.ValidationError{"customerId": "Ausgewählter Kunde wurde nicht gefunden."}
	}
	return nil
}

func listDomainsForQuery(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, customerID *uuid.UUID) ([]Domain, error) {
	query := `
SELECT d.id, d.customer_id, coalesce(c.display_name, ''), d.name, d.description, d.status, d.member_tenant_id,
       usage.mailbox_count, usage.quota_mb, usage.used_mb,
       d.last_synced_at, d.created_at
FROM stalwart_domains d
LEFT JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
LEFT JOIN LATERAL (
    SELECT count(*)::int AS mailbox_count, coalesce(sum(m.quota_mb) FILTER (WHERE m.status='active')::bigint, 0) AS quota_mb,
           coalesce(sum(m.used_mb)::bigint, 0) AS used_mb
    FROM customer_stalwart_mailboxes m
    WHERE m.tenant_id = d.tenant_id AND lower(split_part(m.email, '@', 2)) = lower(d.name)
      AND ($2::uuid IS NULL OR m.customer_id = $2)
) usage ON true
WHERE d.tenant_id = $1 AND ($2::uuid IS NULL OR d.customer_id = $2)
ORDER BY lower(d.name) ASC`

	rows, err := tx.Query(ctx, query, tenantID, customerID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (d Domain, err error) {
		err = row.Scan(&d.ID, &d.CustomerID, &d.CustomerName, &d.Name, &d.Description, &d.Status, &d.MemberTenantID,
			&d.MailboxCount, &d.QuotaStorageMB, &d.UsedStorageMB, &d.LastSyncedAt, &d.CreatedAt)
		return d, err
	})
	if items == nil {
		items = []Domain{}
	}
	return items, err
}

func GetDirectoryOverview(ctx context.Context, tx pgx.Tx, a database.Actor) (DirectoryOverview, error) {
	cfg, err := GetConfig(ctx, tx, a)
	if err != nil {
		return DirectoryOverview{}, err
	}
	domains, err := listDomainsForQuery(ctx, tx, a.TenantID, nil)
	if err != nil {
		return DirectoryOverview{}, err
	}

	mbRows, err := tx.Query(ctx, `
SELECT m.id, m.customer_id, coalesce(c.display_name, ''), m.principal_name, m.email, m.display_name,
       m.aliases, m.quota_mb, m.used_mb, m.status, m.last_synced_at, m.created_at
FROM customer_stalwart_mailboxes m
LEFT JOIN customers c ON c.tenant_id = m.tenant_id AND c.id = m.customer_id
WHERE m.tenant_id = $1
ORDER BY lower(m.email) ASC`, a.TenantID)
	if err != nil {
		return DirectoryOverview{}, err
	}
	mailboxes, err := pgx.CollectRows(mbRows, func(row pgx.CollectableRow) (m Mailbox, err error) {
		err = row.Scan(&m.ID, &m.CustomerID, &m.CustomerName, &m.PrincipalName, &m.Email, &m.DisplayName,
			&m.Aliases, &m.QuotaMB, &m.UsedMB, &m.Status, &m.LastSyncedAt, &m.CreatedAt)
		if m.Aliases == nil {
			m.Aliases = []string{}
		}
		m.Domain = extractEmailDomain(m.Email)
		return m, err
	})
	if err != nil {
		return DirectoryOverview{}, err
	}
	if mailboxes == nil {
		mailboxes = []Mailbox{}
	}
	if err := attachMailboxPackages(ctx, tx, a, mailboxes); err != nil {
		return DirectoryOverview{}, err
	}

	var stats DirectoryStats
	stats.TotalDomains = len(domains)
	for _, d := range domains {
		if d.CustomerID != nil {
			stats.AssignedDomains++
		} else {
			stats.UnassignedDomains++
		}
	}
	stats.TotalMailboxes = len(mailboxes)
	for _, m := range mailboxes {
		if m.CustomerID != nil {
			stats.AssignedMailboxes++
		} else {
			stats.UnassignedMailboxes++
		}
		stats.TotalQuotaMB += m.QuotaMB
		stats.TotalUsedMB += m.UsedMB
	}

	return DirectoryOverview{
		Configured:   cfg.Connected,
		BaseURL:      cfg.BaseURL,
		WebmailURL:   cfg.WebmailURL,
		IMAPHost:     cfg.IMAPHost,
		SMTPHost:     cfg.SMTPHost,
		LastError:    cfg.LastSyncError,
		LastSyncedAt: cfg.LastSyncedAt,
		Stats:        stats,
		Domains:      domains,
		Mailboxes:    mailboxes,
	}, nil
}

func CreateDomain(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in DomainInput) (Domain, error) {
	v := customers.ValidationError{}
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	if !domainPattern.MatchString(in.Name) {
		v["name"] = "Bitte eine gültige Domain angeben (z. B. beispiel.de)."
	}
	in.Description = strings.TrimSpace(in.Description)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "suspended" {
		v["status"] = "Erlaubt sind active oder suspended."
	}
	if in.CustomerID != nil && *in.CustomerID == uuid.Nil {
		in.CustomerID = nil
	}
	if len(v) > 0 {
		return Domain{}, v
	}
	if err := validateCustomerExists(ctx, tx, a.TenantID, in.CustomerID); err != nil {
		return Domain{}, err
	}

	var syncedAt *time.Time
	if cli, err := loadClient(ctx, tx, a, box); err == nil && cli != nil {
		if _, jErr := cli.createDomainJMAP(ctx, in.Name, in.Description, in.Status == "active"); jErr == nil {
			now := time.Now().UTC()
			syncedAt = &now
		} else if errors.Is(jErr, errJMAPNotSupported) {
			payload := map[string]any{
				"type":        "domain",
				"name":        in.Name,
				"description": in.Description,
			}
			if status, _, reqErr := cli.do(ctx, http.MethodPost, "/api/principal", payload); reqErr == nil && status >= 200 && status < 300 {
				now := time.Now().UTC()
				syncedAt = &now
			}
		}
	}

	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO stalwart_domains (tenant_id, customer_id, name, description, status, last_synced_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (tenant_id, lower(name)) DO UPDATE
SET description = CASE WHEN EXCLUDED.description <> '' THEN EXCLUDED.description ELSE stalwart_domains.description END,
    customer_id = COALESCE(EXCLUDED.customer_id, stalwart_domains.customer_id),
    status = EXCLUDED.status,
    last_synced_at = COALESCE(EXCLUDED.last_synced_at, stalwart_domains.last_synced_at),
    updated_at = now()
RETURNING id`, a.TenantID, in.CustomerID, in.Name, in.Description, in.Status, syncedAt).Scan(&id)
	if err != nil {
		return Domain{}, err
	}
	_ = database.Audit(ctx, tx, a, "stalwart.domain_created", "stalwart_domain", id)
	domains, err := listDomainsForQuery(ctx, tx, a.TenantID, nil)
	if err != nil {
		return Domain{}, err
	}
	for _, d := range domains {
		if d.ID == id {
			return d, nil
		}
	}
	return Domain{}, customers.ErrNotFound
}

func AssignDomain(ctx context.Context, tx pgx.Tx, a database.Actor, domainID uuid.UUID, in AssignDomainInput) (Domain, error) {
	if in.CustomerID != nil && *in.CustomerID == uuid.Nil {
		in.CustomerID = nil
	}
	if err := validateCustomerExists(ctx, tx, a.TenantID, in.CustomerID); err != nil {
		return Domain{}, err
	}
	var domainName string
	err := tx.QueryRow(ctx, `
UPDATE stalwart_domains
SET customer_id = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING name`, a.TenantID, domainID, in.CustomerID).Scan(&domainName)
	if errors.Is(err, pgx.ErrNoRows) {
		return Domain{}, customers.ErrNotFound
	}
	if err != nil {
		return Domain{}, err
	}
	if in.AssignDomainMailboxes {
		_, err = tx.Exec(ctx, `
UPDATE customer_stalwart_mailboxes
SET customer_id = $3
WHERE tenant_id = $1 AND lower(split_part(email, '@', 2)) = lower($2)`, a.TenantID, domainName, in.CustomerID)
		if err != nil {
			return Domain{}, mailboxAssignmentError(err)
		}
	}
	_ = database.Audit(ctx, tx, a, "stalwart.domain_assigned", "stalwart_domain", domainID)
	domains, err := listDomainsForQuery(ctx, tx, a.TenantID, nil)
	if err != nil {
		return Domain{}, err
	}
	for _, d := range domains {
		if d.ID == domainID {
			return d, nil
		}
	}
	return Domain{}, customers.ErrNotFound
}

func DeleteDomain(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, domainID uuid.UUID) error {
	var name string
	err := tx.QueryRow(ctx, `
DELETE FROM stalwart_domains
WHERE tenant_id = $1 AND id = $2
RETURNING name`, a.TenantID, domainID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if cli, err := loadClient(ctx, tx, a, box); err == nil && cli != nil {
		if jErr := cli.deleteDomainJMAP(ctx, name); errors.Is(jErr, errJMAPNotSupported) {
			_, _, _ = cli.do(ctx, http.MethodDelete, "/api/principal/"+url.PathEscape(name), nil)
		}
	}
	return database.Audit(ctx, tx, a, "stalwart.domain_deleted", "stalwart_domain", domainID)
}

func AssignMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, mailboxID uuid.UUID, in AssignMailboxInput) (Mailbox, error) {
	if in.CustomerID != nil && *in.CustomerID == uuid.Nil {
		in.CustomerID = nil
	}
	if err := validateCustomerExists(ctx, tx, a.TenantID, in.CustomerID); err != nil {
		return Mailbox{}, err
	}
	var mb Mailbox
	err := tx.QueryRow(ctx, `
UPDATE customer_stalwart_mailboxes m
SET customer_id = $3
WHERE m.tenant_id = $1 AND m.id = $2
RETURNING m.id, m.customer_id,
          coalesce((SELECT c.display_name FROM customers c WHERE c.tenant_id = m.tenant_id AND c.id = m.customer_id), ''),
          m.principal_name, m.email, m.display_name, m.aliases, m.quota_mb, m.used_mb, m.status, m.last_synced_at, m.created_at`,
		a.TenantID, mailboxID, in.CustomerID).Scan(
		&mb.ID, &mb.CustomerID, &mb.CustomerName, &mb.PrincipalName, &mb.Email, &mb.DisplayName,
		&mb.Aliases, &mb.QuotaMB, &mb.UsedMB, &mb.Status, &mb.LastSyncedAt, &mb.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Mailbox{}, customers.ErrNotFound
	}
	if err != nil {
		return Mailbox{}, mailboxAssignmentError(err)
	}
	if mb.Aliases == nil {
		mb.Aliases = []string{}
	}
	mb.Domain = extractEmailDomain(mb.Email)
	_ = database.Audit(ctx, tx, a, "stalwart.mailbox_assigned", "stalwart_mailbox", mailboxID)
	return mb, nil
}

func DeleteMailboxByID(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailboxID uuid.UUID) error {
	var principalName string
	err := tx.QueryRow(ctx, `
DELETE FROM customer_stalwart_mailboxes
WHERE tenant_id = $1 AND id = $2
RETURNING principal_name`, a.TenantID, mailboxID).Scan(&principalName)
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
	return database.Audit(ctx, tx, a, "stalwart.mailbox_deleted", "stalwart_mailbox", mailboxID)
}

type stalwartPrincipal struct {
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	Description    string   `json:"description"`
	Emails         []string `json:"emails"`
	Quota          int64    `json:"quota"`
	QuotaUsed      int64    `json:"quotaUsed"`
	Enable         *bool    `json:"-"`
	MemberTenantID *string  `json:"-"`
}

func parsePrincipalItems(raw []byte) ([]stalwartPrincipal, int) {
	var wrap struct {
		Data struct {
			Items []json.RawMessage `json:"items"`
			Total int               `json:"total"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &wrap) != nil {
		return nil, 0
	}
	out := make([]stalwartPrincipal, 0, len(wrap.Data.Items))
	for _, item := range wrap.Data.Items {
		var p stalwartPrincipal
		if json.Unmarshal(item, &p) == nil && strings.TrimSpace(p.Name) != "" {
			out = append(out, p)
			continue
		}
		var nameOnly string
		if json.Unmarshal(item, &nameOnly) == nil && strings.TrimSpace(nameOnly) != "" {
			out = append(out, stalwartPrincipal{Name: strings.TrimSpace(nameOnly)})
		}
	}
	return out, wrap.Data.Total
}

func fetchPrincipals(ctx context.Context, cli *apiClient, principalType string) ([]stalwartPrincipal, error) {
	var all []stalwartPrincipal
	seen := map[string]bool{}
	const limit = 200
	for page := 1; page <= 25; page++ {
		endpoint := fmt.Sprintf("/api/principal?limit=%d&page=%d", limit, page)
		if principalType != "" {
			endpoint += "&type=" + url.QueryEscape(principalType)
		}
		status, raw, err := cli.do(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if status < 200 || status >= 300 {
			return nil, fmt.Errorf("Stalwart antwortete mit HTTP %d", status)
		}
		batch, total := parsePrincipalItems(raw)
		if len(batch) == 0 {
			break
		}
		for _, p := range batch {
			key := strings.ToLower(strings.TrimSpace(p.Name))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			if p.Type == "" && principalType != "" {
				p.Type = principalType
			}
			all = append(all, p)
		}
		if len(batch) < limit || (total > 0 && len(all) >= total) {
			break
		}
	}
	return all, nil
}

func enrichPrincipal(ctx context.Context, cli *apiClient, p stalwartPrincipal) stalwartPrincipal {
	if len(p.Emails) > 0 && p.Quota > 0 {
		return p
	}
	status, raw, err := cli.do(ctx, http.MethodGet, "/api/principal/"+url.PathEscape(p.Name), nil)
	if err != nil || status < 200 || status >= 300 {
		return p
	}
	var detail struct {
		Data stalwartPrincipal `json:"data"`
	}
	if json.Unmarshal(raw, &detail) == nil {
		if detail.Data.Name == "" {
			detail.Data.Name = p.Name
		}
		if detail.Data.Type == "" {
			detail.Data.Type = p.Type
		}
		if detail.Data.Description == "" {
			detail.Data.Description = p.Description
		}
		if len(detail.Data.Emails) == 0 {
			detail.Data.Emails = p.Emails
		}
		if detail.Data.Quota == 0 {
			detail.Data.Quota = p.Quota
		}
		if detail.Data.QuotaUsed == 0 {
			detail.Data.QuotaUsed = p.QuotaUsed
		}
		return detail.Data
	}
	return p
}

// SyncAll synchronisiert sämtliche Domains und Postfächer vom verbundenen Stalwart-Server nach Manduo.
// Bereits verknüpfte Kundenzuordnungen bleiben erhalten; neue Postfächer einer bereits verknüpften Domain
// übernehmen deren Kundenzuordnung automatisch.
func SyncAll(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (DirectoryOverview, error) {
	var connected bool
	err := tx.QueryRow(ctx, `SELECT connected FROM stalwart_configs WHERE tenant_id = $1 FOR UPDATE`, a.TenantID).Scan(&connected)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !connected {
		return GetDirectoryOverview(ctx, tx, a)
	}
	if err != nil {
		return DirectoryOverview{}, err
	}
	return syncDirectory(ctx, tx, a, box)
}

func syncDirectory(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (DirectoryOverview, error) {
	// Startzeit aus der Datenbankuhr: Änderungen stempeln last_synced_at mit clock_timestamp(),
	// und der Vergleich in syncTenantQuotas darf nicht zwei Uhren mischen.
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return DirectoryOverview{}, err
	}
	now = now.UTC()
	cli, err := loadClient(ctx, tx, a, box)
	if err != nil {
		return directorySyncFailed(ctx, tx, a, now, err)
	}
	if cli == nil {
		return GetDirectoryOverview(ctx, tx, a)
	}

	var domainPrincipals []stalwartPrincipal
	var mailboxPrincipals []stalwartPrincipal
	usedJMAP := false

	// 1. Moderner Stalwart v0.16+ / v1.0+ JMAP Management-Sync (POST /jmap/)
	jDomains, jAccounts, complete, jErr := cli.fetchDirectoryJMAP(ctx)
	if jErr == nil {
		usedJMAP = true
		domainByID := map[string]string{}
		for _, d := range jDomains {
			name := strings.ToLower(strings.TrimSpace(d.Name))
			if name == "" {
				continue
			}
			domainByID[d.ID] = name
			domainPrincipals = append(domainPrincipals, stalwartPrincipal{
				Name:        name,
				Type:        "domain",
				Description: d.Description,
				Enable:      d.Enable, MemberTenantID: d.MemberTenantID,
			})
		}
		for _, acc := range jAccounts {
			if !acc.isMailbox() {
				continue
			}
			email := acc.resolveEmail(domainByID)
			if email == "" {
				continue
			}
			emails := append([]string{email}, acc.extractAliases(domainByID)...)
			principalID := strings.TrimSpace(acc.ID)
			if principalID == "" {
				principalID = email
			}
			mailboxPrincipals = append(mailboxPrincipals, stalwartPrincipal{
				Name:        principalID,
				Type:        "individual",
				Description: strings.TrimSpace(acc.Description),
				Emails:      emails,
				Quota:       acc.quotaBytes(),
				QuotaUsed:   acc.usedBytes(),
				Enable:      acc.enabled(),
			})
		}
	} else if !errors.Is(jErr, errJMAPNotSupported) {
		return directorySyncFailed(ctx, tx, a, now, jErr)
	} else {
		// 2. Fallback für ältere Stalwart-Versionen (<= v0.15 REST /api/principal)
		var domErr, mbErr error
		domainPrincipals, domErr = fetchPrincipals(ctx, cli, "domain")
		mailboxPrincipals, mbErr = fetchPrincipals(ctx, cli, "individual")

		if (domErr != nil || (len(domainPrincipals) == 0 && len(mailboxPrincipals) == 0)) && mbErr == nil {
			if combined, err := fetchPrincipals(ctx, cli, ""); err == nil && len(combined) > 0 {
				for _, p := range combined {
					switch strings.ToLower(strings.TrimSpace(p.Type)) {
					case "domain":
						domainPrincipals = append(domainPrincipals, p)
					case "individual":
						mailboxPrincipals = append(mailboxPrincipals, p)
					}
				}
				domErr = nil
			}
		}
		if err := errors.Join(domErr, mbErr); err != nil {
			return directorySyncFailed(ctx, tx, a, now, err)
		}
	}

	syncedDomains := 0
	for _, dp := range domainPrincipals {
		name := strings.ToLower(strings.TrimSpace(dp.Name))
		if !domainPattern.MatchString(name) {
			continue
		}
		_, err := tx.Exec(ctx, `
INSERT INTO stalwart_domains (tenant_id, name, description, status, last_synced_at, member_tenant_id)
VALUES ($1, $2, $3, CASE WHEN $5::boolean IS FALSE THEN 'suspended' ELSE 'active' END, $4, $6)
ON CONFLICT (tenant_id, lower(name)) DO UPDATE
SET description = CASE WHEN $7 OR EXCLUDED.description <> '' THEN EXCLUDED.description ELSE stalwart_domains.description END,
    status = CASE WHEN $5::boolean IS NOT NULL THEN EXCLUDED.status ELSE stalwart_domains.status END,
    member_tenant_id = CASE WHEN $7 THEN EXCLUDED.member_tenant_id ELSE stalwart_domains.member_tenant_id END,
    last_synced_at = EXCLUDED.last_synced_at,
    updated_at = now()
WHERE stalwart_domains.last_synced_at IS NULL OR stalwart_domains.last_synced_at <= EXCLUDED.last_synced_at`, a.TenantID, name, strings.TrimSpace(dp.Description), now, dp.Enable, dp.MemberTenantID, usedJMAP)
		if err == nil {
			syncedDomains++
		}
	}

	// Bekannte Domain->Kunde-Zuordnungen laden, um neue Postfächer derselben Domain automatisch zuzuordnen.
	domainCustomers := map[string]*uuid.UUID{}
	if rows, err := tx.Query(ctx, `SELECT lower(name), customer_id FROM stalwart_domains WHERE tenant_id = $1 AND customer_id IS NOT NULL`, a.TenantID); err == nil {
		for rows.Next() {
			var dName string
			var cid *uuid.UUID
			if rows.Scan(&dName, &cid) == nil && cid != nil {
				idCopy := *cid
				domainCustomers[dName] = &idCopy
			}
		}
		rows.Close()
	}

	syncedMailboxes := 0
	for _, mp := range mailboxPrincipals {
		enriched := mp
		if !usedJMAP {
			enriched = enrichPrincipal(ctx, cli, mp)
		}
		primaryEmail := ""
		var aliases []string
		for _, rawEmail := range enriched.Emails {
			clean := strings.ToLower(strings.TrimSpace(rawEmail))
			if parsed, err := mail.ParseAddress(clean); err == nil && parsed.Address == clean {
				if primaryEmail == "" {
					primaryEmail = clean
				} else {
					aliases = append(aliases, clean)
				}
			}
		}
		if primaryEmail == "" {
			candidate := strings.ToLower(strings.TrimSpace(enriched.Name))
			if parsed, err := mail.ParseAddress(candidate); err == nil && parsed.Address == candidate {
				primaryEmail = candidate
			}
		}
		if primaryEmail == "" {
			continue
		}
		aliases = cleanAliases(aliases)
		displayName := strings.TrimSpace(enriched.Description)
		if displayName == "" {
			displayName = primaryEmail
		}
		quotaMB := mailboxQuotaMB(enriched.Quota)
		usedMB := max(int64(0), enriched.QuotaUsed/(1024*1024))

		// Domain aus E-Mail-Adresse automatisch ebenfalls in stalwart_domains erfassen.
		emailDomain := extractEmailDomain(primaryEmail)
		if emailDomain != "" && domainPattern.MatchString(emailDomain) {
			_, _ = tx.Exec(ctx, `
INSERT INTO stalwart_domains (tenant_id, name, status, last_synced_at)
VALUES ($1, $2, 'active', $3)
ON CONFLICT (tenant_id, lower(name)) DO UPDATE
SET last_synced_at = EXCLUDED.last_synced_at, updated_at = now()
WHERE stalwart_domains.last_synced_at IS NULL OR stalwart_domains.last_synced_at <= EXCLUDED.last_synced_at`, a.TenantID, emailDomain, now)
		}

		autoCustomerID := domainCustomers[emailDomain]
		_, err := tx.Exec(ctx, `
INSERT INTO customer_stalwart_mailboxes (tenant_id, customer_id, principal_name, email, display_name, aliases, quota_mb, used_mb, status, last_synced_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $11::boolean IS FALSE THEN 'suspended' ELSE 'active' END, $9)
ON CONFLICT (tenant_id, lower(email)) DO UPDATE
SET principal_name = EXCLUDED.principal_name,
    display_name = CASE WHEN EXCLUDED.display_name <> '' THEN EXCLUDED.display_name ELSE customer_stalwart_mailboxes.display_name END,
    aliases = CASE WHEN cardinality(EXCLUDED.aliases) > 0 THEN EXCLUDED.aliases ELSE customer_stalwart_mailboxes.aliases END,
    quota_mb = CASE WHEN $10 OR EXCLUDED.quota_mb > 0 THEN EXCLUDED.quota_mb ELSE customer_stalwart_mailboxes.quota_mb END,
    used_mb = EXCLUDED.used_mb,
    status = CASE WHEN customer_stalwart_mailboxes.license_suspended THEN 'suspended' WHEN $11::boolean IS NOT NULL THEN EXCLUDED.status ELSE customer_stalwart_mailboxes.status END,
    customer_id = COALESCE(customer_stalwart_mailboxes.customer_id, EXCLUDED.customer_id),
    last_synced_at = EXCLUDED.last_synced_at
WHERE customer_stalwart_mailboxes.last_synced_at IS NULL OR customer_stalwart_mailboxes.last_synced_at <= EXCLUDED.last_synced_at`,
			a.TenantID, autoCustomerID, strings.TrimSpace(enriched.Name), primaryEmail, displayName, aliases, quotaMB, usedMB, now, usedJMAP, enriched.Enable)
		if err == nil {
			syncedMailboxes++
			if err := notifyQuota(ctx, tx, a.TenantID, primaryEmail, quotaMB, usedMB); err != nil {
				return DirectoryOverview{}, err
			}
		}
	}

	if usedJMAP && complete {
		if err := syncTenantQuotas(ctx, tx, a, cli, jDomains, jAccounts, now); err != nil {
			return DirectoryOverview{}, err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE stalwart_configs SET last_sync_attempt_at = $2, last_synced_at = clock_timestamp(), last_sync_error = '' WHERE tenant_id = $1`, a.TenantID, now); err != nil {
		return DirectoryOverview{}, err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.directory_synced", "tenant", a.TenantID); err != nil {
		return DirectoryOverview{}, err
	}

	ov, err := GetDirectoryOverview(ctx, tx, a)
	if err != nil {
		return DirectoryOverview{}, err
	}
	ov.SyncedDomains = syncedDomains
	ov.SyncedMailboxes = syncedMailboxes
	return ov, nil
}

func directorySyncFailed(ctx context.Context, tx pgx.Tx, a database.Actor, attemptedAt time.Time, cause error) (DirectoryOverview, error) {
	_, err := tx.Exec(ctx, `UPDATE stalwart_configs SET last_sync_attempt_at = $2, last_sync_error = $3 WHERE tenant_id = $1`,
		a.TenantID, attemptedAt, cause.Error())
	if err != nil {
		return DirectoryOverview{}, err
	}
	return GetDirectoryOverview(ctx, tx, a)
}

// notifyQuota meldet ein Postfach einmal, wenn es zu 90 % gefüllt ist, und gibt die Meldung
// wieder frei, sobald es unter 80 % fällt.
func notifyQuota(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, email string, quotaMB, usedMB int64) error {
	if quotaMB <= 0 {
		return nil
	}
	key := "mail.quota:" + strings.ToLower(email)
	percent := usedMB * 100 / quotaMB
	if percent >= 90 {
		_, err := database.NotifyStaffOnce(ctx, tx, tenant, key, "mail.quota_low", "Postfach fast voll: "+email,
			fmt.Sprintf("%d %% belegt (%d von %d MB). Bitte Speicher erweitern oder aufräumen.", percent, usedMB, quotaMB), "/mail/mailboxes")
		return err
	}
	if percent < 80 {
		_, err := database.ClearNotificationMark(ctx, tx, tenant, key)
		return err
	}
	return nil
}
