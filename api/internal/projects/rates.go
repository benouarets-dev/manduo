package projects

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Rate ist ein Stundensatz. Cents ist der eigene Wert einer Ebene, Effective der gültige
// samt Herkunft: project, customer, tenant oder none.
type Rate struct {
	Cents     *int64 `json:"cents"`
	Effective *int64 `json:"effective"`
	Source    string `json:"source"`
}

type RateInput struct {
	Cents *int64 `json:"cents"`
}

// GetRate: ohne Kunde die zentrale Einstellung, ohne Projekt der Satz des Kunden.
func GetRate(ctx context.Context, tx pgx.Tx, a database.Actor, customer, project *uuid.UUID) (Rate, error) {
	r := Rate{Source: "none"}
	var p, c, t *int64
	err := tx.QueryRow(ctx, `
SELECT (SELECT cents FROM hourly_rates WHERE tenant_id = $1 AND project_id = $3),
       (SELECT cents FROM hourly_rates WHERE tenant_id = $1 AND customer_id = $2 AND project_id IS NULL),
       (SELECT cents FROM hourly_rates WHERE tenant_id = $1 AND customer_id IS NULL)`, a.TenantID, customer, project).Scan(&p, &c, &t)
	if err != nil {
		return r, err
	}
	switch {
	case project != nil:
		r.Cents = p
	case customer != nil:
		r.Cents = c
	default:
		r.Cents = t
	}
	for _, level := range []struct {
		source string
		cents  *int64
	}{{"project", p}, {"customer", c}, {"tenant", t}} {
		if level.cents != nil {
			r.Effective, r.Source = level.cents, level.source
			break
		}
	}
	return r, nil
}

// SetRate ändert eine Ebene; ohne Wert gilt die nächste. Bereits abgerechnete Zeiten bleiben unberührt.
func SetRate(ctx context.Context, tx pgx.Tx, a database.Actor, customer, project *uuid.UUID, in RateInput) (Rate, error) {
	if in.Cents != nil && (*in.Cents < 0 || *in.Cents > 100_000_000) {
		return Rate{}, customers.ValidationError{"cents": "Der Stundensatz muss zwischen 0 € und 1 Mio. € liegen."}
	}
	_, err := tx.Exec(ctx, `
INSERT INTO hourly_rates (tenant_id, customer_id, project_id, cents) VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, customer_id, project_id) DO UPDATE SET cents = $4`, a.TenantID, customer, project, in.Cents)
	if err != nil {
		return Rate{}, err
	}
	kind, id := "tenant", a.TenantID
	switch {
	case project != nil:
		kind, id = "project", *project
	case customer != nil:
		kind, id = "customer", *customer
	}
	if err := database.Audit(ctx, tx, a, "rate.updated", kind, id); err != nil {
		return Rate{}, err
	}
	return GetRate(ctx, tx, a, customer, project)
}

// CustomerRate ist der Satz eines sichtbaren Kunden.
func CustomerRate(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Rate, error) {
	if _, err := customers.Get(ctx, tx, a, id); err != nil {
		return Rate{}, err
	}
	return GetRate(ctx, tx, a, &id, nil)
}

func SetCustomerRate(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in RateInput) (Rate, error) {
	if _, err := customers.Lock(ctx, tx, a, id); err != nil {
		return Rate{}, err
	}
	return SetRate(ctx, tx, a, &id, nil, in)
}

func SetProjectRate(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in RateInput) (Rate, error) {
	p, err := lock(ctx, tx, a, id)
	if err != nil {
		return Rate{}, err
	}
	if p.ArchivedAt != nil {
		return Rate{}, ErrArchived
	}
	return SetRate(ctx, tx, a, &p.CustomerID, &id, in)
}

func TenantRate(ctx context.Context, tx pgx.Tx, a database.Actor) (Rate, error) {
	return GetRate(ctx, tx, a, nil, nil)
}

func SetTenantRate(ctx context.Context, tx pgx.Tx, a database.Actor, in RateInput) (Rate, error) {
	return SetRate(ctx, tx, a, nil, nil, in)
}

var (
	ErrNotHourly       = errors.New("project is not billed by the hour")
	ErrInvoiced        = errors.New("time is already invoiced")
	ErrBilling         = errors.New("invoice draft is not possible")
	ErrChanged         = errors.New("times or rate have changed")
	ErrNoOpenExtraWork = errors.New("no open extra work to invoice")
)
