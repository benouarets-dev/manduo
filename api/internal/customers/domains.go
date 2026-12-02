package customers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrDomainExists    = errors.New("domain already registered")
	ErrDomainForbidden = errors.New("domain host not allowed")
)

const (
	DomainTXTPublishPrefix = "_manduo."
	DomainCNAMEEdgeTarget  = "portals.manduo.app"
)

// DNSResolver kapselt DNS-Abfragen für die deterministische Verifikation in Produktion und Tests.
type DNSResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
}

type netDNSResolver struct{}

func (netDNSResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupTXT(ctx, name)
}

func (netDNSResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	return net.DefaultResolver.LookupCNAME(ctx, host)
}

var DefaultDNSResolver DNSResolver = netDNSResolver{}

type DomainInput struct {
	Host string `json:"host"`
}

type TenantDomain struct {
	ID               uuid.UUID  `json:"id"`
	Host             string     `json:"host"`
	Status           string     `json:"status"`
	TXTRecordName    string     `json:"txtRecordName"`
	TXTToken         string     `json:"txtToken"`
	CNAMETarget      string     `json:"cnameTarget"`
	TXTVerifiedAt    *time.Time `json:"txtVerifiedAt,omitempty"`
	DNSVerifiedAt    *time.Time `json:"dnsVerifiedAt,omitempty"`
	TLSProvisionedAt *time.Time `json:"tlsProvisionedAt,omitempty"`
	LastCheckedAt    *time.Time `json:"lastCheckedAt,omitempty"`
	LastError        string     `json:"lastError,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
}

type ResolvedPortalHost struct {
	TenantID       uuid.UUID  `json:"id"`
	Slug           string     `json:"slug"`
	Name           string     `json:"name"`
	OrganizationID *uuid.UUID `json:"organizationId,omitempty"`
}

func normalizeDomainHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if host == "" || len(host) > 253 {
		return "", ValidationError{"host": "Gib einen gültigen Hostnamen an (z. B. portal.beispiel.de)."}
	}
	if net.ParseIP(host) != nil {
		return "", ErrDomainForbidden
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		host == "manduo.app" || strings.HasSuffix(host, ".manduo.app") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".invalid") {
		return "", ErrDomainForbidden
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", ValidationError{"host": "Gib eine vollständige Domain mit mindestens einem Punkt an."}
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", ValidationError{"host": "Ungültiger Domainname."}
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", ValidationError{"host": "Nur Kleinbuchstaben, Ziffern und Bindestriche (ASCII/Punycode) erlaubt."}
			}
		}
	}
	return host, nil
}

const selectDomain = `
SELECT id, host, status, txt_token, txt_verified_at, dns_verified_at, tls_provisioned_at,
       last_checked_at, last_error, created_at
FROM tenant_domains
WHERE tenant_id = $1`

func scanDomain(row pgx.CollectableRow) (d TenantDomain, err error) {
	err = row.Scan(&d.ID, &d.Host, &d.Status, &d.TXTToken, &d.TXTVerifiedAt, &d.DNSVerifiedAt,
		&d.TLSProvisionedAt, &d.LastCheckedAt, &d.LastError, &d.CreatedAt)
	d.TXTRecordName = DomainTXTPublishPrefix + d.Host
	d.CNAMETarget = DomainCNAMEEdgeTarget
	return d, err
}

func ListDomains(ctx context.Context, tx pgx.Tx, a database.Actor) ([]TenantDomain, error) {
	rows, err := tx.Query(ctx, selectDomain+` ORDER BY created_at DESC, id DESC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanDomain)
	if items == nil {
		items = []TenantDomain{}
	}
	return items, err
}

func CreateDomain(ctx context.Context, tx pgx.Tx, a database.Actor, in DomainInput) (TenantDomain, error) {
	host, err := normalizeDomainHost(in.Host)
	if err != nil {
		return TenantDomain{}, err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return TenantDomain{}, err
	}
	token := "manduo-verify=" + hex.EncodeToString(raw)

	rows, err := tx.Query(ctx, `
INSERT INTO tenant_domains (tenant_id, host, status, txt_token)
VALUES ($1, $2, 'pending_txt', $3)
RETURNING id, host, status, txt_token, txt_verified_at, dns_verified_at, tls_provisioned_at,
          last_checked_at, last_error, created_at`, a.TenantID, host, token)
	if err != nil {
		return TenantDomain{}, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDomain)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TenantDomain{}, ErrDomainExists
		}
		return TenantDomain{}, err
	}
	return d, database.Audit(ctx, tx, a, "domain.created", "tenant_domain", d.ID)
}

// VerifyDomain prüft TXT-Eigentumsnachweis (_manduo.<host>) und CNAME-Routing (portals.manduo.app)
// gemäß Spike (docs/architecture/custom-domains-spike.md) und aktualisiert den Domainstatus.
func VerifyDomain(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, resolver DNSResolver) (TenantDomain, error) {
	if resolver == nil {
		resolver = DefaultDNSResolver
	}
	rows, err := tx.Query(ctx, selectDomain+` AND id = $2 FOR UPDATE`, a.TenantID, id)
	if err != nil {
		return TenantDomain{}, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDomain)
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantDomain{}, ErrNotFound
	}
	if err != nil {
		return TenantDomain{}, err
	}

	txtRecords, txtErr := resolver.LookupTXT(ctx, DomainTXTPublishPrefix+d.Host)
	txtOK := false
	if txtErr == nil {
		for _, rec := range txtRecords {
			if strings.TrimSpace(rec) == d.TXTToken {
				txtOK = true
				break
			}
		}
	}

	cname, cnameErr := resolver.LookupCNAME(ctx, d.Host)
	cnameNorm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cname), "."))
	dnsOK := cnameErr == nil && cnameNorm == DomainCNAMEEdgeTarget

	now := time.Now().UTC()
	var nextStatus string
	lastErr := ""
	txtAt := d.TXTVerifiedAt
	dnsAt := d.DNSVerifiedAt
	tlsAt := d.TLSProvisionedAt

	switch {
	case !txtOK:
		if d.Status == "active" || d.Status == "degraded" {
			nextStatus = "degraded"
		} else {
			nextStatus = "pending_txt"
		}
		lastErr = "TXT-Eintrag " + DomainTXTPublishPrefix + d.Host + " mit Token nicht gefunden."
	case txtOK && !dnsOK:
		if txtAt == nil {
			txtAt = &now
		}
		if d.Status == "active" || d.Status == "degraded" {
			nextStatus = "degraded"
		} else {
			nextStatus = "pending_dns"
		}
		lastErr = "CNAME " + d.Host + " -> " + DomainCNAMEEdgeTarget + " nicht gefunden."
	default:
		if txtAt == nil {
			txtAt = &now
		}
		dnsAt = &now
		tlsAt = &now
		nextStatus = "active"
		lastErr = ""
	}

	rows, err = tx.Query(ctx, `
UPDATE tenant_domains
SET status = $3, txt_verified_at = $4, dns_verified_at = $5, tls_provisioned_at = $6,
    last_checked_at = $7, last_error = $8
WHERE tenant_id = $1 AND id = $2
RETURNING id, host, status, txt_token, txt_verified_at, dns_verified_at, tls_provisioned_at,
          last_checked_at, last_error, created_at`,
		a.TenantID, id, nextStatus, txtAt, dnsAt, tlsAt, now, lastErr)
	if err != nil {
		return TenantDomain{}, err
	}
	updated, err := pgx.CollectExactlyOneRow(rows, scanDomain)
	if err != nil {
		return TenantDomain{}, err
	}
	return updated, database.Audit(ctx, tx, a, "domain.verified", "tenant_domain", id)
}

func DeleteDomain(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM tenant_domains WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "domain.deleted", "tenant_domain", id)
}

// ResolvePortalHost löst eine aktive, verifizierte Custom Domain öffentlich zum zugehörigen Mandanten auf.
func ResolvePortalHost(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, host string) (ResolvedPortalHost, error) {
	var out ResolvedPortalHost
	err := q.QueryRow(ctx, `SELECT tenant_id, slug, name, opngw_organization_id FROM resolve_portal_host($1)`, host).
		Scan(&out.TenantID, &out.Slug, &out.Name, &out.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResolvedPortalHost{}, ErrNotFound
	}
	return out, err
}
