package projects

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type ExtraWorkInvoiceInput struct {
	CompleteProject bool   `json:"completeProject,omitempty"`
	Title           string `json:"title,omitempty"`
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= max {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// CreateExtraWorkInvoiceDraft übernimmt alle offenen Zusatzleistungen eines Projekts
// (Zusatzleistungs-Zeiten zum effektiven Stundensatz + offene manuelle Zusatzleistungen)
// in einen nativen Manduo-Rechnungsentwurf und schließt das Projekt auf Wunsch in derselben Transaktion ab.
func CreateExtraWorkInvoiceDraft(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ExtraWorkInvoiceInput) (billing.Invoice, error) {
	p, err := lockBillingProject(ctx, tx, a, id)
	if err != nil {
		return billing.Invoice{}, err
	}
	if in.CompleteProject {
		var running bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM time_entries WHERE tenant_id = $1 AND project_id = $2 AND ended_at IS NULL AND deleted_at IS NULL)`, a.TenantID, id).Scan(&running); err != nil {
			return billing.Invoice{}, err
		}
		if running {
			return billing.Invoice{}, ErrRunning
		}
	}

	rate, err := GetRate(ctx, tx, a, &p.CustomerID, &id)
	if err != nil {
		return billing.Invoice{}, err
	}
	rateCents := int64(0)
	if rate.Effective != nil {
		rateCents = *rate.Effective
	}

	settings, err := billing.GetTaxSettings(ctx, tx, a)
	if err != nil {
		return billing.Invoice{}, err
	}
	taxRegime := billing.TaxStandard
	taxRate := int64(1900)
	if settings.Locked {
		taxRegime = settings.TaxRegime
		if taxRegime == billing.TaxStandard {
			taxRate = settings.DefaultVATRate
		} else {
			taxRate = 0
		}
	}

	allTimeExtras, err := extraTimeEntries(ctx, tx, a, id)
	if err != nil {
		return billing.Invoice{}, err
	}
	allManualExtras, err := extraWork(ctx, tx, a, id)
	if err != nil {
		return billing.Invoice{}, err
	}

	var (
		items       []billing.NativeInvoiceItemInput
		timeIDs     []uuid.UUID
		extraWorkID []uuid.UUID
	)

	for _, et := range allTimeExtras {
		if et.Invoiced {
			continue
		}
		dayLabel := et.Date
		if parsed, err := time.Parse(time.DateOnly, et.Date); err == nil {
			dayLabel = parsed.Format("02.01.2006")
		}
		taskTitle := ""
		if et.Task != nil {
			taskTitle = strings.TrimSpace(*et.Task)
		}
		desc := strings.TrimSpace(et.Description)
		var name, itemText string
		switch {
		case taskTitle != "" && desc != "":
			name = truncateRunes(taskTitle, 200)
			itemText = dayLabel + " – " + desc
		case desc != "":
			name = truncateRunes(desc, 200)
			itemText = "Zusatzleistung vom " + dayLabel
		case taskTitle != "":
			name = truncateRunes(taskTitle, 200)
			itemText = "Zusatzleistung vom " + dayLabel
		default:
			name = "Zusatzleistung"
			itemText = "Zusatzleistung vom " + dayLabel
		}
		qtyMilli := (et.BillableMinutes * 1000) / 60
		if qtyMilli <= 0 {
			qtyMilli = 250
		}
		items = append(items, billing.NativeInvoiceItemInput{
			Name:          name,
			Text:          itemText,
			Unit:          "Std",
			QuantityMilli: qtyMilli,
			PriceCents:    rateCents,
			TaxRate:       taxRate,
		})
		timeIDs = append(timeIDs, et.ID)
	}

	// Manuelle Zusatzleistungen chronologisch übernehmen (extraWork liefert DESC).
	for i := len(allManualExtras) - 1; i >= 0; i-- {
		ew := allManualExtras[i]
		if ew.InvoiceID != nil {
			continue
		}
		priceCents := int64(0)
		if ew.NetCents != nil {
			priceCents = *ew.NetCents
		}
		items = append(items, billing.NativeInvoiceItemInput{
			Name:          truncateRunes(ew.Title, 200),
			Text:          strings.TrimSpace(ew.Description),
			Unit:          "pauschal",
			QuantityMilli: 1000,
			PriceCents:    priceCents,
			TaxRate:       taxRate,
		})
		extraWorkID = append(extraWorkID, ew.ID)
	}

	if len(items) == 0 {
		return billing.Invoice{}, ErrNoOpenExtraWork
	}

	if in.CompleteProject && p.Status != "completed" {
		if _, err := tx.Exec(ctx, `UPDATE projects SET status = 'completed' WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
			return billing.Invoice{}, err
		}
		if err := database.Audit(ctx, tx, a, "project.completed", "project", id); err != nil {
			return billing.Invoice{}, err
		}
	}

	now := time.Now()
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		now = now.In(loc)
	}
	today := now.Format(time.DateOnly)
	dueDate := now.AddDate(0, 0, 14).Format(time.DateOnly)

	title := truncateRunes(in.Title, 200)
	if title == "" {
		title = truncateRunes("Zusatzleistungen – "+p.Title, 200)
	}

	inv, err := billing.CreateNativeInvoice(ctx, tx, a, billing.NativeInvoiceInput{
		CustomerID:   p.CustomerID,
		Type:         "invoice",
		QuoteID:      p.QuoteID,
		Title:        title,
		Date:         today,
		DueDate:      &dueDate,
		PaymentTerms: "Zahlungsbedingungen: Zahlung innerhalb von 14 Tagen ab Rechnungseingang ohne Abzüge.",
		TaxRegime:    taxRegime,
		Draft:        true,
		Items:        items,
	})
	if err != nil {
		return billing.Invoice{}, err
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO project_invoice_links (tenant_id, customer_id, project_id, invoice_id)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, a.TenantID, p.CustomerID, id, inv.ID); err != nil {
		return billing.Invoice{}, err
	}

	if len(timeIDs) > 0 {
		if _, err := tx.Exec(ctx, `
UPDATE time_entries SET invoice_id = $3, version = version + 1
WHERE tenant_id = $1 AND id = ANY($2)`, a.TenantID, timeIDs, inv.ID); err != nil {
			return billing.Invoice{}, err
		}
	}
	if len(extraWorkID) > 0 {
		if _, err := tx.Exec(ctx, `
UPDATE project_extra_work SET invoice_id = $3
WHERE tenant_id = $1 AND id = ANY($2)`, a.TenantID, extraWorkID, inv.ID); err != nil {
			return billing.Invoice{}, err
		}
	}

	if err := database.Audit(ctx, tx, a, "project.extra_work_invoice_draft_created", "project", id); err != nil {
		return billing.Invoice{}, err
	}
	return inv, nil
}
