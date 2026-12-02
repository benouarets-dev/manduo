package syncer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

type draft struct {
	id, customer, project          uuid.UUID
	kind, title, number, statement string
	minutes, rate                  int64
	from, until                    *time.Time
	quote                          *string
}

// drafts legt Rechnungsentwürfe an. Versendet oder festgeschrieben wird in Manduo nichts.
func (s *Syncer) drafts(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	var list []draft
	err := s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT d.id, d.customer_id, d.project_id, d.kind, d.title, p.number, d.statement, d.minutes, d.rate_cents, d.service_from, d.service_until, q.external_id
FROM invoice_drafts d JOIN projects p ON p.tenant_id = d.tenant_id AND p.id = d.project_id
LEFT JOIN invoices q ON q.tenant_id = p.tenant_id AND q.id = p.external_quote_id
WHERE d.tenant_id = $1 AND d.status = 'pending' AND d.next_attempt_at <= now() ORDER BY d.id LIMIT 50`, j.tenant)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d draft, err error) {
			err = row.Scan(&d.id, &d.customer, &d.project, &d.kind, &d.title, &d.number, &d.statement, &d.minutes, &d.rate, &d.from, &d.until, &d.quote)
			return d, err
		})
		return err
	})
	if err != nil || len(list) == 0 {
		return err
	}
	for _, d := range list {
		external, err := s.draft(ctx, j, client, d)
		if errors.Is(err, sevdesk.ErrUnauthorized) || errors.Is(err, errLease) || ctx.Err() != nil {
			return userError{err}
		}
		if err == nil {
			stats.Drafts++
		} else {
			s.Log.Error("draft not transferred", "tenant", j.tenant, "draft", d.id, "error", err)
		}
		draftErr := err
		err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
			switch {
			case draftErr == nil:
				if _, err := tx.Exec(ctx, `UPDATE invoice_drafts SET status = 'created', external_id = $3, transferred_at = now(), error = NULL WHERE tenant_id = $1 AND id = $2`, j.tenant, d.id, external); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.draft_created", "invoice_draft", d.id)
			case errors.Is(draftErr, sevdesk.ErrRejected) || errors.Is(draftErr, errDraft):
				return release(ctx, tx, a, d.id, "rejected", publicError(draftErr))
			}
			_, err := tx.Exec(ctx, `UPDATE invoice_drafts SET attempts = attempts + 1, error = $3, next_attempt_at = now() + make_interval(mins => least(60, 1 << least(attempts, 6))) WHERE tenant_id = $1 AND id = $2`,
				j.tenant, d.id, publicError(draftErr))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// release gibt die Zeiten eines abgelehnten oder in sevDesk gelöschten Entwurfs wieder frei.
func release(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status, message string) error {
	if _, err := tx.Exec(ctx, `UPDATE invoice_drafts SET status = $3, error = $4 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status, message); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE time_entries SET draft_id = NULL, version = version + 1 WHERE tenant_id = $1 AND draft_id = $2`, a.TenantID, id); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "invoice_draft."+status, "invoice_draft", id)
}

// errDraft: in diesem Zustand kann nie ein Entwurf entstehen.
var errDraft = errors.New("draft is impossible")

func impossible(message string) error { return userError{errors.Join(errors.New(message), errDraft)} }

// taxRates je Steuerregel. Andere Regeln braucht erst die Steuer-Engine.
var taxRates = map[string]float64{"1": 19, "11": 0}

func (s *Syncer) draft(ctx context.Context, j job, client *sevdesk.Client, d draft) (string, error) {
	invoices, err := client.Invoices(ctx)
	if err != nil {
		return "", userError{err}
	}
	if d.kind == "fixed" {
		return s.fixed(ctx, j, client, d, invoices)
	}
	note := marker(d.id)
	find := func(list []sevdesk.Invoice) string {
		for _, i := range list {
			if string(i.InternalNote) == note {
				return i.ID
			}
		}
		return ""
	}
	// Ein früherer Versuch kann schon geschrieben haben.
	if id := find(invoices); id != "" {
		return id, nil
	}
	var contact string
	var customer customers.Customer
	err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) (err error) {
		if customer, err = customers.Get(ctx, tx, a, d.customer); err != nil {
			return err
		}
		contact, err = ref(ctx, tx, j.tenant, d.customer, nil)
		return err
	})
	if err != nil {
		return "", err
	}
	if contact == "" {
		return "", userError{errors.New("der Kunde ist noch nicht in sevDesk")}
	}
	reference := latest(invoices, contact)
	if reference == nil || reference.TaxRule == nil || reference.ContactPerson == nil {
		return "", impossible("In sevDesk fehlt eine Rechnung, aus der Steuerregel und Ansprechpartner übernommen werden können.")
	}
	tax, ok := taxRates[reference.TaxRule.ID]
	if !ok {
		return "", impossible("Die Steuerregel der letzten Rechnung wird noch nicht unterstützt.")
	}
	country, err := client.Country(ctx, customer.Country)
	if err != nil {
		return "", userError{err}
	}
	unity, err := client.HourUnity(ctx)
	if err != nil {
		return "", userError{err}
	}
	in := sevdesk.NewInvoice{
		ObjectName: "Invoice", MapAll: true, Contact: sevdesk.NewRef{ID: contact, ObjectName: "Contact"},
		ContactPerson: sevdesk.NewRef{ID: reference.ContactPerson.ID, ObjectName: "SevUser"}, InvoiceDate: time.Now().In(berlin).Format(time.DateOnly),
		Header: "Rechnung " + d.title, Status: "100", AddressCountry: sevdesk.NewRef{ID: country, ObjectName: "StaticCountry"},
		Address: customer.DisplayName + "\n" + customer.Street + "\n" + customer.PostalCode + " " + customer.City,
		TaxRate: tax, TaxRule: sevdesk.NewRef{ID: reference.TaxRule.ID, ObjectName: "TaxRule"}, TaxText: string(reference.TaxText), TaxType: "default",
		InvoiceType: "RE", Currency: "EUR", InternalNote: note,
	}
	if d.from != nil && d.until != nil {
		in.DeliveryDate = d.from.Format(time.DateOnly)
		if !d.from.Equal(*d.until) {
			in.DeliveryDateUntil = d.until.Unix()
		}
	}
	// Viertelstunden sind als Stunden mit zwei Nachkommastellen exakt.
	position := sevdesk.NewPosition{
		ObjectName: "InvoicePos", MapAll: true, Unity: sevdesk.NewRef{ID: unity, ObjectName: "Unity"}, TaxRate: tax,
		Quantity: float64(d.minutes) / 60, Price: float64(d.rate) / 100, Name: fmt.Sprintf("%s (%s)", d.title, d.number), Text: d.statement,
	}
	if err := client.CreateInvoice(ctx, in, []sevdesk.NewPosition{position}); err != nil {
		return "", userError{err}
	}
	if invoices, err = client.Invoices(ctx); err != nil {
		return "", userError{err}
	}
	if id := find(invoices); id != "" {
		return id, nil
	}
	return "", userError{errors.New("sevDesk hat den Entwurf noch nicht bestätigt")}
}

// latest ist die jüngste reguläre Rechnung des Kunden, sonst des Kontos.
func latest(list []sevdesk.Invoice, contact string) *sevdesk.Invoice {
	var own, any *sevdesk.Invoice
	for n := range list {
		i := &list[n]
		if i.Type != "RE" || i.Status == "100" {
			continue
		}
		if any == nil || i.Date > any.Date {
			any = i
		}
		if i.Contact != nil && i.Contact.ID == contact && (own == nil || i.Date > own.Date) {
			own = i
		}
	}
	if own != nil {
		return own
	}
	return any
}

// fixed lässt sevDesk die Rechnung aus dem Angebot erzeugen: Positionen, Rabatte und Steuer bleiben gleich.
func (s *Syncer) fixed(ctx context.Context, j job, client *sevdesk.Client, d draft, invoices []sevdesk.Invoice) (string, error) {
	if d.quote == nil {
		return "", impossible("Das Projekt ist mit keinem Angebot mehr verknüpft.")
	}
	find := func(list []sevdesk.Invoice) string {
		cancelled := map[string]bool{}
		for _, i := range list {
			if i.Type == "SR" && i.Origin != nil && i.Origin.ObjectName == "Invoice" {
				cancelled[i.Origin.ID] = true
			}
		}
		for _, i := range list {
			if i.Type == "RE" && i.Origin != nil && i.Origin.ObjectName == "Order" && i.Origin.ID == *d.quote && !cancelled[i.ID] {
				return i.ID
			}
		}
		return ""
	}
	if id := find(invoices); id != "" {
		return id, nil
	}
	status, _, err := s.orderState(ctx, j, client, *d.quote)
	if err != nil {
		return "", err
	}
	if status != "500" {
		return "", impossible("Das Angebot ist in sevDesk nicht angenommen oder schon berechnet.")
	}
	if err := client.CreateInvoiceFromOrder(ctx, *d.quote); err != nil {
		return "", userError{err}
	}
	if invoices, err = client.Invoices(ctx); err != nil {
		return "", userError{err}
	}
	if id := find(invoices); id != "" {
		return id, nil
	}
	return "", userError{errors.New("sevDesk hat den Entwurf noch nicht bestätigt")}
}

// deletedDrafts erkennt Entwürfe, die in sevDesk gelöscht wurden.
func deletedDrafts(ctx context.Context, tx pgx.Tx, a database.Actor, started time.Time, present []string) error {
	rows, err := tx.Query(ctx, `SELECT id FROM invoice_drafts WHERE tenant_id = $1 AND status = 'created' AND transferred_at < $2 AND external_id <> ALL($3)`, a.TenantID, started.Add(-10*time.Minute), present)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := release(ctx, tx, a, id, "deleted", "Der Entwurf wurde in sevDesk gelöscht."); err != nil {
			return err
		}
	}
	return nil
}
