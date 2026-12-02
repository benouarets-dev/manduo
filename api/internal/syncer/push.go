package syncer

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
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

type outboxItem struct {
	id, customer uuid.UUID
	contact      *uuid.UUID
}

// marker steht in der Beschreibung des sevDesk-Kontakts. Nach einem Abbruch findet ihn der nächste
// Versuch wieder, statt den Kontakt doppelt anzulegen.
func marker(id uuid.UUID) string { return "[manduo:" + id.String() + "]" }

func parseMarker(t sevdesk.Text) uuid.UUID {
	_, rest, ok := strings.Cut(string(t), "[manduo:")
	if !ok || len(rest) < 37 || rest[36] != ']' {
		return uuid.Nil
	}
	id, _ := uuid.Parse(rest[:36])
	return id
}

// push überträgt in Manduo angelegte Firmen und Ansprechpartner. Ein fehlerhafter Eintrag hält
// weder andere noch den Abgleich auf.
func (s *Syncer) push(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	var items []outboxItem
	err := s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
		var wipe bool
		if err := tx.QueryRow(ctx, `SELECT wipe_pending FROM integrations WHERE tenant_id = $1 AND provider = $2`, j.tenant, billing.Provider).Scan(&wipe); err != nil || wipe {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, customer_id, contact_id FROM outbox WHERE tenant_id = $1 AND done_at IS NULL AND next_attempt_at <= now() ORDER BY id LIMIT 100`, j.tenant)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (i outboxItem, err error) {
			err = row.Scan(&i.id, &i.customer, &i.contact)
			return i, err
		})
		return err
	})
	if err != nil || len(items) == 0 {
		return err
	}
	contacts, err := client.Contacts(ctx)
	if err != nil {
		return userError{err}
	}
	addresses, err := client.Addresses(ctx)
	if err != nil {
		return userError{err}
	}
	ways, err := client.CommunicationWays(ctx)
	if err != nil {
		return userError{err}
	}
	p := pusher{s: s, ctx: ctx, j: j, client: client, byMarker: map[uuid.UUID]string{}, numbers: map[string]bool{}, addresses: map[string]bool{}, ways: map[string]bool{}}
	for _, c := range contacts {
		if id := parseMarker(c.Description); id != uuid.Nil {
			p.byMarker[id] = c.ID
		}
		p.numbers[string(c.CustomerNumber)] = true
	}
	for _, a := range addresses {
		if a.Contact != nil {
			p.addresses[a.Contact.ID] = true
		}
	}
	for _, w := range ways {
		if w.Contact != nil {
			p.ways[w.Contact.ID+"/"+string(w.Type)+"/"+strings.TrimSpace(string(w.Value))] = true
		}
	}
	for _, item := range items {
		err := p.item(item)
		if errors.Is(err, sevdesk.ErrUnauthorized) || errors.Is(err, errLease) || ctx.Err() != nil {
			return userError{err}
		}
		if err == nil {
			stats.Pushed++
		} else {
			s.Log.Error("push failed", "tenant", j.tenant, "item", item.id, "error", err)
		}
		if err := p.done(item, err); err != nil {
			return err
		}
	}
	return nil
}

type pusher struct {
	s         *Syncer
	ctx       context.Context
	j         job
	client    *sevdesk.Client
	byMarker  map[uuid.UUID]string
	numbers   map[string]bool
	addresses map[string]bool
	ways      map[string]bool
}

func (p *pusher) done(item outboxItem, pushErr error) error {
	return p.s.inTenant(p.ctx, p.j, func(tx pgx.Tx, _ database.Actor) error {
		if pushErr == nil {
			_, err := tx.Exec(p.ctx, `UPDATE outbox SET done_at = now(), error = NULL WHERE tenant_id = $1 AND id = $2`, p.j.tenant, item.id)
			return err
		}
		// 1, 2, 4 … höchstens 60 Minuten.
		_, err := tx.Exec(p.ctx, `UPDATE outbox SET attempts = attempts + 1, error = $3, next_attempt_at = now() + make_interval(mins => least(60, 1 << least(attempts, 6))) WHERE tenant_id = $1 AND id = $2`,
			p.j.tenant, item.id, publicError(pushErr))
		return err
	})
}

// ref liest die sevDesk-ID des Kunden selbst oder eines Ansprechpartners.
func ref(ctx context.Context, tx pgx.Tx, tenant, customer uuid.UUID, contact *uuid.UUID) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT external_id FROM external_contacts WHERE tenant_id = $1 AND provider = $2 AND customer_id = $3 AND contact_id IS NOT DISTINCT FROM $4 ORDER BY created_at LIMIT 1`,
		tenant, billing.Provider, customer, contact).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (p *pusher) item(item outboxItem) error {
	var customer customers.Customer
	var contact customers.Contact
	var id, parent string
	err := p.s.inTenant(p.ctx, p.j, func(tx pgx.Tx, a database.Actor) (err error) {
		if customer, err = customers.Get(p.ctx, tx, a, item.customer); err != nil {
			return err
		}
		if id, err = ref(p.ctx, tx, p.j.tenant, item.customer, item.contact); err != nil || item.contact == nil {
			return err
		}
		if contact, err = customers.GetContact(p.ctx, tx, a, item.customer, *item.contact); err != nil {
			return err
		}
		parent, err = ref(p.ctx, tx, p.j.tenant, item.customer, nil)
		return err
	})
	if err != nil {
		return err
	}
	in := sevdesk.NewContact{Category: sevdesk.NewRef{ID: customerCategory, ObjectName: "Category"}, Status: 1000}
	email, phone, key, category := customer.Email, customer.Phone, "2", "43"
	local := item.customer
	switch {
	case item.contact != nil:
		if parent == "" {
			return userError{errors.New("die Organisation ist noch nicht in sevDesk")}
		}
		local, email, phone = *item.contact, contact.Email, contact.Phone
		in.FirstName, in.LastName = contact.FirstName, contact.LastName
		in.Parent = &sevdesk.NewRef{ID: parent, ObjectName: "Contact"}
		in.CustomerNumber = customer.Number
	case customer.Kind == customers.Person:
		in.FirstName, in.LastName, key, category = customer.FirstName, customer.LastName, "1", "44"
	default:
		in.Name, in.VATNumber = customer.Name, customer.VATID
		if customer.LeitwegID != "" {
			in.GovernmentAgency, in.BuyerReference = true, customer.LeitwegID
		}
	}
	in.Description = marker(local)
	if id == "" {
		id = p.byMarker[local]
	}
	if id == "" {
		if item.contact == nil {
			if in.CustomerNumber = customer.Number; in.CustomerNumber == "" {
				if in.CustomerNumber, err = p.client.NextCustomerNumber(p.ctx); err != nil {
					return userError{err}
				}
			} else if p.numbers[in.CustomerNumber] {
				return userError{errors.New("die Kundennummer ist in sevDesk bereits vergeben")}
			}
		}
		if id, err = p.client.CreateContact(p.ctx, in); err != nil {
			return userError{err}
		}
		p.byMarker[local] = id
		p.numbers[in.CustomerNumber] = true
	}
	err = p.s.inTenant(p.ctx, p.j, func(tx pgx.Tx, a database.Actor) error {
		_, err := tx.Exec(p.ctx, `INSERT INTO external_contacts (tenant_id, provider, external_id, customer_id, contact_id) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			p.j.tenant, billing.Provider, id, item.customer, item.contact)
		if err != nil {
			return err
		}
		return database.Audit(p.ctx, tx, a, "sevdesk.pushed", "customer", local)
	})
	if err != nil {
		return err
	}
	if item.contact == nil && customer.Street+customer.PostalCode+customer.City != "" && !p.addresses[id] {
		country, err := p.client.Country(p.ctx, customer.Country)
		if err == nil {
			err = p.client.CreateAddress(p.ctx, id, customer.Street, customer.PostalCode, customer.City, country, category)
		}
		if err != nil {
			return userError{err}
		}
		p.addresses[id] = true
	}
	for kind, value := range map[string]string{"EMAIL": email, "PHONE": phone} {
		if way := id + "/" + kind + "/" + value; value != "" && !p.ways[way] {
			if err := p.client.CreateCommunicationWay(p.ctx, id, kind, value, key); err != nil {
				return userError{err}
			}
			p.ways[way] = true
		}
	}
	return nil
}

// missing beendet Zugänge zu Kontakten, die in sevDesk gelöscht wurden. Gerade erst übertragene
// Kontakte sind ausgenommen.
func (m *mapper) missing(started time.Time) error {
	ids := make([]string, 0, len(m.byID))
	for id := range m.byID {
		ids = append(ids, id)
	}
	const gone = `SELECT %s FROM external_contacts e WHERE e.tenant_id = $1 AND e.provider = $2 AND e.external_id <> ALL($3) AND e.created_at < $4 AND e.contact_id IS `
	tag, err := m.tx.Exec(m.ctx, `UPDATE customers SET archived_at = now(), version = version + 1 WHERE tenant_id = $1 AND archived_at IS NULL AND id IN (`+strings.Replace(gone, "%s", "e.customer_id", 1)+`NULL)
  AND id NOT IN (SELECT e.customer_id FROM external_contacts e WHERE e.tenant_id = $1 AND e.provider = $2 AND e.contact_id IS NULL AND e.external_id = ANY($3))`,
		m.a.TenantID, billing.Provider, ids, started.Add(-10*time.Minute))
	if err != nil {
		return err
	}
	m.stats.Archived = int(tag.RowsAffected())
	if _, err := m.tx.Exec(m.ctx, `UPDATE external_contacts SET missing_at = CASE WHEN external_id <> ALL($3) THEN coalesce(missing_at, now()) END
WHERE tenant_id = $1 AND provider = $2 AND created_at < $4 AND (missing_at IS NULL) = (external_id <> ALL($3))`, m.a.TenantID, billing.Provider, ids, started.Add(-10*time.Minute)); err != nil {
		return err
	}
	_, err = m.tx.Exec(m.ctx, `UPDATE contacts SET status = 'disabled', version = version + 1 WHERE tenant_id = $1 AND status <> 'disabled' AND id IN (`+strings.Replace(gone, "%s", "e.contact_id", 1)+`NOT NULL)`,
		m.a.TenantID, billing.Provider, ids, started.Add(-10*time.Minute))
	return err
}

type decision struct {
	id       uuid.UUID
	external string
	revision string
	accepted bool
}

// errConflict beendet eine Übertragung: in sevDesk gilt inzwischen etwas anderes.
type errConflict struct{ error }

// decisions setzt den Status angenommener und abgelehnter Angebote. Vorher wird geprüft, ob das Angebot
// noch genau dem Stand entspricht, dem der Kunde zugestimmt hat, danach, ob nur der Status anders ist.
func (s *Syncer) decisions(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	var list []decision
	err := s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT d.id, i.external_id, d.revision, d.accepted FROM external_decisions d JOIN invoices i ON i.tenant_id = d.tenant_id AND i.id = d.invoice_id
WHERE d.tenant_id = $1 AND d.transfer = 'pending' AND d.next_attempt_at <= now() ORDER BY d.id LIMIT 100`, j.tenant)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d decision, err error) {
			err = row.Scan(&d.id, &d.external, &d.revision, &d.accepted)
			return d, err
		})
		return err
	})
	if err != nil || len(list) == 0 {
		return err
	}
	for _, d := range list {
		err := s.decide(ctx, j, client, d)
		if errors.Is(err, sevdesk.ErrUnauthorized) || errors.Is(err, errLease) || ctx.Err() != nil {
			return userError{err}
		}
		if err == nil {
			stats.Decisions++
		} else {
			s.Log.Error("decision not transferred", "tenant", j.tenant, "decision", d.id, "error", err)
		}
		var conflict errConflict
		err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
			switch {
			case err == nil:
				if _, err := tx.Exec(ctx, `UPDATE external_decisions SET transfer = 'transferred', error = NULL WHERE tenant_id = $1 AND id = $2`, j.tenant, d.id); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.quote_status_set", "quote", d.id)
			case errors.As(err, &conflict):
				if _, err := tx.Exec(ctx, `UPDATE external_decisions SET transfer = 'rejected', error = $3 WHERE tenant_id = $1 AND id = $2`, j.tenant, d.id, conflict.Error()); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.quote_conflict", "quote", d.id)
			}
			_, err := tx.Exec(ctx, `UPDATE external_decisions SET attempts = attempts + 1, error = $3, next_attempt_at = now() + make_interval(mins => least(60, 1 << least(attempts, 6))) WHERE tenant_id = $1 AND id = $2`,
				j.tenant, d.id, publicError(err))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Syncer) decide(ctx context.Context, j job, client *sevdesk.Client, d decision) error {
	target := sevdesk.OrderDeclined
	if d.accepted {
		target = sevdesk.OrderAccepted
	}
	status, revision, err := s.orderState(ctx, j, client, d.external)
	if err != nil {
		return err
	}
	if d.accepted && (status == "500" || status == "750" || status == "1000") || !d.accepted && status == "300" {
		return nil
	}
	if status != "200" {
		return errConflict{errors.New("das Angebot ist in sevDesk nicht mehr offen")}
	}
	if revision != d.revision {
		return errConflict{errors.New("das Angebot wurde in sevDesk geändert, der Kunde muss neu entscheiden")}
	}
	if err := client.SetOrderStatus(ctx, d.external, target); err != nil {
		return userError{err}
	}
	status, revision, err = s.orderState(ctx, j, client, d.external)
	if err != nil {
		return err
	}
	if status != target.Text() {
		return userError{errors.New("sevDesk hat den Status nicht übernommen")}
	}
	if revision != d.revision {
		s.Log.Error("order content changed while setting the status", "tenant", j.tenant, "decision", d.id)
	}
	return nil
}

// orderState liest Status und Stand eines Angebots direkt aus sevDesk. Leerer Status: nicht vorhanden.
func (s *Syncer) orderState(ctx context.Context, j job, client *sevdesk.Client, id string) (status sevdesk.Text, revision string, err error) {
	orders, err := client.Orders(ctx)
	if err != nil {
		return "", "", userError{err}
	}
	list, err := client.OrderPositions(ctx)
	if err != nil {
		return "", "", userError{err}
	}
	items := positions(list, func(p sevdesk.Position) *sevdesk.Ref { return p.Order })[id]
	if items == nil {
		items = []billing.Item{}
	}
	for _, o := range orders {
		if o.ID != id {
			continue
		}
		q, ok, err := convertQuote(o)
		if err != nil || !ok {
			return "", "", nil
		}
		err = s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
			return tx.QueryRow(ctx, `SELECT quote_revision($1, $2::jsonb)`, q.hash[:], items).Scan(&revision)
		})
		return o.Status, revision, err
	}
	return "", "", nil
}
