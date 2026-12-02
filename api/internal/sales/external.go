package sales

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ExternalChoice nennt den Stand des Angebots, den der Kunde gesehen hat.
type ExternalChoice struct {
	Revision string `json:"revision"`
}

type ExternalDecision struct {
	ExternalChoice
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

type ExternalApproval struct {
	ID          uuid.UUID  `json:"id"`
	Current     bool       `json:"current"`
	AmountCents int64      `json:"amountCents"`
	Basis       string     `json:"basis"`
	RequestedBy string     `json:"requestedBy"`
	DecidedBy   *string    `json:"decidedBy"`
	Decision    *string    `json:"decision"`
	Comment     string     `json:"comment"`
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedAt   *time.Time `json:"decidedAt"`
	requester   uuid.UUID
}

// ExternalOffer ist ein Angebot aus sevDesk aus Sicht eines Ansprechpartners.
type ExternalOffer struct {
	billing.Invoice
	Revision   string             `json:"revision"`
	Required   bool               `json:"required"`
	State      string             `json:"state"`
	CanAccept  bool               `json:"canAccept"`
	CanRequest bool               `json:"canRequest"`
	CanDecide  bool               `json:"canDecide"`
	CanDecline bool               `json:"canDecline"`
	Approvals  []ExternalApproval `json:"approvals"`

	rule   Rule
	amount int64
	live   *ExternalApproval
}

func GetExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (ExternalOffer, error) {
	o := ExternalOffer{State: "none"}
	var err error
	if o.Invoice, err = billing.GetQuote(ctx, tx, a, id); err != nil {
		return o, err
	}
	var kind customers.Kind
	err = tx.QueryRow(ctx, `SELECT quote_revision(i.content_hash, i.items), c.kind FROM invoices i JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id WHERE i.tenant_id = $1 AND i.id = $2`, a.TenantID, id).Scan(&o.Revision, &kind)
	if err != nil {
		return o, err
	}
	if o.rule, err = GetRule(ctx, tx, a, o.CustomerID); err != nil {
		return o, err
	}
	rows, err := tx.Query(ctx, `
SELECT f.id, f.revision = $3, f.amount_cents, f.basis, r.first_name || ' ' || r.last_name, d.first_name || ' ' || d.last_name,
       f.decision, f.comment, f.created_at, f.decided_at, f.requested_by
FROM external_approvals f
JOIN contacts r ON r.tenant_id = f.tenant_id AND r.id = f.requested_by
LEFT JOIN contacts d ON d.tenant_id = f.tenant_id AND d.id = f.decided_by
WHERE f.tenant_id = $1 AND f.invoice_id = $2 ORDER BY f.id DESC`, a.TenantID, id, o.Revision)
	o.Approvals, err = many(rows, err, func(row pgx.CollectableRow) (f ExternalApproval, err error) {
		err = row.Scan(&f.ID, &f.Current, &f.AmountCents, &f.Basis, &f.RequestedBy, &f.DecidedBy, &f.Decision, &f.Comment, &f.CreatedAt, &f.DecidedAt, &f.requester)
		return f, err
	})
	if err != nil {
		return o, err
	}
	if o.amount = o.NetCents; o.rule.Basis == "gross" {
		o.amount = o.GrossCents
	}
	if o.rule.Enabled && kind == customers.Organization {
		o.Required = o.amount >= o.rule.ThresholdCents
		if !o.Required && o.rule.WindowDays > 0 {
			var prior int64
			err = tx.QueryRow(ctx, `
SELECT coalesce(sum(CASE WHEN $3 = 'gross' THEN gross_cents ELSE net_cents END), 0)::bigint FROM external_decisions
WHERE tenant_id = $1 AND customer_id = $2 AND accepted AND approval_id IS NULL AND transfer <> 'rejected' AND decided_at > now() - make_interval(days => $4)`,
				a.TenantID, o.CustomerID, o.rule.Basis, o.rule.WindowDays).Scan(&prior)
			if err != nil {
				return o, err
			}
			o.Required = prior+o.amount >= o.rule.ThresholdCents
		}
	}
	for i := range o.Approvals {
		f := &o.Approvals[i]
		if !f.Current {
			continue
		}
		switch {
		case f.Decision == nil:
			o.State, o.live = "pending", f
		case *f.Decision == "approved":
			o.State, o.live = "approved", f
		default:
			o.State = "rejected"
		}
		break
	}
	if !a.IsPortal() || o.Status != "open" {
		return o, nil
	}
	delegated, err := hasActiveDelegation(ctx, tx, a, o.CustomerID, a.ContactID)
	if err != nil {
		return o, err
	}
	order, approver := CanOrder(a.ContactRole), canApprove(a) || delegated
	self := approver && o.rule.AllowSelf
	o.CanDecline = order
	o.CanAccept = order && (!o.Required || o.State == "approved" || self)
	o.CanRequest = order && o.Required && o.live == nil && !self
	o.CanDecide = approver && o.State == "pending" && (o.live.requester != a.ContactID || o.rule.AllowSelf)
	return o, nil
}

// lockExternal hält Kunde und Angebot fest und liest Rolle und Stand neu.
func lockExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, c ExternalChoice, allowed func(database.Actor) bool) (ExternalOffer, error) {
	if _, err := customers.Lock(ctx, tx, a, a.CustomerID); err != nil {
		return ExternalOffer{}, err
	}
	if managed, err := database.Managed(ctx, tx, a); err != nil {
		return ExternalOffer{}, err
	} else if !managed {
		// Ohne Verbindung käme die Entscheidung nie in sevDesk an.
		return ExternalOffer{}, ErrStatus
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM invoices WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return ExternalOffer{}, err
	}
	err := tx.QueryRow(ctx, `SELECT role, approver FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status = 'active'`, a.TenantID, a.CustomerID, a.ContactID).Scan(&a.ContactRole, &a.Approver)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExternalOffer{}, database.ErrNoAccess
	} else if err != nil {
		return ExternalOffer{}, err
	}
	if !allowed(a) {
		delegated, derr := hasActiveDelegation(ctx, tx, a, a.CustomerID, a.ContactID)
		if derr != nil {
			return ExternalOffer{}, derr
		}
		if !delegated || !allowed(database.Actor{Approver: true}) {
			return ExternalOffer{}, database.ErrNoAccess
		}
	}
	o, err := GetExternal(ctx, tx, a, id)
	switch {
	case err != nil:
		return o, err
	case o.Revision != c.Revision:
		return o, ErrRevision
	case o.Status != "open":
		return o, ErrStatus
	}
	return o, nil
}

func insertExternalApproval(ctx context.Context, tx pgx.Tx, a database.Actor, o ExternalOffer) (id uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO external_approvals (tenant_id, customer_id, invoice_id, revision, amount_cents, basis, requested_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		a.TenantID, o.CustomerID, o.ID, o.Revision, o.amount, o.rule.Basis, a.ContactID).Scan(&id)
	return id, err
}

func decideExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, approve bool, comment string) error {
	decision := "rejected"
	if approve {
		decision = "approved"
	}
	tag, err := tx.Exec(ctx, `UPDATE external_approvals SET decision = $3, decided_by = $4, decided_at = now(), comment = $5 WHERE tenant_id = $1 AND id = $2 AND decision IS NULL`,
		a.TenantID, id, decision, a.ContactID, comment)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrStatus
	}
	return database.Audit(ctx, tx, a, "approval."+decision, "approval", id)
}

func RequestExternalApproval(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, c ExternalChoice) (ExternalOffer, error) {
	o, err := lockExternal(ctx, tx, a, id, c, mayOrder)
	if err != nil {
		return o, err
	}
	if !o.Required {
		return o, ErrNotRequired
	}
	if o.live != nil {
		return o, ErrStatus
	}
	approval, err := insertExternalApproval(ctx, tx, a, o)
	if err != nil {
		return o, err
	}
	if err := database.Audit(ctx, tx, a, "approval.requested", "approval", approval); err != nil {
		return o, err
	}
	num := o.Number
	if err := database.NotifyCustomerApprovers(ctx, tx, a, o.CustomerID, "approval.requested",
		"Freigabe angefordert",
		quoteLabel(&num, o.Title)+" wartet auf Ihre Freigabe.",
		"/quotes"); err != nil {
		return o, err
	}
	return GetExternal(ctx, tx, a, id)
}

func DecideExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ExternalDecision) (ExternalOffer, error) {
	in.Comment = strings.TrimSpace(in.Comment)
	if !validText(in.Comment, 1000) {
		return ExternalOffer{}, customers.ValidationError{"comment": "Höchstens 1000 Zeichen."}
	}
	o, err := lockExternal(ctx, tx, a, id, in.ExternalChoice, canApprove)
	if err != nil {
		return o, err
	}
	if o.State != "pending" {
		return o, ErrStatus
	}
	if !o.CanDecide {
		if o.live.requester == a.ContactID {
			return o, ErrSelfApproval
		}
		return o, database.ErrNoAccess
	}
	if err := decideExternal(ctx, tx, a, o.live.ID, in.Approve, in.Comment); err != nil {
		return o, err
	}
	num := o.Number
	kind, title, body := "approval.rejected", "Freigabe abgelehnt", quoteLabel(&num, o.Title)+" wurde nicht freigegeben."
	if in.Approve {
		kind, title, body = "approval.approved", "Freigabe erteilt", quoteLabel(&num, o.Title)+" wurde freigegeben und kann angenommen werden."
	}
	if in.Comment != "" {
		body += " Hinweis: " + in.Comment
	}
	if err := notifyContact(ctx, tx, a, o.CustomerID, o.live.requester, kind, title, body, "/quotes"); err != nil {
		return o, err
	}
	return GetExternal(ctx, tx, a, id)
}

func AcceptExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, c ExternalChoice) (ExternalOffer, error) {
	o, err := lockExternal(ctx, tx, a, id, c, mayOrder)
	if err != nil {
		return o, err
	}
	if !o.CanAccept {
		return o, ErrApprovalRequired
	}
	var approval *uuid.UUID
	if o.Required {
		if o.live == nil {
			created, err := insertExternalApproval(ctx, tx, a, o)
			if err != nil {
				return o, err
			}
			o.live = &ExternalApproval{ID: created}
		}
		if o.State != "approved" {
			if err := decideExternal(ctx, tx, a, o.live.ID, true, ""); err != nil {
				return o, err
			}
		}
		approval = &o.live.ID
	}
	return finishExternal(ctx, tx, a, o, true, approval)
}

func DeclineExternal(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, c ExternalChoice) (ExternalOffer, error) {
	o, err := lockExternal(ctx, tx, a, id, c, mayOrder)
	if err != nil {
		return o, err
	}
	return finishExternal(ctx, tx, a, o, false, nil)
}

// finishExternal hält die Entscheidung fest; der Worker überträgt sie in Sekunden nach sevDesk.
func finishExternal(ctx context.Context, tx pgx.Tx, a database.Actor, o ExternalOffer, accepted bool, approval *uuid.UUID) (ExternalOffer, error) {
	_, err := tx.Exec(ctx, `INSERT INTO external_decisions (tenant_id, customer_id, invoice_id, revision, accepted, net_cents, gross_cents, approval_id, decided_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		a.TenantID, o.CustomerID, o.ID, o.Revision, accepted, o.NetCents, o.GrossCents, approval, a.ContactID)
	if err != nil {
		return o, err
	}
	action := "quote.declined"
	if accepted {
		action = "quote.accepted"
	}
	if err := database.Audit(ctx, tx, a, action, "quote", o.ID); err != nil {
		return o, err
	}
	num := o.Number
	title, body := "Angebot abgelehnt", o.Customer+" hat "+quoteLabel(&num, o.Title)+" abgelehnt."
	if accepted {
		title, body = "Angebot angenommen", o.Customer+" hat "+quoteLabel(&num, o.Title)+" angenommen."
	}
	if err := notifyStaff(ctx, tx, a, action, title, body, "/quotes"); err != nil {
		return o, err
	}
	return GetExternal(ctx, tx, a, o.ID)
}
