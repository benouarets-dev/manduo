package billing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// Reminder repräsentiert eine Mahnstufe (1: Zahlungserinnerung, 2: 1. Mahnung, 3: 2. / Letzte Mahnung).
type Reminder struct {
	ID                 uuid.UUID `json:"id"`
	InvoiceID          uuid.UUID `json:"invoiceId"`
	InvoiceNumber      string    `json:"invoiceNumber"`
	CustomerID         uuid.UUID `json:"customerId"`
	Customer           string    `json:"customer"`
	Level              int       `json:"level"`
	Number             string    `json:"number"`
	Date               string    `json:"date"`
	DueDate            string    `json:"dueDate"`
	OpenCents          int64     `json:"openCents"`
	FeeCents           int64     `json:"feeCents"`
	DefaultChargeCents int64     `json:"defaultChargeCents"`
	InterestCents      int64     `json:"interestCents"`
	TotalCents         int64     `json:"totalCents"`
	Note               string    `json:"note"`
	CreatedAt          time.Time `json:"createdAt"`
}

type ReminderInput struct {
	Date                 string `json:"date"`
	DueDate              string `json:"dueDate"`
	FeeCents             int64  `json:"feeCents"`
	IncludeDefaultCharge bool   `json:"includeDefaultCharge"`
	ExpectedLevel        int    `json:"expectedLevel"`
	InterestCents        *int64 `json:"interestCents"`
	Note                 string `json:"note"`
}

func reminderLevelLabel(level int) string {
	switch level {
	case 1:
		return "Zahlungserinnerung"
	case 2:
		return "1. Mahnung"
	case 3:
		return "2. Mahnung (Letzte Mahnung)"
	default:
		return "Mahnung"
	}
}

// ListReminders liefert alle Mahnungen einer Rechnung aufsteigend nach Mahnstufe.
func ListReminders(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID uuid.UUID) ([]Reminder, error) {
	if _, err := GetInvoice(ctx, tx, a, invoiceID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT r.id, r.invoice_id, i.number, r.customer_id, c.display_name, r.level, r.number,
       to_char(r.reminder_date, 'YYYY-MM-DD'), to_char(r.due_date, 'YYYY-MM-DD'),
       r.open_cents, r.fee_cents, r.default_charge_cents, r.interest_cents, r.note, r.created_at
FROM invoice_reminders r
JOIN invoices i ON i.tenant_id = r.tenant_id AND i.id = r.invoice_id
JOIN customers c ON c.tenant_id = r.tenant_id AND c.id = r.customer_id
WHERE r.tenant_id = $1 AND r.invoice_id = $2
ORDER BY r.level ASC`, a.TenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r Reminder, err error) {
		err = row.Scan(&r.ID, &r.InvoiceID, &r.InvoiceNumber, &r.CustomerID, &r.Customer,
			&r.Level, &r.Number, &r.Date, &r.DueDate, &r.OpenCents, &r.FeeCents, &r.DefaultChargeCents, &r.InterestCents,
			&r.Note, &r.CreatedAt)
		r.TotalCents = r.OpenCents + r.FeeCents + r.DefaultChargeCents + r.InterestCents
		return r, err
	})
}

// CreateReminder erstellt die nächste Mahnstufe (1 -> 2 -> 3) für eine überfällige offene Rechnung
// inkl. unveränderlich archiviertem Mahnungs-PDF und optionaler Verzugszinsberechnung (§ 288 BGB).
func CreateReminder(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID uuid.UUID, in ReminderInput) (Reminder, error) {
	inv, err := lockInvoiceForEditing(ctx, tx, a, invoiceID)
	if err != nil {
		return Reminder{}, err
	}
	if inv.Type == "cancellation" || inv.Type == "credit_note" ||
		(inv.Status != "open" && inv.Status != "partially_paid") ||
		inv.GrossCents <= inv.PaidCents {
		return Reminder{}, ErrInvalidInvoiceState
	}

	v := customers.ValidationError{}
	today := time.Now().In(berlinTZ).Format(time.DateOnly)
	if in.Date == "" {
		in.Date = today
	}
	remDate, err := time.Parse(time.DateOnly, in.Date)
	if err != nil || remDate.Year() == 0 {
		v["date"] = "Ungültiges Mahndatum."
	}
	if in.DueDate == "" && err == nil {
		in.DueDate = remDate.AddDate(0, 0, 7).Format(time.DateOnly)
	}
	dueDate, dueErr := time.Parse(time.DateOnly, in.DueDate)
	if dueErr != nil || dueDate.Year() == 0 || (err == nil && in.DueDate < in.Date) {
		v["dueDate"] = "Zahlungsziel muss am oder nach dem Mahndatum liegen."
	}
	if in.FeeCents < 0 || in.FeeCents > 100_000 {
		v["feeCents"] = "Mahngebühr muss zwischen 0 € und 1.000 € liegen."
	}
	if in.InterestCents != nil && (*in.InterestCents < 0 || *in.InterestCents > 10_000_000) {
		v["interestCents"] = "Ungültige Verzugszinsen."
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 2000 {
		v["note"] = "Höchstens 2000 Zeichen."
	}
	if len(v) > 0 {
		return Reminder{}, v
	}

	// Überfälligkeit prüfen: Rechnung muss ein Fälligkeitsdatum vor dem Mahndatum besitzen.
	if inv.DueDate == nil || *inv.DueDate >= in.Date {
		return Reminder{}, ErrInvalidInvoiceState
	}

	var maxLevel int
	if err := tx.QueryRow(ctx, `
SELECT COALESCE(MAX(level), 0)
FROM invoice_reminders
WHERE tenant_id = $1 AND invoice_id = $2`, a.TenantID, invoiceID).Scan(&maxLevel); err != nil {
		return Reminder{}, err
	}
	nextLevel := maxLevel + 1
	if nextLevel > 3 || (in.ExpectedLevel != 0 && in.ExpectedLevel != nextLevel) {
		return Reminder{}, ErrInvalidInvoiceState
	}

	cust, err := customers.Get(ctx, tx, a, inv.CustomerID)
	if err != nil {
		return Reminder{}, err
	}
	var defaultChargeCents int64
	if in.IncludeDefaultCharge {
		switch {
		case nextLevel != 2:
			v["includeDefaultCharge"] = "Die Verzugspauschale ist in der ersten Mahnung verfügbar."
		case cust.Kind != customers.Organization:
			v["includeDefaultCharge"] = "Die Verzugspauschale ist für als Organisation geführte Kunden verfügbar."
		case inv.Currency != "EUR":
			v["includeDefaultCharge"] = "Die Verzugspauschale ist bei Rechnungen in Euro verfügbar."
		case *inv.DueDate >= today:
			v["includeDefaultCharge"] = "Die Rechnung muss bereits überfällig sein."
		case in.FeeCents != 0:
			v["feeCents"] = "Wähle für die Verzugspauschale keine zusätzliche Mahngebühr."
		default:
			defaultChargeCents = 4000
		}
		if len(v) > 0 {
			return Reminder{}, v
		}
	}

	openCents := inv.GrossCents - inv.PaidCents
	var interestCents int64
	if in.InterestCents != nil {
		interestCents = *in.InterestCents
	} else if nextLevel >= 2 {
		// Verzugszinsen nach § 288 BGB: B2B 9 %-Punkte + Basiszinssatz (~12 % p.a.), B2C 5 %-Punkte (~8 % p.a.).
		annualBps := int64(800) // 8,00 % p.a. für Verbraucher
		if cust.Kind == customers.Organization {
			annualBps = 1200 // 12,00 % p.a. für Unternehmer
		}
		invDue, _ := time.Parse(time.DateOnly, *inv.DueDate)
		overdueDays := int64(math.Max(0, remDate.Sub(invDue).Hours()/24))
		interestCents = (openCents*annualBps*overdueDays + 1_825_000) / 3_650_000
	}

	number, err := database.Number(ctx, tx, a, "MH")
	if err != nil {
		return Reminder{}, err
	}

	r := Reminder{
		InvoiceID:          inv.ID,
		InvoiceNumber:      inv.Number,
		CustomerID:         inv.CustomerID,
		Customer:           inv.Customer,
		Level:              nextLevel,
		Number:             number,
		Date:               in.Date,
		DueDate:            in.DueDate,
		OpenCents:          openCents,
		FeeCents:           in.FeeCents,
		DefaultChargeCents: defaultChargeCents,
		InterestCents:      interestCents,
		TotalCents:         openCents + in.FeeCents + defaultChargeCents + interestCents,
		Note:               in.Note,
	}
	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	pdfBytes, err := renderReminderPDF(stationery, cust, inv, r)
	if err != nil {
		return Reminder{}, err
	}

	pdfData, pdfKey := blobs.Offload(ctx, a.TenantID, "reminders", pdfBytes, "application/pdf")
	err = tx.QueryRow(ctx, `
INSERT INTO invoice_reminders (
  tenant_id, invoice_id, customer_id, level, number, reminder_date, due_date,
  open_cents, fee_cents, default_charge_cents, interest_cents, note, pdf_content, pdf_key
) VALUES ($1, $2, $3, $4, $5, $6::date, $7::date, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, created_at`,
		a.TenantID, inv.ID, inv.CustomerID, nextLevel, number, in.Date, in.DueDate,
		openCents, in.FeeCents, defaultChargeCents, interestCents, in.Note, pdfData, pdfKey).Scan(&r.ID, &r.CreatedAt)
	if err != nil {
		return Reminder{}, err
	}
	if err := database.Audit(ctx, tx, a, "invoice.reminder_created", "invoice", inv.ID); err != nil {
		return Reminder{}, err
	}
	return r, nil
}

// ReminderPDF liefert das unveränderlich archivierte PDF einer Mahnung.
func ReminderPDF(ctx context.Context, tx pgx.Tx, a database.Actor, invoiceID, reminderID uuid.UUID) (string, []byte, error) {
	var number string
	var pdf []byte
	var key *string
	err := tx.QueryRow(ctx, `
SELECT number, pdf_content, pdf_key
FROM invoice_reminders
WHERE tenant_id = $1 AND invoice_id = $2 AND id = $3`, a.TenantID, invoiceID, reminderID).Scan(&number, &pdf, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, customers.ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	pdf, err = blobs.Resolve(ctx, pdf, key)
	return number + ".pdf", pdf, err
}

func renderReminderPDF(s pdfstyle.Stationery, cust customers.Customer, inv Invoice, r Reminder) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle(fmt.Sprintf("%s %s", reminderLevelLabel(r.Level), r.Number), true)
	p.SetAuthor(s.CompanyName, true)
	pdfstyle.SetupDIN5008(p, s)
	p.AddPage()

	country := "Deutschland"
	if cust.Country != "" && cust.Country != "DE" {
		country = cust.Country
	}
	recipient := []string{
		r.Customer,
		cust.PrimaryContact,
		cust.Street,
		strings.TrimSpace(cust.PostalCode + " " + cust.City),
		country,
	}
	meta := [][2]string{
		{"Mahnungs-Nr.", r.Number},
		{"Mahndatum", formatGermanDate(r.Date)},
		{"Zahlungsziel", formatGermanDate(r.DueDate)},
		{"Bezugsrechnung", inv.Number},
	}
	if cust.Number != "" {
		meta = append(meta, [2]string{"Ihre Kundennummer", cust.Number})
	}
	if s.ContactName != "" {
		meta = append(meta, [2]string{"Ihr Ansprechpartner", s.ContactName})
	}
	pdfstyle.DrawAddressAndMeta(p, s, recipient, meta)
	pdfstyle.DrawHeading(p, s, fmt.Sprintf("%s Nr. %s", reminderLevelLabel(r.Level), r.Number))

	sr, sg, sb := pdfstyle.ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetFont(pdfstyle.FontFamily, "", 9.8)
	p.SetTextColor(sr, sg, sb)
	introText := "Sehr geehrte Damen und Herren,\n\nbei der Prüfung unserer offenen Posten haben wir festgestellt, dass die Rechnung " + inv.Number + " vom " + formatGermanDate(inv.Date) + " noch nicht vollständig ausgeglichen ist. Bitte überweisen Sie den offenen Betrag bis zum genannten Zahlungsziel."
	if r.Level == 2 {
		introText = "Sehr geehrte Damen und Herren,\n\ntrotz unserer Zahlungserinnerung konnten wir bislang keinen Zahlungseingang für Rechnung " + inv.Number + " feststellen. Wir bitten Sie dringend um Ausgleich bis zum angegebenen Zahlungsziel."
	} else if r.Level >= 3 {
		introText = "Sehr geehrte Damen und Herren,\n\ntrotz wiederholter Mahnung ist die Forderung aus Rechnung " + inv.Number + " weiterhin offen. Wir fordern Sie letztmalig auf, den Gesamtbetrag bis zum genannten Zahlungsziel vollständig zu begleichen."
	}
	p.MultiCell(pdfstyle.ContentW, 5.2, introText, "", "L", false)
	if r.Note != "" {
		p.Ln(3)
		p.MultiCell(pdfstyle.ContentW, 5, r.Note, "", "L", false)
	}
	p.Ln(6)

	cols := []pdfstyle.TableColumn{
		{Title: "Position", Width: 125, Align: "L"},
		{Title: "Betrag", Width: 40, Align: "R"},
	}
	pdfstyle.DrawOpenTableHeader(p, s, cols)
	row := func(label string, cents int64, bold bool) {
		style := ""
		if bold {
			style = "B"
		}
		p.SetFont(pdfstyle.FontFamily, style, 9.5)
		p.SetTextColor(sr, sg, sb)
		p.SetX(pdfstyle.MarginLeft)
		p.CellFormat(125, 6.5, label, "", 0, "L", false, 0, "")
		p.CellFormat(40, 6.5, formatEuroDE(cents), "", 1, "R", false, 0, "")
	}
	row("Offener Rechnungsbetrag ("+inv.Number+")", r.OpenCents, false)
	if r.FeeCents > 0 {
		row("Mahngebühr", r.FeeCents, false)
	}
	if r.DefaultChargeCents > 0 {
		row("Verzugspauschale nach § 288 Abs. 5 BGB", r.DefaultChargeCents, false)
	}
	if r.InterestCents > 0 {
		row("Verzugszinsen (§ 288 BGB)", r.InterestCents, false)
	}
	pdfstyle.DrawTableClosingLine(p)
	row("Gesamtbetrag fällig bis "+formatGermanDate(r.DueDate), r.TotalCents, true)

	p.Ln(7)
	p.SetFont(pdfstyle.FontFamily, "", 9.3)
	p.SetTextColor(sr, sg, sb)
	p.MultiCell(pdfstyle.ContentW, 5, fmt.Sprintf("Bitte überweisen Sie den Gesamtbetrag unter Angabe der Rechnungsnummer %s auf das unten angegebene Konto. Sofern Sie zwischenzeitlich die Zahlung veranlasst haben, betrachten Sie dieses Schreiben bitte als gegenstandslos.", inv.Number), "", "L", false)
	p.Ln(5)
	p.CellFormat(pdfstyle.ContentW, 5, "Mit freundlichen Grüßen", "", 1, "L", false, 0, "")
	if s.ContactName != "" {
		p.CellFormat(pdfstyle.ContentW, 5, s.ContactName, "", 1, "L", false, 0, "")
	}

	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
