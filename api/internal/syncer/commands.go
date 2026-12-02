package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

type sevdeskCmd struct {
	id, customer      uuid.UUID
	invoiceID         *uuid.UUID
	kind              string
	payload           []byte
	previewGrossCents int64
}

var errCommandConflict = errors.New("sevdesk amount differs from preview")

// commands überträgt Rechnungs- und Stornoaufträge nach sevDesk. Vor jedem POST wird zuerst
// gesucht, sodass Timeouts und Wiederholungen niemals eine Doppelrechnung erzeugen.
func (s *Syncer) commands(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	var list []sevdeskCmd
	err := s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT id, customer_id, invoice_id, kind, payload, preview_gross_cents
FROM sevdesk_commands
WHERE tenant_id = $1 AND status = 'pending' AND next_attempt_at <= now()
ORDER BY id LIMIT 50`, j.tenant)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (c sevdeskCmd, err error) {
			err = row.Scan(&c.id, &c.customer, &c.invoiceID, &c.kind, &c.payload, &c.previewGrossCents)
			return c, err
		})
		return err
	})
	if err != nil || len(list) == 0 {
		return err
	}
	for _, cmd := range list {
		var externalID string
		var cmdErr error
		switch cmd.kind {
		case "create_invoice":
			externalID, cmdErr = s.runCreateInvoiceCmd(ctx, j, client, cmd)
		case "cancel_invoice":
			externalID, cmdErr = s.runCancelInvoiceCmd(ctx, j, client, cmd)
		default:
			cmdErr = impossible("Unbekannter sevDesk-Auftragstyp.")
		}
		if errors.Is(cmdErr, sevdesk.ErrUnauthorized) || errors.Is(cmdErr, errLease) || ctx.Err() != nil {
			return userError{cmdErr}
		}
		if cmdErr == nil {
			stats.Commands++
		} else {
			s.Log.Error("sevdesk command failed", "tenant", j.tenant, "command", cmd.id, "kind", cmd.kind, "error", cmdErr)
		}
		err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
			switch {
			case cmdErr == nil:
				if _, err := tx.Exec(ctx, `
UPDATE sevdesk_commands SET status = 'synced', external_id = $3, error = NULL, transferred_at = now()
WHERE tenant_id = $1 AND id = $2`, j.tenant, cmd.id, externalID); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.command_synced", "sevdesk_command", cmd.id)
			case errors.Is(cmdErr, errCommandConflict):
				if _, err := tx.Exec(ctx, `
UPDATE sevdesk_commands SET status = 'conflict', external_id = nullif($3, ''), error = $4
WHERE tenant_id = $1 AND id = $2`, j.tenant, cmd.id, externalID, publicError(cmdErr)); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.command_conflict", "sevdesk_command", cmd.id)
			case errors.Is(cmdErr, sevdesk.ErrRejected) || errors.Is(cmdErr, errDraft):
				if _, err := tx.Exec(ctx, `
UPDATE sevdesk_commands SET status = 'rejected', error = $3
WHERE tenant_id = $1 AND id = $2`, j.tenant, cmd.id, publicError(cmdErr)); err != nil {
					return err
				}
				return database.Audit(ctx, tx, a, "sevdesk.command_rejected", "sevdesk_command", cmd.id)
			default:
				_, err := tx.Exec(ctx, `
UPDATE sevdesk_commands
SET attempts = attempts + 1, error = $3,
    next_attempt_at = now() + make_interval(mins => least(60, 1 << least(attempts, 6)))
WHERE tenant_id = $1 AND id = $2`, j.tenant, cmd.id, publicError(cmdErr))
				return err
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Syncer) runCreateInvoiceCmd(ctx context.Context, j job, client *sevdesk.Client, cmd sevdeskCmd) (string, error) {
	var in billing.NativeInvoiceInput
	if err := json.Unmarshal(cmd.payload, &in); err != nil {
		return "", impossible("Auftragsdaten nicht lesbar.")
	}
	invoices, err := client.Invoices(ctx)
	if err != nil {
		return "", userError{err}
	}
	note := marker(cmd.id)
	findByNote := func(list []sevdesk.Invoice) *sevdesk.Invoice {
		for idx := range list {
			if string(list[idx].InternalNote) == note {
				return &list[idx]
			}
		}
		return nil
	}
	// Idempotenz: Nach einem Timeout zuerst suchen, bevor jemals neu angelegt wird.
	if found := findByNote(invoices); found != nil {
		return verifySevdeskGross(found, cmd.previewGrossCents)
	}

	var contact string
	var customer customers.Customer
	err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) (err error) {
		if customer, err = customers.Get(ctx, tx, a, cmd.customer); err != nil {
			return err
		}
		contact, err = ref(ctx, tx, j.tenant, cmd.customer, nil)
		return err
	})
	if err != nil {
		return "", err
	}
	if contact == "" {
		return "", userError{errors.New("der Kunde ist noch nicht in sevDesk")}
	}
	reference := latest(invoices, contact)
	if reference == nil || reference.ContactPerson == nil {
		return "", impossible("In sevDesk fehlt eine Referenzrechnung für den Ansprechpartner.")
	}
	countryCode := customer.Country
	if countryCode == "" {
		countryCode = "DE"
	}
	country, err := client.Country(ctx, countryCode)
	if err != nil {
		return "", userError{err}
	}
	unity, err := client.HourUnity(ctx)
	if err != nil {
		return "", userError{err}
	}
	taxRuleID := "1"
	taxText := "Umsatzsteuer 19%"
	defaultRate := 19.0
	switch in.TaxRegime {
	case billing.TaxSmallBusiness:
		taxRuleID, taxText, defaultRate = "11", "Steuerbefreit nach § 19 UStG", 0
	case billing.TaxReverseCharge:
		taxRuleID, taxText, defaultRate = "17", "Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG)", 0
	case billing.TaxEUB2B:
		taxRuleID, taxText, defaultRate = "18", "Innergemeinschaftliche Leistung (Reverse Charge)", 0
	}
	positions := make([]sevdesk.NewPosition, 0, len(in.Items))
	for _, it := range in.Items {
		rate := float64(it.TaxRate) / 100.0
		if in.TaxRegime != billing.TaxStandard {
			rate = 0
		}
		positions = append(positions, sevdesk.NewPosition{
			ObjectName: "InvoicePos",
			MapAll:     true,
			Unity:      sevdesk.NewRef{ID: unity, ObjectName: "Unity"},
			TaxRate:    rate,
			Quantity:   float64(it.QuantityMilli) / 1000.0,
			Price:      float64(it.PriceCents) / 100.0,
			Name:       it.Name,
			Text:       it.Text,
		})
	}
	newInv := sevdesk.NewInvoice{
		ObjectName:     "Invoice",
		MapAll:         true,
		Contact:        sevdesk.NewRef{ID: contact, ObjectName: "Contact"},
		ContactPerson:  sevdesk.NewRef{ID: reference.ContactPerson.ID, ObjectName: "SevUser"},
		InvoiceDate:    in.Date,
		Header:         in.Title,
		Status:         "200",
		AddressCountry: sevdesk.NewRef{ID: country, ObjectName: "StaticCountry"},
		Address:        customer.DisplayName + "\n" + customer.Street + "\n" + customer.PostalCode + " " + customer.City,
		TaxRate:        defaultRate,
		TaxRule:        sevdesk.NewRef{ID: taxRuleID, ObjectName: "TaxRule"},
		TaxText:        taxText,
		TaxType:        "default",
		InvoiceType:    "RE",
		Currency:       "EUR",
		InternalNote:   note,
	}
	if in.ServiceDate != nil && *in.ServiceDate != "" {
		newInv.DeliveryDate = *in.ServiceDate
	}
	if err := client.CreateInvoice(ctx, newInv, positions); err != nil {
		return "", userError{err}
	}
	if invoices, err = client.Invoices(ctx); err != nil {
		return "", userError{err}
	}
	if found := findByNote(invoices); found != nil {
		return verifySevdeskGross(found, cmd.previewGrossCents)
	}
	return "", userError{errors.New("sevDesk hat die Rechnung noch nicht bestätigt")}
}

func verifySevdeskGross(found *sevdesk.Invoice, previewGrossCents int64) (string, error) {
	actual, err := cents(found.Gross)
	if err != nil {
		return found.ID, nil
	}
	if previewGrossCents > 0 && actual > 0 && math.Abs(float64(actual-previewGrossCents)) > 1 {
		return found.ID, userError{fmt.Errorf("%w: Vorschau %d Cent, sevDesk %d Cent", errCommandConflict, previewGrossCents, actual)}
	}
	return found.ID, nil
}

func (s *Syncer) runCancelInvoiceCmd(ctx context.Context, j job, client *sevdesk.Client, cmd sevdeskCmd) (string, error) {
	var meta struct {
		ExternalInvoiceID string `json:"externalInvoiceId"`
	}
	if err := json.Unmarshal(cmd.payload, &meta); err != nil || meta.ExternalInvoiceID == "" {
		return "", impossible("Externe Rechnungs-ID fehlt.")
	}
	invoices, err := client.Invoices(ctx)
	if err != nil {
		return "", userError{err}
	}
	findStorno := func(list []sevdesk.Invoice) string {
		for _, i := range list {
			if i.Type == "SR" && i.Origin != nil && i.Origin.ObjectName == "Invoice" && i.Origin.ID == meta.ExternalInvoiceID {
				return i.ID
			}
		}
		return ""
	}
	// Idempotenz: bereits stornierte Rechnung nicht doppelt stornieren.
	if stornoID := findStorno(invoices); stornoID != "" {
		return stornoID, nil
	}
	for _, invoice := range invoices {
		if invoice.ID == meta.ExternalInvoiceID && invoice.Status == "1000" {
			return "", impossible("Bezahlte Rechnungen können nicht storniert werden.")
		}
	}
	var paid bool
	err = s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM invoices WHERE tenant_id = $1 AND id = $2 AND status = 'paid'
)`, j.tenant, cmd.invoiceID).Scan(&paid)
	})
	if err != nil {
		return "", err
	}
	if paid {
		return "", impossible("Bezahlte Rechnungen können nicht storniert werden.")
	}
	stornoID, err := client.CancelInvoice(ctx, meta.ExternalInvoiceID)
	if err != nil {
		return "", userError{err}
	}
	if stornoID != "" {
		return stornoID, nil
	}
	if invoices, err = client.Invoices(ctx); err != nil {
		return "", userError{err}
	}
	if stornoID = findStorno(invoices); stornoID != "" {
		return stornoID, nil
	}
	return "", userError{errors.New("sevDesk hat die Stornorechnung noch nicht bestätigt")}
}

// syncPayments meldet in Manduo eingegangene Online-Zahlungen über das konfigurierte
// Verrechnungskonto zurück nach sevDesk (Plan §4.2 Regel 8).
func (s *Syncer) syncPayments(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	type pendingPayment struct {
		paymentID       uuid.UUID
		invoiceID       uuid.UUID
		externalID      string
		clearingAccount string
		amountCents     int64
		paidDate        string
	}
	var list []pendingPayment
	err := s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT p.id, p.invoice_id, i.external_id, pp.clearing_account, p.amount_cents,
       to_char(coalesce(p.paid_at, p.created_at) AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD')
FROM online_payments p
JOIN invoices i ON i.tenant_id = p.tenant_id AND i.id = p.invoice_id
JOIN payment_providers pp ON pp.tenant_id = p.tenant_id AND pp.provider = p.provider
WHERE p.tenant_id = $1
  AND i.issuer = 'sevdesk'
  AND p.status IN ('paid', 'partially_refunded', 'refunded')
  AND NOT p.sevdesk_synced
  AND btrim(pp.clearing_account) <> ''
ORDER BY p.created_at ASC LIMIT 50`, j.tenant)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (x pendingPayment, err error) {
			err = row.Scan(&x.paymentID, &x.invoiceID, &x.externalID, &x.clearingAccount, &x.amountCents, &x.paidDate)
			return x, err
		})
		return err
	})
	if err != nil || len(list) == 0 {
		return err
	}
	invoices, err := client.Invoices(ctx)
	if err != nil {
		return userError{err}
	}
	paidInSevdesk := map[string]int64{}
	for _, inv := range invoices {
		if p, err := cents(inv.Paid); err == nil {
			paidInSevdesk[inv.ID] = p
		}
	}
	for _, pay := range list {
		// Wenn sevDesk den Betrag bereits als bezahlt führt, keine Doppelbuchung erzeugen.
		if paidInSevdesk[pay.externalID] < pay.amountCents {
			if err := client.BookInvoicePayment(ctx, pay.externalID, pay.clearingAccount, float64(pay.amountCents)/100.0, pay.paidDate); err != nil {
				if errors.Is(err, sevdesk.ErrUnauthorized) || ctx.Err() != nil {
					return userError{err}
				}
				s.Log.Error("sevdesk payment sync failed", "tenant", j.tenant, "payment", pay.paymentID, "error", err)
				continue
			}
			paidInSevdesk[pay.externalID] += pay.amountCents
		}
		if err := s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
			if _, err := tx.Exec(ctx, `UPDATE online_payments SET sevdesk_synced = true, updated_at = now() WHERE tenant_id = $1 AND id = $2`,
				j.tenant, pay.paymentID); err != nil {
				return err
			}
			return database.Audit(ctx, tx, a, "sevdesk.payment_synced", "online_payment", pay.paymentID)
		}); err != nil {
			return err
		}
		stats.Payments++
	}
	return nil
}
