package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

type DeliveryNoteItem struct {
	Name          string `json:"name"`
	Text          string `json:"text"`
	Unit          string `json:"unit"`
	QuantityMilli int64  `json:"quantityMilli"`
}

type DeliveryNote struct {
	ID           uuid.UUID          `json:"id"`
	CustomerID   uuid.UUID          `json:"customerId"`
	Customer     string             `json:"customer"`
	InvoiceID    *uuid.UUID         `json:"invoiceId"`
	Number       string             `json:"number"`
	Title        string             `json:"title"`
	DeliveryDate string             `json:"deliveryDate"`
	Note         string             `json:"note"`
	Items        []DeliveryNoteItem `json:"items"`
	CreatedAt    time.Time          `json:"createdAt"`
}

type DeliveryNoteInput struct {
	CustomerID   uuid.UUID          `json:"customerId"`
	InvoiceID    *uuid.UUID         `json:"invoiceId"`
	Title        string             `json:"title"`
	DeliveryDate string             `json:"deliveryDate"`
	Note         string             `json:"note"`
	Items        []DeliveryNoteItem `json:"items"`
}

const selectDeliveryNote = `
SELECT d.id, d.customer_id, c.display_name, d.invoice_id, d.number, d.title,
       to_char(d.delivery_date, 'YYYY-MM-DD'), d.note, d.items, d.created_at
FROM delivery_notes d
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE d.tenant_id = $1 `

func scanDeliveryNote(row pgx.CollectableRow) (d DeliveryNote, err error) {
	var raw []byte
	err = row.Scan(&d.ID, &d.CustomerID, &d.Customer, &d.InvoiceID, &d.Number, &d.Title,
		&d.DeliveryDate, &d.Note, &raw, &d.CreatedAt)
	if err != nil {
		return d, err
	}
	if len(raw) > 0 {
		err = json.Unmarshal(raw, &d.Items)
	}
	return d, err
}

func ListDeliveryNotes(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[DeliveryNote], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: selectDeliveryNote,
		After:  "d.id < $%d",
		Order:  "d.delivery_date DESC, d.id DESC",
		Search: []string{"d.number", "d.title", "c.display_name"},
		Filters: map[string]string{
			"customer": "d.customer_id::text",
		},
	}, []any{a.TenantID}, scanDeliveryNote, func(d DeliveryNote) uuid.UUID { return d.ID })
}

func GetDeliveryNote(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (DeliveryNote, error) {
	rows, err := tx.Query(ctx, selectDeliveryNote+`AND d.id = $2`, a.TenantID, id)
	if err != nil {
		return DeliveryNote{}, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDeliveryNote)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return d, err
}

func CreateDeliveryNote(ctx context.Context, tx pgx.Tx, a database.Actor, in DeliveryNoteInput) (DeliveryNote, error) {
	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel erforderlich (max. 200 Zeichen)."
	}
	if in.DeliveryDate == "" {
		in.DeliveryDate = time.Now().In(berlinTZ).Format(time.DateOnly)
	} else if day, err := time.Parse(time.DateOnly, in.DeliveryDate); err != nil || day.Year() == 0 {
		v["deliveryDate"] = "Ungültiges Lieferdatum."
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 2000 {
		v["note"] = "Höchstens 2000 Zeichen."
	}
	if len(in.Items) == 0 {
		v["items"] = "Mindestens eine Position erforderlich."
	}
	cleaned := make([]DeliveryNoteItem, 0, len(in.Items))
	for i, it := range in.Items {
		name := strings.TrimSpace(it.Name)
		if name == "" || utf8.RuneCountInString(name) > 200 {
			v[fmt.Sprintf("items.%d.name", i)] = "Bezeichnung erforderlich (max. 200 Zeichen)."
			continue
		}
		if it.QuantityMilli <= 0 {
			v[fmt.Sprintf("items.%d.quantityMilli", i)] = "Menge muss größer als 0 sein."
			continue
		}
		unit := strings.TrimSpace(it.Unit)
		if unit == "" {
			unit = "Stk"
		}
		cleaned = append(cleaned, DeliveryNoteItem{
			Name:          name,
			Text:          strings.TrimSpace(it.Text),
			Unit:          unit,
			QuantityMilli: it.QuantityMilli,
		})
	}
	if len(v) > 0 {
		return DeliveryNote{}, v
	}

	cust, err := customers.Get(ctx, tx, a, in.CustomerID)
	if err != nil {
		return DeliveryNote{}, err
	}
	if cust.ArchivedAt != nil {
		return DeliveryNote{}, customers.ErrArchived
	}
	var invoiceNumber string
	if in.InvoiceID != nil {
		inv, err := GetInvoice(ctx, tx, a, *in.InvoiceID)
		if err != nil {
			return DeliveryNote{}, err
		}
		if inv.CustomerID != in.CustomerID {
			return DeliveryNote{}, customers.ValidationError{"invoiceId": "Die Rechnung gehört zu einem anderen Kunden."}
		}
		invoiceNumber = inv.Number
	}

	number, err := database.Number(ctx, tx, a, "LS")
	if err != nil {
		return DeliveryNote{}, err
	}
	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)

	dn := DeliveryNote{
		CustomerID:   in.CustomerID,
		Customer:     cust.DisplayName,
		InvoiceID:    in.InvoiceID,
		Number:       number,
		Title:        in.Title,
		DeliveryDate: in.DeliveryDate,
		Note:         in.Note,
		Items:        cleaned,
	}
	pdfBytes, err := renderDeliveryNotePDF(stationery, cust, invoiceNumber, dn)
	if err != nil {
		return DeliveryNote{}, err
	}
	itemsJSON, err := json.Marshal(cleaned)
	if err != nil {
		return DeliveryNote{}, err
	}
	pdfData, pdfKey := blobs.Offload(ctx, a.TenantID, "delivery-notes", pdfBytes, "application/pdf")
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO delivery_notes (
  tenant_id, customer_id, invoice_id, number, title, delivery_date, note, items, pdf_content, pdf_key
) VALUES ($1, $2, $3, $4, $5, $6::date, $7, $8, $9, $10)
RETURNING id`,
		a.TenantID, in.CustomerID, in.InvoiceID, number, in.Title, in.DeliveryDate, in.Note, itemsJSON, pdfData, pdfKey).Scan(&id)
	if err != nil {
		return DeliveryNote{}, err
	}
	if err := database.Audit(ctx, tx, a, "delivery_note.created", "delivery_note", id); err != nil {
		return DeliveryNote{}, err
	}
	return GetDeliveryNote(ctx, tx, a, id)
}

func DeliveryNotePDF(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (string, []byte, error) {
	var number string
	var pdf []byte
	var key *string
	err := tx.QueryRow(ctx, `
SELECT number, pdf_content, pdf_key
FROM delivery_notes
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&number, &pdf, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, customers.ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	pdf, err = blobs.Resolve(ctx, pdf, key)
	return number + ".pdf", pdf, err
}

func renderDeliveryNotePDF(s pdfstyle.Stationery, cust customers.Customer, invoiceNumber string, d DeliveryNote) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle("Lieferschein "+d.Number, true)
	p.SetAuthor(s.CompanyName, true)
	pdfstyle.SetupDIN5008(p, s)
	p.AddPage()

	country := "Deutschland"
	if cust.Country != "" && cust.Country != "DE" {
		country = cust.Country
	}
	recipient := []string{
		d.Customer,
		cust.PrimaryContact,
		cust.Street,
		strings.TrimSpace(cust.PostalCode + " " + cust.City),
		country,
	}
	meta := [][2]string{
		{"Lieferschein-Nr.", d.Number},
		{"Lieferdatum", formatGermanDate(d.DeliveryDate)},
	}
	if invoiceNumber != "" {
		meta = append(meta, [2]string{"Rechnungs-Nr.", invoiceNumber})
	}
	if cust.Number != "" {
		meta = append(meta, [2]string{"Ihre Kundennummer", cust.Number})
	}
	if s.ContactName != "" {
		meta = append(meta, [2]string{"Ihr Ansprechpartner", s.ContactName})
	}
	pdfstyle.DrawAddressAndMeta(p, s, recipient, meta)
	pdfstyle.DrawHeading(p, s, "Lieferschein Nr. "+d.Number)

	sr, sg, sb := pdfstyle.ParseHexRGB(s.SecondaryHex, 17, 24, 39)
	p.SetTextColor(sr, sg, sb)
	if d.Title != "" {
		p.SetFont(pdfstyle.FontFamily, "B", 10)
		p.MultiCell(pdfstyle.ContentW, 5.5, d.Title, "", "L", false)
		p.Ln(3)
	}

	cols := []pdfstyle.TableColumn{
		{Title: "Beschreibung", Width: 125, Align: "L"},
		{Title: "Menge", Width: 40, Align: "R"},
	}
	pdfstyle.DrawOpenTableHeader(p, s, cols)

	const numColW = 8.5
	printer := message.NewPrinter(language.German)
	for i, it := range d.Items {
		qty := printer.Sprintf("%d", it.QuantityMilli/1000)
		if rem := it.QuantityMilli % 1000; rem != 0 {
			qty += "," + strings.TrimRight(fmt.Sprintf("%03d", rem), "0")
		}
		y := p.GetY()
		p.SetFont(pdfstyle.FontFamily, "B", 9.5)
		p.SetTextColor(sr, sg, sb)
		p.SetXY(pdfstyle.MarginLeft, y)
		p.CellFormat(numColW, 5.2, fmt.Sprintf("%d.", i+1), "", 0, "L", false, 0, "")
		p.SetXY(pdfstyle.MarginLeft+numColW, y)
		p.MultiCell(125-numColW, 5.2, strings.TrimSpace(it.Name), "", "L", false)
		if strings.TrimSpace(it.Text) != "" {
			p.SetXY(pdfstyle.MarginLeft+numColW, p.GetY()+1.0)
			p.SetFont(pdfstyle.FontFamily, "", 8.8)
			p.SetTextColor(75, 85, 99)
			p.MultiCell(125-numColW, 4.6, strings.TrimSpace(it.Text), "", "L", false)
		}
		nextY := p.GetY()
		p.SetFont(pdfstyle.FontFamily, "", 9.5)
		p.SetTextColor(sr, sg, sb)
		p.SetXY(pdfstyle.MarginLeft+125, y)
		p.CellFormat(40, 5.2, strings.TrimSpace(qty+" "+it.Unit), "", 1, "R", false, 0, "")
		if nextY > p.GetY() {
			p.SetY(nextY)
		}
		p.Ln(2.8)
	}
	pdfstyle.DrawTableClosingLine(p)

	if d.Note != "" {
		p.Ln(3)
		p.SetFont(pdfstyle.FontFamily, "", 9.5)
		p.MultiCell(pdfstyle.ContentW, 5, d.Note, "", "L", false)
	}

	p.Ln(12)
	p.SetFont(pdfstyle.FontFamily, "", 9)
	p.SetTextColor(75, 85, 99)
	p.CellFormat(pdfstyle.ContentW, 5, "Lieferung vollständig und unbeschädigt erhalten:", "", 1, "L", false, 0, "")
	p.Ln(10)
	p.SetDrawColor(107, 114, 128)
	p.Line(pdfstyle.MarginLeft, p.GetY(), pdfstyle.MarginLeft+72, p.GetY())
	p.Line(pdfstyle.MarginLeft+90, p.GetY(), pdfstyle.MarginLeft+pdfstyle.ContentW, p.GetY())
	p.Ln(2)
	p.CellFormat(90, 5, "Ort, Datum", "", 0, "L", false, 0, "")
	p.CellFormat(75, 5, "Unterschrift Empfänger", "", 1, "L", false, 0, "")

	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
