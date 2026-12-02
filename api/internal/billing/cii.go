package billing

import (
	"encoding/xml"
	"fmt"
	"strings"
)

const (
	ciiNSRSM = "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
	ciiNSRAM = "urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"
	ciiNSUDT = "urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100"
	ciiNSQDT = "urn:un:unece:uncefact:data:standard:QualifiedDataType:100"
	// EN 16931 / ZUGFeRD 2.3 Comfort / Factur-X 1.07 EN 16931 Profilkennung (BT-24).
	facturXEN16931Guideline = "urn:cen.eu:en16931:2017"
)

type ciiCrossIndustryInvoice struct {
	XMLName     xml.Name        `xml:"rsm:CrossIndustryInvoice"`
	XMLNSRSM    string          `xml:"xmlns:rsm,attr"`
	XMLNSRAM    string          `xml:"xmlns:ram,attr"`
	XMLNSUDT    string          `xml:"xmlns:udt,attr"`
	XMLNSQDT    string          `xml:"xmlns:qdt,attr"`
	Context     ciiDocContext   `xml:"rsm:ExchangedDocumentContext"`
	Document    ciiExchangedDoc `xml:"rsm:ExchangedDocument"`
	Transaction ciiTransaction  `xml:"rsm:SupplyChainTradeTransaction"`
}

type ciiDocContext struct {
	Guideline ciiIDWrapper `xml:"ram:GuidelineSpecifiedDocumentContextParameter"`
}

type ciiIDWrapper struct {
	ID string `xml:"ram:ID"`
}

type ciiExchangedDoc struct {
	ID            string         `xml:"ram:ID"`
	TypeCode      string         `xml:"ram:TypeCode"`
	IssueDateTime ciiDateTimeUDT `xml:"ram:IssueDateTime"`
	Notes         []ciiNote      `xml:"ram:IncludedNote,omitempty"`
}

type ciiNote struct {
	Content string `xml:"ram:Content"`
}

type ciiDateTimeUDT struct {
	Value ciiDateString `xml:"udt:DateTimeString"`
}

type ciiDateUDT struct {
	Value ciiDateString `xml:"udt:DateString"`
}

type ciiDateTimeQDT struct {
	Value ciiDateString `xml:"qdt:DateTimeString"`
}

type ciiDateString struct {
	Format string `xml:"format,attr"`
	Value  string `xml:",chardata"`
}

type ciiTransaction struct {
	Lines      []ciiLineItem       `xml:"ram:IncludedSupplyChainTradeLineItem"`
	Agreement  ciiHeaderAgreement  `xml:"ram:ApplicableHeaderTradeAgreement"`
	Delivery   ciiHeaderDelivery   `xml:"ram:ApplicableHeaderTradeDelivery"`
	Settlement ciiHeaderSettlement `xml:"ram:ApplicableHeaderTradeSettlement"`
}

type ciiLineItem struct {
	LineDoc    ciiLineDoc        `xml:"ram:AssociatedDocumentLineDocument"`
	Product    ciiTradeProduct   `xml:"ram:SpecifiedTradeProduct"`
	Agreement  ciiLineAgreement  `xml:"ram:SpecifiedLineTradeAgreement"`
	Delivery   ciiLineDelivery   `xml:"ram:SpecifiedLineTradeDelivery"`
	Settlement ciiLineSettlement `xml:"ram:SpecifiedLineTradeSettlement"`
}

type ciiLineDoc struct {
	LineID string `xml:"ram:LineID"`
}

type ciiTradeProduct struct {
	Name        string `xml:"ram:Name"`
	Description string `xml:"ram:Description,omitempty"`
}

type ciiLineAgreement struct {
	NetPrice ciiTradePrice `xml:"ram:NetPriceProductTradePrice"`
}

type ciiTradePrice struct {
	ChargeAmount string `xml:"ram:ChargeAmount"`
}

type ciiLineDelivery struct {
	BilledQuantity ciiQuantity `xml:"ram:BilledQuantity"`
}

type ciiQuantity struct {
	UnitCode string `xml:"unitCode,attr"`
	Value    string `xml:",chardata"`
}

type ciiLineSettlement struct {
	Tax       ciiLineTax        `xml:"ram:ApplicableTradeTax"`
	Allowance *ciiLineAllowance `xml:"ram:SpecifiedTradeAllowanceCharge,omitempty"`
	Summation ciiLineSummation  `xml:"ram:SpecifiedTradeSettlementLineMonetarySummation"`
}

type ciiLineAllowance struct {
	ChargeIndicator bool   `xml:"ram:ChargeIndicator>udt:Indicator"`
	Amount          string `xml:"ram:ActualAmount"`
	Reason          string `xml:"ram:Reason"`
}

type ciiLineTax struct {
	TypeCode     string `xml:"ram:TypeCode"`
	CategoryCode string `xml:"ram:CategoryCode"`
	Percent      string `xml:"ram:RateApplicablePercent"`
}

type ciiLineSummation struct {
	LineTotalAmount string `xml:"ram:LineTotalAmount"`
}

type ciiHeaderAgreement struct {
	BuyerReference string        `xml:"ram:BuyerReference,omitempty"`
	Seller         ciiTradeParty `xml:"ram:SellerTradeParty"`
	Buyer          ciiTradeParty `xml:"ram:BuyerTradeParty"`
}

type ciiTradeParty struct {
	ID               string               `xml:"ram:ID,omitempty"`
	Name             string               `xml:"ram:Name"`
	Contact          *ciiTradeContact     `xml:"ram:DefinedTradeContact,omitempty"`
	Address          *ciiPostalAddress    `xml:"ram:PostalTradeAddress,omitempty"`
	URI              *ciiUniversalComm    `xml:"ram:URIUniversalCommunication,omitempty"`
	TaxRegistrations []ciiTaxRegistration `xml:"ram:SpecifiedTaxRegistration,omitempty"`
}

type ciiTradeContact struct {
	PersonName string            `xml:"ram:PersonName,omitempty"`
	Telephone  *ciiPhoneComm     `xml:"ram:TelephoneUniversalCommunication,omitempty"`
	Email      *ciiUniversalComm `xml:"ram:EmailURIUniversalCommunication,omitempty"`
}

type ciiPhoneComm struct {
	CompleteNumber string `xml:"ram:CompleteNumber"`
}

type ciiUniversalComm struct {
	URIID ciiSchemeID `xml:"ram:URIID"`
}

type ciiPostalAddress struct {
	PostcodeCode string `xml:"ram:PostcodeCode,omitempty"`
	LineOne      string `xml:"ram:LineOne,omitempty"`
	CityName     string `xml:"ram:CityName,omitempty"`
	CountryID    string `xml:"ram:CountryID,omitempty"`
}

type ciiTaxRegistration struct {
	ID ciiSchemeID `xml:"ram:ID"`
}

type ciiSchemeID struct {
	SchemeID string `xml:"schemeID,attr,omitempty"`
	Value    string `xml:",chardata"`
}

type ciiHeaderDelivery struct {
	ActualDelivery *ciiSupplyChainEvent `xml:"ram:ActualDeliverySupplyChainEvent,omitempty"`
}

type ciiSupplyChainEvent struct {
	OccurrenceDateTime ciiDateTimeUDT `xml:"ram:OccurrenceDateTime"`
}

type ciiHeaderSettlement struct {
	PaymentReference  string                 `xml:"ram:PaymentReference,omitempty"`
	CurrencyCode      string                 `xml:"ram:InvoiceCurrencyCode"`
	PaymentMeans      *ciiPaymentMeans       `xml:"ram:SpecifiedTradeSettlementPaymentMeans,omitempty"`
	Taxes             []ciiHeaderTax         `xml:"ram:ApplicableTradeTax"`
	PaymentTerms      *ciiPaymentTerms       `xml:"ram:SpecifiedTradePaymentTerms,omitempty"`
	MonetarySummation ciiHeaderSummation     `xml:"ram:SpecifiedTradeSettlementHeaderMonetarySummation"`
	ReferencedDoc     *ciiReferencedDocument `xml:"ram:InvoiceReferencedDocument,omitempty"`
}

type ciiPaymentMeans struct {
	TypeCode     string              `xml:"ram:TypeCode"`
	PayeeAccount *ciiCreditorAccount `xml:"ram:PayeePartyCreditorFinancialAccount,omitempty"`
}

type ciiCreditorAccount struct {
	IBANID string `xml:"ram:IBANID"`
}

type ciiHeaderTax struct {
	CalculatedAmount    string      `xml:"ram:CalculatedAmount"`
	TypeCode            string      `xml:"ram:TypeCode"`
	ExemptionReason     string      `xml:"ram:ExemptionReason,omitempty"`
	BasisAmount         string      `xml:"ram:BasisAmount"`
	CategoryCode        string      `xml:"ram:CategoryCode"`
	ExemptionReasonCode string      `xml:"ram:ExemptionReasonCode,omitempty"`
	TaxPointDate        *ciiDateUDT `xml:"ram:TaxPointDate,omitempty"`
	Percent             string      `xml:"ram:RateApplicablePercent"`
}

type ciiPaymentTerms struct {
	Description     string          `xml:"ram:Description,omitempty"`
	DueDateDateTime *ciiDateTimeUDT `xml:"ram:DueDateDateTime,omitempty"`
}

type ciiHeaderSummation struct {
	LineTotalAmount     string            `xml:"ram:LineTotalAmount"`
	TaxBasisTotalAmount string            `xml:"ram:TaxBasisTotalAmount"`
	TaxTotalAmount      ciiCurrencyAmount `xml:"ram:TaxTotalAmount"`
	GrandTotalAmount    string            `xml:"ram:GrandTotalAmount"`
	TotalPrepaidAmount  string            `xml:"ram:TotalPrepaidAmount,omitempty"`
	DuePayableAmount    string            `xml:"ram:DuePayableAmount"`
}

type ciiCurrencyAmount struct {
	CurrencyID string `xml:"currencyID,attr"`
	Value      string `xml:",chardata"`
}

type ciiReferencedDocument struct {
	IssuerAssignedID       string          `xml:"ram:IssuerAssignedID"`
	FormattedIssueDateTime *ciiDateTimeQDT `xml:"ram:FormattedIssueDateTime,omitempty"`
}

func ciiDate102(iso string) string {
	return strings.ReplaceAll(strings.TrimSpace(iso), "-", "")
}

func marshalFacturXCII(e electronicInvoice) ([]byte, error) {
	inv := e.Invoice
	s, b := e.Parties.Seller, e.Parties.Buyer

	seller := ciiTradeParty{Name: s.Name}
	if s.Email != "" {
		seller.Address = &ciiPostalAddress{
			PostcodeCode: s.PostalCode,
			LineOne:      s.Street,
			CityName:     s.City,
			CountryID:    "DE",
		}
		seller.URI = &ciiUniversalComm{URIID: ciiSchemeID{SchemeID: "EM", Value: s.Email}}
		contact := &ciiTradeContact{PersonName: s.Contact}
		if s.Phone != "" {
			contact.Telephone = &ciiPhoneComm{CompleteNumber: s.Phone}
		}
		contact.Email = &ciiUniversalComm{URIID: ciiSchemeID{Value: s.Email}}
		seller.Contact = contact
	}
	if s.VATID != "" {
		seller.TaxRegistrations = append(seller.TaxRegistrations, ciiTaxRegistration{
			ID: ciiSchemeID{SchemeID: "VA", Value: s.VATID},
		})
	}
	if s.TaxNumber != "" {
		seller.TaxRegistrations = append(seller.TaxRegistrations, ciiTaxRegistration{
			ID: ciiSchemeID{SchemeID: "FC", Value: s.TaxNumber},
		})
		if s.VATID == "" {
			seller.ID = s.TaxNumber
		}
	}

	buyer := ciiTradeParty{
		Name: e.Parties.BuyerName,
		Address: &ciiPostalAddress{
			PostcodeCode: b.PostalCode,
			LineOne:      b.Street,
			CityName:     b.City,
			CountryID:    b.Country,
		},
	}
	if b.Email != "" {
		buyer.URI = &ciiUniversalComm{URIID: ciiSchemeID{SchemeID: "EM", Value: b.Email}}
	}
	if b.VATID != "" {
		buyer.TaxRegistrations = append(buyer.TaxRegistrations, ciiTaxRegistration{
			ID: ciiSchemeID{SchemeID: "VA", Value: b.VATID},
		})
	}

	lines := make([]ciiLineItem, 0, len(e.Lines))
	for _, l := range e.Lines {
		var allowance *ciiLineAllowance
		if l.DiscountCents > 0 {
			allowance = &ciiLineAllowance{Amount: formatCentsDecimal(l.DiscountCents), Reason: "Rabatt"}
		}
		lines = append(lines, ciiLineItem{
			LineDoc: ciiLineDoc{LineID: l.ID},
			Product: ciiTradeProduct{
				Name:        l.Name,
				Description: l.Description,
			},
			Agreement: ciiLineAgreement{
				NetPrice: ciiTradePrice{ChargeAmount: formatCentsDecimal(l.PriceCents)},
			},
			Delivery: ciiLineDelivery{
				BilledQuantity: ciiQuantity{
					UnitCode: "C62",
					Value:    fmt.Sprintf("%.3f", float64(l.QuantityMilli)/1000.0),
				},
			},
			Settlement: ciiLineSettlement{
				Allowance: allowance,
				Tax: ciiLineTax{
					TypeCode:     "VAT",
					CategoryCode: l.CategoryCode,
					Percent:      formatCentsDecimal(l.TaxRate),
				},
				Summation: ciiLineSummation{
					LineTotalAmount: formatCentsDecimal(l.NetCents),
				},
			},
		})
	}

	var taxPointDate *ciiDateUDT
	if inv.AdvanceReceivedOn != nil && *inv.AdvanceReceivedOn != "" {
		taxPointDate = &ciiDateUDT{Value: ciiDateString{Format: "102", Value: ciiDate102(*inv.AdvanceReceivedOn)}}
	}
	taxes := make([]ciiHeaderTax, 0, len(e.TaxSubtotals))
	for _, sub := range e.TaxSubtotals {
		taxes = append(taxes, ciiHeaderTax{
			CalculatedAmount:    formatCentsDecimal(sub.TaxCents),
			TypeCode:            "VAT",
			ExemptionReason:     sub.Reason,
			BasisAmount:         formatCentsDecimal(sub.BaseCents),
			CategoryCode:        sub.CategoryCode,
			ExemptionReasonCode: sub.ReasonCode,
			TaxPointDate:        taxPointDate,
			Percent:             formatCentsDecimal(sub.Rate),
		})
	}

	settlement := ciiHeaderSettlement{
		CurrencyCode: inv.Currency,
		Taxes:        taxes,
		MonetarySummation: ciiHeaderSummation{
			LineTotalAmount:     formatCentsDecimal(e.NetCents),
			TaxBasisTotalAmount: formatCentsDecimal(e.NetCents),
			TaxTotalAmount:      ciiCurrencyAmount{CurrencyID: inv.Currency, Value: formatCentsDecimal(e.TaxCents)},
			GrandTotalAmount:    formatCentsDecimal(e.GrossCents),
			DuePayableAmount:    formatCentsDecimal(e.PayableCents),
		},
	}
	if e.PaidCents > 0 {
		settlement.MonetarySummation.TotalPrepaidAmount = formatCentsDecimal(e.PaidCents)
	}
	onlineOnly := inv.SubscriptionInvoice && !inv.SEPATransferAllowed
	if onlineOnly {
		settlement.PaymentReference = inv.Number
		settlement.PaymentMeans = &ciiPaymentMeans{TypeCode: "68"}
	} else if s.IBAN != "" {
		settlement.PaymentReference = inv.Number
		settlement.PaymentMeans = &ciiPaymentMeans{
			TypeCode:     "58",
			PayeeAccount: &ciiCreditorAccount{IBANID: s.IBAN},
		}
	}
	if inv.DueDate != nil && *inv.DueDate != "" {
		settlement.PaymentTerms = &ciiPaymentTerms{
			DueDateDateTime: &ciiDateTimeUDT{Value: ciiDateString{Format: "102", Value: ciiDate102(*inv.DueDate)}},
		}
	} else if !e.IsCreditNote && s.IBAN != "" && e.PayableCents > 0 {
		settlement.PaymentTerms = &ciiPaymentTerms{Description: "Zahlbar ohne Abzug."}
	}
	if onlineOnly {
		if settlement.PaymentTerms == nil {
			settlement.PaymentTerms = &ciiPaymentTerms{}
		}
		settlement.PaymentTerms.Description = "Bitte online im Kundenportal bezahlen."
	}
	if e.ReferenceNumber != "" {
		ref := &ciiReferencedDocument{IssuerAssignedID: e.ReferenceNumber}
		if e.ReferenceDate != "" {
			ref.FormattedIssueDateTime = &ciiDateTimeQDT{
				Value: ciiDateString{Format: "102", Value: ciiDate102(e.ReferenceDate)},
			}
		}
		settlement.ReferencedDoc = ref
	}

	var delivery ciiHeaderDelivery
	if inv.ServiceDate != nil && *inv.ServiceDate != "" {
		delivery.ActualDelivery = &ciiSupplyChainEvent{
			OccurrenceDateTime: ciiDateTimeUDT{
				Value: ciiDateString{Format: "102", Value: ciiDate102(*inv.ServiceDate)},
			},
		}
	}

	var notes []ciiNote
	if inv.Title != "" {
		notes = append(notes, ciiNote{Content: inv.Title})
	}

	doc := ciiCrossIndustryInvoice{
		XMLNSRSM: ciiNSRSM,
		XMLNSRAM: ciiNSRAM,
		XMLNSUDT: ciiNSUDT,
		XMLNSQDT: ciiNSQDT,
		Context: ciiDocContext{
			Guideline: ciiIDWrapper{ID: facturXEN16931Guideline},
		},
		Document: ciiExchangedDoc{
			ID:       inv.Number,
			TypeCode: e.TypeCode,
			IssueDateTime: ciiDateTimeUDT{
				Value: ciiDateString{Format: "102", Value: ciiDate102(inv.Date)},
			},
			Notes: notes,
		},
		Transaction: ciiTransaction{
			Lines: lines,
			Agreement: ciiHeaderAgreement{
				BuyerReference: e.BuyerReference,
				Seller:         seller,
				Buyer:          buyer,
			},
			Delivery:   delivery,
			Settlement: settlement,
		},
	}

	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), raw...), nil
}
