package customers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrSelfLink   = errors.New("cannot link customer to own tenant")
	ErrLinkExists = errors.New("customer already has an active or pending tenant link")
	ErrLinkState  = errors.New("invalid tenant link state")
)

// TenantLink beschreibt eine beidseitig bestätigte Verknüpfung zwischen einem Endkunden
// eines Mandanten und einem eigenen Manduo-Mandanten (ohne Datenzugriff, PLAN §3).
type TenantLink struct {
	ID                 uuid.UUID  `json:"id"`
	TenantID           uuid.UUID  `json:"tenantId"`
	ProviderTenantSlug string     `json:"providerTenantSlug"`
	ProviderTenantName string     `json:"providerTenantName"`
	CustomerID         uuid.UUID  `json:"customerId"`
	LinkedTenantID     uuid.UUID  `json:"linkedTenantId"`
	LinkedTenantSlug   string     `json:"linkedTenantSlug"`
	LinkedTenantName   string     `json:"linkedTenantName"`
	Status             string     `json:"status"`
	RequestedAt        time.Time  `json:"requestedAt"`
	ConfirmedAt        *time.Time `json:"confirmedAt"`
	ClosedAt           *time.Time `json:"closedAt"`
}

type TenantLinkInput struct {
	TargetSlug string `json:"targetSlug"`
}

const selectTenantLink = `
SELECT l.id, l.tenant_id, p.slug, p.name, l.customer_id, l.linked_tenant_id, t.slug, t.name,
       l.status, l.requested_at, l.confirmed_at, l.closed_at
FROM customer_tenant_links l
JOIN LATERAL lookup_tenant_public_by_id(l.tenant_id) p ON true
JOIN LATERAL lookup_tenant_public_by_id(l.linked_tenant_id) t ON true `

func scanTenantLink(row pgx.CollectableRow) (l TenantLink, err error) {
	err = row.Scan(&l.ID, &l.TenantID, &l.ProviderTenantSlug, &l.ProviderTenantName,
		&l.CustomerID, &l.LinkedTenantID, &l.LinkedTenantSlug, &l.LinkedTenantName,
		&l.Status, &l.RequestedAt, &l.ConfirmedAt, &l.ClosedAt)
	return l, err
}

// GetTenantLink liefert die aktive oder ausstehende Mandantenverknüpfung eines Endkunden (oder nil).
func GetTenantLink(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (*TenantLink, error) {
	if _, err := Get(ctx, tx, a, customerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, selectTenantLink+`
WHERE l.tenant_id = $1 AND l.customer_id = $2 AND l.status IN ('pending', 'confirmed')
ORDER BY l.requested_at DESC LIMIT 1`, a.TenantID, customerID)
	if err != nil {
		return nil, err
	}
	link, err := pgx.CollectExactlyOneRow(rows, scanTenantLink)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &link, nil
}

// RequestTenantLink stößt eine Verknüpfungsanfrage für eine Endkunden-Organisation an.
func RequestTenantLink(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in TenantLinkInput) (TenantLink, error) {
	slug := strings.ToLower(strings.TrimSpace(in.TargetSlug))
	if slug == "" {
		return TenantLink{}, ValidationError{"targetSlug": "Bitte den Slug des Ziel-Mandanten angeben."}
	}
	kind, err := Lock(ctx, tx, a, customerID)
	if err != nil {
		return TenantLink{}, err
	}
	if kind != Organization {
		return TenantLink{}, ValidationError{"customerId": "Nur Organisationen können mit einem eigenen Mandanten verknüpft werden."}
	}
	var targetID uuid.UUID
	var targetSlug, targetName string
	err = tx.QueryRow(ctx, `SELECT id, slug, name FROM lookup_tenant_public($1)`, slug).Scan(&targetID, &targetSlug, &targetName)
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantLink{}, ValidationError{"targetSlug": "Unbekannter Mandant."}
	}
	if err != nil {
		return TenantLink{}, err
	}
	if targetID == a.TenantID {
		return TenantLink{}, ErrSelfLink
	}
	existing, err := GetTenantLink(ctx, tx, a, customerID)
	if err != nil {
		return TenantLink{}, err
	}
	if existing != nil {
		return TenantLink{}, ErrLinkExists
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO customer_tenant_links (tenant_id, customer_id, linked_tenant_id, status)
VALUES ($1, $2, $3, 'pending')
RETURNING id`, a.TenantID, customerID, targetID).Scan(&id); err != nil {
		return TenantLink{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer.tenant_link_requested", "customer", customerID); err != nil {
		return TenantLink{}, err
	}
	rows, err := tx.Query(ctx, selectTenantLink+`WHERE l.tenant_id = $1 AND l.id = $2`, a.TenantID, id)
	if err != nil {
		return TenantLink{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanTenantLink)
}

// RevokeTenantLink hebt eine ausstehende oder bestätigte Verknüpfung seitens des Anbieters auf.
func RevokeTenantLink(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (TenantLink, error) {
	if _, err := Lock(ctx, tx, a, customerID); err != nil {
		return TenantLink{}, err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
UPDATE customer_tenant_links
SET status = 'revoked', closed_at = now()
WHERE tenant_id = $1 AND customer_id = $2 AND status IN ('pending', 'confirmed')
RETURNING id`, a.TenantID, customerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantLink{}, ErrNotFound
	}
	if err != nil {
		return TenantLink{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer.tenant_link_revoked", "customer", customerID); err != nil {
		return TenantLink{}, err
	}
	rows, err := tx.Query(ctx, selectTenantLink+`WHERE l.tenant_id = $1 AND l.id = $2`, a.TenantID, id)
	if err != nil {
		return TenantLink{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanTenantLink)
}

// ListIncomingTenantLinks zeigt Verknüpfungsanfragen und aktive Verknüpfungen für den eigenen Mandanten.
func ListIncomingTenantLinks(ctx context.Context, tx pgx.Tx, a database.Actor) ([]TenantLink, error) {
	rows, err := tx.Query(ctx, selectTenantLink+`
WHERE l.linked_tenant_id = $1 AND l.status IN ('pending', 'confirmed')
ORDER BY l.requested_at DESC, l.id DESC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanTenantLink)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []TenantLink{}
	}
	return items, nil
}

// DecideIncomingTenantLink bestätigt, lehnt ab oder widerruft eine eingehende Verknüpfung seitens des Ziel-Mandanten.
func DecideIncomingTenantLink(ctx context.Context, tx pgx.Tx, a database.Actor, linkID uuid.UUID, confirm bool) (TenantLink, error) {
	var currentStatus string
	err := tx.QueryRow(ctx, `
SELECT status FROM customer_tenant_links
WHERE linked_tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, linkID).Scan(&currentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantLink{}, ErrNotFound
	}
	if err != nil {
		return TenantLink{}, err
	}
	var nextStatus, action string
	if confirm {
		if currentStatus != "pending" {
			return TenantLink{}, ErrLinkState
		}
		nextStatus, action = "confirmed", "tenant_link.confirmed"
		_, err = tx.Exec(ctx, `
UPDATE customer_tenant_links
SET status = 'confirmed', confirmed_at = now()
WHERE linked_tenant_id = $1 AND id = $2`, a.TenantID, linkID)
	} else {
		switch currentStatus {
		case "pending":
			nextStatus, action = "rejected", "tenant_link.rejected"
		case "confirmed":
			nextStatus, action = "revoked", "tenant_link.revoked"
		default:
			return TenantLink{}, ErrLinkState
		}
		_, err = tx.Exec(ctx, `
UPDATE customer_tenant_links
SET status = $3, closed_at = now()
WHERE linked_tenant_id = $1 AND id = $2`, a.TenantID, linkID, nextStatus)
	}
	if err != nil {
		return TenantLink{}, err
	}
	if err := database.Audit(ctx, tx, a, action, "tenant_link", linkID); err != nil {
		return TenantLink{}, err
	}
	rows, err := tx.Query(ctx, selectTenantLink+`WHERE l.linked_tenant_id = $1 AND l.id = $2`, a.TenantID, linkID)
	if err != nil {
		return TenantLink{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanTenantLink)
}
