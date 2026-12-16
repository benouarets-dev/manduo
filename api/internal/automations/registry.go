// Package automations bindet die Flow-Engine (api/pkg/flows) an Manduo an: Ereignisse,
// Aktionen, Speicherung mit RLS, eingehende Webhooks und den Worker.
package automations

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/crm"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/projects"
	"github.com/benouarets-dev/manduo/api/internal/sales"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

// SignatureHeader signiert ausgehende HTTP-Schritte und eingehende Webhooks.
const SignatureHeader = "X-Manduo-Signature"

// Events sind die Ereignisse, auf die Flows reagieren können.
var Events = []flows.EventSpec{
	{Name: "customer.created", Label: "Kunde angelegt", Group: "Kunden"},
	{Name: "customer.updated", Label: "Kunde geändert", Group: "Kunden"},
	{Name: "customer.note_created", Label: "Kontakt erfasst", Group: "Kunden", Description: "Neuer Eintrag in der Kontakthistorie"},
	{Name: "contact.created", Label: "Ansprechpartner angelegt", Group: "Kunden"},
	{Name: "request.created", Label: "Anfrage eingegangen", Group: "Vertrieb"},
	{Name: "request.closed", Label: "Anfrage abgeschlossen", Group: "Vertrieb"},
	{Name: "quote.created", Label: "Angebot erstellt", Group: "Vertrieb"},
	{Name: "quote.accepted", Label: "Angebot angenommen", Group: "Vertrieb"},
	{Name: "order.created", Label: "Auftrag erstellt", Group: "Vertrieb"},
	{Name: "crm.record_created", Label: "CRM-Datensatz angelegt", Group: "Vertrieb"},
	{Name: "crm.record_updated", Label: "CRM-Datensatz geändert", Group: "Vertrieb"},
	{Name: "invoice.created", Label: "Rechnung erstellt", Group: "Abrechnung"},
	{Name: "invoice.sent", Label: "Rechnung versendet", Group: "Abrechnung"},
	{Name: "invoice.payment_recorded", Label: "Zahlung erfasst", Group: "Abrechnung"},
	{Name: "invoice.paid", Label: "Rechnung bezahlt", Group: "Abrechnung"},
	{Name: "invoice.reminder_created", Label: "Mahnung erstellt", Group: "Abrechnung"},
	{Name: "expense.created", Label: "Ausgabe erfasst", Group: "Abrechnung"},
	{Name: "project.created", Label: "Projekt erstellt", Group: "Projekte"},
	{Name: "project.completed", Label: "Projekt abgeschlossen", Group: "Projekte"},
	{Name: "task.created", Label: "Aufgabe erstellt", Group: "Projekte"},
	{Name: "ticket.created", Label: "Ticket erstellt", Group: "Service"},
	{Name: "ticket.replied", Label: "Ticket beantwortet", Group: "Service"},
	{Name: "ticket.closed", Label: "Ticket geschlossen", Group: "Service"},
	{Name: "booking.created", Label: "Termin gebucht", Group: "Termine"},
	{Name: "booking.cancelled", Label: "Termin storniert", Group: "Termine"},
	{Name: "form.submitted", Label: "Formular abgeschickt", Group: "Website"},
	{Name: "document.created", Label: "Dokument erstellt", Group: "Dokumente"},
}

var eventFields = []flows.OutputSpec{
	{Key: "event", Label: "Ereignis"}, {Key: "objectType", Label: "Objekttyp"}, {Key: "objectId", Label: "Objekt-ID"},
	{Key: "object", Label: "Geladener Datensatz"}, {Key: "actorId", Label: "Auslösende Person"}, {Key: "timestamp", Label: "Zeitpunkt"},
}

type txKey struct{}

type txScope struct {
	tx    pgx.Tx
	actor database.Actor
}

func withTx(ctx context.Context, tx pgx.Tx, a database.Actor) context.Context {
	return context.WithValue(ctx, txKey{}, txScope{tx, a})
}

func txFrom(ctx context.Context) (txScope, bool) {
	s, ok := ctx.Value(txKey{}).(txScope)
	return s, ok
}

type manduoAction struct {
	flows.Action
	allowed func(database.Actor) bool
	run     func(ctx context.Context, tx pgx.Tx, a database.Actor, x *flows.Exec, p params) (any, error)
}

// wrap führt eine Manduo-Aktion in einem Savepoint der Lauf-Transaktion aus. Schlägt sie
// fehl, bleibt der Zustand des Laufs speicherbar.
func (m manduoAction) build() flows.Action {
	a := m.Action
	a.Run = func(ctx context.Context, x *flows.Exec, raw map[string]any) (any, error) {
		s, ok := txFrom(ctx)
		if !ok {
			return nil, errors.New("Aktion braucht eine Manduo-Transaktion")
		}
		if m.allowed != nil && !m.allowed(s.actor) {
			return nil, errors.New("Die Person, die den Flow gespeichert hat, darf diese Aktion nicht ausführen.")
		}
		sp, err := s.tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		out, err := m.run(ctx, sp, s.actor, x, params(raw))
		if err != nil {
			_ = sp.Rollback(ctx)
			return nil, friendly(err)
		}
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		return out, nil
	}
	return a
}

// friendly übersetzt Fehler der Fachlogik in lesbare Meldungen für das Protokoll.
func friendly(err error) error {
	var v customers.ValidationError
	if errors.As(err, &v) {
		parts := make([]string, 0, len(v))
		for k, msg := range v {
			parts = append(parts, k+": "+msg)
		}
		return errors.New(strings.Join(parts, " "))
	}
	if errors.Is(err, customers.ErrNotFound) {
		return errors.New("Datensatz nicht gefunden.")
	}
	if errors.Is(err, database.ErrNoAccess) {
		return errors.New("Kein Zugriff.")
	}
	return err
}

type params map[string]any

func (p params) str(key string) string { return strings.TrimSpace(flows.Stringify(p[key])) }

func (p params) id(key, label string) (uuid.UUID, error) {
	id, err := uuid.Parse(p.str(key))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%s ist keine gültige ID", label)
	}
	return id, nil
}

func (p params) optionalID(key, label string) (*uuid.UUID, error) {
	if p.str(key) == "" {
		return nil, nil
	}
	id, err := p.id(key, label)
	return &id, err
}

var objectTypes = []flows.Option{
	{Value: "customer", Label: "Kunde"}, {Value: "request", Label: "Anfrage"}, {Value: "quote", Label: "Angebot"},
	{Value: "invoice", Label: "Rechnung"}, {Value: "project", Label: "Projekt"}, {Value: "ticket", Label: "Ticket"},
	{Value: "crm_record", Label: "CRM-Datensatz"},
}

// LoadObject liest einen Datensatz für Ausdrücke wie {{ trigger.object.subject }}.
func LoadObject(ctx context.Context, tx pgx.Tx, a database.Actor, kind string, id uuid.UUID) (any, error) {
	switch kind {
	case "customer":
		return customers.Get(ctx, tx, a, id)
	case "request":
		return sales.GetRequest(ctx, tx, a, id)
	case "quote":
		return sales.GetQuote(ctx, tx, a, id)
	case "invoice":
		if !a.Role.CanSeeInvoices() && !a.BillingRead {
			return nil, database.ErrNoAccess
		}
		return billing.GetInvoice(ctx, tx, a, id)
	case "project":
		return projects.Get(ctx, tx, a, id)
	case "ticket":
		return collab.GetTicket(ctx, tx, a, id)
	case "crm_record":
		table, rec, err := crm.GetRecordByID(ctx, tx, a, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": rec.ID, "name": rec.Name, "version": rec.Version, "values": rec.Values,
			"relations": rec.Relations, "tableKey": table.TableKey, "tableName": table.TableName}, nil
	}
	return nil, fmt.Errorf("Objekttyp %q wird nicht unterstützt", kind)
}

func canWrite(a database.Actor) bool { return a.Role.CanWriteCustomers() }
func canTrack(a database.Actor) bool { return a.Role.CanTrack() }

// NewRegistry erzeugt das Registry mit Manduos Ereignissen und Aktionen.
func NewRegistry(sender *webhooks.Sender) *flows.Registry {
	r := flows.NewRegistry()
	for _, e := range Events {
		e.Fields = eventFields
		r.RegisterEvent(e)
	}
	opts := flows.HTTPOptions{SignatureHeader: SignatureHeader, UserAgent: "Manduo-Automations/1"}
	if sender != nil {
		opts.Client = sender.HTTPClient()
		opts.AllowURL = sender.CheckURL
	}
	r.RegisterHTTP(opts)
	for _, a := range actions() {
		r.MustRegister(a.build())
	}
	return r
}

func actions() []manduoAction {
	return []manduoAction{
		{
			Action: flows.Action{Type: "manduo.record.get", Label: "Datensatz laden", Group: "Manduo",
				Description: "Liest Kunde, Anfrage, Angebot, Rechnung, Projekt, Ticket oder CRM-Datensatz.",
				Params: []flows.ParamSpec{
					{Key: "type", Label: "Typ", Type: flows.ParamSelect, Required: true, Options: objectTypes, Default: "{{ trigger.objectType }}"},
					{Key: "id", Label: "ID", Type: flows.ParamID, Required: true, Default: "{{ trigger.objectId }}"},
				}},
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				id, err := p.id("id", "ID")
				if err != nil {
					return nil, err
				}
				return LoadObject(ctx, tx, a, p.str("type"), id)
			},
		},
		{
			Action: flows.Action{Type: "manduo.ticket.create", Label: "Ticket erstellen", Group: "Service",
				Description: "Legt ein Ticket mit einer für den Kunden sichtbaren Nachricht an.",
				Params: []flows.ParamSpec{
					{Key: "customerId", Label: "Kunde", Type: flows.ParamID, Lookup: "customers", Required: true},
					{Key: "subject", Label: "Betreff", Type: flows.ParamString, Required: true},
					{Key: "body", Label: "Nachricht", Type: flows.ParamText, Required: true},
					{Key: "type", Label: "Art", Type: flows.ParamSelect, Default: "support", Options: []flows.Option{
						{Value: "support", Label: "Support"}, {Value: "bug", Label: "Störung"}, {Value: "message", Label: "Nachricht"}, {Value: "billing", Label: "Abrechnung"}}},
					{Key: "priority", Label: "Priorität", Type: flows.ParamSelect, Default: "medium", Options: priorities},
					{Key: "projectId", Label: "Projekt", Type: flows.ParamID, Lookup: "projects"},
				},
				Outputs: []flows.OutputSpec{{Key: "id", Label: "Ticket-ID"}, {Key: "number", Label: "Ticketnummer"}}},
			allowed: canWrite,
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				customer, err := p.id("customerId", "Kunde")
				if err != nil {
					return nil, err
				}
				project, err := p.optionalID("projectId", "Projekt")
				if err != nil {
					return nil, err
				}
				return collab.CreateTicket(ctx, tx, a, collab.TicketInput{CustomerID: customer, ProjectID: project,
					Type: p.str("type"), Subject: p.str("subject"), Body: p.str("body"), Priority: p.str("priority")})
			},
		},
		{
			Action: flows.Action{Type: "manduo.ticket.reply", Label: "Ticket kommentieren", Group: "Service",
				Description: "Fügt eine interne Notiz oder eine Antwort an den Kunden hinzu.",
				Params: []flows.ParamSpec{
					{Key: "ticketId", Label: "Ticket", Type: flows.ParamID, Lookup: "tickets", Required: true, Default: "{{ trigger.objectId }}"},
					{Key: "body", Label: "Text", Type: flows.ParamText, Required: true},
					{Key: "internal", Label: "Nur intern", Type: flows.ParamBoolean, Default: true},
				}},
			allowed: canWrite,
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				id, err := p.id("ticketId", "Ticket")
				if err != nil {
					return nil, err
				}
				internal := p.str("internal") != "false"
				t, err := collab.Reply(ctx, tx, a, id, collab.MessageInput{Body: p.str("body"), Internal: internal})
				if err != nil {
					return nil, err
				}
				return map[string]any{"ticketId": t.ID, "status": t.Status, "internal": internal}, nil
			},
		},
		{
			Action: flows.Action{Type: "manduo.task.create", Label: "Projektaufgabe anlegen", Group: "Projekte",
				Params: []flows.ParamSpec{
					{Key: "projectId", Label: "Projekt", Type: flows.ParamID, Lookup: "projects", Required: true},
					{Key: "title", Label: "Titel", Type: flows.ParamString, Required: true},
					{Key: "description", Label: "Beschreibung", Type: flows.ParamText},
					{Key: "priority", Label: "Priorität", Type: flows.ParamSelect, Default: "medium", Options: priorities},
					{Key: "dueInDays", Label: "Fällig in Tagen", Type: flows.ParamNumber},
					{Key: "public", Label: "Für Kunden sichtbar", Type: flows.ParamBoolean, Default: false},
				},
				Outputs: []flows.OutputSpec{{Key: "id", Label: "Aufgaben-ID"}}},
			allowed: canTrack,
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				project, err := p.id("projectId", "Projekt")
				if err != nil {
					return nil, err
				}
				in := projects.TaskInput{Title: p.str("title"), Description: p.str("description"), Status: "todo",
					Priority: p.str("priority"), Public: p.str("public") == "true"}
				if days := p.str("dueInDays"); days != "" {
					var n float64
					if _, err := fmt.Sscan(days, &n); err != nil || n < 0 || n > 3650 {
						return nil, errors.New("Fällig in Tagen muss zwischen 0 und 3650 liegen")
					}
					due := time.Now().AddDate(0, 0, int(n)).Format("2006-01-02")
					in.DueDate = &due
				}
				return projects.CreateTask(ctx, tx, a, project, in)
			},
		},
		{
			Action: flows.Action{Type: "manduo.customer.history", Label: "Kontakthistorie ergänzen", Group: "Kunden",
				Description: "Schreibt einen Eintrag in die Kontakthistorie des Kunden.",
				Params: []flows.ParamSpec{
					{Key: "customerId", Label: "Kunde", Type: flows.ParamID, Lookup: "customers", Required: true},
					{Key: "kind", Label: "Art", Type: flows.ParamSelect, Default: "note", Options: []flows.Option{
						{Value: "note", Label: "Notiz"}, {Value: "call", Label: "Telefonat"}, {Value: "email", Label: "E-Mail"}, {Value: "meeting", Label: "Termin"}}},
					{Key: "subject", Label: "Betreff", Type: flows.ParamString},
					{Key: "body", Label: "Text", Type: flows.ParamText, Required: true},
				}},
			allowed: canTrack,
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				customer, err := p.id("customerId", "Kunde")
				if err != nil {
					return nil, err
				}
				in := customers.CustomerNoteInput{Kind: p.str("kind"), Subject: p.str("subject"), Body: p.str("body")}
				if in.Kind != "" && in.Kind != "note" {
					now := time.Now().UTC()
					in.OccurredAt = &now
				}
				return customers.CreateCustomerNote(ctx, tx, a, customer, in)
			},
		},
		{
			Action: flows.Action{Type: "manduo.crm.record.save", Label: "CRM-Datensatz anlegen", Group: "Vertrieb",
				Description: "Legt einen Datensatz in einer CRM-Tabelle an, etwa eine Vertriebschance.",
				Params: []flows.ParamSpec{
					{Key: "table", Label: "Tabelle", Type: flows.ParamString, Lookup: "crm_tables", Required: true},
					{Key: "name", Label: "Name", Type: flows.ParamString, Required: true},
					{Key: "values", Label: "Felder", Type: flows.ParamMap, Help: "Feldschlüssel und Werte; Relationen als ID."},
				},
				Outputs: []flows.OutputSpec{{Key: "id", Label: "Datensatz-ID"}}},
			allowed: canWrite,
			run: func(ctx context.Context, tx pgx.Tx, a database.Actor, _ *flows.Exec, p params) (any, error) {
				values, _ := p["values"].(map[string]any)
				return crm.SaveRecord(ctx, tx, a, p.str("table"), uuid.Nil, crm.RecordInput{Name: p.str("name"), Values: values})
			},
		},
	}
}

var priorities = []flows.Option{{Value: "low", Label: "Niedrig"}, {Value: "medium", Label: "Mittel"}, {Value: "high", Label: "Hoch"}}
