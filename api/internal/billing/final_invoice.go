package billing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrAdvanceAlreadySettled = errors.New("advance invoice already settled in a final invoice")
	ErrAdvancesExceedTotal   = errors.New("deducted advances exceed final invoice total")
)

type FinalInvoiceInput struct {
	CustomerID           uuid.UUID                `json:"customerId"`
	QuoteID              *uuid.UUID               `json:"quoteId,omitempty"`
	QuoteNumber          string                   `json:"quoteNumber,omitempty"`
	ExternalReference    string                   `json:"externalReference,omitempty"`
	PaymentTerms         string                   `json:"paymentTerms,omitempty"`
	Title                string                   `json:"title"`
	Date                 string                   `json:"date"`
	DueDate              *string                  `json:"dueDate"`
	ServiceDate          *string                  `json:"serviceDate"`
	TaxRegime            string                   `json:"taxRegime"`
	InvoiceDiscountCents int64                    `json:"invoiceDiscountCents,omitempty"`
	Items                []NativeInvoiceItemInput `json:"items"`
	AdvanceInvoiceIDs    []uuid.UUID              `json:"advanceInvoiceIds"`
	ConstructionWork     bool                     `json:"constructionWork"`
	ExemptionCertNumber  string                   `json:"exemptionCertNumber"`
	ExemptionValidUntil  *string                  `json:"exemptionValidUntil"`
	NumberOverride       *string                  `json:"numberOverride,omitempty"`
}

type SettledAdvance struct {
	InvoiceID  uuid.UUID `json:"invoiceId"`
	Number     string    `json:"number"`
	Date       string    `json:"date"`
	NetCents   int64     `json:"netCents"`
	TaxCents   int64     `json:"taxCents"`
	GrossCents int64     `json:"grossCents"`
	PaidCents  int64     `json:"paidCents"`
}

type FinalSettlement struct {
	Advances            []SettledAdvance `json:"advances"`
	DeductedNetCents    int64            `json:"deductedNetCents"`
	DeductedTaxCents    int64            `json:"deductedTaxCents"`
	DeductedGrossCents  int64            `json:"deductedGrossCents"`
	RemainingNetCents   int64            `json:"remainingNetCents"`
	RemainingTaxCents   int64            `json:"remainingTaxCents"`
	RemainingGrossCents int64            `json:"remainingGrossCents"`
	ConstructionWork    bool             `json:"constructionWork"`
	WithholdingTaxCents int64            `json:"withholdingTaxCents"`
	NetTransferCents    int64            `json:"netTransferCents"`
	ExemptionCertNumber string           `json:"exemptionCertNumber,omitempty"`
	ExemptionValidUntil *string          `json:"exemptionValidUntil,omitempty"`
	ExemptionApplied    bool             `json:"exemptionApplied"`
}

// CreateFinalInvoice erstellt eine native Schlussrechnung (Typ 'final') mit vollständiger
// Anrechnung bereits ausgestellter Abschlagsrechnungen (Netto, USt, Brutto nach § 14 Abs. 5 UStG)
// sowie optionaler Bauabzugsteuer-Berechnung (15 % gemäß § 48 EStG bzw. Freistellung nach § 48b EStG).
func CreateFinalInvoice(ctx context.Context, tx pgx.Tx, a database.Actor, in FinalInvoiceInput) (Invoice, error) {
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
		v["date"] = "Ungültiges Rechnungsdatum."
	}
	if in.DueDate != nil && *in.DueDate != "" {
		if day, err := time.Parse(time.DateOnly, *in.DueDate); err != nil || day.Year() == 0 || *in.DueDate < in.Date {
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
	in.ExemptionCertNumber = strings.TrimSpace(in.ExemptionCertNumber)
	if in.ExemptionValidUntil != nil && *in.ExemptionValidUntil != "" {
		if day, err := time.Parse(time.DateOnly, *in.ExemptionValidUntil); err != nil || day.Year() == 0 {
			v["exemptionValidUntil"] = "Ungültiges Gültigkeitsdatum der Freistellungsbescheinigung."
		}
	} else {
		in.ExemptionValidUntil = nil
	}
	if len(v) > 0 {
		return Invoice{}, v
	}

	// Zentrale Steuereinstellung & § 19 UStG prüfen (bereits abgerechnete Abschläge werden vorab abgezogen).
	var existingAdvNet int64
	if len(in.AdvanceInvoiceIDs) > 0 {
		_ = tx.QueryRow(ctx, `
SELECT COALESCE(SUM(net_cents), 0)::bigint
FROM invoices
WHERE tenant_id = $1 AND id = ANY($2) AND type = 'advance' AND status <> 'cancelled' AND removed_at IS NULL`,
			a.TenantID, in.AdvanceInvoiceIDs).Scan(&existingAdvNet)
	}
	_, pendingNet, _, _, err := calculateInvoiceTotals(TaxSmallBusiness, in.Items, in.InvoiceDiscountCents)
	if err != nil {
		return Invoice{}, err
	}
	pendingDeltaNet := max(0, pendingNet-existingAdvNet)
	resolvedRegime, resolvedItems, _, err := ResolveTaxRegimeForInvoice(
		ctx, tx, a, in.TaxRegime, in.Date, in.Items, pendingDeltaNet,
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

	// Abschlagsrechnungen laden, sperren und anrechnen (Doppelverrechnung ausgeschlossen).
	seenAdv := map[uuid.UUID]bool{}
	var advances []SettledAdvance
	var deductedNet, deductedTax, deductedGross int64
	for _, advID := range in.AdvanceInvoiceIDs {
		if seenAdv[advID] {
			continue
		}
		seenAdv[advID] = true
		var (
			adv       SettledAdvance
			advCustID uuid.UUID
			advIssuer string
			advType   string
			advStatus string
		)
		err := tx.QueryRow(ctx, `
SELECT id, customer_id, issuer, type, status, number, to_char(invoice_date, 'YYYY-MM-DD'),
       net_cents, tax_cents, gross_cents, paid_cents
FROM invoices
WHERE tenant_id = $1 AND id = $2 AND kind = 'invoice' AND removed_at IS NULL
FOR SHARE`, a.TenantID, advID).
			Scan(&adv.InvoiceID, &advCustID, &advIssuer, &advType, &advStatus,
				&adv.Number, &adv.Date, &adv.NetCents, &adv.TaxCents, &adv.GrossCents, &adv.PaidCents)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invoice{}, customers.ErrNotFound
		}
		if err != nil {
			return Invoice{}, err
		}
		if advCustID != in.CustomerID || advIssuer != "manduo" || advType != "advance" || advStatus == "cancelled" || advStatus == "draft" {
			return Invoice{}, ErrInvalidInvoiceState
		}
		advances = append(advances, adv)
		deductedNet += adv.NetCents
		deductedTax += adv.TaxCents
		deductedGross += adv.GrossCents
	}
	if deductedGross > grossCents {
		return Invoice{}, ErrAdvancesExceedTotal
	}
	remainingNet := netCents - deductedNet
	remainingTax := taxCents - deductedTax
	remainingGross := grossCents - deductedGross

	// Bauabzugsteuer (§§ 48, 48b EStG): 15 % auf den noch fälligen Bruttobetrag für B2B-Bauleistungen
	// ohne gültige Freistellungsbescheinigung.
	certNum := in.ExemptionCertNumber
	certUntil := in.ExemptionValidUntil
	if certNum == "" && parties != nil && parties.Seller.ExemptionCertNumber != "" {
		certNum = parties.Seller.ExemptionCertNumber
		certUntil = parties.Seller.ExemptionValidUntil
	}
	exemptionApplied := false
	var withholdingCents int64
	if in.ConstructionWork && cust.Kind == customers.Organization {
		if certNum != "" && certUntil != nil && *certUntil >= in.Date {
			exemptionApplied = true
		} else if remainingGross > 0 {
			withholdingCents = (remainingGross*15 + 50) / 100
		}
	}

	settlement := FinalSettlement{
		Advances:            advances,
		DeductedNetCents:    deductedNet,
		DeductedTaxCents:    deductedTax,
		DeductedGrossCents:  deductedGross,
		RemainingNetCents:   remainingNet,
		RemainingTaxCents:   remainingTax,
		RemainingGrossCents: remainingGross,
		ConstructionWork:    in.ConstructionWork,
		WithholdingTaxCents: withholdingCents,
		NetTransferCents:    remainingGross - withholdingCents,
		ExemptionCertNumber: certNum,
		ExemptionValidUntil: certUntil,
		ExemptionApplied:    exemptionApplied,
	}
	if settlement.Advances == nil {
		settlement.Advances = []SettledAdvance{}
	}

	var prefix string
	if err := tx.QueryRow(ctx, `SELECT invoice_prefix FROM tenants WHERE id = $1`, a.TenantID).Scan(&prefix); err != nil {
		return Invoice{}, err
	}
	if prefix == "" {
		prefix = "RE"
	}
	number, err := issueInvoiceNumber(ctx, tx, a, prefix, invoiceNumberOverride(in.NumberOverride))
	if err != nil {
		return Invoice{}, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return Invoice{}, err
	}
	settlementJSON, err := json.Marshal(settlement)
	if err != nil {
		return Invoice{}, err
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%s|%s", number, in.Date, netCents, grossCents, itemsJSON, settlementJSON))
	if parties != nil {
		metadata, err := json.Marshal(parties)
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
  content_hash, items, tax_regime, service_date, electronic_data, retention_until,
  final_settlement, withholding_tax_cents, quote_id, quote_number, external_reference, payment_terms
) VALUES (
  $1, $2, 'manduo', 'invoice', $3, $3, 'final', 'open', $4,
  $5::date, $6::text::date, 'EUR', $7, $8, $9, 0,
  $10, $11, $12, $13::text::date, $14, $15::date,
  $16, $17, $18, $19, $20, $21
) RETURNING id`,
		a.TenantID, in.CustomerID, number, in.Title, in.Date, in.DueDate,
		netCents, taxCents, grossCents, hash[:], itemsJSON, in.TaxRegime,
		in.ServiceDate, parties, retentionUntilDate(in.Date),
		settlementJSON, withholdingCents, quoteID, quoteNumber, in.ExternalReference, strings.TrimSpace(in.PaymentTerms)).Scan(&id)
	if err != nil {
		return Invoice{}, err
	}
	for _, adv := range advances {
		if _, err := tx.Exec(ctx, `
INSERT INTO invoice_advance_links (tenant_id, final_invoice_id, advance_invoice_id)
VALUES ($1, $2, $3)`, a.TenantID, id, adv.InvoiceID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return Invoice{}, ErrAdvanceAlreadySettled
			}
			return Invoice{}, err
		}
	}
	if _, err := archiveNativeDocuments(ctx, tx, a, id); err != nil {
		return Invoice{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.final_created", "invoice", id); err != nil {
		return Invoice{}, err
	}
	return GetInvoice(ctx, tx, a, id)
}
