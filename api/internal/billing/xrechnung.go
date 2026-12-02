package billing

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// electronicInvoice bündelt die fachlich geprüften Rechnungsdaten für UBL 2.1 (XRechnung)
// und UN/CEFACT CII (ZUGFeRD 2.3 / Factur-X EN 16931).
type electronicInvoice struct {
	Invoice         Invoice
	Parties         invoiceParties
	Stationery      pdfstyle.Stationery
	TaxRegime       string
	TypeCode        string
	IsCreditNote    bool
	BuyerReference  string
	ReferenceNumber string
	ReferenceDate   string
	Lines           []electronicLine
	TaxSubtotals    []electronicTaxSubtotal
	NetCents        int64
	TaxCents        int64
	GrossCents      int64
	PaidCents       int64
	PayableCents    int64
}

type electronicLine struct {
	ID            string
	Name          string
	Description   string
	Unit          string
	QuantityMilli int64
	PriceCents    int64
	DiscountCents int64
	NetCents      int64
	TaxRate       int64
	CategoryCode  string
}

type electronicTaxSubtotal struct {
	Rate         int64
	BaseCents    int64
	TaxCents     int64
	CategoryCode string
	ReasonCode   string
	Reason       string
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func vatCategorySpec(regime string, rate int64) (code, reasonCode, reason string) {
	switch regime {
	case TaxSmallBusiness:
		return "E", "", pdfstyle.SmallBusinessTaxNote
	case TaxReverseCharge, TaxEUB2B:
		return "AE", "VATEX-EU-AE", "Steuerschuldnerschaft des Leistungsempfängers"
	default:
		if rate == 0 {
			return "Z", "", ""
		}
		return "S", "", ""
	}
}

func loadElectronicInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (electronicInvoice, error) {
	inv, err := GetInvoice(ctx, tx, a, id)
	if err != nil {
		return electronicInvoice{}, err
	}
	var (
		parties       *invoiceParties
		taxRegime     string
		cancelledID   uuid.NullUUID
		refNumber     *string
		refDate       *string
		origTaxRegime *string
	)
	if err := tx.QueryRow(ctx, `
SELECT i.electronic_data, i.tax_regime, i.cancelled_invoice_id,
       o.number, to_char(o.invoice_date, 'YYYY-MM-DD'), o.tax_regime
FROM invoices i
LEFT JOIN invoices o ON o.tenant_id = i.tenant_id AND o.id = i.cancelled_invoice_id
WHERE i.tenant_id = $1 AND i.id = $2`, a.TenantID, id).
		Scan(&parties, &taxRegime, &cancelledID, &refNumber, &refDate, &origTaxRegime); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return electronicInvoice{}, customers.ErrNotFound
		}
		return electronicInvoice{}, err
	}
	if parties == nil {
		cust, err := customers.Get(ctx, tx, a, inv.CustomerID)
		if err != nil {
			return electronicInvoice{}, err
		}
		parties = &invoiceParties{Buyer: cust.Input, BuyerName: cust.DisplayName, BuyerContact: cust.PrimaryContact}
		if err := tx.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, a.TenantID).Scan(&parties.Seller.Name); err != nil {
			return electronicInvoice{}, err
		}
	}
	if inv.Type == "cancellation" && taxRegime == TaxStandard && origTaxRegime != nil && *origTaxRegime != "" {
		taxRegime = *origTaxRegime
	}

	typeCode := "380"
	isCreditNote := false
	switch inv.Type {
	case "advance":
		typeCode = "386"
	case "partial", "installment":
		typeCode = "326"
	case "cancellation", "credit_note":
		typeCode = "381"
		isCreditNote = true
	}

	buyerRef := parties.Buyer.LeitwegID
	if buyerRef == "" {
		buyerRef = strings.TrimSpace(inv.ExternalReference)
	}
	if buyerRef == "" {
		buyerRef = parties.Buyer.Number
	}
	if buyerRef == "" {
		buyerRef = parties.BuyerName
	}

	// EN 16931 (BR-27): Bei Gutschriften und Stornos (Typ 381) sind Artikelpreis (BT-146)
	// sowie Positions-, Steuer- und Gesamtsummen als positive Beträge auszuweisen.
	sign := int64(1)
	if isCreditNote {
		sign = -1
	}
	normalize := func(v int64) int64 {
		if isCreditNote {
			return absInt64(v)
		}
		return v
	}
	_ = sign

	lines := make([]electronicLine, 0, len(inv.Items))
	taxBases := map[int64]int64{}
	lineNo := 0
	for _, it := range inv.Items {
		if it.Optional {
			continue
		}
		lineNo++
		lineNet := normalize(it.NetCents)
		linePrice := absInt64(it.PriceCents)

		catCode, _, _ := vatCategorySpec(taxRegime, it.TaxRate)
		lines = append(lines, electronicLine{
			ID:            strconv.Itoa(lineNo),
			Name:          it.Name,
			Description:   it.Text,
			Unit:          it.Unit,
			QuantityMilli: absInt64(it.QuantityMilli),
			PriceCents:    linePrice,
			DiscountCents: it.DiscountCents + it.InvoiceDiscountCents,
			NetCents:      lineNet,
			TaxRate:       it.TaxRate,
			CategoryCode:  catCode,
		})
		taxBases[it.TaxRate] += lineNet
	}
	rates := make([]int64, 0, len(taxBases))
	for rate := range taxBases {
		rates = append(rates, rate)
	}
	sort.Slice(rates, func(i, j int) bool { return rates[i] < rates[j] })

	subtotals := make([]electronicTaxSubtotal, 0, len(rates))
	for _, rate := range rates {
		base := taxBases[rate]
		vat := taxOn(base, rate)
		if base < 0 {
			vat = -taxOn(-base, rate)
		}
		code, reasonCode, reason := vatCategorySpec(taxRegime, rate)
		subtotals = append(subtotals, electronicTaxSubtotal{
			Rate:         rate,
			BaseCents:    base,
			TaxCents:     vat,
			CategoryCode: code,
			ReasonCode:   reasonCode,
			Reason:       reason,
		})
	}

	netCents := normalize(inv.NetCents)
	taxCents := normalize(inv.TaxCents)
	grossCents := normalize(inv.GrossCents)
	paidCents := inv.PaidCents
	if !isCreditNote && inv.FinalSettlement != nil && inv.FinalSettlement.DeductedGrossCents > 0 {
		paidCents += inv.FinalSettlement.DeductedGrossCents
	}
	if isCreditNote {
		paidCents = 0
	}
	payableCents := grossCents - paidCents

	doc := electronicInvoice{
		Invoice:        inv,
		Parties:        *parties,
		Stationery:     pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID),
		TaxRegime:      taxRegime,
		TypeCode:       typeCode,
		IsCreditNote:   isCreditNote,
		BuyerReference: buyerRef,
		Lines:          lines,
		TaxSubtotals:   subtotals,
		NetCents:       netCents,
		TaxCents:       taxCents,
		GrossCents:     grossCents,
		PaidCents:      paidCents,
		PayableCents:   payableCents,
	}
	if cancelledID.Valid && refNumber != nil {
		doc.ReferenceNumber = *refNumber
		if refDate != nil {
			doc.ReferenceDate = *refDate
		}
	}
	return doc, nil
}

type ublInvoice struct {
	XMLName            xml.Name         `xml:"ubl:Invoice"`
	XMLNSUBL           string           `xml:"xmlns:ubl,attr"`
	XMLNSCAC           string           `xml:"xmlns:cac,attr"`
	XMLNSCBC           string           `xml:"xmlns:cbc,attr"`
	CustomizationID    string           `xml:"cbc:CustomizationID"`
	ProfileID          string           `xml:"cbc:ProfileID"`
	ID                 string           `xml:"cbc:ID"`
	IssueDate          string           `xml:"cbc:IssueDate"`
	DueDate            string           `xml:"cbc:DueDate,omitempty"`
	InvoiceTypeCode    string           `xml:"cbc:InvoiceTypeCode"`
	TaxPointDate       *string          `xml:"cbc:TaxPointDate,omitempty"`
	DocumentCurrency   string           `xml:"cbc:DocumentCurrencyCode"`
	BuyerReference     string           `xml:"cbc:BuyerReference"`
	BillingReference   *ublBillingRef   `xml:"cac:BillingReference,omitempty"`
	SupplierParty      ublPartyWrapper  `xml:"cac:AccountingSupplierParty"`
	CustomerParty      ublPartyWrapper  `xml:"cac:AccountingCustomerParty"`
	Delivery           *ublDelivery     `xml:"cac:Delivery,omitempty"`
	PaymentMeans       *ublPayment      `xml:"cac:PaymentMeans,omitempty"`
	PaymentTerms       *ublPaymentTerms `xml:"cac:PaymentTerms,omitempty"`
	TaxTotal           ublTaxTotal      `xml:"cac:TaxTotal"`
	LegalMonetaryTotal ublMonetaryTotal `xml:"cac:LegalMonetaryTotal"`
	Lines              []ublInvoiceLine `xml:"cac:InvoiceLine"`
}

type ublCreditNote struct {
	XMLName            xml.Name            `xml:"cn:CreditNote"`
	XMLNSCN            string              `xml:"xmlns:cn,attr"`
	XMLNSCAC           string              `xml:"xmlns:cac,attr"`
	XMLNSCBC           string              `xml:"xmlns:cbc,attr"`
	CustomizationID    string              `xml:"cbc:CustomizationID"`
	ProfileID          string              `xml:"cbc:ProfileID"`
	ID                 string              `xml:"cbc:ID"`
	IssueDate          string              `xml:"cbc:IssueDate"`
	CreditNoteTypeCode string              `xml:"cbc:CreditNoteTypeCode"`
	TaxPointDate       *string             `xml:"cbc:TaxPointDate,omitempty"`
	DocumentCurrency   string              `xml:"cbc:DocumentCurrencyCode"`
	BuyerReference     string              `xml:"cbc:BuyerReference"`
	BillingReference   *ublBillingRef      `xml:"cac:BillingReference,omitempty"`
	SupplierParty      ublPartyWrapper     `xml:"cac:AccountingSupplierParty"`
	CustomerParty      ublPartyWrapper     `xml:"cac:AccountingCustomerParty"`
	Delivery           *ublDelivery        `xml:"cac:Delivery,omitempty"`
	PaymentMeans       *ublPayment         `xml:"cac:PaymentMeans,omitempty"`
	PaymentTerms       *ublPaymentTerms    `xml:"cac:PaymentTerms,omitempty"`
	TaxTotal           ublTaxTotal         `xml:"cac:TaxTotal"`
	LegalMonetaryTotal ublMonetaryTotal    `xml:"cac:LegalMonetaryTotal"`
	Lines              []ublCreditNoteLine `xml:"cac:CreditNoteLine"`
}

type ublBillingRef struct {
	InvoiceDocRef ublInvoiceDocRef `xml:"cac:InvoiceDocumentReference"`
}

type ublInvoiceDocRef struct {
	ID        string `xml:"cbc:ID"`
	IssueDate string `xml:"cbc:IssueDate,omitempty"`
}

type ublDelivery struct {
	ActualDeliveryDate string `xml:"cbc:ActualDeliveryDate"`
}

type ublPartyWrapper struct {
	Party ublParty `xml:"cac:Party"`
}

type ublParty struct {
	Endpoint   *ublEndpoint        `xml:"cbc:EndpointID,omitempty"`
	Identifier *ublPartyIdentifier `xml:"cac:PartyIdentification,omitempty"`
	Address    *ublAddress         `xml:"cac:PostalAddress,omitempty"`
	Taxes      []ublPartyTax       `xml:"cac:PartyTaxScheme"`
	Legal      ublLegalName        `xml:"cac:PartyLegalEntity"`
	Contact    *ublContact         `xml:"cac:Contact,omitempty"`
}

type ublEndpoint struct {
	Scheme string `xml:"schemeID,attr"`
	Value  string `xml:",chardata"`
}

type ublPartyIdentifier struct {
	ID string `xml:"cbc:ID"`
}

type ublLegalName struct {
	Name string `xml:"cbc:RegistrationName"`
}

type ublContact struct {
	Name  string `xml:"cbc:Name"`
	Phone string `xml:"cbc:Telephone"`
	Email string `xml:"cbc:ElectronicMail"`
}

type ublPayment struct {
	Code      string              `xml:"cbc:PaymentMeansCode"`
	Reference string              `xml:"cbc:PaymentID"`
	Account   *ublPartyIdentifier `xml:"cac:PayeeFinancialAccount,omitempty"`
}

type ublPaymentTerms struct {
	Note string `xml:"cbc:Note"`
}

type ublAddress struct {
	Street     string `xml:"cbc:StreetName,omitempty"`
	City       string `xml:"cbc:CityName,omitempty"`
	PostalCode string `xml:"cbc:PostalZone,omitempty"`
	Country    struct {
		Code string `xml:"cbc:IdentificationCode"`
	} `xml:"cac:Country"`
}

type ublPartyTax struct {
	CompanyID string             `xml:"cbc:CompanyID"`
	TaxScheme ublPartyIdentifier `xml:"cac:TaxScheme"`
}

type ublAmount struct {
	Currency string `xml:"currencyID,attr"`
	Value    string `xml:",chardata"`
}

type ublQuantity struct {
	UnitCode string `xml:"unitCode,attr"`
	Value    string `xml:",chardata"`
}

type ublTaxTotal struct {
	TaxAmount ublAmount        `xml:"cbc:TaxAmount"`
	Subtotals []ublTaxSubtotal `xml:"cac:TaxSubtotal"`
}

type ublTaxCategory struct {
	ID         string             `xml:"cbc:ID"`
	Percent    string             `xml:"cbc:Percent"`
	ReasonCode string             `xml:"cbc:TaxExemptionReasonCode,omitempty"`
	Reason     string             `xml:"cbc:TaxExemptionReason,omitempty"`
	Scheme     ublPartyIdentifier `xml:"cac:TaxScheme"`
}

type ublTaxSubtotal struct {
	Base     ublAmount      `xml:"cbc:TaxableAmount"`
	Tax      ublAmount      `xml:"cbc:TaxAmount"`
	Category ublTaxCategory `xml:"cac:TaxCategory"`
}

type ublMonetaryTotal struct {
	LineExtensionAmount ublAmount  `xml:"cbc:LineExtensionAmount"`
	TaxExclusiveAmount  ublAmount  `xml:"cbc:TaxExclusiveAmount"`
	TaxInclusiveAmount  ublAmount  `xml:"cbc:TaxInclusiveAmount"`
	PrepaidAmount       *ublAmount `xml:"cbc:PrepaidAmount,omitempty"`
	PayableAmount       ublAmount  `xml:"cbc:PayableAmount"`
}

type ublItem struct {
	Description string         `xml:"cbc:Description,omitempty"`
	Name        string         `xml:"cbc:Name"`
	Category    ublTaxCategory `xml:"cac:ClassifiedTaxCategory"`
}

type ublPrice struct {
	PriceAmount ublAmount `xml:"cbc:PriceAmount"`
}

type ublLineAllowance struct {
	ChargeIndicator bool      `xml:"cbc:ChargeIndicator"`
	Reason          string    `xml:"cbc:AllowanceChargeReason"`
	Amount          ublAmount `xml:"cbc:Amount"`
}

func ublDiscount(cents int64, amount func(int64) ublAmount) *ublLineAllowance {
	if cents == 0 {
		return nil
	}
	return &ublLineAllowance{Reason: "Rabatt", Amount: amount(cents)}
}

type ublInvoiceLine struct {
	ID                  string            `xml:"cbc:ID"`
	InvoicedQuantity    ublQuantity       `xml:"cbc:InvoicedQuantity"`
	LineExtensionAmount ublAmount         `xml:"cbc:LineExtensionAmount"`
	Allowance           *ublLineAllowance `xml:"cac:AllowanceCharge,omitempty"`
	Item                ublItem           `xml:"cac:Item"`
	Price               ublPrice          `xml:"cac:Price"`
}

type ublCreditNoteLine struct {
	ID                  string            `xml:"cbc:ID"`
	CreditedQuantity    ublQuantity       `xml:"cbc:CreditedQuantity"`
	LineExtensionAmount ublAmount         `xml:"cbc:LineExtensionAmount"`
	Allowance           *ublLineAllowance `xml:"cac:AllowanceCharge,omitempty"`
	Item                ublItem           `xml:"cac:Item"`
	Price               ublPrice          `xml:"cac:Price"`
}

func postalAddress(street, city, postalCode, country string) *ublAddress {
	address := &ublAddress{Street: street, City: city, PostalCode: postalCode}
	address.Country.Code = country
	return address
}

func formatCentsDecimal(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func marshalXRechnungUBL(e electronicInvoice) ([]byte, error) {
	inv := e.Invoice
	s, b := e.Parties.Seller, e.Parties.Buyer
	seller := ublParty{Legal: ublLegalName{s.Name}}
	if s.Email != "" {
		seller.Endpoint = &ublEndpoint{Scheme: "EM", Value: s.Email}
		seller.Address = postalAddress(s.Street, s.City, s.PostalCode, "DE")
		seller.Contact = &ublContact{Name: s.Contact, Phone: s.Phone, Email: s.Email}
	}
	if s.VATID != "" {
		seller.Taxes = append(seller.Taxes, ublPartyTax{s.VATID, ublPartyIdentifier{"VAT"}})
	}
	if s.TaxNumber != "" {
		seller.Taxes = append(seller.Taxes, ublPartyTax{s.TaxNumber, ublPartyIdentifier{"FC"}})
		if s.VATID == "" {
			seller.Identifier = &ublPartyIdentifier{s.TaxNumber}
		}
	}
	buyer := ublParty{Legal: ublLegalName{e.Parties.BuyerName}, Address: postalAddress(b.Street, b.City, b.PostalCode, b.Country)}
	if b.Email != "" {
		buyer.Endpoint = &ublEndpoint{Scheme: "EM", Value: b.Email}
	}
	if b.VATID != "" {
		buyer.Taxes = []ublPartyTax{{b.VATID, ublPartyIdentifier{"VAT"}}}
	}

	amount := func(cents int64) ublAmount {
		return ublAmount{Currency: inv.Currency, Value: formatCentsDecimal(cents)}
	}
	tax := ublTaxTotal{TaxAmount: amount(e.TaxCents)}
	for _, sub := range e.TaxSubtotals {
		tax.Subtotals = append(tax.Subtotals, ublTaxSubtotal{
			Base: amount(sub.BaseCents),
			Tax:  amount(sub.TaxCents),
			Category: ublTaxCategory{
				ID:         sub.CategoryCode,
				Percent:    formatCentsDecimal(sub.Rate),
				ReasonCode: sub.ReasonCode,
				Reason:     sub.Reason,
				Scheme:     ublPartyIdentifier{"VAT"},
			},
		})
	}
	totals := ublMonetaryTotal{
		LineExtensionAmount: amount(e.NetCents),
		TaxExclusiveAmount:  amount(e.NetCents),
		TaxInclusiveAmount:  amount(e.GrossCents),
		PayableAmount:       amount(e.PayableCents),
	}
	if e.PaidCents > 0 {
		prepaid := amount(e.PaidCents)
		totals.PrepaidAmount = &prepaid
	}

	var billingRef *ublBillingRef
	if e.ReferenceNumber != "" {
		billingRef = &ublBillingRef{InvoiceDocRef: ublInvoiceDocRef{
			ID:        e.ReferenceNumber,
			IssueDate: e.ReferenceDate,
		}}
	}
	var delivery *ublDelivery
	if inv.ServiceDate != nil {
		delivery = &ublDelivery{ActualDeliveryDate: *inv.ServiceDate}
	}
	var paymentMeans *ublPayment
	var paymentTerms *ublPaymentTerms
	if inv.SubscriptionInvoice && !inv.SEPATransferAllowed {
		paymentMeans = &ublPayment{Code: "68", Reference: inv.Number}
		paymentTerms = &ublPaymentTerms{Note: "Bitte online im Kundenportal bezahlen."}
	} else if s.IBAN != "" {
		paymentMeans = &ublPayment{Code: "58", Reference: inv.Number, Account: &ublPartyIdentifier{s.IBAN}}
		if !e.IsCreditNote && inv.DueDate == nil && e.PayableCents > 0 {
			paymentTerms = &ublPaymentTerms{Note: "Zahlbar ohne Abzug."}
		}
	}

	var (
		raw []byte
		err error
	)
	if e.IsCreditNote {
		lines := make([]ublCreditNoteLine, 0, len(e.Lines))
		for _, l := range e.Lines {
			lines = append(lines, ublCreditNoteLine{
				ID: l.ID,
				CreditedQuantity: ublQuantity{
					UnitCode: "C62",
					Value:    fmt.Sprintf("%.3f", float64(l.QuantityMilli)/1000.0),
				},
				LineExtensionAmount: amount(l.NetCents),
				Allowance:           ublDiscount(l.DiscountCents, amount),
				Item: ublItem{
					Name:        l.Name,
					Description: l.Description,
					Category: ublTaxCategory{
						ID:      l.CategoryCode,
						Percent: formatCentsDecimal(l.TaxRate),
						Scheme:  ublPartyIdentifier{"VAT"},
					},
				},
				Price: ublPrice{PriceAmount: amount(l.PriceCents)},
			})
		}
		doc := ublCreditNote{
			XMLNSCN:            "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2",
			XMLNSCAC:           "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2",
			XMLNSCBC:           "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2",
			CustomizationID:    "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0",
			ProfileID:          "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0",
			ID:                 inv.Number,
			IssueDate:          inv.Date,
			CreditNoteTypeCode: e.TypeCode,
			TaxPointDate:       inv.AdvanceReceivedOn,
			DocumentCurrency:   inv.Currency,
			BuyerReference:     e.BuyerReference,
			BillingReference:   billingRef,
			SupplierParty:      ublPartyWrapper{Party: seller},
			CustomerParty:      ublPartyWrapper{Party: buyer},
			Delivery:           delivery,
			PaymentMeans:       paymentMeans,
			PaymentTerms:       paymentTerms,
			TaxTotal:           tax,
			LegalMonetaryTotal: totals,
			Lines:              lines,
		}
		raw, err = xml.MarshalIndent(doc, "", "  ")
	} else {
		lines := make([]ublInvoiceLine, 0, len(e.Lines))
		for _, l := range e.Lines {
			lines = append(lines, ublInvoiceLine{
				ID: l.ID,
				InvoicedQuantity: ublQuantity{
					UnitCode: "C62",
					Value:    fmt.Sprintf("%.3f", float64(l.QuantityMilli)/1000.0),
				},
				LineExtensionAmount: amount(l.NetCents),
				Allowance:           ublDiscount(l.DiscountCents, amount),
				Item: ublItem{
					Name:        l.Name,
					Description: l.Description,
					Category: ublTaxCategory{
						ID:      l.CategoryCode,
						Percent: formatCentsDecimal(l.TaxRate),
						Scheme:  ublPartyIdentifier{"VAT"},
					},
				},
				Price: ublPrice{PriceAmount: amount(l.PriceCents)},
			})
		}
		doc := ublInvoice{
			XMLNSUBL:           "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2",
			XMLNSCAC:           "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2",
			XMLNSCBC:           "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2",
			CustomizationID:    "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0",
			ProfileID:          "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0",
			ID:                 inv.Number,
			IssueDate:          inv.Date,
			InvoiceTypeCode:    e.TypeCode,
			TaxPointDate:       inv.AdvanceReceivedOn,
			DocumentCurrency:   inv.Currency,
			BuyerReference:     e.BuyerReference,
			BillingReference:   billingRef,
			SupplierParty:      ublPartyWrapper{Party: seller},
			CustomerParty:      ublPartyWrapper{Party: buyer},
			Delivery:           delivery,
			PaymentMeans:       paymentMeans,
			PaymentTerms:       paymentTerms,
			TaxTotal:           tax,
			LegalMonetaryTotal: totals,
			Lines:              lines,
		}
		if inv.DueDate != nil {
			doc.DueDate = *inv.DueDate
		}
		raw, err = xml.MarshalIndent(doc, "", "  ")
	}
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), raw...), nil
}

// GenerateXRechnungXML serialisiert die vorhandenen Rechnungsdaten als UBL 2.1 (Invoice oder CreditNote)
// oder liefert bei sevDesk-Belegen das dort archivierte Original-XML.
func GenerateXRechnungXML(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (filename string, data []byte, err error) {
	inv, err := GetInvoice(ctx, tx, a, id)
	if err != nil {
		return "", nil, err
	}
	if inv.Issuer == Provider {
		var archived []byte
		err := tx.QueryRow(ctx, `
SELECT content FROM invoice_documents
WHERE tenant_id = $1 AND invoice_id = $2 AND format = 'xrechnung_xml'
ORDER BY id DESC LIMIT 1`, a.TenantID, id).Scan(&archived)
		if err == nil && len(archived) > 0 {
			return inv.Number + "-xrechnung.xml", archived, nil
		}
	}
	e, err := loadElectronicInvoice(ctx, tx, a, id)
	if err != nil {
		return "", nil, err
	}
	payload, err := marshalXRechnungUBL(e)
	if err != nil {
		return "", nil, err
	}
	return e.Invoice.Number + "-xrechnung.xml", payload, nil
}
