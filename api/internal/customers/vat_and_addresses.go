package customers

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

var vatPatterns = map[string]*regexp.Regexp{
	"AT": regexp.MustCompile(`^ATU[0-9]{8}$`),
	"BE": regexp.MustCompile(`^BE[01][0-9]{9}$`),
	"BG": regexp.MustCompile(`^BG[0-9]{9,10}$`),
	"CH": regexp.MustCompile(`^CHE[0-9]{9}(MWST|TVA|IVA)?$`),
	"CY": regexp.MustCompile(`^CY[0-9]{8}[A-Z]$`),
	"CZ": regexp.MustCompile(`^CZ[0-9]{8,10}$`),
	"DE": regexp.MustCompile(`^DE[0-9]{9}$`),
	"DK": regexp.MustCompile(`^DK[0-9]{8}$`),
	"EE": regexp.MustCompile(`^EE[0-9]{9}$`),
	"EL": regexp.MustCompile(`^EL[0-9]{9}$`),
	"ES": regexp.MustCompile(`^ES[A-Z0-9][0-9]{7}[A-Z0-9]$`),
	"FI": regexp.MustCompile(`^FI[0-9]{8}$`),
	"FR": regexp.MustCompile(`^FR[A-HJ-NP-Z0-9]{2}[0-9]{9}$`),
	"HR": regexp.MustCompile(`^HR[0-9]{11}$`),
	"HU": regexp.MustCompile(`^HU[0-9]{8}$`),
	"IE": regexp.MustCompile(`^IE([0-9]{7}[A-Z]{1,2}|[0-9][A-Z+*][0-9]{5}[A-Z])$`),
	"IT": regexp.MustCompile(`^IT[0-9]{11}$`),
	"LT": regexp.MustCompile(`^LT([0-9]{9}|[0-9]{12})$`),
	"LU": regexp.MustCompile(`^LU[0-9]{8}$`),
	"LV": regexp.MustCompile(`^LV[0-9]{11}$`),
	"MT": regexp.MustCompile(`^MT[0-9]{8}$`),
	"NL": regexp.MustCompile(`^NL[0-9]{9}B[0-9]{2}$`),
	"PL": regexp.MustCompile(`^PL[0-9]{10}$`),
	"PT": regexp.MustCompile(`^PT[0-9]{9}$`),
	"RO": regexp.MustCompile(`^RO[0-9]{2,10}$`),
	"SE": regexp.MustCompile(`^SE[0-9]{12}$`),
	"SI": regexp.MustCompile(`^SI[0-9]{8}$`),
	"SK": regexp.MustCompile(`^SK[0-9]{10}$`),
}

// ValidVATID prüft das länderspezifische Format europäischer USt-IdNr. (inkl. CH).
func ValidVATID(vat string) bool {
	if len(vat) < 4 {
		return false
	}
	re, ok := vatPatterns[vat[:2]]
	if !ok {
		return false
	}
	return re.MatchString(vat)
}

type AddressInput struct {
	Label      string `json:"label"`
	Kind       string `json:"kind"`
	Street     string `json:"street"`
	PostalCode string `json:"postalCode"`
	City       string `json:"city"`
	Country    string `json:"country"`
}

type Address struct {
	ID         uuid.UUID `json:"id"`
	CustomerID uuid.UUID `json:"customerId"`
	AddressInput
	CreatedAt time.Time `json:"createdAt"`
}

type AddressList struct {
	Items []Address `json:"items"`
}

func ListAddresses(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (AddressList, error) {
	if _, err := Get(ctx, tx, a, customerID); err != nil {
		return AddressList{}, err
	}
	rows, err := tx.Query(ctx, `
SELECT id, customer_id, label, kind, street, postal_code, city, country, created_at
FROM customer_addresses
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY created_at, id`, a.TenantID, customerID)
	if err != nil {
		return AddressList{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (addr Address, err error) {
		err = row.Scan(&addr.ID, &addr.CustomerID, &addr.Label, &addr.Kind, &addr.Street, &addr.PostalCode, &addr.City, &addr.Country, &addr.CreatedAt)
		return addr, err
	})
	if err != nil {
		return AddressList{}, err
	}
	if items == nil {
		items = []Address{}
	}
	return AddressList{Items: items}, nil
}

func CreateAddress(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in AddressInput) (Address, error) {
	trim(&in.Label, &in.Kind, &in.Street, &in.PostalCode, &in.City, &in.Country)
	in.Country = strings.ToUpper(in.Country)
	if in.Country == "" {
		in.Country = "DE"
	}
	if in.Kind == "" {
		in.Kind = "other"
	}
	v := ValidationError{}
	required(v, "label", in.Label)
	checkText(v, map[string]string{
		"label": in.Label, "street": in.Street, "postalCode": in.PostalCode, "city": in.City,
	})
	if !country.MatchString(in.Country) {
		v["country"] = "Zweistelliger Ländercode erwartet."
	}
	switch in.Kind {
	case "billing", "shipping", "site", "other":
	default:
		v["kind"] = "Ungültige Adressart."
	}
	if len(v) > 0 {
		return Address{}, v
	}
	if _, err := Lock(ctx, tx, a, customerID); err != nil {
		return Address{}, err
	}
	current, err := Get(ctx, tx, a, customerID)
	if err != nil {
		return Address{}, err
	}
	if current.Managed {
		return Address{}, ErrManaged
	}
	var addr Address
	err = tx.QueryRow(ctx, `
INSERT INTO customer_addresses (tenant_id, customer_id, label, kind, street, postal_code, city, country)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, customer_id, label, kind, street, postal_code, city, country, created_at`,
		a.TenantID, customerID, in.Label, in.Kind, in.Street, in.PostalCode, in.City, in.Country).
		Scan(&addr.ID, &addr.CustomerID, &addr.Label, &addr.Kind, &addr.Street, &addr.PostalCode, &addr.City, &addr.Country, &addr.CreatedAt)
	if err != nil {
		return Address{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer_address.created", "customer_address", addr.ID); err != nil {
		return Address{}, err
	}
	return addr, nil
}

func DeleteAddress(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, id uuid.UUID) (Address, error) {
	if _, err := Lock(ctx, tx, a, customerID); err != nil {
		return Address{}, err
	}
	current, err := Get(ctx, tx, a, customerID)
	if err != nil {
		return Address{}, err
	}
	if current.Managed {
		return Address{}, ErrManaged
	}
	var addr Address
	err = tx.QueryRow(ctx, `
DELETE FROM customer_addresses
WHERE tenant_id = $1 AND customer_id = $2 AND id = $3
RETURNING id, customer_id, label, kind, street, postal_code, city, country, created_at`,
		a.TenantID, customerID, id).
		Scan(&addr.ID, &addr.CustomerID, &addr.Label, &addr.Kind, &addr.Street, &addr.PostalCode, &addr.City, &addr.Country, &addr.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Address{}, ErrNotFound
	}
	if err != nil {
		return Address{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer_address.deleted", "customer_address", addr.ID); err != nil {
		return Address{}, err
	}
	return addr, nil
}
