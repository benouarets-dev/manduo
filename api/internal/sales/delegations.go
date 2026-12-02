package sales

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

type DelegationInput struct {
	ApproverID uuid.UUID `json:"approverId"`
	DelegateID uuid.UUID `json:"delegateId"`
	StartsOn   string    `json:"startsOn"`
	EndsOn     string    `json:"endsOn"`
	Note       string    `json:"note"`
}

type Delegation struct {
	ID         uuid.UUID  `json:"id"`
	ApproverID uuid.UUID  `json:"approverId"`
	Approver   string     `json:"approver"`
	DelegateID uuid.UUID  `json:"delegateId"`
	Delegate   string     `json:"delegate"`
	StartsOn   string     `json:"startsOn"`
	EndsOn     string     `json:"endsOn"`
	Note       string     `json:"note"`
	Active     bool       `json:"active"`
	CreatedAt  time.Time  `json:"createdAt"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

const selectDelegation = `
SELECT d.id, d.approver_id, a.first_name || ' ' || a.last_name,
       d.delegate_id, g.first_name || ' ' || g.last_name,
       to_char(d.starts_on, 'YYYY-MM-DD'), to_char(d.ends_on, 'YYYY-MM-DD'),
       d.note,
       (d.revoked_at IS NULL AND a.status = 'active' AND g.status = 'active'
         AND (now() AT TIME ZONE 'Europe/Berlin')::date BETWEEN d.starts_on AND d.ends_on),
       d.created_at, d.revoked_at
FROM approval_delegations d
JOIN contacts a ON a.tenant_id = d.tenant_id AND a.customer_id = d.customer_id AND a.id = d.approver_id
JOIN contacts g ON g.tenant_id = d.tenant_id AND g.customer_id = d.customer_id AND g.id = d.delegate_id
WHERE d.tenant_id = $1 AND d.customer_id = $2`

func scanDelegation(row pgx.CollectableRow) (d Delegation, err error) {
	err = row.Scan(&d.ID, &d.ApproverID, &d.Approver, &d.DelegateID, &d.Delegate,
		&d.StartsOn, &d.EndsOn, &d.Note, &d.Active, &d.CreatedAt, &d.RevokedAt)
	return d, err
}

func ListDelegations(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) ([]Delegation, error) {
	rows, err := tx.Query(ctx, selectDelegation+` ORDER BY d.revoked_at NULLS FIRST, d.starts_on DESC, d.id DESC`,
		a.TenantID, customerID)
	return many(rows, err, scanDelegation)
}

// CreateDelegation legt eine zeitlich begrenzte Freigabe-Vertretung für einen Kunden an.
// Zulässig für Kunden-Admins (beliebiger Freigeber) oder Freigabeberechtigte für sich selbst.
func CreateDelegation(ctx context.Context, tx pgx.Tx, a database.Actor, in DelegationInput) (Delegation, error) {
	v := customers.ValidationError{}
	if in.ApproverID == uuid.Nil {
		in.ApproverID = a.ContactID
	}
	if in.DelegateID == uuid.Nil {
		v["delegateId"] = "Bitte eine Vertretung auswählen."
	} else if in.DelegateID == in.ApproverID {
		v["delegateId"] = "Vertretung und Freigeber müssen unterschiedlich sein."
	}
	start, err1 := time.Parse(time.DateOnly, strings.TrimSpace(in.StartsOn))
	if err1 != nil || start.Year() < 2000 || start.Year() > 2200 {
		v["startsOn"] = "Bitte ein gültiges Startdatum (JJJJ-MM-TT) angeben."
	}
	end, err2 := time.Parse(time.DateOnly, strings.TrimSpace(in.EndsOn))
	if err2 != nil || end.Year() < 2000 || end.Year() > 2200 {
		v["endsOn"] = "Bitte ein gültiges Enddatum (JJJJ-MM-TT) angeben."
	}
	if err1 == nil && err2 == nil && end.Before(start) {
		v["endsOn"] = "Das Enddatum muss am oder nach dem Startdatum liegen."
	}
	in.Note = strings.TrimSpace(in.Note)
	if !validText(in.Note, 500) {
		v["note"] = "Höchstens 500 Zeichen."
	}
	if err := fieldErrors(v); err != nil {
		return Delegation{}, err
	}

	if a.ContactRole != identity.ContactAdmin {
		if !a.Approver || in.ApproverID != a.ContactID {
			return Delegation{}, database.ErrNoAccess
		}
	}
	var customerKind customers.Kind
	if err := tx.QueryRow(ctx, `SELECT kind FROM customers WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, a.CustomerID).Scan(&customerKind); err != nil {
		return Delegation{}, err
	}
	if customerKind != customers.Organization {
		return Delegation{}, ErrStatus
	}

	// Beide Kontakte müssen aktiv beim Kunden sein; der Vertretene muss freigabeberechtigt sein.
	var approverRole identity.ContactRole
	var approverFlag bool
	err := tx.QueryRow(ctx, `
SELECT role, approver FROM contacts
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status = 'active'`,
		a.TenantID, a.CustomerID, in.ApproverID).Scan(&approverRole, &approverFlag)
	if errors.Is(err, pgx.ErrNoRows) {
		return Delegation{}, customers.ValidationError{"approverId": "Aktiver Kontakt nicht gefunden."}
	}
	if err != nil {
		return Delegation{}, err
	}
	if approverRole != identity.ContactAdmin && !approverFlag {
		return Delegation{}, customers.ValidationError{"approverId": "Der Kontakt ist nicht freigabeberechtigt."}
	}

	var delegateExists bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status = 'active')`,
		a.TenantID, a.CustomerID, in.DelegateID).Scan(&delegateExists); err != nil {
		return Delegation{}, err
	}
	if !delegateExists {
		return Delegation{}, customers.ValidationError{"delegateId": "Aktive Vertretung nicht gefunden."}
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO approval_delegations (tenant_id, customer_id, approver_id, delegate_id, starts_on, ends_on, note)
VALUES ($1, $2, $3, $4, $5::date, $6::date, $7) RETURNING id`,
		a.TenantID, a.CustomerID, in.ApproverID, in.DelegateID, in.StartsOn, in.EndsOn, in.Note).Scan(&id); err != nil {
		return Delegation{}, err
	}
	if err := database.Audit(ctx, tx, a, "approval_delegation.created", "customer", a.CustomerID); err != nil {
		return Delegation{}, err
	}
	rows, err := tx.Query(ctx, selectDelegation+` AND d.id = $3`, a.TenantID, a.CustomerID, id)
	return one(rows, err, scanDelegation)
}

func RevokeDelegation(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Delegation, error) {
	var approverID uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT approver_id FROM approval_delegations
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`, a.TenantID, a.CustomerID, id).Scan(&approverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Delegation{}, customers.ErrNotFound
	}
	if err != nil {
		return Delegation{}, err
	}
	if a.ContactRole != identity.ContactAdmin && approverID != a.ContactID {
		return Delegation{}, database.ErrNoAccess
	}
	if _, err := tx.Exec(ctx, `
UPDATE approval_delegations SET revoked_at = coalesce(revoked_at, now())
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`, a.TenantID, a.CustomerID, id); err != nil {
		return Delegation{}, err
	}
	if err := database.Audit(ctx, tx, a, "approval_delegation.revoked", "customer", a.CustomerID); err != nil {
		return Delegation{}, err
	}
	rows, err := tx.Query(ctx, selectDelegation+` AND d.id = $3`, a.TenantID, a.CustomerID, id)
	return one(rows, err, scanDelegation)
}

// hasActiveDelegation prüft, ob der Kontakt aktuell eine aktive Freigabe-Vertretung im Zeitraum wahrnimmt.
func hasActiveDelegation(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, contactID uuid.UUID) (bool, error) {
	if contactID == uuid.Nil {
		return false, nil
	}
	var active bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM approval_delegations d
  JOIN contacts ap ON ap.tenant_id = d.tenant_id AND ap.customer_id = d.customer_id AND ap.id = d.approver_id
  WHERE d.tenant_id = $1
    AND d.customer_id = $2
    AND d.delegate_id = $3
    AND d.revoked_at IS NULL
    AND ap.status = 'active'
    AND (ap.role = 'admin' OR ap.approver)
    AND (now() AT TIME ZONE 'Europe/Berlin')::date BETWEEN d.starts_on AND d.ends_on
)`, a.TenantID, customerID, contactID).Scan(&active)
	return active, err
}
