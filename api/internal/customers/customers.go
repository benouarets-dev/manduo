// Package customers verwaltet Endkunden und ihre Kontakte.
package customers

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrStale         = errors.New("version is stale")
	ErrPersonContact = errors.New("a person has exactly one contact")
	ErrKindImmutable = errors.New("kind cannot be changed")
	ErrArchived      = errors.New("customer is archived")
	ErrManaged       = errors.New("master data is managed by sevDesk")
	ErrSelf          = errors.New("own access cannot be changed")
	ErrActive        = errors.New("access is already active")
	ErrDisabled      = errors.New("access is disabled")
	ErrInvitation    = errors.New("invitation is invalid")
	ErrAlreadyMember = errors.New("identity already belongs to this customer")
	// ErrStaffInvitation: Mitarbeiter des Mandanten können keine Kundeneinladung annehmen.
	ErrStaffInvitation = errors.New("staff cannot accept customer invitations")
	// ErrInvitationEmail: Die bestätigte E-Mail der Anmeldung passt nicht zur Einladung.
	ErrInvitationEmail = errors.New("invitation is for another email address")
)

// ValidationError ordnet jedem ungültigen Feld eine Meldung zu.
type ValidationError map[string]string

func (ValidationError) Error() string { return "validation failed" }

type Kind string

const (
	Organization Kind = "organization"
	Person       Kind = "person"
)

type Input struct {
	Kind       Kind   `json:"kind"`
	Number     string `json:"number"`
	Name       string `json:"name"`
	FirstName  string `json:"firstName"`
	LastName   string `json:"lastName"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Street     string `json:"street"`
	PostalCode string `json:"postalCode"`
	City       string `json:"city"`
	Country    string `json:"country"`
	VATID      string `json:"vatId"`
	LeitwegID  string `json:"leitwegId"`
}

type Customer struct {
	ID                      uuid.UUID  `json:"id"`
	DisplayName             string     `json:"displayName"`
	PrimaryContact          string     `json:"primaryContact"`
	PaymentMethodID         *uuid.UUID `json:"paymentMethodId"`
	SubscriptionSEPAAllowed bool       `json:"subscriptionSepaAllowed"`
	CustomerType            string     `json:"customerType"`
	BrandKitEnabled         bool       `json:"brandKitEnabled"`
	Input
	// Managed: sevDesk führt die Stammdaten, Manduo zeigt sie nur an.
	Managed bool `json:"managed"`
	// Transfer: none, pending oder failed auf dem Weg nach sevDesk.
	Transfer   string     `json:"transfer"`
	Version    int        `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

var country = regexp.MustCompile(`^[A-Z]{2}$`)

func trim(fields ...*string) {
	for _, f := range fields {
		*f = strings.TrimSpace(*f)
	}
}

func checkText(v ValidationError, fields map[string]string) {
	for name, value := range fields {
		if utf8.RuneCountInString(value) > 200 {
			v[name] = "Höchstens 200 Zeichen."
		} else if strings.ContainsRune(value, 0) {
			v[name] = "Enthält ungültige Zeichen."
		}
	}
}

func checkEmail(v ValidationError, email string) {
	if email == "" {
		return
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		v["email"] = "Keine gültige E-Mail-Adresse."
	}
}

func required(v ValidationError, name, value string) {
	if value == "" {
		v[name] = "Pflichtfeld."
	}
}

// Validate normalisiert die Eingabe. Ohne Organisation ist ein Kunde Privatkunde.
func (in *Input) Validate() error {
	trim(&in.Number, &in.Name, &in.FirstName, &in.LastName, &in.Email, &in.Phone, &in.Street, &in.PostalCode, &in.City, &in.Country, &in.VATID, &in.LeitwegID)
	in.Country = strings.ToUpper(in.Country)
	if in.Country == "" {
		in.Country = "DE"
	}
	in.VATID = strings.ToUpper(strings.ReplaceAll(in.VATID, " ", ""))
	v := ValidationError{}
	checkText(v, map[string]string{
		"number": in.Number, "name": in.Name, "firstName": in.FirstName, "lastName": in.LastName, "email": in.Email, "phone": in.Phone, "street": in.Street,
		"postalCode": in.PostalCode, "city": in.City, "vatId": in.VATID, "leitwegId": in.LeitwegID,
	})
	checkEmail(v, in.Email)
	if !country.MatchString(in.Country) {
		v["country"] = "Zweistelliger Ländercode erwartet."
	}
	switch in.Kind {
	case Organization:
		required(v, "name", in.Name)
		if in.FirstName != "" || in.LastName != "" {
			v["firstName"] = "Personen einer Organisation werden als Kontakt angelegt."
		}
	case Person:
		required(v, "firstName", in.FirstName)
		required(v, "lastName", in.LastName)
		if in.Name != "" {
			v["name"] = "Nur für Organisationen."
		}
		if in.VATID != "" {
			v["vatId"] = "Nur für Organisationen."
		}
		if in.LeitwegID != "" {
			v["leitwegId"] = "Nur für Organisationen."
		}
	default:
		v["kind"] = "Erlaubt sind organization und person."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

// contact ist der eigene Kontakt eines Privatkunden.
func (in Input) contact() ContactInput {
	return ContactInput{in.FirstName, in.LastName, in.Email, in.Phone, identity.ContactAdmin, true}
}

func (in Input) displayName() string {
	if in.Kind == Person {
		return in.FirstName + " " + in.LastName
	}
	return in.Name
}

// Führt sevDesk die Daten, ist nur sichtbar, was von dort stammt oder dorthin übertragen wird.
// TypeSQL ist die Beziehung eines Kontakts (customer, supplier, both, lead) als SQL-Ausdruck über
// den Alias c; auch für Datenbank-Ansichten.
const TypeSQL = customerTypeSQL

const customerTypeSQL = `CASE
  WHEN c.crm_profile->>'customerType' IN ('supplier', 'both', 'lead') THEN c.crm_profile->>'customerType'
  WHEN c.is_vendor THEN 'both'
  ELSE 'customer'
END`

const selectCustomer = `
SELECT c.id, c.kind, c.number, c.display_name,
       coalesce(CASE WHEN c.kind = 'organization' THEN (
         SELECT btrim(k.first_name || ' ' || k.last_name)
         FROM contacts k
         WHERE k.tenant_id = c.tenant_id AND k.customer_id = c.id AND k.customer_kind = 'organization'
         ORDER BY (k.role = 'admin') DESC, k.created_at ASC, k.id ASC
         LIMIT 1
       ) ELSE '' END, ''),
       coalesce(p.first_name, ''), coalesce(p.last_name, ''), c.email, c.phone,
       c.street, c.postal_code, c.city, c.country, c.vat_id, c.leitweg_id, c.version, c.archived_at, c.created_at, c.updated_at,
       c.source = 'sevdesk' AND EXISTS (SELECT 1 FROM tenants t WHERE t.id = c.tenant_id AND t.master = 'sevdesk'),
       coalesce((SELECT CASE WHEN o.error IS NULL THEN 'pending' ELSE 'failed' END FROM outbox o
                 WHERE o.tenant_id = c.tenant_id AND o.customer_id = c.id AND o.contact_id IS NULL AND o.done_at IS NULL LIMIT 1), 'none'), c.payment_method_id, ` + customerTypeSQL + `, c.brand_kit_enabled, c.subscription_sepa_allowed
FROM customers c
LEFT JOIN contacts p ON p.tenant_id = c.tenant_id AND p.customer_id = c.id AND p.customer_kind = 'person'
WHERE c.tenant_id = $1 AND (c.source = 'sevdesk' OR NOT app_managed()) `

func scan(row pgx.CollectableRow) (Customer, error) {
	var c Customer
	err := row.Scan(&c.ID, &c.Kind, &c.Number, &c.DisplayName, &c.PrimaryContact, &c.FirstName, &c.LastName, &c.Email, &c.Phone,
		&c.Street, &c.PostalCode, &c.City, &c.Country, &c.VATID, &c.LeitwegID, &c.Version, &c.ArchivedAt, &c.CreatedAt, &c.UpdatedAt, &c.Managed, &c.Transfer, &c.PaymentMethodID, &c.CustomerType, &c.BrandKitEnabled, &c.SubscriptionSEPAAllowed)
	if c.Kind == Organization {
		c.Name = c.DisplayName
	}
	return c, err
}

// List zeigt neueste zuerst, ohne Filter nur nicht archivierte Kunden.
func List(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Customer], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: selectCustomer, After: "c.id < $%d", Order: "c.id DESC",
		Search: []string{"c.display_name", "c.email", "c.number", "c.city"},
		// Volltext auch über die Kontakthistorie (Notizen, Anrufe, E-Mails).
		SearchPredicate: `EXISTS (SELECT 1 FROM customer_notes n WHERE n.tenant_id = c.tenant_id AND n.customer_id = c.id
			AND (strpos(lower(n.body), lower($%[1]d)) > 0 OR strpos(lower(n.subject), lower($%[1]d)) > 0))`,
		Filters:  map[string]string{"kind": "c.kind", "archived": "(c.archived_at IS NOT NULL)::text", "customerType": customerTypeSQL, "brandKit": "c.brand_kit_enabled::text"},
		Defaults: map[string]string{"archived": "false"},
	}, []any{a.TenantID}, scan, func(c Customer) uuid.UUID { return c.ID })
}

type Stats struct {
	Organizations int `json:"organizations"`
	Persons       int `json:"persons"`
	Contacts      int `json:"contacts"`
}

// Count zählt Kunden nach Art und die Ansprechpartner von Organisationen.
func Count(ctx context.Context, tx pgx.Tx, a database.Actor) (Stats, error) {
	var s Stats
	err := tx.QueryRow(ctx, `
SELECT (SELECT count(*) FROM customers WHERE tenant_id = $1 AND kind = 'organization' AND archived_at IS NULL AND (source = 'sevdesk' OR NOT app_managed())),
       (SELECT count(*) FROM customers WHERE tenant_id = $1 AND kind = 'person' AND archived_at IS NULL AND (source = 'sevdesk' OR NOT app_managed())),
       (SELECT count(*) FROM contacts k JOIN customers c ON c.tenant_id = k.tenant_id AND c.id = k.customer_id
        WHERE k.tenant_id = $1 AND k.customer_kind = 'organization' AND c.archived_at IS NULL AND (c.source = 'sevdesk' OR NOT app_managed()))`, a.TenantID).Scan(&s.Organizations, &s.Persons, &s.Contacts)
	return s, err
}

func Get(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Customer, error) {
	rows, err := tx.Query(ctx, selectCustomer+`AND c.id = $2`, a.TenantID, id)
	if err != nil {
		return Customer{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

func Create(ctx context.Context, tx pgx.Tx, a database.Actor, in Input) (Customer, error) {
	return CreateWithType(ctx, tx, a, in, "")
}

func CreateWithType(ctx context.Context, tx pgx.Tx, a database.Actor, in Input, customerType string) (Customer, error) {
	switch customerType {
	case "", "customer":
		customerType = "customer"
	case "supplier", "lead":
	default:
		return Customer{}, ValidationError{"customerType": "Bitte wähle eine gültige Kontaktbeziehung."}
	}
	if err := in.Validate(); err != nil {
		return Customer{}, err
	}
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Customer{}, err
	}
	if !managed {
		resolved, err := database.ResolveNumber(ctx, tx, a, "customer", in.Number)
		if err != nil {
			return Customer{}, err
		}
		in.Number = resolved
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO customers (tenant_id, kind, display_name, email, phone, street, postal_code, city, country, vat_id, leitweg_id, number, source, crm_profile, is_vendor)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
        CASE WHEN app_managed() THEN 'sevdesk' ELSE 'manduo' END,
        CASE WHEN $13::text = 'customer' THEN '{}'::jsonb ELSE jsonb_build_object('customerType', $13::text) END,
        $13::text IN ('supplier', 'both')) RETURNING id`,
		a.TenantID, in.Kind, in.displayName(), in.Email, in.Phone, in.Street, in.PostalCode, in.City, in.Country, in.VATID, in.LeitwegID, in.Number, customerType).Scan(&id)
	if err != nil {
		return Customer{}, numberError(err)
	}
	if in.Kind == Person {
		_, err = insertContact(ctx, tx, a, id, Person, in.contact())
		if err != nil {
			return Customer{}, err
		}
	}
	if err := enqueue(ctx, tx, a, id, nil); err != nil {
		return Customer{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer.created", "customer", id); err != nil {
		return Customer{}, err
	}
	return Get(ctx, tx, a, id)
}

func numberError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "customers_number" {
		return ValidationError{"number": "Die Kundennummer ist bereits vergeben."}
	}
	return err
}

// Update ersetzt die Stammdaten, sofern version noch aktuell ist.
func Update(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, version int, in Input) (Customer, error) {
	if err := in.Validate(); err != nil {
		return Customer{}, err
	}
	kind, err := LockAsAdmin(ctx, tx, a, id)
	if err != nil {
		return Customer{}, err
	}
	current, err := Get(ctx, tx, a, id)
	if err != nil {
		return Customer{}, err
	}
	if current.Managed {
		return Customer{}, ErrManaged
	}
	if kind != in.Kind {
		return Customer{}, ErrKindImmutable
	}
	tag, err := tx.Exec(ctx, `
UPDATE customers SET display_name = $4, email = $5, phone = $6, street = $7, postal_code = $8, city = $9, country = $10,
  vat_id = $11, leitweg_id = $12, number = $13, version = version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND version = $3`,
		a.TenantID, id, version, in.displayName(), in.Email, in.Phone, in.Street, in.PostalCode, in.City, in.Country, in.VATID, in.LeitwegID, in.Number)
	if err != nil {
		return Customer{}, numberError(err)
	}
	if tag.RowsAffected() == 0 {
		return Customer{}, ErrStale
	}
	if in.Kind == Person {
		contacts, err := ListContacts(ctx, tx, a, id, database.Paging{Limit: 1})
		if err != nil {
			return Customer{}, err
		}
		for _, c := range contacts.Items {
			if err := writeContact(ctx, tx, a, c, in.contact()); err != nil {
				return Customer{}, err
			}
		}
	}
	if err := database.Audit(ctx, tx, a, "customer.updated", "customer", id); err != nil {
		return Customer{}, err
	}
	return Get(ctx, tx, a, id)
}

// SetArchived sperrt einen Kunden für Änderungen und beendet den Portalzugang.
func SetArchived(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, archived bool) (Customer, error) {
	tag, err := tx.Exec(ctx, `
UPDATE customers SET archived_at = CASE WHEN $3 THEN now() END, version = version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND (archived_at IS NOT NULL) <> $3`, a.TenantID, id, archived)
	if err != nil {
		return Customer{}, err
	}
	if tag.RowsAffected() == 1 {
		action := "customer.restored"
		if archived {
			action = "customer.archived"
		}
		if err := database.Audit(ctx, tx, a, action, "customer", id); err != nil {
			return Customer{}, err
		}
	}
	return Get(ctx, tx, a, id)
}

// enqueue überträgt Neues nach sevDesk, wenn es dort geführt wird. Der Abgleich selbst handelt
// ohne Nutzer und überträgt nichts zurück.
func enqueue(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, contact *uuid.UUID) error {
	if a.UserID == uuid.Nil {
		return nil
	}
	if managed, err := database.Managed(ctx, tx, a); err != nil || !managed {
		return err
	}
	if contact == nil {
		if _, err := tx.Exec(ctx, `UPDATE contacts SET source = 'sevdesk' WHERE tenant_id = $1 AND customer_id = $2 AND customer_kind = 'person'`, a.TenantID, customer); err != nil {
			return err
		}
	} else {
		// Ohne Firma in sevDesk gibt es dort auch keinen Ansprechpartner.
		tag, err := tx.Exec(ctx, `UPDATE contacts k SET source = 'sevdesk' FROM customers c WHERE k.tenant_id = $1 AND k.id = $2 AND c.tenant_id = k.tenant_id AND c.id = k.customer_id AND c.source = 'sevdesk'`, a.TenantID, contact)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO outbox (tenant_id, customer_id, contact_id) VALUES ($1, $2, $3)`, a.TenantID, customer, contact)
	return err
}

// Import übernimmt Stammdaten des führenden Systems und meldet, ob sich etwas geändert hat.
func Import(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in Input) (bool, error) {
	current, err := Get(ctx, tx, a, id)
	if err != nil {
		return false, err
	}
	// Die Nummer wird gesondert abgeglichen, sie muss eindeutig bleiben.
	in.Number = current.Number
	if err := in.Validate(); err != nil || current.Kind != in.Kind || current.Input == in {
		return false, nil
	}
	_, err = tx.Exec(ctx, `
UPDATE customers SET display_name = $3, email = $4, phone = $5, street = $6, postal_code = $7, city = $8, country = $9,
  vat_id = $10, leitweg_id = $11, version = version + 1, updated_at = now() WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.displayName(), in.Email, in.Phone, in.Street, in.PostalCode, in.City, in.Country, in.VATID, in.LeitwegID)
	if err != nil {
		return false, err
	}
	if in.Kind == Person {
		contacts, err := ListContacts(ctx, tx, a, id, database.Paging{Limit: 1})
		if err != nil {
			return false, err
		}
		for _, c := range contacts.Items {
			if err := writeContact(ctx, tx, a, c, in.contact()); err != nil {
				return false, err
			}
		}
	}
	return true, database.Audit(ctx, tx, a, "customer.imported", "customer", id)
}
