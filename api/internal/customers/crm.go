package customers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

type CRMAddress struct {
	Kind       string `json:"kind"` // work | private | billing | shipping | pickup
	Street     string `json:"street"`
	PostalCode string `json:"postalCode"`
	City       string `json:"city"`
	Country    string `json:"country"`
}

type CRMChannel struct {
	Value string `json:"value"`
	Label string `json:"label"` // work | mobile | private | fax | billing | autobox | newsletter | shop | other
}

type CRMCustomField struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// CRMProfile speichert alle erweiterten Kunden- und Kontaktstammdaten (sevDesk-kompatibel).
type CRMProfile struct {
	Salutation      string           `json:"salutation"`
	AcademicTitle   string           `json:"academicTitle"`
	NameAddition    string           `json:"nameAddition"`
	Position        string           `json:"position"`
	CustomerType    string           `json:"customerType"` // customer | supplier | both | lead
	EInvoiceDefault bool             `json:"eInvoiceDefault"`
	Addresses       []CRMAddress     `json:"addresses"`
	Phones          []CRMChannel     `json:"phones"`
	Emails          []CRMChannel     `json:"emails"`
	Websites        []CRMChannel     `json:"websites"`
	IBAN            string           `json:"iban"`
	BIC             string           `json:"bic"`
	TaxNumber       string           `json:"taxNumber"`
	ShowVATID       bool             `json:"showVatId"`
	SkontoDays      int              `json:"skontoDays"`
	SkontoPercent   float64          `json:"skontoPercent"`
	PaymentTermDays int              `json:"paymentTermDays"`
	DiscountValue   float64          `json:"discountValue"`
	DiscountUnit    string           `json:"discountUnit"` // percent | euro
	CustomFields    []CRMCustomField `json:"customFields"`
	Tags            []string         `json:"tags"`
	Description     string           `json:"description"`
	DebtorNumber    string           `json:"debtorNumber"`
	CreditorNumber  string           `json:"creditorNumber"`
}

// CRMUpdateInput aktualisiert sowohl erweiterte CRM-Felder als auch optionale Kernstammdaten atomar.
type CRMUpdateInput struct {
	Number     *string    `json:"number,omitempty"`
	Name       *string    `json:"name,omitempty"`
	FirstName  *string    `json:"firstName,omitempty"`
	LastName   *string    `json:"lastName,omitempty"`
	Email      *string    `json:"email,omitempty"`
	Phone      *string    `json:"phone,omitempty"`
	Street     *string    `json:"street,omitempty"`
	PostalCode *string    `json:"postalCode,omitempty"`
	City       *string    `json:"city,omitempty"`
	Country    *string    `json:"country,omitempty"`
	VATID      *string    `json:"vatId,omitempty"`
	LeitwegID  *string    `json:"leitwegId,omitempty"`
	Profile    CRMProfile `json:"profile"`
}

type CustomerNote struct {
	ID          uuid.UUID  `json:"id"`
	CustomerID  uuid.UUID  `json:"customerId"`
	AuthorName  string     `json:"authorName"`
	Body        string     `json:"body"`
	CreatedAt   time.Time  `json:"createdAt"`
	Kind        string     `json:"kind"`
	Subject     string     `json:"subject"`
	OccurredAt  *time.Time `json:"occurredAt,omitempty"`
	ContactID   *uuid.UUID `json:"contactId,omitempty"`
	ContactName string     `json:"contactName"`
}

type CustomerNoteInput struct {
	Body       string     `json:"body"`
	Kind       string     `json:"kind"`
	Subject    string     `json:"subject"`
	OccurredAt *time.Time `json:"occurredAt"`
	ContactID  *uuid.UUID `json:"contactId"`
}

type CustomerPrice struct {
	ID                 uuid.UUID `json:"id"`
	CustomerID         uuid.UUID `json:"customerId"`
	ArticleID          uuid.UUID `json:"articleId"`
	ArticleNumber      string    `json:"articleNumber"`
	ArticleName        string    `json:"articleName"`
	ArticleUnit        string    `json:"articleUnit"`
	StandardPriceCents int64     `json:"standardPriceCents"`
	CustomPriceCents   int64     `json:"customPriceCents"`
	Note               string    `json:"note"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type CustomerPriceInput struct {
	ArticleID        uuid.UUID `json:"articleId"`
	CustomPriceCents int64     `json:"customPriceCents"`
	Note             string    `json:"note"`
}

type CustomerCRMDetails struct {
	Customer Customer        `json:"customer"`
	Profile  CRMProfile      `json:"profile"`
	Notes    []CustomerNote  `json:"notes"`
	Prices   []CustomerPrice `json:"prices"`
}

func normalizeCRMProfile(p *CRMProfile) {
	p.Salutation = strings.TrimSpace(p.Salutation)
	p.AcademicTitle = strings.TrimSpace(p.AcademicTitle)
	p.NameAddition = strings.TrimSpace(p.NameAddition)
	p.Position = strings.TrimSpace(p.Position)
	p.CustomerType = strings.TrimSpace(p.CustomerType)
	if p.CustomerType != "supplier" && p.CustomerType != "both" && p.CustomerType != "lead" {
		p.CustomerType = "customer"
	}
	p.IBAN = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(p.IBAN), " ", ""))
	p.BIC = strings.ToUpper(strings.TrimSpace(p.BIC))
	p.TaxNumber = strings.TrimSpace(p.TaxNumber)
	p.DebtorNumber = strings.TrimSpace(p.DebtorNumber)
	p.CreditorNumber = strings.TrimSpace(p.CreditorNumber)
	p.Description = strings.TrimSpace(p.Description)
	if p.DiscountUnit != "euro" {
		p.DiscountUnit = "percent"
	}
	if p.SkontoDays < 0 {
		p.SkontoDays = 0
	}
	if p.SkontoPercent < 0 {
		p.SkontoPercent = 0
	}
	if p.PaymentTermDays < 0 {
		p.PaymentTermDays = 0
	}
	if p.DiscountValue < 0 {
		p.DiscountValue = 0
	}

	cleanAddr := make([]CRMAddress, 0, len(p.Addresses))
	for _, a := range p.Addresses {
		a.Street = strings.TrimSpace(a.Street)
		a.PostalCode = strings.TrimSpace(a.PostalCode)
		a.City = strings.TrimSpace(a.City)
		a.Country = strings.ToUpper(strings.TrimSpace(a.Country))
		if a.Country == "" {
			a.Country = "DE"
		}
		if a.Kind == "" {
			a.Kind = "billing"
		}
		if a.Street == "" && a.PostalCode == "" && a.City == "" {
			continue
		}
		cleanAddr = append(cleanAddr, a)
	}
	p.Addresses = cleanAddr

	cleanChannels := func(src []CRMChannel, defLabel string) []CRMChannel {
		out := make([]CRMChannel, 0, len(src))
		for _, ch := range src {
			ch.Value = strings.TrimSpace(ch.Value)
			ch.Label = strings.TrimSpace(ch.Label)
			if ch.Label == "" {
				ch.Label = defLabel
			}
			if ch.Value == "" {
				continue
			}
			out = append(out, ch)
		}
		return out
	}
	p.Phones = cleanChannels(p.Phones, "work")
	p.Emails = cleanChannels(p.Emails, "work")
	p.Websites = cleanChannels(p.Websites, "work")

	cleanFields := make([]CRMCustomField, 0, len(p.CustomFields))
	for _, f := range p.CustomFields {
		f.Key = strings.TrimSpace(f.Key)
		f.Value = strings.TrimSpace(f.Value)
		if f.Key == "" && f.Value == "" {
			continue
		}
		cleanFields = append(cleanFields, f)
	}
	p.CustomFields = cleanFields

	cleanTags := make([]string, 0, len(p.Tags))
	seenTags := map[string]bool{}
	for _, t := range p.Tags {
		t = strings.TrimSpace(t)
		if t == "" || seenTags[strings.ToLower(t)] {
			continue
		}
		seenTags[strings.ToLower(t)] = true
		cleanTags = append(cleanTags, t)
	}
	p.Tags = cleanTags
}

// GetCRMDetails liefert das erweiterte Kundenprofil, Notizen und kundenindividuelle Artikelpreise.
func GetCRMDetails(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (CustomerCRMDetails, error) {
	cust, err := Get(ctx, tx, a, id)
	if err != nil {
		return CustomerCRMDetails{}, err
	}

	var rawProfile []byte
	var debtor, creditor string
	if err := tx.QueryRow(ctx, `
SELECT crm_profile, debtor_number, creditor_number
FROM customers
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&rawProfile, &debtor, &creditor); err != nil {
		return CustomerCRMDetails{}, err
	}

	prof := CRMProfile{
		CustomerType: "customer",
		ShowVATID:    true,
		DiscountUnit: "percent",
		Addresses:    []CRMAddress{},
		Phones:       []CRMChannel{},
		Emails:       []CRMChannel{},
		Websites:     []CRMChannel{},
		CustomFields: []CRMCustomField{},
		Tags:         []string{},
	}
	if len(rawProfile) > 0 && string(rawProfile) != "{}" {
		_ = json.Unmarshal(rawProfile, &prof)
	}
	prof.CustomerType = cust.CustomerType
	prof.DebtorNumber = debtor
	prof.CreditorNumber = creditor

	// Fallback-Synchronisation: Primärdaten als ersten Eintrag anzeigen, wenn Listen leer sind.
	if len(prof.Emails) == 0 && cust.Email != "" {
		prof.Emails = []CRMChannel{{Value: cust.Email, Label: "work"}}
	}
	if len(prof.Phones) == 0 && cust.Phone != "" {
		prof.Phones = []CRMChannel{{Value: cust.Phone, Label: "work"}}
	}
	if len(prof.Addresses) == 0 && (cust.Street != "" || cust.PostalCode != "" || cust.City != "") {
		prof.Addresses = []CRMAddress{{
			Kind:       "billing",
			Street:     cust.Street,
			PostalCode: cust.PostalCode,
			City:       cust.City,
			Country:    cust.Country,
		}}
	}
	normalizeCRMProfile(&prof)

	notes, err := ListCustomerNotes(ctx, tx, a, id, CustomerNotesTimelineLimit, nil)
	if err != nil {
		return CustomerCRMDetails{}, err
	}
	prices, err := ListCustomerPrices(ctx, tx, a, id)
	if err != nil {
		return CustomerCRMDetails{}, err
	}

	return CustomerCRMDetails{
		Customer: cust,
		Profile:  prof,
		Notes:    notes,
		Prices:   prices,
	}, nil
}

// UpdateCRMProfile aktualisiert das erweiterte Kundenprofil (inkl. optionaler Kernstammdaten).
func UpdateCRMProfile(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in CRMUpdateInput) (CustomerCRMDetails, error) {
	cust, err := Get(ctx, tx, a, id)
	if err != nil {
		return CustomerCRMDetails{}, err
	}
	if cust.ArchivedAt != nil {
		return CustomerCRMDetails{}, ErrArchived
	}

	prof := in.Profile
	normalizeCRMProfile(&prof)

	// Wenn der Kunde nicht fremdgeführt ist, Kernfelder (Name, Nr., primäre E-Mail/Telefon/Adresse, USt-ID) synchron halten.
	if !cust.Managed {
		next := cust.Input
		if in.Number != nil {
			next.Number = *in.Number
		}
		if in.Name != nil && cust.Kind == Organization {
			next.Name = *in.Name
		}
		if in.FirstName != nil && cust.Kind == Person {
			next.FirstName = *in.FirstName
		}
		if in.LastName != nil && cust.Kind == Person {
			next.LastName = *in.LastName
		}
		if in.Email != nil {
			next.Email = *in.Email
		} else if len(prof.Emails) > 0 {
			next.Email = prof.Emails[0].Value
		}
		if in.Phone != nil {
			next.Phone = *in.Phone
		} else if len(prof.Phones) > 0 {
			next.Phone = prof.Phones[0].Value
		}
		if in.Street != nil {
			next.Street = *in.Street
		} else if len(prof.Addresses) > 0 {
			next.Street = prof.Addresses[0].Street
		}
		if in.PostalCode != nil {
			next.PostalCode = *in.PostalCode
		} else if len(prof.Addresses) > 0 {
			next.PostalCode = prof.Addresses[0].PostalCode
		}
		if in.City != nil {
			next.City = *in.City
		} else if len(prof.Addresses) > 0 {
			next.City = prof.Addresses[0].City
		}
		if in.Country != nil {
			next.Country = *in.Country
		} else if len(prof.Addresses) > 0 {
			next.Country = prof.Addresses[0].Country
		}
		if in.VATID != nil && cust.Kind == Organization {
			next.VATID = *in.VATID
		}
		if in.LeitwegID != nil && cust.Kind == Organization {
			next.LeitwegID = *in.LeitwegID
		}
		if _, err := Update(ctx, tx, a, id, cust.Version, next); err != nil {
			return CustomerCRMDetails{}, err
		}
	}

	isVendor := prof.CustomerType == "supplier" || prof.CustomerType == "both"
	debtor := prof.DebtorNumber
	creditor := prof.CreditorNumber
	// Debtor/Creditor werden in eigenen Spalten gepflegt.
	storedProf := prof
	storedProf.DebtorNumber = ""
	storedProf.CreditorNumber = ""
	rawJSON, err := json.Marshal(storedProf)
	if err != nil {
		return CustomerCRMDetails{}, err
	}

	if _, err := tx.Exec(ctx, `
UPDATE customers
SET crm_profile = $3, debtor_number = $4, creditor_number = $5, is_vendor = $6, updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, rawJSON, debtor, creditor, isVendor); err != nil {
		return CustomerCRMDetails{}, err
	}

	_ = database.Audit(ctx, tx, a, "customer.profile_updated", "customer", id)
	return GetCRMDetails(ctx, tx, a, id)
}

const customerNoteColumns = `id, customer_id, author_name, body, created_at, kind, subject, occurred_at, contact_id, contact_name`

func scanCustomerNote(row pgx.Row) (n CustomerNote, err error) {
	err = row.Scan(&n.ID, &n.CustomerID, &n.AuthorName, &n.Body, &n.CreatedAt, &n.Kind, &n.Subject, &n.OccurredAt, &n.ContactID, &n.ContactName)
	return n, err
}

const CustomerNotesTimelineLimit = 200

func ListCustomerNotes(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, limit int, cursor *uuid.UUID) ([]CustomerNote, error) {
	sql := `
SELECT ` + customerNoteColumns + `
FROM customer_notes
WHERE tenant_id = $1 AND customer_id = $2`
	args := []any{a.TenantID, customerID, limit}
	if cursor != nil {
		sql += ` AND (coalesce(occurred_at, created_at), id) < (
  SELECT coalesce(occurred_at, created_at), id FROM customer_notes
  WHERE tenant_id = $1 AND customer_id = $2 AND id = $4
)`
		args = append(args, cursor)
	}
	rows, err := tx.Query(ctx, sql+` ORDER BY coalesce(occurred_at, created_at) DESC, id DESC LIMIT $3`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CustomerNote, error) {
		return scanCustomerNote(row)
	})
}

func validateCustomerNote(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in *CustomerNoteInput) (string, error) {
	in.Body = strings.TrimSpace(in.Body)
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Kind == "" {
		in.Kind = "note"
	}
	switch in.Kind {
	case "note", "call", "email", "meeting":
	default:
		return "", ValidationError{"kind": "Ungültige Kontaktart."}
	}
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 5000 {
		return "", ValidationError{"body": "Beschreibung erforderlich (max. 5.000 Zeichen)."}
	}
	if utf8.RuneCountInString(in.Subject) > 200 || (in.Kind != "note" && in.Subject == "") {
		return "", ValidationError{"subject": "Betreff erforderlich (max. 200 Zeichen)."}
	}
	if (in.Kind != "note" && in.OccurredAt == nil) || (in.OccurredAt != nil && (in.OccurredAt.Year() < 1900 || in.OccurredAt.After(time.Now()))) {
		return "", ValidationError{"occurredAt": "Bitte ein gültiges Datum in der Vergangenheit angeben."}
	}
	if in.ContactID == nil {
		return "", nil
	}
	var contactName string
	err := tx.QueryRow(ctx, `
SELECT concat_ws(' ', first_name, last_name)
FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 FOR KEY SHARE`,
		a.TenantID, customerID, in.ContactID).Scan(&contactName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ValidationError{"contactId": "Diese Person gehört nicht zum Kunden."}
	}
	return contactName, err
}

func lockCustomerForNote(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) error {
	var archived bool
	err := tx.QueryRow(ctx, `
SELECT archived_at IS NOT NULL OR gdpr_erased_at IS NOT NULL FROM customers
WHERE tenant_id = $1 AND id = $2 AND (source = 'sevdesk' OR NOT app_managed()) FOR SHARE`,
		a.TenantID, customerID).Scan(&archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if archived {
		return ErrArchived
	}
	return nil
}

func CreateCustomerNote(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in CustomerNoteInput) (CustomerNote, error) {
	if err := lockCustomerForNote(ctx, tx, a, customerID); err != nil {
		return CustomerNote{}, err
	}
	contactName, err := validateCustomerNote(ctx, tx, a, customerID, &in)
	if err != nil {
		return CustomerNote{}, err
	}
	var authorName string
	var authorID *uuid.UUID
	if a.UserID != uuid.Nil {
		authorID = &a.UserID
		_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&authorName)
	}
	if authorName == "" {
		authorName = "Mitarbeiter"
	}
	note, err := scanCustomerNote(tx.QueryRow(ctx, `
INSERT INTO customer_notes (tenant_id, customer_id, author_user_id, author_name, body, kind, subject, occurred_at, contact_id, contact_name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING `+customerNoteColumns,
		a.TenantID, customerID, authorID, authorName, in.Body, in.Kind, in.Subject, in.OccurredAt, in.ContactID, contactName))
	if err != nil {
		return CustomerNote{}, err
	}
	_ = database.Audit(ctx, tx, a, "customer.note_created", "customer", customerID)
	return note, nil
}

func UpdateCustomerNote(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, noteID uuid.UUID, in CustomerNoteInput) (CustomerNote, error) {
	if err := lockCustomerForNote(ctx, tx, a, customerID); err != nil {
		return CustomerNote{}, err
	}
	contactName, err := validateCustomerNote(ctx, tx, a, customerID, &in)
	if err != nil {
		return CustomerNote{}, err
	}
	note, err := scanCustomerNote(tx.QueryRow(ctx, `
UPDATE customer_notes SET kind = $4, subject = $5, body = $6, occurred_at = $7, contact_id = $8,
  contact_name = CASE WHEN contact_id IS NULL AND $8::uuid IS NULL THEN contact_name ELSE $9 END
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3
RETURNING `+customerNoteColumns,
		a.TenantID, customerID, noteID, in.Kind, in.Subject, in.Body, in.OccurredAt, in.ContactID, contactName))
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomerNote{}, ErrNotFound
	}
	return note, err
}

func DeleteCustomerNote(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, noteID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM customer_notes WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`,
		a.TenantID, customerID, noteID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func ListCustomerPrices(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) ([]CustomerPrice, error) {
	rows, err := tx.Query(ctx, `
SELECT cp.id, cp.customer_id, cp.article_id, a.number, a.name, a.unit, a.price_cents,
       cp.custom_price_cents, cp.note, cp.updated_at
FROM customer_prices cp
JOIN articles a ON a.tenant_id = cp.tenant_id AND a.id = cp.article_id
WHERE cp.tenant_id = $1 AND cp.customer_id = $2
ORDER BY a.name ASC`, a.TenantID, customerID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p CustomerPrice, err error) {
		err = row.Scan(&p.ID, &p.CustomerID, &p.ArticleID, &p.ArticleNumber, &p.ArticleName, &p.ArticleUnit,
			&p.StandardPriceCents, &p.CustomPriceCents, &p.Note, &p.UpdatedAt)
		return p, err
	})
	if items == nil {
		items = []CustomerPrice{}
	}
	return items, err
}

func UpsertCustomerPrice(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in CustomerPriceInput) (CustomerPrice, error) {
	if in.ArticleID == uuid.Nil {
		return CustomerPrice{}, ValidationError{"articleId": "Bitte einen Artikel auswählen."}
	}
	if in.CustomPriceCents < 0 {
		return CustomerPrice{}, ValidationError{"customPriceCents": "Preis darf nicht negativ sein."}
	}
	if _, err := Get(ctx, tx, a, customerID); err != nil {
		return CustomerPrice{}, err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO customer_prices (tenant_id, customer_id, article_id, custom_price_cents, note)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, customer_id, article_id)
DO UPDATE SET custom_price_cents = EXCLUDED.custom_price_cents, note = EXCLUDED.note, updated_at = now()
RETURNING id`,
		a.TenantID, customerID, in.ArticleID, in.CustomPriceCents, strings.TrimSpace(in.Note)).Scan(&id)
	if err != nil {
		return CustomerPrice{}, err
	}
	_ = database.Audit(ctx, tx, a, "customer.price_updated", "customer", customerID)
	var out CustomerPrice
	err = tx.QueryRow(ctx, `
SELECT cp.id, cp.customer_id, cp.article_id, a.number, a.name, a.unit, a.price_cents,
       cp.custom_price_cents, cp.note, cp.updated_at
FROM customer_prices cp
JOIN articles a ON a.tenant_id = cp.tenant_id AND a.id = cp.article_id
WHERE cp.tenant_id = $1 AND cp.id = $2`, a.TenantID, id).Scan(
		&out.ID, &out.CustomerID, &out.ArticleID, &out.ArticleNumber, &out.ArticleName, &out.ArticleUnit,
		&out.StandardPriceCents, &out.CustomPriceCents, &out.Note, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomerPrice{}, ErrNotFound
	}
	return out, err
}

func DeleteCustomerPrice(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, priceID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM customer_prices WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`,
		a.TenantID, customerID, priceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
