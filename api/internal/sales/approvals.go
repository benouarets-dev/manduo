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
)

// Rule legt fest, ab welchem Betrag ein Kunde eine ein- oder zweistufige Freigabe
// oder eine Budgetprüfung verlangt.
type Rule struct {
	Enabled        bool  `json:"enabled"`
	ThresholdCents int64 `json:"thresholdCents"`
	// SecondThresholdCents verlangt ab diesem Betrag eine zweistufige Freigabe (zwei getrennte Personen).
	SecondThresholdCents *int64 `json:"secondThresholdCents,omitempty"`
	Basis                string `json:"basis"`
	// WindowDays zählt ohne Freigabe erteilte Aufträge dieses Zeitraums mit, gegen Stückelung.
	WindowDays int `json:"windowDays"`
	// AllowSelf erlaubt Freigabeberechtigten, eigene Vorgänge selbst freizugeben.
	AllowSelf bool `json:"allowSelf"`
	// BudgetCents begrenzt das Auftragsvolumen im gewählten Zeitraum (monthly/quarterly/yearly).
	BudgetCents     *int64 `json:"budgetCents,omitempty"`
	BudgetPeriod    string `json:"budgetPeriod"`
	BudgetUsedCents int64  `json:"budgetUsedCents"`
	Version         int    `json:"version"`
}

type Choice struct {
	Revision  int   `json:"revision"`
	Selection []int `json:"selection"`
}

type RecordedAcceptance struct {
	Choice
	AcceptedOn string `json:"acceptedOn,omitempty"`
}

type Decision struct {
	Choice
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

type Approval struct {
	ID             uuid.UUID  `json:"id"`
	Revision       int        `json:"revision"`
	Selection      []int32    `json:"selection"`
	AmountCents    int64      `json:"amountCents"`
	Basis          string     `json:"basis"`
	RequiredSteps  int        `json:"requiredSteps"`
	CompletedSteps int        `json:"completedSteps"`
	RequestedBy    string     `json:"requestedBy"`
	Step1DecidedBy *string    `json:"step1DecidedBy,omitempty"`
	Step1DecidedAt *time.Time `json:"step1DecidedAt,omitempty"`
	Step1Comment   string     `json:"step1Comment,omitempty"`
	DecidedBy      *string    `json:"decidedBy"`
	Decision       *string    `json:"decision"`
	Comment        string     `json:"comment"`
	CreatedAt      time.Time  `json:"createdAt"`
	DecidedAt      *time.Time `json:"decidedAt"`
	requester      uuid.UUID
	step1Decider   uuid.NullUUID
}

// Offer ist ein Angebot aus Sicht eines Ansprechpartners mit einer Auswahl optionaler Positionen.
type Offer struct {
	Quote
	Selection []int `json:"selection"`
	// Required: diese Auswahl braucht eine Freigabe. State ist none, pending, approved oder rejected.
	Required        bool       `json:"required"`
	RequiredSteps   int        `json:"requiredSteps"`
	CompletedSteps  int        `json:"completedSteps"`
	BudgetExceeded  bool       `json:"budgetExceeded"`
	BudgetCents     *int64     `json:"budgetCents,omitempty"`
	BudgetUsedCents int64      `json:"budgetUsedCents"`
	State           string     `json:"state"`
	CanAccept       bool       `json:"canAccept"`
	CanRequest      bool       `json:"canRequest"`
	CanDecide       bool       `json:"canDecide"`
	CanDecline      bool       `json:"canDecline"`
	Approvals       []Approval `json:"approvals"`

	rule   Rule
	amount int64
	live   *Approval
	self   bool
	own    bool
}

func budgetPeriodUnit(period string) string {
	switch period {
	case "quarterly":
		return "quarter"
	case "yearly":
		return "year"
	default:
		return "month"
	}
}

func budgetUsedInPeriod(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, basis, period string) (int64, error) {
	var used int64
	err := tx.QueryRow(ctx, `
SELECT coalesce(sum(CASE WHEN $3 = 'gross' THEN gross_cents ELSE net_cents END), 0)::bigint
FROM orders
WHERE tenant_id = $1
  AND customer_id = $2
  AND withdrawn_at IS NULL
  AND (accepted_at AT TIME ZONE 'Europe/Berlin') >= date_trunc($4, now() AT TIME ZONE 'Europe/Berlin')`,
		a.TenantID, customer, basis, budgetPeriodUnit(period)).Scan(&used)
	return used, err
}

func GetRule(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (Rule, error) {
	var r Rule
	err := tx.QueryRow(ctx, `
SELECT enabled, threshold_cents, second_threshold_cents, basis, window_days, allow_self,
       budget_cents, budget_period, version
FROM approval_rules
WHERE tenant_id = $1 AND customer_id = $2`, a.TenantID, customer).
		Scan(&r.Enabled, &r.ThresholdCents, &r.SecondThresholdCents, &r.Basis, &r.WindowDays, &r.AllowSelf,
			&r.BudgetCents, &r.BudgetPeriod, &r.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{Basis: "net", WindowDays: 30, BudgetPeriod: "monthly"}, nil
	}
	if err != nil {
		return r, err
	}
	if r.BudgetCents != nil {
		r.BudgetUsedCents, err = budgetUsedInPeriod(ctx, tx, a, customer, r.Basis, r.BudgetPeriod)
	}
	return r, err
}

// SetRule wird vom Admin des Kunden aufgerufen.
func SetRule(ctx context.Context, tx pgx.Tx, a database.Actor, version int, in Rule) (Rule, error) {
	v := customers.ValidationError{}
	if in.ThresholdCents < 0 || in.ThresholdCents > 1_000_000_000_000 {
		v["thresholdCents"] = "Der Betrag muss zwischen 0 € und 10 Mrd. € liegen."
	}
	if in.SecondThresholdCents != nil {
		if *in.SecondThresholdCents < in.ThresholdCents || *in.SecondThresholdCents > 1_000_000_000_000 {
			v["secondThresholdCents"] = "Die zweite Stufe muss mindestens so hoch wie die erste Grenze sein."
		}
	}
	if in.Basis != "net" && in.Basis != "gross" {
		v["basis"] = "Erlaubt sind net und gross."
	}
	if in.WindowDays < 0 || in.WindowDays > 365 {
		v["windowDays"] = "Erlaubt sind 0 bis 365 Tage."
	}
	if in.BudgetPeriod == "" {
		in.BudgetPeriod = "monthly"
	}
	switch in.BudgetPeriod {
	case "monthly", "quarterly", "yearly":
	default:
		v["budgetPeriod"] = "Erlaubt sind monthly, quarterly und yearly."
	}
	if in.BudgetCents != nil && (*in.BudgetCents < 0 || *in.BudgetCents > 1_000_000_000_000) {
		v["budgetCents"] = "Das Budget muss zwischen 0 € und 10 Mrd. € liegen."
	}
	if err := fieldErrors(v); err != nil {
		return in, err
	}
	kind, err := customers.LockAsAdmin(ctx, tx, a, a.CustomerID)
	if err != nil {
		return in, err
	}
	if kind != customers.Organization {
		return in, ErrStatus
	}
	current, err := GetRule(ctx, tx, a, a.CustomerID)
	if err != nil {
		return in, err
	}
	if current.Version != version {
		return in, customers.ErrStale
	}
	_, err = tx.Exec(ctx, `
INSERT INTO approval_rules (
  tenant_id, customer_id, threshold_cents, second_threshold_cents, basis, window_days, allow_self,
  budget_cents, budget_period, enabled
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (tenant_id, customer_id) DO UPDATE SET
  threshold_cents = $3,
  second_threshold_cents = $4,
  basis = $5,
  window_days = $6,
  allow_self = $7,
  budget_cents = $8,
  budget_period = $9,
  enabled = $10,
  version = approval_rules.version + 1`,
		a.TenantID, a.CustomerID, in.ThresholdCents, in.SecondThresholdCents, in.Basis, in.WindowDays, in.AllowSelf,
		in.BudgetCents, in.BudgetPeriod, in.Enabled)
	if err != nil {
		return in, err
	}
	if err := database.Audit(ctx, tx, a, "approval_rule.updated", "customer", a.CustomerID); err != nil {
		return in, err
	}
	return GetRule(ctx, tx, a, a.CustomerID)
}

func listApprovals(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID) ([]Approval, error) {
	rows, err := tx.Query(ctx, `
SELECT f.id, f.revision, f.selection, f.amount_cents, f.basis, f.required_steps, f.completed_steps,
       r.first_name || ' ' || r.last_name,
       s1.first_name || ' ' || s1.last_name, f.step1_decided_at, f.step1_comment,
       d.first_name || ' ' || d.last_name,
       f.decision, f.comment, f.created_at, f.decided_at, f.requested_by, f.step1_decided_by
FROM approvals f
JOIN contacts r ON r.tenant_id = f.tenant_id AND r.id = f.requested_by
LEFT JOIN contacts s1 ON s1.tenant_id = f.tenant_id AND s1.id = f.step1_decided_by
LEFT JOIN contacts d ON d.tenant_id = f.tenant_id AND d.id = f.decided_by
WHERE f.tenant_id = $1 AND f.quote_id = $2 ORDER BY f.id DESC`, a.TenantID, quote)
	return many(rows, err, func(row pgx.CollectableRow) (f Approval, err error) {
		err = row.Scan(&f.ID, &f.Revision, &f.Selection, &f.AmountCents, &f.Basis, &f.RequiredSteps, &f.CompletedSteps,
			&f.RequestedBy, &f.Step1DecidedBy, &f.Step1DecidedAt, &f.Step1Comment,
			&f.DecidedBy, &f.Decision, &f.Comment, &f.CreatedAt, &f.DecidedAt, &f.requester, &f.step1Decider)
		return f, err
	})
}

func sameSelection(a []int32, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if int(a[i]) != b[i] {
			return false
		}
	}
	return true
}

// GetOffer bewertet eine Auswahl, ohne etwas zu ändern. Ohne Auswahl (nil) gilt die der
// neuesten offenen oder erteilten Freigabe, nach der Annahme die des Auftrags.
func GetOffer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, selection []int) (Offer, error) {
	q, err := GetQuote(ctx, tx, a, id)
	if err != nil {
		return Offer{}, err
	}
	if selection == nil {
		var stored []int32
		err := tx.QueryRow(ctx, `
SELECT selection FROM (
  SELECT selection, 0 AS rank, id FROM orders WHERE tenant_id = $1 AND quote_id = $2 AND revision = $3
  UNION ALL
  SELECT selection, 1, id FROM approvals WHERE tenant_id = $1 AND quote_id = $2 AND revision = $3 AND decision IS DISTINCT FROM 'rejected'
) s ORDER BY rank, id DESC LIMIT 1`, a.TenantID, id, q.Revision).Scan(&stored)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Offer{}, err
		}
		for _, index := range stored {
			selection = append(selection, int(index))
		}
	}
	return evaluate(ctx, tx, a, q, selection)
}

func evaluate(ctx context.Context, tx pgx.Tx, a database.Actor, q Quote, selection []int) (Offer, error) {
	o := Offer{Quote: q, State: "none", RequiredSteps: 1}
	var err error
	if o.Selection, err = normalize(q.Items, selection); err != nil {
		return o, err
	}
	o.Totals = Sum(q.Items, o.Selection, q.DiscountCents)
	if o.rule, err = GetRule(ctx, tx, a, q.CustomerID); err != nil {
		return o, err
	}
	if o.Approvals, err = listApprovals(ctx, tx, a, q.ID); err != nil {
		return o, err
	}
	o.amount = o.Totals.NetCents
	if o.rule.Basis == "gross" {
		o.amount = o.Totals.GrossCents
	}
	o.BudgetCents = o.rule.BudgetCents
	o.BudgetUsedCents = o.rule.BudgetUsedCents

	if o.rule.Enabled && q.CustomerKind == customers.Organization {
		o.Required = o.amount >= o.rule.ThresholdCents
		if o.rule.BudgetCents != nil && o.rule.BudgetUsedCents+o.amount > *o.rule.BudgetCents {
			o.BudgetExceeded = true
			o.Required = true
		}
		if !o.Required && o.rule.WindowDays > 0 {
			var prior int64
			err = tx.QueryRow(ctx, `
SELECT coalesce(sum(CASE WHEN $3 = 'gross' THEN gross_cents ELSE net_cents END), 0)::bigint FROM orders
WHERE tenant_id = $1 AND customer_id = $2 AND approval_id IS NULL AND withdrawn_at IS NULL AND accepted_at > now() - make_interval(days => $4)`,
				a.TenantID, q.CustomerID, o.rule.Basis, o.rule.WindowDays).Scan(&prior)
			if err != nil {
				return o, err
			}
			o.Required = prior+o.amount >= o.rule.ThresholdCents
		}
		if o.Required && o.rule.SecondThresholdCents != nil && o.amount >= *o.rule.SecondThresholdCents {
			o.RequiredSteps = 2
		}
	}
	// Absteigend sortiert: der neueste Eintrag zu Revision und Auswahl zählt.
	for i := range o.Approvals {
		f := &o.Approvals[i]
		if f.Revision != q.Revision || !sameSelection(f.Selection, o.Selection) {
			continue
		}
		switch {
		case f.Decision == nil:
			o.State, o.live = "pending", f
			o.RequiredSteps = f.RequiredSteps
			o.CompletedSteps = f.CompletedSteps
		case *f.Decision == "approved":
			o.State, o.live = "approved", f
			o.RequiredSteps = f.RequiredSteps
			o.CompletedSteps = f.CompletedSteps
		default:
			o.State = "rejected"
		}
		break
	}
	if !a.IsPortal() || q.Status != "sent" || q.Expired {
		return o, nil
	}
	delegated, err := hasActiveDelegation(ctx, tx, a, q.CustomerID, a.ContactID)
	if err != nil {
		return o, err
	}
	order, approver := CanOrder(a.ContactRole), canApprove(a) || delegated
	o.self = approver && o.rule.AllowSelf && o.RequiredSteps == 1
	o.CanDecline = order
	o.CanAccept = order && (!o.Required || o.State == "approved" || o.self)
	o.CanRequest = order && o.Required && o.live == nil && !o.self
	if approver && o.State == "pending" {
		// Eigene Vorgänge: selbst angefragt, selbst zur Freigabe gegeben oder bereits Stufe 1 freigegeben.
		alreadyStep1 := o.live.step1Decider.Valid && o.live.step1Decider.UUID == a.ContactID
		err = tx.QueryRow(ctx, `SELECT $3 OR $5 OR EXISTS (SELECT 1 FROM requests WHERE tenant_id = $1 AND id = $2 AND contact_id = $4)`,
			a.TenantID, q.RequestID, o.live.requester == a.ContactID, a.ContactID, alreadyStep1).Scan(&o.own)
		o.CanDecide = !o.own || (o.rule.AllowSelf && !alreadyStep1)
	}
	return o, err
}

// lockOffer bewertet die Auswahl unter Sperre und liest die Rolle des Ansprechpartners neu.
func lockOffer(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, c Choice, allowed func(database.Actor) bool) (Offer, error) {
	q, err := lockQuote(ctx, tx, a, id)
	if err != nil {
		return Offer{}, err
	}
	err = tx.QueryRow(ctx, `SELECT role, approver FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND status = 'active'`, a.TenantID, a.CustomerID, a.ContactID).Scan(&a.ContactRole, &a.Approver)
	if errors.Is(err, pgx.ErrNoRows) {
		return Offer{}, database.ErrNoAccess
	} else if err != nil {
		return Offer{}, err
	}
	if !allowed(a) {
		delegated, derr := hasActiveDelegation(ctx, tx, a, a.CustomerID, a.ContactID)
		if derr != nil {
			return Offer{}, derr
		}
		if !delegated || !allowed(database.Actor{Approver: true}) {
			return Offer{}, database.ErrNoAccess
		}
	}
	switch {
	case q.Revision != c.Revision:
		return Offer{}, ErrRevision
	case q.Status != "sent":
		return Offer{}, ErrStatus
	case q.Expired:
		return Offer{}, ErrExpired
	}
	return evaluate(ctx, tx, a, q, c.Selection)
}

func insertApproval(ctx context.Context, tx pgx.Tx, a database.Actor, o Offer) (id uuid.UUID, err error) {
	steps := o.RequiredSteps
	if steps < 1 {
		steps = 1
	}
	err = tx.QueryRow(ctx, `
INSERT INTO approvals (tenant_id, customer_id, quote_id, revision, selection, amount_cents, basis, required_steps, requested_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		a.TenantID, o.CustomerID, o.ID, o.Revision, o.Selection, o.amount, o.rule.Basis, steps, a.ContactID).Scan(&id)
	return id, err
}

func decide(ctx context.Context, tx pgx.Tx, a database.Actor, f Approval, approve bool, comment string) (finalized bool, err error) {
	if approve && f.RequiredSteps == 2 && f.CompletedSteps == 0 {
		tag, err := tx.Exec(ctx, `
UPDATE approvals
SET completed_steps = 1, step1_decided_by = $3, step1_decided_at = now(), step1_comment = $4
WHERE tenant_id = $1 AND id = $2 AND decision IS NULL AND completed_steps = 0`,
			a.TenantID, f.ID, a.ContactID, comment)
		if err != nil {
			return false, err
		}
		if tag.RowsAffected() != 1 {
			return false, ErrStatus
		}
		return false, database.Audit(ctx, tx, a, "approval.step1_approved", "approval", f.ID)
	}
	decision := "rejected"
	completed := f.CompletedSteps
	if approve {
		decision = "approved"
		completed = f.RequiredSteps
	}
	tag, err := tx.Exec(ctx, `
UPDATE approvals
SET decision = $3, decided_by = $4, decided_at = now(), comment = $5, completed_steps = $6
WHERE tenant_id = $1 AND id = $2 AND decision IS NULL`,
		a.TenantID, f.ID, decision, a.ContactID, comment, completed)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, ErrStatus
	}
	return true, database.Audit(ctx, tx, a, "approval."+decision, "approval", f.ID)
}

func RequestApproval(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, c Choice) (Offer, error) {
	o, err := lockOffer(ctx, tx, a, quote, c, mayOrder)
	if err != nil {
		return o, err
	}
	if !o.Required {
		return o, ErrNotRequired
	}
	if o.live != nil {
		return o, ErrStatus
	}
	id, err := insertApproval(ctx, tx, a, o)
	if err != nil {
		return o, err
	}
	if err := database.Audit(ctx, tx, a, "approval.requested", "approval", id); err != nil {
		return o, err
	}
	if err := database.NotifyCustomerApprovers(ctx, tx, a, o.CustomerID, "approval.requested",
		"Freigabe angefordert",
		quoteLabel(o.Number, o.Title)+" wartet auf Ihre Freigabe.",
		"/quotes"); err != nil {
		return o, err
	}
	return GetOffer(ctx, tx, a, quote, o.Selection)
}

// Decide gibt eine angeforderte Freigabe (ein- oder zweistufig) oder lehnt sie ab.
func Decide(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, in Decision) (Offer, error) {
	in.Comment = strings.TrimSpace(in.Comment)
	if !validText(in.Comment, 1000) {
		return Offer{}, customers.ValidationError{"comment": "Höchstens 1000 Zeichen."}
	}
	o, err := lockOffer(ctx, tx, a, quote, in.Choice, canApprove)
	if err != nil {
		return o, err
	}
	if o.State != "pending" {
		return o, ErrStatus
	}
	if !o.CanDecide {
		if o.own {
			return o, ErrSelfApproval
		}
		return o, database.ErrNoAccess
	}
	finalized, err := decide(ctx, tx, a, *o.live, in.Approve, in.Comment)
	if err != nil {
		return o, err
	}
	if !finalized {
		// Stufe 1 einer zweistufigen Freigabe bestätigt: weitere Freigeber informieren.
		if err := database.NotifyCustomerApprovers(ctx, tx, a, o.CustomerID, "approval.requested",
			"Zweite Freigabe erforderlich",
			quoteLabel(o.Number, o.Title)+" wurde in Stufe 1 freigegeben und wartet auf die zweite Freigabe.",
			"/quotes"); err != nil {
			return o, err
		}
		return GetOffer(ctx, tx, a, quote, o.Selection)
	}
	kind, title, body := "approval.rejected", "Freigabe abgelehnt", quoteLabel(o.Number, o.Title)+" wurde nicht freigegeben."
	if in.Approve {
		kind, title, body = "approval.approved", "Freigabe erteilt", quoteLabel(o.Number, o.Title)+" wurde freigegeben und kann angenommen werden."
	}
	if in.Comment != "" {
		body += " Hinweis: " + in.Comment
	}
	if err := notifyContact(ctx, tx, a, o.CustomerID, o.live.requester, kind, title, body, "/quotes"); err != nil {
		return o, err
	}
	return GetOffer(ctx, tx, a, quote, o.Selection)
}

// Accept prüft die Freigabe und legt den Auftrag in einer Transaktion an.
func Accept(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, c Choice) (Offer, error) {
	o, err := lockOffer(ctx, tx, a, quote, c, mayOrder)
	if err != nil {
		return o, err
	}
	if !o.CanAccept {
		return o, ErrApprovalRequired
	}
	var approval *uuid.UUID
	if o.Required {
		if o.live == nil {
			id, err := insertApproval(ctx, tx, a, o)
			if err != nil {
				return o, err
			}
			o.live = &Approval{ID: id, RequiredSteps: o.RequiredSteps}
		}
		if o.State != "approved" {
			if _, err := decide(ctx, tx, a, *o.live, true, ""); err != nil {
				return o, err
			}
		}
		approval = &o.live.ID
	}
	return createOrder(ctx, tx, a, o, approval, nil)
}

// RecordAcceptance erfasst eine bereits außerhalb des Portals erhaltene Annahme.
func RecordAcceptance(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, in RecordedAcceptance) (Offer, error) {
	if a.IsPortal() || a.UserID == uuid.Nil || !a.Role.CanWriteSales() {
		return Offer{}, database.ErrNoAccess
	}
	q, err := lockQuote(ctx, tx, a, quote)
	if err != nil {
		return Offer{}, err
	}
	if in.Revision != q.Revision {
		return Offer{}, ErrRevision
	}
	if q.Status != "sent" {
		return Offer{}, ErrStatus
	}
	day := strings.TrimSpace(in.AcceptedOn)
	var acceptedAt *time.Time
	if day == "" {
		if q.Expired {
			return Offer{}, customers.ValidationError{"acceptedOn": "Bitte gib das Annahmedatum des abgelaufenen Angebots an."}
		}
	} else {
		berlin, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			return Offer{}, err
		}
		date, err := time.ParseInLocation(time.DateOnly, day, berlin)
		if err != nil || date.Year() < 2000 || date.After(time.Now()) {
			return Offer{}, customers.ValidationError{"acceptedOn": "Bitte gib ein gültiges Annahmedatum bis heute an."}
		}
		acceptedAt = &date
	}

	selection, err := normalize(q.Items, in.Selection)
	if err != nil {
		return Offer{}, err
	}
	o := Offer{Quote: q, Selection: selection}
	o.Totals = Sum(q.Items, selection, q.DiscountCents)
	return createOrder(ctx, tx, a, o, nil, acceptedAt)
}

func createOrder(ctx context.Context, tx pgx.Tx, a database.Actor, o Offer, approval *uuid.UUID, acceptedAt *time.Time) (Offer, error) {
	quote := o.ID
	var acceptedBy, recordedBy *uuid.UUID
	if a.IsPortal() {
		acceptedBy = &a.ContactID
	} else {
		recordedBy = &a.UserID
	}
	n, err := database.Number(ctx, tx, a, "AU")
	if err != nil {
		return o, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO orders (tenant_id, customer_id, quote_id, revision, number, selection, net_cents, tax_cents, gross_cents, approval_id, accepted_by, recorded_by, accepted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE($13::timestamptz, now())) RETURNING id`,
		a.TenantID, o.CustomerID, quote, o.Revision, n, o.Selection, o.Totals.NetCents, o.Totals.TaxCents, o.Totals.GrossCents, approval, acceptedBy, recordedBy, acceptedAt).Scan(&id)
	if err != nil {
		return o, err
	}
	if err := database.Audit(ctx, tx, a, "order.created", "order", id); err != nil {
		return o, err
	}
	if _, err := finish(ctx, tx, a, quote, "accepted", "quote.accepted"); err != nil {
		return o, err
	}
	if err := notifyStaff(ctx, tx, a, "quote.accepted",
		"Angebot angenommen",
		o.Customer+" hat "+quoteLabel(o.Number, o.Title)+" angenommen (Auftrag "+n+").",
		"/quotes/"+quote.String()); err != nil {
		return o, err
	}
	return GetOffer(ctx, tx, a, quote, o.Selection)
}

func Decline(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, c Choice) (Offer, error) {
	o, err := lockOffer(ctx, tx, a, quote, c, mayOrder)
	if err != nil {
		return o, err
	}
	if _, err := finish(ctx, tx, a, quote, "declined", "quote.declined"); err != nil {
		return o, err
	}
	if err := notifyStaff(ctx, tx, a, "quote.declined",
		"Angebot abgelehnt",
		o.Customer+" hat "+quoteLabel(o.Number, o.Title)+" abgelehnt.",
		"/quotes/"+quote.String()); err != nil {
		return o, err
	}
	return GetOffer(ctx, tx, a, quote, o.Selection)
}
