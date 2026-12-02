package billing

import (
	"context"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/jackc/pgx/v5"
)

type Profile struct {
	Name                             string               `json:"name"`
	Street                           string               `json:"street"`
	PostalCode                       string               `json:"postalCode"`
	City                             string               `json:"city"`
	VATID                            string               `json:"vatId"`
	TaxNumber                        string               `json:"taxNumber"`
	Contact                          string               `json:"contact"`
	Email                            string               `json:"email"`
	Phone                            string               `json:"phone"`
	IBAN                             string               `json:"iban"`
	CreditorID                       string               `json:"creditorId,omitempty"`
	TaxRegime                        string               `json:"taxRegime,omitempty"`
	EstimatedProfitTaxBps            *int                 `json:"estimatedProfitTaxBps,omitempty"`
	DefaultVATRate                   int64                `json:"defaultVatRate"`
	FoundedYear                      *int                 `json:"foundedYear,omitempty"`
	PriorYearExternalTurnoverCents   int64                `json:"priorYearExternalTurnoverCents,omitempty"`
	CurrentYearExternalTurnoverCents int64                `json:"currentYearExternalTurnoverCents,omitempty"`
	SmallBusinessAutoSwitchedAt      *string              `json:"smallBusinessAutoSwitchedAt,omitempty"`
	SmallBusinessAutoSwitchReason    string               `json:"smallBusinessAutoSwitchReason,omitempty"`
	SmallBusinessStatus              *SmallBusinessStatus `json:"smallBusinessStatus,omitempty"`
	ExemptionCertNumber              string               `json:"exemptionCertNumber,omitempty"`
	ExemptionValidUntil              *string              `json:"exemptionValidUntil,omitempty"`
	RegistryCourt                    string               `json:"registryCourt,omitempty"`
	CommercialRegisterNumber         string               `json:"commercialRegisterNumber,omitempty"`
	ProfitMethod                     string               `json:"profitMethod,omitempty"`    // eur | guv
	ChartOfAccounts                  string               `json:"chartOfAccounts,omitempty"` // SKR04 | SKR03
	PriceInputMode                   string               `json:"priceInputMode,omitempty"`  // net | gross
}

type invoiceParties struct {
	Seller       Profile         `json:"seller"`
	Buyer        customers.Input `json:"buyer"`
	BuyerName    string          `json:"buyerName"`
	BuyerContact string          `json:"buyerContact,omitempty"`
}

var (
	germanPostalCode = regexp.MustCompile(`^[0-9]{5}$`)
	taxNumber        = regexp.MustCompile(`^[0-9/ -]{8,30}$`)
	sepaIBAN         = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
)

func isAddress(email string) bool {
	_, domain, ok := strings.Cut(email, "@")
	if !ok {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(domain, ".")
}

func validIBAN(iban string) bool {
	if !sepaIBAN.MatchString(iban) || strings.HasPrefix(iban, "DE") && len(iban) != 22 {
		return false
	}
	remainder := 0
	for _, r := range iban[4:] + iban[:4] {
		if r >= '0' && r <= '9' {
			remainder = (remainder*10 + int(r-'0')) % 97
		} else {
			remainder = (remainder*100 + int(r-'A') + 10) % 97
		}
	}
	return remainder == 1
}

func GetProfile(ctx context.Context, tx pgx.Tx, a database.Actor) (*Profile, error) {
	p, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil || p == nil {
		return p, err
	}
	status, err := EvaluateSmallBusinessStatus(ctx, tx, a.TenantID, p, currentBerlinYear(), 0)
	if err != nil {
		return nil, err
	}
	if p.TaxRegime == TaxSmallBusiness && status.Exceeded {
		if err := persistAutoSwitchToStandard(ctx, tx, a, p, &status); err != nil {
			return nil, err
		}
	}
	p.SmallBusinessStatus = &status
	return p, nil
}

func SetProfile(ctx context.Context, tx pgx.Tx, a database.Actor, p Profile) (Profile, error) {
	v := customers.ValidationError{}
	for field, value := range map[string]*string{
		"name": &p.Name, "street": &p.Street, "postalCode": &p.PostalCode, "city": &p.City,
		"contact": &p.Contact, "email": &p.Email, "phone": &p.Phone, "vatId": &p.VATID,
		"taxNumber": &p.TaxNumber, "iban": &p.IBAN, "taxRegime": &p.TaxRegime,
		"registryCourt": &p.RegistryCourt, "commercialRegisterNumber": &p.CommercialRegisterNumber,
		"profitMethod": &p.ProfitMethod, "chartOfAccounts": &p.ChartOfAccounts, "priceInputMode": &p.PriceInputMode,
	} {
		*value = strings.TrimSpace(*value)
		if utf8.RuneCountInString(*value) > 200 || strings.ContainsFunc(*value, unicode.IsControl) {
			v[field] = "Höchstens 200 Zeichen ohne Steuerzeichen."
		}
	}
	p.VATID = strings.ToUpper(strings.ReplaceAll(p.VATID, " ", ""))
	p.IBAN = strings.ToUpper(strings.ReplaceAll(p.IBAN, " ", ""))
	if p.PostalCode != "" && !germanPostalCode.MatchString(p.PostalCode) {
		v["postalCode"] = "Gib eine fünfstellige deutsche Postleitzahl an."
	}
	if p.Email != "" && !isAddress(p.Email) {
		v["email"] = "Gib eine gültige E-Mail-Adresse an."
	}
	if p.VATID != "" && (!strings.HasPrefix(p.VATID, "DE") || !customers.ValidVATID(p.VATID)) {
		v["vatId"] = "Gib eine gültige deutsche USt-IdNr. an."
	}
	if p.TaxNumber != "" && !taxNumber.MatchString(p.TaxNumber) {
		v["taxNumber"] = "Gib eine gültige Steuernummer an."
	}
	if p.IBAN != "" && !validIBAN(p.IBAN) {
		v["iban"] = "Gib eine gültige IBAN an."
	}
	switch p.TaxRegime {
	case "", TaxStandard, TaxSmallBusiness:
	default:
		v["taxRegime"] = "Erlaubt sind Regelbesteuerung (standard) oder Kleinunternehmer (small_business)."
	}
	switch p.ProfitMethod {
	case "", "eur", "guv":
	default:
		v["profitMethod"] = "Erlaubt sind EÜR (eur) oder GuV (guv)."
	}
	p.ChartOfAccounts = strings.ToUpper(p.ChartOfAccounts)
	switch p.ChartOfAccounts {
	case "", "SKR03", "SKR04":
	default:
		v["chartOfAccounts"] = "Erlaubt sind SKR03 oder SKR04."
	}
	switch p.PriceInputMode {
	case "", "net", "gross":
	default:
		v["priceInputMode"] = "Erlaubt sind Netto (net) oder Brutto (gross)."
	}
	switch p.DefaultVATRate {
	case 0, 700, 1900:
	default:
		v["defaultVatRate"] = "Erlaubt sind 0 %, 7 % oder 19 %."
	}
	if p.EstimatedProfitTaxBps != nil && (*p.EstimatedProfitTaxBps < 0 || *p.EstimatedProfitTaxBps > 10_000) {
		v["estimatedProfitTaxRate"] = "Gib einen Prozentsatz zwischen 0 und 100 an."
	}
	if p.FoundedYear != nil && (*p.FoundedYear < 1900 || *p.FoundedYear > 2100) {
		v["foundedYear"] = "Gib ein gültiges Gründungsjahr an."
	}
	if p.PriorYearExternalTurnoverCents < 0 {
		v["priorYearExternalTurnoverCents"] = "Umsatz darf nicht negativ sein."
	}
	if p.CurrentYearExternalTurnoverCents < 0 {
		v["currentYearExternalTurnoverCents"] = "Umsatz darf nicht negativ sein."
	}
	if len(v) > 0 {
		return Profile{}, v
	}

	// Ältere Clients und andere Einstellungsformulare können die Schätzung auslassen.
	if p.EstimatedProfitTaxBps == nil {
		var existing *Profile
		if err := tx.QueryRow(ctx, `SELECT billing_profile FROM tenants WHERE id = $1 FOR UPDATE`, a.TenantID).Scan(&existing); err != nil {
			return Profile{}, err
		}
		if existing != nil {
			p.EstimatedProfitTaxBps = existing.EstimatedProfitTaxBps
		}
	}

	if p.TaxRegime == TaxSmallBusiness {
		p.DefaultVATRate = 0
	} else if p.TaxRegime == TaxStandard && p.DefaultVATRate == 0 {
		p.DefaultVATRate = 1900
	}
	p.SmallBusinessAutoSwitchedAt = nil
	p.SmallBusinessAutoSwitchReason = ""
	p.SmallBusinessStatus = nil

	status, err := EvaluateSmallBusinessStatus(ctx, tx, a.TenantID, &p, currentBerlinYear(), 0)
	if err != nil {
		return Profile{}, err
	}
	if p.TaxRegime == TaxSmallBusiness && status.Exceeded {
		if err := persistAutoSwitchToStandard(ctx, tx, a, &p, &status); err != nil {
			return Profile{}, err
		}
		p.SmallBusinessStatus = &status
		return p, database.Audit(ctx, tx, a, "billing.profile_updated", "tenant", a.TenantID)
	}

	if _, err := tx.Exec(ctx, `UPDATE tenants SET billing_profile = $2 WHERE id = $1`, a.TenantID, p); err != nil {
		return Profile{}, err
	}
	p.SmallBusinessStatus = &status
	return p, database.Audit(ctx, tx, a, "billing.profile_updated", "tenant", a.TenantID)
}

// SetEstimatedProfitTax speichert nur den Planungssatz und lässt die Rechnungsstammdaten stehen.
func SetEstimatedProfitTax(ctx context.Context, tx pgx.Tx, a database.Actor, bps *int) error {
	if bps == nil || *bps < 0 || *bps > 10_000 {
		return customers.ValidationError{"estimatedProfitTaxRate": "Gib einen Prozentsatz zwischen 0 und 100 an."}
	}
	if _, err := tx.Exec(ctx, `
UPDATE tenants
SET billing_profile = jsonb_set(COALESCE(NULLIF(billing_profile, 'null'::jsonb), '{}'::jsonb),
                                '{estimatedProfitTaxBps}', to_jsonb($2::int))
WHERE id = $1`, a.TenantID, *bps); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "billing.profit_tax_updated", "tenant", a.TenantID)
}

func snapshotParties(ctx context.Context, tx pgx.Tx, a database.Actor, buyer customers.Customer) (*invoiceParties, error) {
	profile, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil || profile == nil {
		return nil, err
	}
	seller := *profile
	seller.SmallBusinessStatus = nil
	b := buyer.Input
	if b.Street == "" || b.PostalCode == "" || b.City == "" || b.Country == "" || !isAddress(b.Email) {
		return nil, ErrInvoiceBuyerIncomplete
	}
	return &invoiceParties{Seller: seller, Buyer: customers.Input{
		Number: b.Number, Email: b.Email, Street: b.Street, PostalCode: b.PostalCode, City: b.City, Country: b.Country,
		VATID: b.VATID, LeitwegID: b.LeitwegID,
	}, BuyerName: buyer.DisplayName, BuyerContact: buyer.PrimaryContact}, nil
}
