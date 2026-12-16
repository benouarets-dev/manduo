// Package saas bildet M11 SaaS-Betrieb ab: Tarife, Limits, Testphase, Self-Service-Registrierung,
// Mandanten-Abrechnung, Kündigung, Komplettexport sowie Betreiberkonsole mit protokolliertem Supportzugriff.
package saas

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

var (
	ErrSlugTaken             = errors.New("slug is already taken")
	ErrInvalidSlug           = errors.New("invalid slug")
	ErrInvalidPlan           = errors.New("invalid plan")
	ErrPlanLimitExceeded     = errors.New("plan limit exceeded")
	ErrOperatorForbidden     = errors.New("operator access forbidden")
	ErrSupportAccessDenied   = errors.New("support access not granted or expired")
	ErrSupportGrantNotFound  = errors.New("support access grant not found")
	ErrSubscriptionCancelled = errors.New("subscription is already cancelled")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$`)

var reservedSlugs = map[string]bool{
	"api": true, "id": true, "www": true, "admin": true, "mail": true,
	"status": true, "docs": true, "cdn": true, "app": true,
	"operator": true, "help": true, "legal": true, "register": true,
	// Frühere deutsche Pfade bleiben reserviert, damit keine Kundenadresse alte Links übernimmt.
	"betreiber": true, "hilfe": true, "rechtliches": true, "registrieren": true,
}

type Plan struct {
	Code                 string `json:"code"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	MonthlyPriceCents    int64  `json:"monthlyPriceCents"`
	YearlyPriceCents     int64  `json:"yearlyPriceCents"`
	MaxCustomers         int    `json:"maxCustomers"`
	MaxMembers           int    `json:"maxMembers"`
	MaxInvoicesPerYear   int    `json:"maxInvoicesPerYear"`
	MaxStorageMB         int    `json:"maxStorageMb"`
	CustomDomainsAllowed bool   `json:"customDomainsAllowed"`
	IntegrationsAllowed  bool   `json:"integrationsAllowed"`
	SSOAllowed           bool   `json:"ssoAllowed"`
}

type Usage struct {
	CustomersUsed    int   `json:"customersUsed"`
	MembersUsed      int   `json:"membersUsed"`
	InvoicesThisYear int   `json:"invoicesThisYear"`
	StorageUsedBytes int64 `json:"storageUsedBytes"`
}

type SaaSInvoice struct {
	ID           uuid.UUID `json:"id"`
	Number       string    `json:"number"`
	PlanCode     string    `json:"planCode"`
	BillingCycle string    `json:"billingCycle"`
	PeriodStart  string    `json:"periodStart"`
	PeriodEnd    string    `json:"periodEnd"`
	NetCents     int64     `json:"netCents"`
	TaxCents     int64     `json:"taxCents"`
	GrossCents   int64     `json:"grossCents"`
	Status       string    `json:"status"`
	IssuedAt     time.Time `json:"issuedAt"`
}

type Subscription struct {
	TenantID           uuid.UUID     `json:"tenantId"`
	PlanCode           string        `json:"planCode"`
	Plan               Plan          `json:"plan"`
	BillingCycle       string        `json:"billingCycle"`
	Status             string        `json:"status"`
	TrialEndsAt        *time.Time    `json:"trialEndsAt,omitempty"`
	TrialDaysRemaining int           `json:"trialDaysRemaining"`
	CurrentPeriodStart time.Time     `json:"currentPeriodStart"`
	CurrentPeriodEnd   time.Time     `json:"currentPeriodEnd"`
	CancelAtPeriodEnd  bool          `json:"cancelAtPeriodEnd"`
	CancelledAt        *time.Time    `json:"cancelledAt,omitempty"`
	CancellationReason string        `json:"cancellationReason"`
	BillingEmail       string        `json:"billingEmail"`
	Usage              Usage         `json:"usage"`
	AvailablePlans     []Plan        `json:"availablePlans"`
	Invoices           []SaaSInvoice `json:"invoices"`
	// PendingPlanCode: Vorgemerktes Upgrade, aktiv erst nach Zahlung der offenen Rechnung.
	PendingPlanCode     string  `json:"pendingPlanCode,omitempty"`
	PendingBillingCycle string  `json:"pendingBillingCycle,omitempty"`
	Addons              []Addon `json:"addons"`
}

type SignupInput struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	PlanCode    string `json:"planCode"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}

type SignupResult struct {
	TenantID    uuid.UUID `json:"tenantId"`
	UserID      uuid.UUID `json:"userId"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	PlanCode    string    `json:"planCode"`
	Status      string    `json:"status"`
	TrialEndsAt time.Time `json:"trialEndsAt"`
}

type PlanChangeInput struct {
	PlanCode     string `json:"planCode"`
	BillingCycle string `json:"billingCycle"`
	BillingEmail string `json:"billingEmail"`
}

type CancelInput struct {
	Reason string `json:"reason"`
}

type SupportGrant struct {
	ID        uuid.UUID  `json:"id"`
	Scope     string     `json:"scope"`
	Reason    string     `json:"reason"`
	ExpiresAt time.Time  `json:"expiresAt"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
	Active    bool       `json:"active"`
	CreatedAt time.Time  `json:"createdAt"`
}

type SupportAccessLog struct {
	ID            uuid.UUID `json:"id"`
	GrantID       uuid.UUID `json:"grantId"`
	OperatorEmail string    `json:"operatorEmail"`
	Action        string    `json:"action"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
}

type SupportGrantInput struct {
	Scope         string `json:"scope"`
	Reason        string `json:"reason"`
	DurationHours int    `json:"durationHours"`
}

type SupportAccessOverview struct {
	Grants []SupportGrant     `json:"grants"`
	Logs   []SupportAccessLog `json:"logs"`
}

type OperatorTenantSummary struct {
	TenantID             uuid.UUID  `json:"tenantId"`
	Slug                 string     `json:"slug"`
	Name                 string     `json:"name"`
	Master               string     `json:"master"`
	PlanCode             string     `json:"planCode"`
	BillingCycle         string     `json:"billingCycle"`
	Status               string     `json:"status"`
	TrialEndsAt          *time.Time `json:"trialEndsAt,omitempty"`
	CancelAtPeriodEnd    bool       `json:"cancelAtPeriodEnd"`
	CustomerCount        int64      `json:"customerCount"`
	MemberCount          int64      `json:"memberCount"`
	ActiveGrantID        *uuid.UUID `json:"activeGrantId,omitempty"`
	ActiveGrantScope     *string    `json:"activeGrantScope,omitempty"`
	ActiveGrantExpiresAt *time.Time `json:"activeGrantExpiresAt,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
}

type OperatorDiagnostic struct {
	TenantID          uuid.UUID `json:"tenantId"`
	TenantSlug        string    `json:"tenantSlug"`
	TenantName        string    `json:"tenantName"`
	GrantScope        string    `json:"grantScope"`
	GrantExpiresAt    time.Time `json:"grantExpiresAt"`
	CustomersTotal    int64     `json:"customersTotal"`
	InvoicesTotal     int64     `json:"invoicesTotal"`
	OpenTicketsTotal  int64     `json:"openTicketsTotal"`
	DocumentsTotal    int64     `json:"documentsTotal"`
	PendingOutboxJobs int64     `json:"pendingOutboxJobs"`
	FailedWebhooks    int64     `json:"failedWebhooks"`
	AuditEventsTotal  int64     `json:"auditEventsTotal"`
	LoggedAt          time.Time `json:"loggedAt"`
}

// ListPlans liefert den öffentlichen Tarifkatalog.
func ListPlans(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) ([]Plan, error) {
	rows, err := q.Query(ctx, `
SELECT code, name, description, monthly_price_cents, yearly_price_cents,
       max_customers, max_members, max_invoices_per_year, max_storage_mb,
       custom_domains_allowed, integrations_allowed, sso_allowed
FROM saas_plans
ORDER BY sort_order ASC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		if err := rows.Scan(
			&p.Code, &p.Name, &p.Description, &p.MonthlyPriceCents, &p.YearlyPriceCents,
			&p.MaxCustomers, &p.MaxMembers, &p.MaxInvoicesPerYear, &p.MaxStorageMB,
			&p.CustomDomainsAllowed, &p.IntegrationsAllowed, &p.SSOAllowed,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Signup legt ohne manuelle Betreiberhilfe einen neuen Mandanten samt 14-tägiger Testphase an.
func Signup(ctx context.Context, pool *pgxpool.Pool, principal identity.Principal, in SignupInput) (SignupResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.PlanCode = strings.ToLower(strings.TrimSpace(in.PlanCode))
	in.Email = strings.TrimSpace(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.PlanCode == "" {
		in.PlanCode = "pro"
	}

	v := customers.ValidationError{}
	if in.Name == "" {
		v["name"] = "Unternehmensname ist erforderlich."
	} else if utf8.RuneCountInString(in.Name) > 120 {
		v["name"] = "Höchstens 120 Zeichen."
	}
	if !slugPattern.MatchString(in.Slug) || reservedSlugs[in.Slug] {
		v["slug"] = "Ungültige oder reservierte Subdomain (3–63 Zeichen, Kleinbuchstaben, Ziffern und Bindestriche)."
	}
	if in.PlanCode != "starter" && in.PlanCode != "pro" && in.PlanCode != "enterprise" {
		v["planCode"] = "Erlaubt sind starter, pro oder enterprise."
	}
	if in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
			v["email"] = "Keine gültige E-Mail-Adresse."
		}
	}
	if len(v) > 0 {
		return SignupResult{}, v
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return SignupResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tenantID, userID uuid.UUID
	var slug string
	err = tx.QueryRow(ctx, `SELECT tenant_id, user_id, slug FROM signup_tenant($1, $2, $3, $4, $5, $6, $7)`,
		principal.Issuer, principal.Subject, in.Email, in.DisplayName, in.Slug, in.Name, in.PlanCode).
		Scan(&tenantID, &userID, &slug)
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "slug_taken"):
			return SignupResult{}, ErrSlugTaken
		case strings.Contains(msg, "invalid_slug"):
			return SignupResult{}, ErrInvalidSlug
		case strings.Contains(msg, "invalid_plan"):
			return SignupResult{}, ErrInvalidPlan
		default:
			return SignupResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return SignupResult{}, err
	}

	return SignupResult{
		TenantID:    tenantID,
		UserID:      userID,
		Slug:        slug,
		Name:        in.Name,
		PlanCode:    in.PlanCode,
		Status:      "trialing",
		TrialEndsAt: time.Now().UTC().Add(14 * 24 * time.Hour),
	}, nil
}

// GetSubscription liefert den aktuellen Tarif, Testphase, Nutzung vs. Limits und SaaS-Rechnungen des Mandanten.
func GetSubscription(ctx context.Context, tx pgx.Tx, a database.Actor) (Subscription, error) {
	plans, err := ListPlans(ctx, tx)
	if err != nil {
		return Subscription{}, err
	}
	planByCode := map[string]Plan{}
	for _, p := range plans {
		planByCode[p.Code] = p
	}

	// Falls Alt-Mandant noch keinen Eintrag hat, standardmäßig Pro anlegen.
	if _, err := tx.Exec(ctx, `
INSERT INTO tenant_subscriptions (tenant_id, plan_code, billing_cycle, status, current_period_start, current_period_end)
VALUES ($1, 'pro', 'monthly', 'active', now(), now() + interval '30 days')
ON CONFLICT (tenant_id) DO NOTHING`, a.TenantID); err != nil {
		return Subscription{}, err
	}

	var out Subscription
	out.TenantID = a.TenantID
	out.AvailablePlans = plans
	if err := tx.QueryRow(ctx, `
SELECT plan_code, billing_cycle, status, trial_ends_at,
       current_period_start, current_period_end,
       cancel_at_period_end, cancelled_at, cancellation_reason, billing_email,
       coalesce(pending_plan_code, ''), coalesce(pending_billing_cycle, '')
FROM tenant_subscriptions
WHERE tenant_id = $1`, a.TenantID).Scan(
		&out.PlanCode, &out.BillingCycle, &out.Status, &out.TrialEndsAt,
		&out.CurrentPeriodStart, &out.CurrentPeriodEnd,
		&out.CancelAtPeriodEnd, &out.CancelledAt, &out.CancellationReason, &out.BillingEmail,
		&out.PendingPlanCode, &out.PendingBillingCycle,
	); err != nil {
		return Subscription{}, err
	}
	out.Plan = planByCode[out.PlanCode]
	if out.Status == "trialing" && out.TrialEndsAt != nil {
		rem := time.Until(*out.TrialEndsAt)
		if rem > 0 {
			out.TrialDaysRemaining = int(math.Ceil(rem.Hours() / 24))
		}
	}

	// Aktuelle Nutzung gegen Tariflimits ermitteln.
	if err := tx.QueryRow(ctx, `
SELECT
  (SELECT COUNT(*)::int FROM customers WHERE tenant_id = $1 AND archived_at IS NULL),
  (SELECT COUNT(*)::int FROM memberships WHERE tenant_id = $1),
  (SELECT COUNT(*)::int FROM invoices WHERE tenant_id = $1 AND kind = 'invoice' AND removed_at IS NULL AND EXTRACT(YEAR FROM invoice_date) = EXTRACT(YEAR FROM current_date)),
  COALESCE((SELECT SUM(size)::bigint FROM document_versions WHERE tenant_id = $1), 0)
  + COALESCE((SELECT SUM(octet_length(content))::bigint FROM invoice_documents WHERE tenant_id = $1), 0)`,
		a.TenantID).Scan(
		&out.Usage.CustomersUsed,
		&out.Usage.MembersUsed,
		&out.Usage.InvoicesThisYear,
		&out.Usage.StorageUsedBytes,
	); err != nil {
		return Subscription{}, err
	}

	invRows, err := tx.Query(ctx, `
SELECT id, number, plan_code, billing_cycle,
       to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'),
       net_cents, tax_cents, gross_cents, status, issued_at
FROM saas_invoices
WHERE tenant_id = $1
ORDER BY issued_at DESC, id DESC
LIMIT 50`, a.TenantID)
	if err != nil {
		return Subscription{}, err
	}
	defer invRows.Close()
	out.Invoices = []SaaSInvoice{}
	for invRows.Next() {
		var inv SaaSInvoice
		if err := invRows.Scan(
			&inv.ID, &inv.Number, &inv.PlanCode, &inv.BillingCycle,
			&inv.PeriodStart, &inv.PeriodEnd,
			&inv.NetCents, &inv.TaxCents, &inv.GrossCents, &inv.Status, &inv.IssuedAt,
		); err != nil {
			return Subscription{}, err
		}
		out.Invoices = append(out.Invoices, inv)
	}
	if err := invRows.Err(); err != nil {
		return Subscription{}, err
	}
	out.Addons, err = ListAddons(ctx, tx, a)
	return out, err
}

// ChangePlan wechselt den Tarif / Zyklus, aktiviert ggf. aus der Testphase und erzeugt eine SaaS-Rechnung.
func ChangePlan(ctx context.Context, tx pgx.Tx, a database.Actor, in PlanChangeInput) (Subscription, error) {
	in.PlanCode = strings.ToLower(strings.TrimSpace(in.PlanCode))
	in.BillingCycle = strings.ToLower(strings.TrimSpace(in.BillingCycle))
	in.BillingEmail = strings.TrimSpace(in.BillingEmail)
	if in.BillingCycle == "" {
		in.BillingCycle = "monthly"
	}

	v := customers.ValidationError{}
	if in.BillingCycle != "monthly" && in.BillingCycle != "yearly" {
		v["billingCycle"] = "Erlaubt sind monthly oder yearly."
	}
	if in.BillingEmail != "" {
		if addr, err := mail.ParseAddress(in.BillingEmail); err != nil || addr.Address != in.BillingEmail {
			v["billingEmail"] = "Keine gültige E-Mail-Adresse."
		}
	}
	var target Plan
	err := tx.QueryRow(ctx, `
SELECT code, name, description, monthly_price_cents, yearly_price_cents,
       max_customers, max_members, max_invoices_per_year, max_storage_mb,
       custom_domains_allowed, integrations_allowed, sso_allowed
FROM saas_plans WHERE code = $1`, in.PlanCode).Scan(
		&target.Code, &target.Name, &target.Description, &target.MonthlyPriceCents, &target.YearlyPriceCents,
		&target.MaxCustomers, &target.MaxMembers, &target.MaxInvoicesPerYear, &target.MaxStorageMB,
		&target.CustomDomainsAllowed, &target.IntegrationsAllowed, &target.SSOAllowed,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		v["planCode"] = "Unbekannter Tarif."
	} else if err != nil {
		return Subscription{}, err
	}
	if len(v) > 0 {
		return Subscription{}, v
	}

	// Downgrade-Prüfung gegen aktuelle Nutzung (Kunden & Teammitglieder).
	current, err := GetSubscription(ctx, tx, a)
	if err != nil {
		return Subscription{}, err
	}
	if target.MaxCustomers >= 0 && current.Usage.CustomersUsed > target.MaxCustomers {
		return Subscription{}, ErrPlanLimitExceeded
	}
	if target.MaxMembers >= 0 && current.Usage.MembersUsed > target.MaxMembers {
		return Subscription{}, ErrPlanLimitExceeded
	}

	now := time.Now().UTC()
	periodEnd := now.AddDate(0, 1, 0)
	netCents := target.MonthlyPriceCents
	if in.BillingCycle == "yearly" {
		periodEnd = now.AddDate(1, 0, 0)
		netCents = target.YearlyPriceCents
	}
	taxCents := (netCents*19 + 50) / 100
	grossCents := netCents + taxCents

	// Teurer als bisher (oder aus der Testphase heraus): erst nach Zahlung. Der Tarif wird nur
	// vorgemerkt, die Rechnung bleibt offen, bis der Betreiber den Zahlungseingang bestätigt.
	// Sonst könnte jeder Admin sich SSO, Domains und höhere Limits ohne Zahlung freischalten.
	monthly := func(p Plan, cycle string) int64 {
		if cycle == "yearly" {
			return p.YearlyPriceCents / 12
		}
		return p.MonthlyPriceCents
	}
	if netCents > 0 && (current.Status == "trialing" || monthly(target, in.BillingCycle) > monthly(current.Plan, current.BillingCycle)) {
		num, err := database.Number(ctx, tx, a, "SAAS")
		if err != nil {
			return Subscription{}, err
		}
		var invoice uuid.UUID
		if err := tx.QueryRow(ctx, `
INSERT INTO saas_invoices (
  tenant_id, number, plan_code, billing_cycle,
  period_start, period_end, net_cents, tax_cents, gross_cents, status, issued_at
)
VALUES ($1, $2, $3, $4, $5::date, $6::date, $7, $8, $9, 'open', $10)
RETURNING id`,
			a.TenantID, num, target.Code, in.BillingCycle,
			now.Format(time.DateOnly), periodEnd.Format(time.DateOnly),
			netCents, taxCents, grossCents, now).Scan(&invoice); err != nil {
			return Subscription{}, err
		}
		if _, err := tx.Exec(ctx, `
UPDATE tenant_subscriptions
SET pending_plan_code = $2, pending_billing_cycle = $3, pending_invoice_id = $4,
    billing_email = CASE WHEN $5 <> '' THEN $5 ELSE billing_email END, updated_at = now()
WHERE tenant_id = $1`, a.TenantID, target.Code, in.BillingCycle, invoice, in.BillingEmail); err != nil {
			return Subscription{}, err
		}
		if err := database.Audit(ctx, tx, a, "subscription.upgrade_requested", "tenant", a.TenantID); err != nil {
			return Subscription{}, err
		}
		return GetSubscription(ctx, tx, a)
	}

	if _, err := tx.Exec(ctx, `
UPDATE tenant_subscriptions
SET plan_code = $2,
    billing_cycle = $3,
    status = 'active',
    current_period_start = $4,
    current_period_end = $5,
    cancel_at_period_end = false,
    cancelled_at = NULL,
    cancellation_reason = '',
    billing_email = CASE WHEN $6 <> '' THEN $6 ELSE billing_email END,
    pending_plan_code = NULL, pending_billing_cycle = NULL, pending_invoice_id = NULL,
    updated_at = $4
WHERE tenant_id = $1`, a.TenantID, target.Code, in.BillingCycle, now, periodEnd, in.BillingEmail); err != nil {
		return Subscription{}, err
	}

	num, err := database.Number(ctx, tx, a, "SAAS")
	if err != nil {
		return Subscription{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO saas_invoices (
  tenant_id, number, plan_code, billing_cycle,
  period_start, period_end, net_cents, tax_cents, gross_cents, status, issued_at
)
VALUES ($1, $2, $3, $4, $5::date, $6::date, $7, $8, $9, 'paid', $10)`,
		a.TenantID, num, target.Code, in.BillingCycle,
		now.Format(time.DateOnly), periodEnd.Format(time.DateOnly),
		netCents, taxCents, grossCents, now); err != nil {
		return Subscription{}, err
	}
	if err := database.Audit(ctx, tx, a, "subscription.plan_changed", "tenant", a.TenantID); err != nil {
		return Subscription{}, err
	}
	return GetSubscription(ctx, tx, a)
}

// CancelSubscription kündigt das Abonnement zum Ende des aktuellen Abrechnungszeitraums.
func CancelSubscription(ctx context.Context, tx pgx.Tx, a database.Actor, reason string) (Subscription, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return Subscription{}, customers.ValidationError{"reason": "Höchstens 500 Zeichen."}
	}
	if _, err := GetSubscription(ctx, tx, a); err != nil {
		return Subscription{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
UPDATE tenant_subscriptions
SET cancel_at_period_end = true,
    cancelled_at = COALESCE(cancelled_at, $2),
    cancellation_reason = $3,
    updated_at = $2
WHERE tenant_id = $1`, a.TenantID, now, reason); err != nil {
		return Subscription{}, err
	}
	if err := database.Audit(ctx, tx, a, "subscription.cancelled", "tenant", a.TenantID); err != nil {
		return Subscription{}, err
	}
	return GetSubscription(ctx, tx, a)
}

// ReactivateSubscription nimmt eine vorgemerkte Kündigung zurück.
func ReactivateSubscription(ctx context.Context, tx pgx.Tx, a database.Actor) (Subscription, error) {
	if _, err := GetSubscription(ctx, tx, a); err != nil {
		return Subscription{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
UPDATE tenant_subscriptions
SET cancel_at_period_end = false,
    cancelled_at = NULL,
    cancellation_reason = '',
    status = CASE WHEN status = 'cancelled' THEN 'active' ELSE status END,
    updated_at = $2
WHERE tenant_id = $1`, a.TenantID, now); err != nil {
		return Subscription{}, err
	}
	if err := database.Audit(ctx, tx, a, "subscription.reactivated", "tenant", a.TenantID); err != nil {
		return Subscription{}, err
	}
	return GetSubscription(ctx, tx, a)
}

// ExportTenantData erzeugt ein vollständiges portables Mandanten-Export-ZIP (bei Kündigung / Anbieterwechsel).
func ExportTenantData(ctx context.Context, tx pgx.Tx, a database.Actor) (string, []byte, error) {
	if err := database.Audit(ctx, tx, a, "tenant.exported", "tenant", a.TenantID); err != nil {
		return "", nil, err
	}
	var slug, name, master string
	if err := tx.QueryRow(ctx, `SELECT slug, name, master FROM tenants WHERE id = $1`, a.TenantID).
		Scan(&slug, &name, &master); err != nil {
		return "", nil, err
	}
	sub, err := GetSubscription(ctx, tx, a)
	if err != nil {
		return "", nil, err
	}
	auditCheck, err := database.VerifyAuditChain(ctx, tx, a)
	if err != nil {
		return "", nil, err
	}

	queryJSON := func(sql string) ([]byte, error) {
		var raw []byte
		err := tx.QueryRow(ctx, sql, a.TenantID).Scan(&raw)
		if err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			return []byte("[]"), nil
		}
		return raw, nil
	}

	customersJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, kind, number, display_name, email, phone, street, postal_code, city, country, vat_id, leitweg_id, archived_at, created_at FROM customers WHERE tenant_id = $1 ORDER BY created_at) t`)
	if err != nil {
		return "", nil, err
	}
	contactsJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, customer_id, first_name, last_name, email, phone, role, approver, status, created_at FROM contacts WHERE tenant_id = $1 ORDER BY created_at) t`)
	if err != nil {
		return "", nil, err
	}
	invoicesJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, customer_id, number, issuer, type, status, title, invoice_date, due_date, tax_regime, currency, net_cents, tax_cents, gross_cents, paid_cents, retention_until FROM invoices WHERE tenant_id = $1 AND kind = 'invoice' AND removed_at IS NULL ORDER BY invoice_date, number) t`)
	if err != nil {
		return "", nil, err
	}
	projectsJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, customer_id, number, title, billing, status, archived_at, created_at FROM projects WHERE tenant_id = $1 ORDER BY created_at) t`)
	if err != nil {
		return "", nil, err
	}
	ticketsJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, customer_id, number, type, subject, status, priority, created_at FROM tickets WHERE tenant_id = $1 ORDER BY created_at) t`)
	if err != nil {
		return "", nil, err
	}
	documentsJSON, err := queryJSON(`SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json) FROM (SELECT id, customer_id, name, folder, visibility, retention, signable, archived_at, created_at FROM documents WHERE tenant_id = $1 ORDER BY created_at) t`)
	if err != nil {
		return "", nil, err
	}

	now := time.Now().UTC()
	tenantJSON, _ := json.MarshalIndent(map[string]any{
		"tenantId":     a.TenantID,
		"slug":         slug,
		"name":         name,
		"master":       master,
		"subscription": sub,
		"auditChain":   auditCheck,
		"exportedAt":   now.Format(time.RFC3339),
	}, "", "  ")

	files := map[string][]byte{
		"tenant.json":    tenantJSON,
		"customers.json": customersJSON,
		"contacts.json":  contactsJSON,
		"invoices.json":  invoicesJSON,
		"projects.json":  projectsJSON,
		"tickets.json":   ticketsJSON,
		"documents.json": documentsJSON,
	}

	type fileHash struct {
		Path   string `json:"path"`
		Bytes  int    `json:"bytes"`
		SHA256 string `json:"sha256"`
	}
	manifestFiles := make([]fileHash, 0, len(files))
	for _, k := range []string{"tenant.json", "customers.json", "contacts.json", "invoices.json", "projects.json", "tickets.json", "documents.json"} {
		sum := sha256.Sum256(files[k])
		manifestFiles = append(manifestFiles, fileHash{Path: k, Bytes: len(files[k]), SHA256: hex.EncodeToString(sum[:])})
	}
	manifestJSON, _ := json.MarshalIndent(map[string]any{
		"schemaVersion": "manduo-tenant-export-v1",
		"exportedAt":    now.Format(time.RFC3339),
		"tenantId":      a.TenantID,
		"tenantSlug":    slug,
		"files":         manifestFiles,
	}, "", "  ")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(fname string, content []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: fname, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}
	if err := add("manifest.json", manifestJSON); err != nil {
		return "", nil, err
	}
	for _, k := range []string{"tenant.json", "customers.json", "contacts.json", "invoices.json", "projects.json", "tickets.json", "documents.json"} {
		if err := add(k, files[k]); err != nil {
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("manduo-mandantenexport-%s-%s.zip", slug, now.Format(time.DateOnly)), buf.Bytes(), nil
}

// ListSupportAccess liefert alle Support-Freigaben und Betreiber-Zugriffsprotokolle des Mandanten.
func ListSupportAccess(ctx context.Context, tx pgx.Tx, a database.Actor) (SupportAccessOverview, error) {
	out := SupportAccessOverview{Grants: []SupportGrant{}, Logs: []SupportAccessLog{}}
	now := time.Now().UTC()

	rows, err := tx.Query(ctx, `
SELECT id, scope, reason, expires_at, revoked_at, created_at
FROM support_access_grants
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT 50`, a.TenantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var g SupportGrant
		if err := rows.Scan(&g.ID, &g.Scope, &g.Reason, &g.ExpiresAt, &g.RevokedAt, &g.CreatedAt); err != nil {
			rows.Close()
			return out, err
		}
		g.Active = g.RevokedAt == nil && g.ExpiresAt.After(now)
		out.Grants = append(out.Grants, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	logRows, err := tx.Query(ctx, `
SELECT id, grant_id, operator_email, action, note, created_at
FROM support_access_logs
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT 100`, a.TenantID)
	if err != nil {
		return out, err
	}
	defer logRows.Close()
	for logRows.Next() {
		var l SupportAccessLog
		if err := logRows.Scan(&l.ID, &l.GrantID, &l.OperatorEmail, &l.Action, &l.Note, &l.CreatedAt); err != nil {
			return out, err
		}
		out.Logs = append(out.Logs, l)
	}
	return out, logRows.Err()
}

// GrantSupportAccess erteilt dem Betreiber einen zeitlich begrenzten Supportzugriff (1 bis 72 Stunden).
func GrantSupportAccess(ctx context.Context, tx pgx.Tx, a database.Actor, in SupportGrantInput) (SupportGrant, error) {
	in.Scope = strings.ToLower(strings.TrimSpace(in.Scope))
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Scope == "" {
		in.Scope = "diagnostic"
	}
	if in.DurationHours == 0 {
		in.DurationHours = 24
	}
	v := customers.ValidationError{}
	if in.Scope != "diagnostic" && in.Scope != "readonly" {
		v["scope"] = "Erlaubt sind diagnostic oder readonly."
	}
	if in.Reason == "" {
		v["reason"] = "Bitte gib den Anlass für den Supportzugriff an."
	} else if utf8.RuneCountInString(in.Reason) > 300 {
		v["reason"] = "Höchstens 300 Zeichen."
	}
	if in.DurationHours < 1 || in.DurationHours > 72 {
		v["durationHours"] = "Zulässige Dauer: 1 bis 72 Stunden."
	}
	if len(v) > 0 {
		return SupportGrant{}, v
	}

	now := time.Now().UTC()
	expires := now.Add(time.Duration(in.DurationHours) * time.Hour)
	var g SupportGrant
	err := tx.QueryRow(ctx, `
INSERT INTO support_access_grants (tenant_id, granted_by_user_id, scope, reason, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, scope, reason, expires_at, revoked_at, created_at`,
		a.TenantID, a.UserID, in.Scope, in.Reason, expires).
		Scan(&g.ID, &g.Scope, &g.Reason, &g.ExpiresAt, &g.RevokedAt, &g.CreatedAt)
	if err != nil {
		return SupportGrant{}, err
	}
	g.Active = true
	if err := database.Audit(ctx, tx, a, "support_access.granted", "support_grant", g.ID); err != nil {
		return SupportGrant{}, err
	}
	return g, nil
}

// RevokeSupportAccess beendet eine aktive Support-Freigabe sofort.
func RevokeSupportAccess(ctx context.Context, tx pgx.Tx, a database.Actor, grantID uuid.UUID) (SupportGrant, error) {
	var g SupportGrant
	err := tx.QueryRow(ctx, `
UPDATE support_access_grants
SET revoked_at = COALESCE(revoked_at, now()),
    revoked_by_user_id = COALESCE(revoked_by_user_id, $3)
WHERE tenant_id = $1 AND id = $2
RETURNING id, scope, reason, expires_at, revoked_at, created_at`,
		a.TenantID, grantID, a.UserID).
		Scan(&g.ID, &g.Scope, &g.Reason, &g.ExpiresAt, &g.RevokedAt, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupportGrant{}, ErrSupportGrantNotFound
	}
	if err != nil {
		return SupportGrant{}, err
	}
	g.Active = false
	if err := database.Audit(ctx, tx, a, "support_access.revoked", "support_grant", g.ID); err != nil {
		return SupportGrant{}, err
	}
	return g, nil
}

// ResolveOperator prüft, ob die verifizierte Identität ein autorisierter Plattform-Betreiber ist.
func ResolveOperator(ctx context.Context, pool *pgxpool.Pool, principal identity.Principal) (uuid.UUID, error) {
	var uid uuid.UUID
	var email, name string
	err := pool.QueryRow(ctx, `SELECT user_id, email, display_name FROM resolve_operator_user($1, $2)`,
		principal.Issuer, principal.Subject).Scan(&uid, &email, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrOperatorForbidden
	}
	return uid, err
}

// OperatorListTenants liefert der Betreiberkonsole aggregierte Mandanten-Metadaten (nie Kunden-PII).
func OperatorListTenants(ctx context.Context, pool *pgxpool.Pool, operatorUserID uuid.UUID) ([]OperatorTenantSummary, error) {
	rows, err := pool.Query(ctx, `SELECT * FROM operator_list_tenants($1)`, operatorUserID)
	if err != nil {
		if strings.Contains(err.Error(), "operator_forbidden") {
			return nil, ErrOperatorForbidden
		}
		return nil, err
	}
	defer rows.Close()
	out := []OperatorTenantSummary{}
	for rows.Next() {
		var t OperatorTenantSummary
		if err := rows.Scan(
			&t.TenantID, &t.Slug, &t.Name, &t.Master, &t.PlanCode, &t.BillingCycle,
			&t.Status, &t.TrialEndsAt, &t.CancelAtPeriodEnd,
			&t.CustomerCount, &t.MemberCount,
			&t.ActiveGrantID, &t.ActiveGrantScope, &t.ActiveGrantExpiresAt,
			&t.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OperatorInspectWithGrant führt einen protokollierten Betreiber-Diagnosezugriff über eine aktive Freigabe aus.
func OperatorInspectWithGrant(ctx context.Context, pool *pgxpool.Pool, operatorUserID, grantID uuid.UUID, note string) (OperatorDiagnostic, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 300 {
		return OperatorDiagnostic{}, customers.ValidationError{"note": "Höchstens 300 Zeichen."}
	}
	var out OperatorDiagnostic
	err := pool.QueryRow(ctx, `SELECT * FROM operator_inspect_with_grant($1, $2, $3)`,
		operatorUserID, grantID, note).Scan(
		&out.TenantID, &out.TenantSlug, &out.TenantName, &out.GrantScope, &out.GrantExpiresAt,
		&out.CustomersTotal, &out.InvoicesTotal, &out.OpenTicketsTotal,
		&out.DocumentsTotal, &out.PendingOutboxJobs, &out.FailedWebhooks, &out.AuditEventsTotal,
	)
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "operator_forbidden"):
			return OperatorDiagnostic{}, ErrOperatorForbidden
		case strings.Contains(msg, "support_access_not_granted"):
			return OperatorDiagnostic{}, ErrSupportAccessDenied
		default:
			return OperatorDiagnostic{}, err
		}
	}
	out.LoggedAt = time.Now().UTC()
	return out, nil
}

// ErrInvoiceNotOpen: Die SaaS-Rechnung ist nicht (mehr) offen.
var ErrInvoiceNotOpen = errors.New("saas invoice is not open")

// OperatorConfirmPayment bestätigt den Zahlungseingang einer SaaS-Rechnung; ein dazu vorgemerktes
// Upgrade wird damit aktiv.
func OperatorConfirmPayment(ctx context.Context, pool *pgxpool.Pool, operatorUserID, tenant, invoice uuid.UUID) error {
	_, err := pool.Exec(ctx, `SELECT operator_confirm_saas_payment($1, $2, $3)`, operatorUserID, tenant, invoice)
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "operator_forbidden"):
		return ErrOperatorForbidden
	case strings.Contains(err.Error(), "invoice_not_open"):
		return ErrInvoiceNotOpen
	}
	return err
}

// Addon ist ein zubuchbares Add-on mit dem Stand des Mandanten.
type Addon struct {
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	MonthlyPriceCents int64      `json:"monthlyPriceCents"`
	TokenLimit        int64      `json:"tokenLimit"`
	Active            bool       `json:"active"`
	PaymentPending    bool       `json:"paymentPending"`
	PeriodEnd         *time.Time `json:"periodEnd,omitempty"`
	CancelAtPeriodEnd bool       `json:"cancelAtPeriodEnd"`
}

var (
	ErrUnknownAddon = errors.New("unknown addon")
	ErrAddonActive  = errors.New("addon already active")
	ErrAddonState   = errors.New("addon not active")
)

// ListAddons zeigt alle Add-ons mit Buchungsstand.
func ListAddons(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Addon, error) {
	rows, err := tx.Query(ctx, `
SELECT d.code, d.name, d.description, d.monthly_price_cents, d.monthly_token_limit,
  tenant_addon_active($1, d.code), t.current_period_end, coalesce(t.cancel_at_period_end, false),
  EXISTS (SELECT 1 FROM saas_invoices i WHERE i.tenant_id = $1 AND i.addon_code = d.code AND i.status = 'open')
FROM saas_addons d
LEFT JOIN tenant_addons t ON t.tenant_id = $1 AND t.addon_code = d.code
ORDER BY d.sort_order, d.code`, a.TenantID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Addon, error) {
		var x Addon
		return x, row.Scan(&x.Code, &x.Name, &x.Description, &x.MonthlyPriceCents, &x.TokenLimit,
			&x.Active, &x.PeriodEnd, &x.CancelAtPeriodEnd, &x.PaymentPending)
	})
	if out == nil {
		out = []Addon{}
	}
	return out, err
}

func getAddon(ctx context.Context, tx pgx.Tx, a database.Actor, code string) (Addon, error) {
	items, err := ListAddons(ctx, tx, a)
	if err != nil {
		return Addon{}, err
	}
	for _, x := range items {
		if x.Code == code {
			return x, nil
		}
	}
	return Addon{}, ErrUnknownAddon
}

// RequestAddon bucht ein Add-on. Wie bei teureren Tarifen entsteht eine offene Rechnung;
// freigeschaltet wird nach Bestätigung des Zahlungseingangs durch den Betreiber. Eine
// vorgemerkte Kündigung wird dagegen einfach zurückgenommen.
func RequestAddon(ctx context.Context, tx pgx.Tx, a database.Actor, code string) (Addon, error) {
	addon, err := getAddon(ctx, tx, a, code)
	if err != nil {
		return addon, err
	}
	switch {
	case addon.Active && addon.CancelAtPeriodEnd:
		if _, err := tx.Exec(ctx, `UPDATE tenant_addons SET cancel_at_period_end = false, updated_at = now() WHERE tenant_id = $1 AND addon_code = $2`,
			a.TenantID, code); err != nil {
			return addon, err
		}
		if err := database.Audit(ctx, tx, a, "subscription.addon_reactivated", "tenant", a.TenantID); err != nil {
			return addon, err
		}
		return getAddon(ctx, tx, a, code)
	case addon.Active:
		return addon, ErrAddonActive
	case addon.PaymentPending:
		return addon, nil
	}
	sub, err := GetSubscription(ctx, tx, a)
	if err != nil {
		return addon, err
	}
	num, err := database.Number(ctx, tx, a, "SAAS")
	if err != nil {
		return addon, err
	}
	now := time.Now().UTC()
	net := addon.MonthlyPriceCents
	tax := (net*19 + 50) / 100
	if _, err := tx.Exec(ctx, `
INSERT INTO saas_invoices (tenant_id, number, plan_code, billing_cycle, period_start, period_end,
  net_cents, tax_cents, gross_cents, status, issued_at, addon_code)
VALUES ($1, $2, $3, 'monthly', $4::date, $5::date, $6, $7, $8, 'open', $9, $10)`,
		a.TenantID, num, sub.PlanCode, now.Format(time.DateOnly), now.AddDate(0, 1, 0).Format(time.DateOnly),
		net, tax, net+tax, now, code); err != nil {
		return addon, err
	}
	if err := database.Audit(ctx, tx, a, "subscription.addon_requested", "tenant", a.TenantID); err != nil {
		return addon, err
	}
	return getAddon(ctx, tx, a, code)
}

// CancelAddon kündigt ein Add-on zum Ende des bezahlten Zeitraums.
func CancelAddon(ctx context.Context, tx pgx.Tx, a database.Actor, code string) (Addon, error) {
	addon, err := getAddon(ctx, tx, a, code)
	if err != nil {
		return addon, err
	}
	if !addon.Active || addon.CancelAtPeriodEnd {
		return addon, ErrAddonState
	}
	if _, err := tx.Exec(ctx, `UPDATE tenant_addons SET cancel_at_period_end = true, updated_at = now() WHERE tenant_id = $1 AND addon_code = $2`,
		a.TenantID, code); err != nil {
		return addon, err
	}
	if err := database.Audit(ctx, tx, a, "subscription.addon_cancelled", "tenant", a.TenantID); err != nil {
		return addon, err
	}
	return getAddon(ctx, tx, a, code)
}
