package billing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pricing"
)

var (
	ErrManagedExternally      = errors.New("billing is managed externally")
	ErrInvalidInvoiceState    = errors.New("invalid invoice state")
	ErrSubscriptionOnlineOnly = errors.New("subscription invoices require online payment")
	ErrInvoiceBuyerIncomplete = errors.New("invoice buyer details incomplete")
)

const (
	TaxStandard      = "standard"
	TaxSmallBusiness = "small_business"
	TaxReverseCharge = "reverse_charge"
	TaxEUB2B         = "eu_b2b"
)

type NativeInvoiceItemInput struct {
	ArticleID       *uuid.UUID `json:"articleId,omitempty"`
	Name            string     `json:"name"`
	Text            string     `json:"text"`
	Unit            string     `json:"unit"`
	QuantityMilli   int64      `json:"quantityMilli"`
	PriceCents      int64      `json:"priceCents"`
	DiscountCents   int64      `json:"discountCents,omitempty"`
	DiscountPercent int64      `json:"discountPercent,omitempty"`
	TaxRate         int64      `json:"taxRate"`
}

type NativeInvoiceInput struct {
	CustomerID             uuid.UUID                `json:"customerId"`
	Type                   string                   `json:"type,omitempty"` // invoice | advance | partial | installment
	QuoteID                *uuid.UUID               `json:"quoteId,omitempty"`
	QuoteNumber            string                   `json:"quoteNumber,omitempty"`
	ExternalReference      string                   `json:"externalReference,omitempty"`
	PaymentTerms           string                   `json:"paymentTerms,omitempty"`
	InstallmentAgreementID *uuid.UUID               `json:"installmentAgreementId,omitempty"`
	Title                  string                   `json:"title"`
	Date                   string                   `json:"date"`
	DueDate                *string                  `json:"dueDate"`
	ServiceDate            *string                  `json:"serviceDate"`
	AdvanceReceivedOn      *string                  `json:"advanceReceivedOn,omitempty"`
	TaxRegime              string                   `json:"taxRegime"`
	Draft                  bool                     `json:"draft,omitempty"`
	InvoiceDiscountCents   int64                    `json:"invoiceDiscountCents,omitempty"`
	Items                  []NativeInvoiceItemInput `json:"items"`
	subscriptionInvoice    bool
	NumberOverride         *string `json:"numberOverride,omitempty"`
}

type InstallmentInvoice struct {
	Type              string
	ServiceDate       *string
	AdvanceReceivedOn *string
}

type CreditNoteInput struct {
	CustomerID           uuid.UUID                `json:"customerId"`
	InvoiceID            *uuid.UUID               `json:"invoiceId"`
	QuoteID              *uuid.UUID               `json:"quoteId,omitempty"`
	QuoteNumber          string                   `json:"quoteNumber,omitempty"`
	ExternalReference    string                   `json:"externalReference,omitempty"`
	Title                string                   `json:"title"`
	Date                 string                   `json:"date"`
	ServiceDate          *string                  `json:"serviceDate"`
	TaxRegime            string                   `json:"taxRegime"`
	InvoiceDiscountCents int64                    `json:"invoiceDiscountCents,omitempty"`
	Items                []NativeInvoiceItemInput `json:"items"`
	NumberOverride       *string                  `json:"numberOverride,omitempty"`
}

type PaymentInput struct {
	AmountCents int64 `json:"amountCents"`
	// PaidOn: Tag des Zahlungseingangs (YYYY-MM-DD); leer heißt heute. Grundlage der EÜR.
	PaidOn string `json:"paidOn,omitempty"`
}

// CalculateTotals berechnet Positionsnettos und rundet die Steuer je Steuersatz.
func CalculateTotals(regime string, raw []NativeInvoiceItemInput) ([]Item, int64, int64, int64, error) {
	return calculateInvoiceTotals(regime, raw, 0)
}

func calculateInvoiceTotals(regime string, raw []NativeInvoiceItemInput, invoiceDiscount int64) ([]Item, int64, int64, int64, error) {
	v := customers.ValidationError{}
	if len(raw) == 0 {
		v["items"] = "Mindestens eine Position erforderlich."
		return nil, 0, 0, 0, v
	}
	items := make([]Item, 0, len(raw))
	var netSum, taxSum int64
	taxBases := map[int64]int64{}
	for idx, it := range raw {
		name := strings.TrimSpace(it.Name)
		if name == "" || utf8.RuneCountInString(name) > 200 {
			v[fmt.Sprintf("items.%d.name", idx)] = "Bezeichnung erforderlich (max. 200 Zeichen)."
			continue
		}
		if it.QuantityMilli <= 0 {
			v[fmt.Sprintf("items.%d.quantityMilli", idx)] = "Menge muss größer als 0 sein."
			continue
		}
		if it.PriceCents < 0 {
			v[fmt.Sprintf("items.%d.priceCents", idx)] = "Preis darf nicht negativ sein."
			continue
		}
		if it.PriceCents > 0 && it.QuantityMilli > (math.MaxInt64-500)/it.PriceCents {
			v[fmt.Sprintf("items.%d.priceCents", idx)] = "Der Positionsbetrag ist zu groß."
			continue
		}
		rate := it.TaxRate
		if regime != TaxStandard {
			rate = 0
		} else if rate != 0 && rate != 700 && rate != 1900 {
			v[fmt.Sprintf("items.%d.taxRate", idx)] = "Erlaubt sind 0 %, 7 % und 19 %."
			continue
		}
		unit := strings.TrimSpace(it.Unit)
		if unit == "" {
			unit = "Stk"
		}
		// Kaufmännische Rundung: (quantityMilli * priceCents + 500) / 1000 abzüglich Positionsrabatt.
		baseLineNet := (it.QuantityMilli*it.PriceCents + 500) / 1000
		if it.DiscountPercent < 0 || it.DiscountPercent > 10000 {
			v[fmt.Sprintf("items.%d.discountPercent", idx)] = "Rabatt muss zwischen 0 und 100 % liegen."
			continue
		}
		disc := it.DiscountCents
		if disc == 0 && it.DiscountPercent > 0 {
			disc = taxOn(baseLineNet, it.DiscountPercent)
		}
		if disc < 0 || disc > baseLineNet {
			v[fmt.Sprintf("items.%d.discountCents", idx)] = "Rabatt muss zwischen 0 und dem Positionsbetrag liegen."
			continue
		}
		lineNet := baseLineNet - disc
		if lineNet > math.MaxInt64/2-netSum {
			v["items"] = "Der gesamte Nettobetrag ist zu groß."
			break
		}
		items = append(items, Item{
			ArticleID:       it.ArticleID,
			Name:            name,
			Text:            strings.TrimSpace(it.Text),
			Unit:            unit,
			QuantityMilli:   it.QuantityMilli,
			PriceCents:      it.PriceCents,
			DiscountCents:   disc,
			DiscountPercent: it.DiscountPercent,
			TaxRate:         rate,
			NetCents:        lineNet,
		})
		netSum += lineNet
		taxBases[rate] += lineNet
	}
	if len(v) > 0 {
		return nil, 0, 0, 0, v
	}
	if invoiceDiscount < 0 || invoiceDiscount > netSum {
		v["invoiceDiscountCents"] = "Der Rechnungsrabatt muss zwischen 0 und der Netto-Zwischensumme liegen."
		return nil, 0, 0, 0, v
	}

	if invoiceDiscount > 0 {
		// Verteile zuerst auf die Steuersätze in fester Reihenfolge, dann auf deren
		// Positionen. Verschieben von Positionen ändert die Steuerbeträge nicht.
		discounts := map[int64]int64{}
		var subtotal, allocated int64
		for _, rate := range []int64{0, 700, 1900} {
			subtotal += taxBases[rate]
			next := pricing.Proportion(subtotal, invoiceDiscount, netSum)
			discounts[rate] = next - allocated
			allocated = next
		}
		bases := map[int64]int64{}
		shares := map[int64]int64{}
		for i := range items {
			item := &items[i]
			rate := item.TaxRate
			if discounts[rate] == 0 {
				continue
			}
			bases[rate] += item.NetCents
			next := pricing.Proportion(bases[rate], discounts[rate], taxBases[rate])
			item.InvoiceDiscountCents = next - shares[rate]
			item.NetCents -= item.InvoiceDiscountCents
			shares[rate] = next
		}
		for rate, discount := range discounts {
			taxBases[rate] -= discount
		}
		netSum -= invoiceDiscount
	}
	for rate, base := range taxBases {
		taxSum += taxOn(base, rate)
	}
	return items, netSum, taxSum, netSum + taxSum, nil
}

func taxOn(net, rate int64) int64 {
	return net/10000*rate + (net%10000*rate+5000)/10000
}

func validateInventoryArticles(ctx context.Context, tx pgx.Tx, a database.Actor, items []NativeInvoiceItemInput) error {
	for idx, it := range items {
		if it.ArticleID == nil || *it.ArticleID == uuid.Nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM articles
  WHERE tenant_id = $1 AND id = $2 AND archived_at IS NULL
)`, a.TenantID, *it.ArticleID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return customers.ValidationError{
				fmt.Sprintf("items.%d.articleId", idx): "Dieser Artikel ist im Inventar nicht verfügbar oder archiviert.",
			}
		}
	}
	return nil
}

func resolveQuoteReference(ctx context.Context, tx pgx.Tx, a database.Actor, quoteID *uuid.UUID, quoteNumber string) (*uuid.UUID, string, error) {
	num := strings.TrimSpace(quoteNumber)
	if quoteID == nil || *quoteID == uuid.Nil {
		return nil, num, nil
	}
	var dbNum *string
	err := tx.QueryRow(ctx, `SELECT number FROM quotes WHERE tenant_id = $1 AND id = $2`, a.TenantID, *quoteID).Scan(&dbNum)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", customers.ValidationError{"quoteId": "Das ausgewählte Bezugsangebot wurde nicht gefunden."}
	}
	if err != nil {
		return nil, "", err
	}
	if num == "" && dbNum != nil {
		num = strings.TrimSpace(*dbNum)
	}
	return quoteID, num, nil
}

func isEditableNativeType(t string) bool {
	switch t {
	case "invoice", "advance", "partial", "installment":
		return true
	default:
		return false
	}
}

func invoiceNumberOverride(submitted *string) string {
	if submitted == nil {
		return ""
	}
	return strings.TrimSpace(*submitted)
}

func issueInvoiceNumber(ctx context.Context, tx pgx.Tx, a database.Actor, prefix, override string) (string, error) {
	number, err := database.IssueDocumentNumber(ctx, tx, a, false, prefix, override)
	switch {
	case errors.Is(err, database.ErrDocumentNumberTaken):
		return "", customers.ValidationError{"numberOverride": "Diese Belegnummer ist bereits vergeben."}
	case errors.Is(err, database.ErrDocumentNumberInvalid):
		return "", customers.ValidationError{"numberOverride": "Die Nummer darf höchstens 120 Zeichen lang sein und keine Steuerzeichen enthalten."}
	}
	return number, err
}

// CreateNativeInvoice legt eine native Manduo-Rechnung (Standard, Abschlag, Teil- oder Ratenrechnung) an.
func CreateNativeInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in NativeInvoiceInput) (Invoice, error) {
	invType := strings.TrimSpace(in.Type)
	if invType == "" {
		invType = "invoice"
	}
	if !isEditableNativeType(invType) {
		return Invoice{}, customers.ValidationError{"type": "Ungültige Rechnungsart."}
	}
	return createInvoice(ctx, tx, a, in, InstallmentInvoice{
		Type:              invType,
		ServiceDate:       in.ServiceDate,
		AdvanceReceivedOn: in.AdvanceReceivedOn,
	})
}

func CreateInstallmentInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in NativeInvoiceInput, installment InstallmentInvoice) (Invoice, error) {
	if installment.Type != "advance" && installment.Type != "partial" && installment.Type != "installment" {
		return Invoice{}, ErrInvalidInvoiceState
	}
	return createInvoice(ctx, tx, a, in, installment)
}

func createInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in NativeInvoiceInput, installment InstallmentInvoice) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}

	v := customers.ValidationError{}
	numberOverride := invoiceNumberOverride(in.NumberOverride)
	if !database.ValidDocumentNumber(numberOverride) {
		v["numberOverride"] = "Die Nummer darf höchstens 120 Zeichen lang sein und keine Steuerzeichen enthalten."
	}
	in.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel darf höchstens 200 Zeichen lang sein."
	}
	in.ExternalReference = strings.TrimSpace(in.ExternalReference)
	if utf8.RuneCountInString(in.ExternalReference) > 120 {
		v["externalReference"] = "Externe Referenz darf höchstens 120 Zeichen lang sein."
	}
	if in.TaxRegime != "" {
		switch in.TaxRegime {
		case TaxStandard, TaxSmallBusiness, TaxReverseCharge, TaxEUB2B:
		default:
			v["taxRegime"] = "Ungültiges Steuerregime."
		}
	}
	if in.Date == "" {
		in.Date = time.Now().Format(time.DateOnly)
	} else if day, err := time.Parse(time.DateOnly, in.Date); err != nil || day.Year() == 0 {
		v["date"] = "Ungültiges Rechnungsdatum."
	}
	if in.DueDate != nil && *in.DueDate != "" {
		if day, err := time.Parse(time.DateOnly, *in.DueDate); err != nil || day.Year() == 0 {
			v["dueDate"] = "Ungültiges Fälligkeitsdatum."
		}
	} else {
		in.DueDate = nil
	}
	if installment.Type != "invoice" {
		if in.DueDate != nil && *in.DueDate < in.Date {
			v["dueDate"] = "Die Fälligkeit liegt vor dem Rechnungsdatum."
		}
		if installment.Type == "partial" && installment.ServiceDate != nil && *installment.ServiceDate != "" && *installment.ServiceDate > in.Date {
			v["date"] = "Das Rechnungsdatum muss am oder nach dem Leistungsdatum liegen."
		}
		if installment.AdvanceReceivedOn != nil && *installment.AdvanceReceivedOn != "" {
			day, err := time.Parse(time.DateOnly, *installment.AdvanceReceivedOn)
			if err != nil || day.Year() == 0 || *installment.AdvanceReceivedOn > in.Date || installment.Type != "advance" {
				v["advanceReceivedOn"] = "Gib für einen Abschlag ein gültiges Datum bis zum Rechnungsdatum an."
			}
		} else {
			installment.AdvanceReceivedOn = nil
		}
	}
	if in.ServiceDate != nil && *in.ServiceDate != "" {
		day, err := time.Parse(time.DateOnly, *in.ServiceDate)
		if err != nil || day.Year() == 0 || *in.ServiceDate > in.Date {
			v["serviceDate"] = "Gib ein gültiges Lieferdatum bis zum Rechnungsdatum an."
		}
		if installment.ServiceDate == nil {
			installment.ServiceDate = in.ServiceDate
		}
	} else {
		in.ServiceDate = nil
	}
	if len(v) > 0 {
		return Invoice{}, v
	}

	_, pendingNet, _, _, err := calculateInvoiceTotals(TaxSmallBusiness, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	resolvedRegime, resolvedItems, _, err := ResolveTaxRegimeForInvoice(
		ctx, tx, a, in.TaxRegime, in.Date, in.Items, pendingNet,
	)
	if err != nil {
		return Invoice{}, err
	}
	in.TaxRegime = resolvedRegime
	in.Items = resolvedItems

	cust, err := customers.Get(ctx, tx, a, in.CustomerID)
	if err != nil {
		return Invoice{}, err
	}
	if cust.ArchivedAt != nil {
		return Invoice{}, customers.ErrArchived
	}
	if (in.TaxRegime == TaxReverseCharge || in.TaxRegime == TaxEUB2B) && cust.Kind != customers.Organization {
		return Invoice{}, customers.ValidationError{"taxRegime": "Nur für Organisationen (B2B) zulässig."}
	}
	if in.TaxRegime == TaxEUB2B && !customers.ValidVATID(cust.VATID) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für EU-B2B ist eine gültige USt-IdNr. des Kunden erforderlich."}
	}
	parties, err := snapshotParties(ctx, tx, a, cust)
	if err != nil {
		return Invoice{}, err
	}
	if parties != nil && (in.TaxRegime == TaxEUB2B || in.TaxRegime == TaxReverseCharge) &&
		(!customers.ValidVATID(parties.Seller.VATID) || !customers.ValidVATID(cust.VATID)) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für diesen Steuerfall werden die USt-IdNr. von Aussteller und Kunde benötigt."}
	}
	if installment.Type == "invoice" {
		installment.ServiceDate = in.ServiceDate
	}

	var agreementID *uuid.UUID
	var agreementTitle string
	if installment.Type == "installment" && in.InstallmentAgreementID != nil && *in.InstallmentAgreementID != uuid.Nil {
		ag, err := ValidateSignedAgreement(ctx, tx, a, cust.ID, in.InstallmentAgreementID)
		if err != nil {
			return Invoice{}, err
		}
		agreementID = &ag.ID
		agreementTitle = ag.Title
	}

	if err := validateInventoryArticles(ctx, tx, a, in.Items); err != nil {
		return Invoice{}, err
	}
	quoteID, quoteNumber, err := resolveQuoteReference(ctx, tx, a, in.QuoteID, in.QuoteNumber)
	if err != nil {
		return Invoice{}, err
	}
	items, netCents, taxCents, grossCents, err := calculateInvoiceTotals(in.TaxRegime, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	status := "open"
	var number, externalID string
	if in.Draft && isEditableNativeType(installment.Type) {
		status = "draft"
		draftID, err := uuid.NewV7()
		if err != nil {
			return Invoice{}, err
		}
		externalID = "draft-" + draftID.String()
		number = ""
	} else {
		var prefix string
		if err := tx.QueryRow(ctx, `SELECT invoice_prefix FROM tenants WHERE id = $1`, a.TenantID).Scan(&prefix); err != nil {
			return Invoice{}, err
		}
		if prefix == "" {
			prefix = "RE"
		}
		number, err = issueInvoiceNumber(ctx, tx, a, prefix, numberOverride)
		if err != nil {
			return Invoice{}, err
		}
		externalID = number
		numberOverride = ""
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Invoice{}, err
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%s", externalID, in.Date, netCents, grossCents, itemsJSON))
	if installment.Type != "invoice" {
		metadata, err := json.Marshal(installment)
		if err != nil {
			return Invoice{}, err
		}
		hash = sha256.Sum256(append(hash[:], metadata...))
	}
	if parties != nil || in.ServiceDate != nil {
		metadata, err := json.Marshal(struct {
			Parties     *invoiceParties
			ServiceDate *string
		}{parties, in.ServiceDate})
		if err != nil {
			return Invoice{}, err
		}
		hash = sha256.Sum256(append(hash[:], metadata...))
	}

	retentionUntil := retentionUntilDate(in.Date)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO invoices (
  tenant_id, customer_id, issuer, kind, external_id, number, type, status, title,
  invoice_date, due_date, currency, net_cents, tax_cents, gross_cents, paid_cents,
  content_hash, items, tax_regime, service_date, advance_received_on, electronic_data, retention_until,
  quote_id, quote_number, external_reference, payment_terms, installment_agreement_id, installment_agreement_title, subscription_invoice, number_override
) VALUES (
  $1, $2, 'manduo', 'invoice', $3, $4, $14, $15, $5,
  $6::date, $7::text::date, 'EUR', $8, $9, $10, 0,
  $11, $12, $13, $16::text::date, $17::text::date, $18, $19::date,
  $20, $21, $22, $23, $24, $25, $26, $27
) RETURNING id`,
		a.TenantID, in.CustomerID, externalID, number, in.Title, in.Date, in.DueDate,
		netCents, taxCents, grossCents, hash[:], itemsJSON, in.TaxRegime,
		installment.Type, status, installment.ServiceDate, installment.AdvanceReceivedOn, parties, retentionUntil,
		quoteID, quoteNumber, in.ExternalReference, strings.TrimSpace(in.PaymentTerms), agreementID, agreementTitle, in.subscriptionInvoice, numberOverride).Scan(&id)
	if err != nil {
		return Invoice{}, err
	}
	if status != "draft" {
		if _, err := archiveNativeDocuments(ctx, tx, a, id); err != nil {
			return Invoice{}, err
		}
	}
	auditAction := "invoice.created"
	if status == "draft" {
		auditAction = "invoice.draft_created"
	}
	if err := database.Audit(ctx, tx, a, auditAction, "invoice", id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}

// UpdateNativeInvoice bearbeitet eine native Manduo-Rechnung, solange sie sich im Status „draft“ befindet.
func UpdateNativeInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in NativeInvoiceInput) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}
	orig, err := lockInvoiceForEditing(ctx, tx, a, id)
	if err != nil {
		return Invoice{}, err
	}
	if orig.Issuer != "manduo" || orig.Status != "draft" || !isEditableNativeType(orig.Type) {
		return Invoice{}, ErrInvalidInvoiceState
	}

	nextType := strings.TrimSpace(in.Type)
	if nextType == "" {
		nextType = orig.Type
	}
	if !isEditableNativeType(nextType) {
		return Invoice{}, customers.ValidationError{"type": "Ungültige Rechnungsart."}
	}

	v := customers.ValidationError{}
	numberOverride := orig.NumberOverride
	if in.NumberOverride != nil {
		numberOverride = invoiceNumberOverride(in.NumberOverride)
	}
	if !database.ValidDocumentNumber(numberOverride) {
		v["numberOverride"] = "Die Nummer darf höchstens 120 Zeichen lang sein und keine Steuerzeichen enthalten."
	}
	in.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel darf höchstens 200 Zeichen lang sein."
	}
	in.ExternalReference = strings.TrimSpace(in.ExternalReference)
	if utf8.RuneCountInString(in.ExternalReference) > 120 {
		v["externalReference"] = "Externe Referenz darf höchstens 120 Zeichen lang sein."
	}
	if in.TaxRegime != "" {
		switch in.TaxRegime {
		case TaxStandard, TaxSmallBusiness, TaxReverseCharge, TaxEUB2B:
		default:
			v["taxRegime"] = "Ungültiges Steuerregime."
		}
	}
	if in.Date == "" {
		in.Date = orig.Date
	} else if day, err := time.Parse(time.DateOnly, in.Date); err != nil || day.Year() == 0 {
		v["date"] = "Ungültiges Rechnungsdatum."
	}
	if in.DueDate != nil && *in.DueDate != "" {
		if day, err := time.Parse(time.DateOnly, *in.DueDate); err != nil || day.Year() == 0 {
			v["dueDate"] = "Ungültiges Fälligkeitsdatum."
		}
	} else {
		in.DueDate = nil
	}
	if in.ServiceDate != nil && *in.ServiceDate != "" {
		if day, err := time.Parse(time.DateOnly, *in.ServiceDate); err != nil || day.Year() == 0 || *in.ServiceDate > in.Date {
			v["serviceDate"] = "Gib ein gültiges Leistungsdatum bis zum Rechnungsdatum an."
		}
	} else {
		in.ServiceDate = nil
	}
	if len(v) > 0 {
		return Invoice{}, v
	}

	_, pendingNet, _, _, err := calculateInvoiceTotals(TaxSmallBusiness, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	resolvedRegime, resolvedItems, _, err := ResolveTaxRegimeForInvoice(
		ctx, tx, a, in.TaxRegime, in.Date, in.Items, pendingNet,
	)
	if err != nil {
		return Invoice{}, err
	}
	in.TaxRegime = resolvedRegime
	in.Items = resolvedItems

	customerID := orig.CustomerID
	if in.CustomerID != uuid.Nil {
		customerID = in.CustomerID
	}
	cust, err := customers.Get(ctx, tx, a, customerID)
	if err != nil {
		return Invoice{}, err
	}
	if cust.ArchivedAt != nil {
		return Invoice{}, customers.ErrArchived
	}
	if (in.TaxRegime == TaxReverseCharge || in.TaxRegime == TaxEUB2B) && cust.Kind != customers.Organization {
		return Invoice{}, customers.ValidationError{"taxRegime": "Nur für Organisationen (B2B) zulässig."}
	}
	if in.TaxRegime == TaxEUB2B && !customers.ValidVATID(cust.VATID) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für EU-B2B ist eine gültige USt-IdNr. des Kunden erforderlich."}
	}
	parties, err := snapshotParties(ctx, tx, a, cust)
	if err != nil {
		return Invoice{}, err
	}
	if parties != nil && (in.TaxRegime == TaxEUB2B || in.TaxRegime == TaxReverseCharge) &&
		(!customers.ValidVATID(parties.Seller.VATID) || !customers.ValidVATID(cust.VATID)) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für diesen Steuerfall werden die USt-IdNr. von Aussteller und Kunde benötigt."}
	}
	var agreementID *uuid.UUID
	var agreementTitle string
	if nextType == "installment" {
		reqAgreementID := in.InstallmentAgreementID
		if reqAgreementID == nil {
			reqAgreementID = orig.InstallmentAgreementID
		}
		if reqAgreementID != nil && *reqAgreementID != uuid.Nil {
			ag, err := ValidateSignedAgreement(ctx, tx, a, cust.ID, reqAgreementID)
			if err != nil {
				return Invoice{}, err
			}
			agreementID = &ag.ID
			agreementTitle = ag.Title
		}
	}

	if err := validateInventoryArticles(ctx, tx, a, in.Items); err != nil {
		return Invoice{}, err
	}
	quoteID, quoteNumber, err := resolveQuoteReference(ctx, tx, a, in.QuoteID, in.QuoteNumber)
	if err != nil {
		return Invoice{}, err
	}
	var advReceivedOn *string
	if nextType == "advance" && in.AdvanceReceivedOn != nil && *in.AdvanceReceivedOn != "" {
		advReceivedOn = in.AdvanceReceivedOn
	}
	items, netCents, taxCents, grossCents, err := calculateInvoiceTotals(in.TaxRegime, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Invoice{}, err
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%s", id.String(), in.Date, netCents, grossCents, itemsJSON))
	retentionUntil := retentionUntilDate(in.Date)

	if _, err := tx.Exec(ctx, `
UPDATE invoices
SET customer_id = $3,
    type = $4,
    title = $5,
    invoice_date = $6::date,
    due_date = $7::text::date,
    service_date = $8::text::date,
    advance_received_on = $9::text::date,
    tax_regime = $10,
    net_cents = $11,
    tax_cents = $12,
    gross_cents = $13,
    content_hash = $14,
    items = $15,
    electronic_data = $16,
    retention_until = $17::date,
    quote_id = $18,
    quote_number = $19,
    external_reference = $20,
    payment_terms = $21,
    installment_agreement_id = $22,
    installment_agreement_title = $23,
    number_override = $24,
    synced_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`,
		a.TenantID, id, customerID, nextType, in.Title, in.Date, in.DueDate, in.ServiceDate, advReceivedOn,
		in.TaxRegime, netCents, taxCents, grossCents, hash[:], itemsJSON, parties, retentionUntil, quoteID, quoteNumber, in.ExternalReference, strings.TrimSpace(in.PaymentTerms), agreementID, agreementTitle, numberOverride); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.draft_updated", "invoice", id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}

// SendNativeInvoice stellt einen Rechnungsentwurf verbindlich aus, vergibt die fortlaufende Rechnungsnummer
// und archiviert das endgültige ZUGFeRD-PDF/A-3b sowie die XRechnung (danach unveränderlich).
func SendNativeInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}
	orig, err := lockInvoiceForEditing(ctx, tx, a, id)
	if err != nil {
		return Invoice{}, err
	}
	if orig.Issuer != "manduo" || orig.Status != "draft" || !isEditableNativeType(orig.Type) {
		return Invoice{}, ErrInvalidInvoiceState
	}
	if orig.Type == "installment" && orig.InstallmentAgreementID != nil {
		if _, err := ValidateSignedAgreement(ctx, tx, a, orig.CustomerID, orig.InstallmentAgreementID); err != nil {
			return Invoice{}, err
		}
	}

	var prefix string
	if err := tx.QueryRow(ctx, `SELECT invoice_prefix FROM tenants WHERE id = $1`, a.TenantID).Scan(&prefix); err != nil {
		return Invoice{}, err
	}
	if prefix == "" {
		prefix = "RE"
	}
	number, err := issueInvoiceNumber(ctx, tx, a, prefix, orig.NumberOverride)
	if err != nil {
		return Invoice{}, err
	}
	itemsJSON, err := json.Marshal(orig.Items)
	if err != nil {
		return Invoice{}, err
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%s", number, orig.Date, orig.NetCents, orig.GrossCents, itemsJSON))

	if _, err := tx.Exec(ctx, `
UPDATE invoices
SET external_id = $3,
    number = $3,
    number_override = '',
    status = 'open',
    content_hash = $4,
    synced_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`,
		a.TenantID, id, number, hash[:]); err != nil {
		return Invoice{}, err
	}
	if _, err := archiveNativeDocuments(ctx, tx, a, id); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.sent", "invoice", id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}

func retentionUntilDate(invoiceDate string) string {
	d, err := time.Parse(time.DateOnly, invoiceDate)
	if err != nil {
		d = time.Now().UTC()
	}
	return fmt.Sprintf("%04d-12-31", d.Year()+8)
}

func lockInvoiceForEditing(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM invoices WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}

func GetInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	rows, err := tx.Query(ctx, selectDocument+` AND i.id = $3`, a.TenantID, "invoice", id)
	if err != nil {
		return Invoice{}, err
	}
	i, err := pgx.CollectExactlyOneRow(rows, scanDocument)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return i, err
}

// CancelInvoice erstellt eine GoBD-konforme Stornorechnung und markiert das Original als storniert.
func CancelInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}
	if err := lockManualInvoicePayment(ctx, tx, a, id); err != nil {
		return Invoice{}, err
	}
	orig, err := GetInvoice(ctx, tx, a, id)
	if err != nil {
		return Invoice{}, err
	}
	if orig.Issuer != "manduo" || orig.Type == "cancellation" || orig.Type == "credit_note" || orig.Status == "cancelled" || orig.Status == "paid" {
		return Invoice{}, ErrInvalidInvoiceState
	}
	var (
		origRegime  string
		origParties *invoiceParties
	)
	if err := tx.QueryRow(ctx, `SELECT tax_regime, electronic_data FROM invoices WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, orig.ID).Scan(&origRegime, &origParties); err != nil {
		return Invoice{}, err
	}

	stornoNumber, err := issueInvoiceNumber(ctx, tx, a, "ST", "")
	if err != nil {
		return Invoice{}, err
	}
	stornoItems := make([]Item, len(orig.Items))
	for i, it := range orig.Items {
		it.NetCents = -it.NetCents
		it.PriceCents = -it.PriceCents
		stornoItems[i] = it
	}
	itemsJSON, err := json.Marshal(stornoItems)
	if err != nil {
		return Invoice{}, err
	}
	today := time.Now().Format(time.DateOnly)
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%s|%s", stornoNumber, today, -orig.GrossCents, origRegime, itemsJSON))
	if origParties != nil {
		metadata, err := json.Marshal(origParties)
		if err != nil {
			return Invoice{}, err
		}
		hash = sha256.Sum256(append(hash[:], metadata...))
	}

	if _, err := tx.Exec(ctx, `UPDATE invoices SET status = 'cancelled' WHERE tenant_id = $1 AND id = $2`, a.TenantID, orig.ID); err != nil {
		return Invoice{}, err
	}
	if orig.Type == "final" {
		if _, err := tx.Exec(ctx, `DELETE FROM invoice_advance_links WHERE tenant_id = $1 AND final_invoice_id = $2`, a.TenantID, orig.ID); err != nil {
			return Invoice{}, err
		}
	}
	var stornoID uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO invoices (
  tenant_id, customer_id, issuer, kind, external_id, number, type, status, title,
  invoice_date, due_date, currency, net_cents, tax_cents, gross_cents, paid_cents,
  content_hash, items, tax_regime, service_date, advance_received_on, electronic_data,
  cancelled_invoice_id, retention_until, external_reference
) VALUES (
  $1, $2, 'manduo', 'invoice', $3, $3, 'cancellation', 'cancelled', $4,
  $5::date, NULL, $6, $7, $8, $9, 0,
  $10, $11, $12, $13::text::date, $14::text::date, $15,
  $16, $17::date, $18
) RETURNING id`,
		a.TenantID, orig.CustomerID, stornoNumber, "Storno zu "+orig.Number,
		today, orig.Currency, -orig.NetCents, -orig.TaxCents, -orig.GrossCents,
		hash[:], itemsJSON, origRegime, orig.ServiceDate, orig.AdvanceReceivedOn, origParties,
		orig.ID, retentionUntilDate(today), orig.ExternalReference).Scan(&stornoID)
	if err != nil {
		return Invoice{}, err
	}
	if _, err := archiveNativeDocuments(ctx, tx, a, stornoID); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.cancelled", "invoice", orig.ID); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, stornoID)
}

// CreateCreditNote erstellt eine native Gutschrift / Rechnungskorrektur mit eigenem Nummernkreis (GS).
func CreateCreditNote(ctx context.Context, tx pgx.Tx, a database.Actor, in CreditNoteInput) (Invoice, error) {
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}

	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel darf höchstens 200 Zeichen lang sein."
	}
	in.ExternalReference = strings.TrimSpace(in.ExternalReference)
	if utf8.RuneCountInString(in.ExternalReference) > 120 {
		v["externalReference"] = "Externe Referenz darf höchstens 120 Zeichen lang sein."
	}
	if in.TaxRegime != "" {
		switch in.TaxRegime {
		case TaxStandard, TaxSmallBusiness, TaxReverseCharge, TaxEUB2B:
		default:
			v["taxRegime"] = "Ungültiges Steuerregime."
		}
	}
	if in.Date == "" {
		in.Date = time.Now().Format(time.DateOnly)
	} else if day, err := time.Parse(time.DateOnly, in.Date); err != nil || day.Year() == 0 {
		v["date"] = "Ungültiges Belegdatum."
	}
	if in.ServiceDate != nil && *in.ServiceDate != "" {
		if day, err := time.Parse(time.DateOnly, *in.ServiceDate); err != nil || day.Year() == 0 || *in.ServiceDate > in.Date {
			v["serviceDate"] = "Gib ein gültiges Leistungsdatum bis zum Belegdatum an."
		}
	} else {
		in.ServiceDate = nil
	}
	if len(v) > 0 {
		return Invoice{}, v
	}

	// Bei Gutschriften ohne Bezugsrechnung gilt die zentrale Steuereinstellung; bei Bezug zu einer
	// bestehenden Rechnung darf deren historisches Steuerregime beibehalten werden.
	if in.InvoiceID == nil {
		resolvedRegime, resolvedItems, _, err := ResolveTaxRegimeForInvoice(ctx, tx, a, in.TaxRegime, in.Date, in.Items, 0)
		if err != nil {
			return Invoice{}, err
		}
		in.TaxRegime = resolvedRegime
		in.Items = resolvedItems
	} else if in.TaxRegime == "" {
		if ts, err := GetTaxSettings(ctx, tx, a); err == nil {
			in.TaxRegime = ts.TaxRegime
		} else {
			in.TaxRegime = TaxStandard
		}
	}

	cust, err := customers.Get(ctx, tx, a, in.CustomerID)
	if err != nil {
		return Invoice{}, err
	}
	if cust.ArchivedAt != nil {
		return Invoice{}, customers.ErrArchived
	}
	if (in.TaxRegime == TaxReverseCharge || in.TaxRegime == TaxEUB2B) && cust.Kind != customers.Organization {
		return Invoice{}, customers.ValidationError{"taxRegime": "Nur für Organisationen (B2B) zulässig."}
	}
	if in.TaxRegime == TaxEUB2B && !customers.ValidVATID(cust.VATID) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für EU-B2B ist eine gültige USt-IdNr. des Kunden erforderlich."}
	}
	if in.InvoiceID != nil {
		orig, err := GetInvoice(ctx, tx, a, *in.InvoiceID)
		if err != nil {
			return Invoice{}, err
		}
		if orig.CustomerID != in.CustomerID || orig.Issuer != "manduo" || orig.Type == "cancellation" {
			return Invoice{}, ErrInvalidInvoiceState
		}
		if in.ServiceDate == nil && orig.ServiceDate != nil && *orig.ServiceDate <= in.Date {
			in.ServiceDate = orig.ServiceDate
		}
	}
	parties, err := snapshotParties(ctx, tx, a, cust)
	if err != nil {
		return Invoice{}, err
	}
	if parties != nil && (in.TaxRegime == TaxEUB2B || in.TaxRegime == TaxReverseCharge) &&
		(!customers.ValidVATID(parties.Seller.VATID) || !customers.ValidVATID(cust.VATID)) {
		return Invoice{}, customers.ValidationError{"taxRegime": "Für diesen Steuerfall werden die USt-IdNr. von Aussteller und Kunde benötigt."}
	}

	if err := validateInventoryArticles(ctx, tx, a, in.Items); err != nil {
		return Invoice{}, err
	}
	quoteID, quoteNumber, err := resolveQuoteReference(ctx, tx, a, in.QuoteID, in.QuoteNumber)
	if err != nil {
		return Invoice{}, err
	}
	items, netCents, taxCents, grossCents, err := calculateInvoiceTotals(in.TaxRegime, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	for i := range items {
		items[i].NetCents = -items[i].NetCents
		items[i].PriceCents = -items[i].PriceCents
	}
	number, err := issueInvoiceNumber(ctx, tx, a, "GS", invoiceNumberOverride(in.NumberOverride))
	if err != nil {
		return Invoice{}, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Invoice{}, err
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%s", number, in.Date, -netCents, -grossCents, itemsJSON))
	if parties != nil || in.ServiceDate != nil {
		metadata, err := json.Marshal(struct {
			Parties     *invoiceParties
			ServiceDate *string
		}{parties, in.ServiceDate})
		if err != nil {
			return Invoice{}, err
		}
		hash = sha256.Sum256(append(hash[:], metadata...))
	}

	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO invoices (
  tenant_id, customer_id, issuer, kind, external_id, number, type, status, title,
  invoice_date, due_date, currency, net_cents, tax_cents, gross_cents, paid_cents,
  content_hash, items, tax_regime, service_date, electronic_data, cancelled_invoice_id, retention_until,
  quote_id, quote_number, external_reference
) VALUES (
  $1, $2, 'manduo', 'invoice', $3, $3, 'credit_note', 'open', $4,
  $5::date, NULL, 'EUR', $6, $7, $8, 0,
  $9, $10, $11, $12::text::date, $13, $14, $15::date,
  $16, $17, $18
) RETURNING id`,
		a.TenantID, in.CustomerID, number, in.Title, in.Date,
		-netCents, -taxCents, -grossCents, hash[:], itemsJSON, in.TaxRegime,
		in.ServiceDate, parties, in.InvoiceID, retentionUntilDate(in.Date), quoteID, quoteNumber, in.ExternalReference).Scan(&id)
	if err != nil {
		return Invoice{}, err
	}
	if _, err := archiveNativeDocuments(ctx, tx, a, id); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.credit_note_created", "invoice", id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}

// RecordPayment bucht eine Teil- oder Vollzahlung auf eine offene native Rechnung.
func RecordPayment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in PaymentInput) (Invoice, error) {
	return recordPayment(ctx, tx, a, id, in, "manual", nil)
}

// recordPayment verbucht einen Zahlungseingang mit Herkunft (manuell oder Bankabgleich).
func recordPayment(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in PaymentInput, source string, bankTransaction *uuid.UUID) (Invoice, error) {
	paidOn, err := parsePaidOn(in.PaidOn, "paidOn")
	if err != nil {
		return Invoice{}, err
	}
	managed, err := database.Managed(ctx, tx, a)
	if err != nil {
		return Invoice{}, err
	}
	if managed {
		return Invoice{}, ErrManagedExternally
	}
	if in.AmountCents <= 0 {
		return Invoice{}, customers.ValidationError{"amountCents": "Betrag muss größer als 0 sein."}
	}
	if err := lockManualInvoicePayment(ctx, tx, a, id); err != nil {
		return Invoice{}, err
	}
	inv, err := GetInvoice(ctx, tx, a, id)
	if err != nil {
		return Invoice{}, err
	}
	if inv.Issuer != "manduo" || inv.Type == "cancellation" || inv.Type == "credit_note" || inv.Status == "cancelled" || inv.Status == "paid" {
		return Invoice{}, ErrInvalidInvoiceState
	}
	if inv.SubscriptionInvoice && !inv.SEPATransferAllowed {
		return Invoice{}, ErrSubscriptionOnlineOnly
	}
	nextPaid := inv.PaidCents + in.AmountCents
	if nextPaid > inv.GrossCents {
		return Invoice{}, customers.ValidationError{"amountCents": "Zahlung übersteigt den offenen Restbetrag."}
	}
	nextStatus := "partially_paid"
	if nextPaid == inv.GrossCents {
		nextStatus = "paid"
	}
	if err := bookInvoicePayment(ctx, tx, a, inv.ID, in.AmountCents, paidOn, source, bankTransaction, nil); err != nil {
		return Invoice{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET paid_cents = $3, status = $4 WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, inv.ID, nextPaid, nextStatus); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.payment_recorded", "invoice", inv.ID); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, inv.ID)
}
