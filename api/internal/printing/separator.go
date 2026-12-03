package printing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
)

// jobCode ist die kurze Kennung eines Auftrags auf Trennseite und Umschlag.
func jobCode(id uuid.UUID) string {
	s := strings.ReplaceAll(id.String(), "-", "")
	return strings.ToUpper(s[len(s)-8:])
}

func euro(cents int64) string {
	return fmt.Sprintf("%d,%02d €", cents/100, cents%100)
}

// renderSeparator erzeugt die Trennseite mit Packliste. Bei beidseitigem Druck folgt eine
// leere Rückseite, damit der Brief auf einem eigenen Blatt beginnt.
func renderSeparator(job Job, postage QuoteLine, service *QuoteLine) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetTitle("Trennseite "+jobCode(job.ID), true)
	pdfstyle.RegisterDocumentFonts(p)
	p.SetMargins(20, 18, 20)
	p.SetAutoPageBreak(false, 0)
	p.AddPage()
	font := pdfstyle.FontFamily

	// Schwarzer Balken am rechten Rand: im Papierstapel von der Seite sichtbar.
	p.SetFillColor(0, 0, 0)
	p.Rect(200, 0, 10, 297, "F")

	p.SetTextColor(17, 24, 39)
	p.SetFont(font, "B", 11)
	p.CellFormat(170, 6, "TRENNSEITE · NICHT VERSENDEN", "", 1, "L", false, 0, "")
	p.SetFont(font, "B", 30)
	p.CellFormat(170, 14, "Auftrag "+jobCode(job.ID), "", 1, "L", false, 0, "")
	p.SetFont(font, "", 10.5)
	p.SetTextColor(71, 85, 105)
	p.CellFormat(170, 6, fmt.Sprintf("%s · Eingang %s", job.Customer, job.CreatedAt.In(berlin()).Format("02.01.2006 15:04")), "", 1, "L", false, 0, "")
	p.CellFormat(170, 6, job.Title, "", 1, "L", false, 0, "")
	p.Ln(4)

	// Empfänger groß: zum Abgleich mit dem Adressfeld im Fenster.
	p.SetDrawColor(17, 24, 39)
	p.SetLineWidth(0.4)
	top := p.GetY()
	p.SetTextColor(17, 24, 39)
	p.SetXY(26, top+5)
	p.SetFont(font, "B", 9)
	p.CellFormat(150, 5, "EMPFÄNGER", "", 1, "L", false, 0, "")
	p.SetX(26)
	p.SetFont(font, "", 14)
	p.MultiCell(158, 6.8, job.Recipient, "", "L", false)
	boxH := p.GetY() - top + 5
	p.Rect(20, top, 170, boxH, "D")
	p.SetY(top + boxH + 7)

	// Daten des Pakets.
	mode := "s/w"
	if job.Color {
		mode = "Farbe"
	}
	sides := "einseitig"
	if job.Duplex {
		sides = "beidseitig"
	}
	rows := [][2]string{
		{"Umfang", fmt.Sprintf("%d %s auf %d %s · %s · %s", job.Pages, plural1(job.Pages, "Seite", "Seiten"), job.Sheets, plural1(job.Sheets, "Blatt", "Blätter"), mode, sides)},
		{"Umschlag", job.Envelope},
		{"Postformat", fmt.Sprintf("%s (%s) · ca. %s g", job.PostalFormat, job.Size, strings.Replace(fmt.Sprintf("%.1f", job.WeightG), ".", ",", 1))},
		{"Porto", fmt.Sprintf("%s · %s", postage.Label, euro(postage.UnitCents))},
	}
	if service != nil {
		rows = append(rows, [2]string{"Zusatzleistung", fmt.Sprintf("%s · %s", service.Label, euro(service.UnitCents))})
	}
	rows = append(rows, [2]string{"Abgebucht", fmt.Sprintf("%s · %s", job.BookingName, euro(job.TotalCents))})
	for _, r := range rows {
		p.SetFont(font, "", 10.5)
		p.SetTextColor(71, 85, 105)
		p.CellFormat(38, 7, r[0], "B", 0, "L", false, 0, "")
		p.SetFont(font, "B", 10.5)
		p.SetTextColor(17, 24, 39)
		p.CellFormat(132, 7, r[1], "B", 1, "L", false, 0, "")
	}
	p.Ln(8)

	// Packliste zum Abhaken.
	p.SetFont(font, "B", 13)
	p.CellFormat(170, 8, "Packliste", "", 1, "L", false, 0, "")
	fold := "dreifach falten (DIN lang)"
	if !strings.Contains(strings.ToLower(job.Envelope), "lang") {
		fold = "ungefaltet einlegen"
	}
	checks := []string{
		fmt.Sprintf("%d %s vollständig gedruckt und geprüft", job.Sheets, plural1(job.Sheets, "Blatt", "Blätter")),
		"Blätter " + fold,
		fmt.Sprintf("In „%s“ kuvertiert, Anschrift im Fenster sichtbar", job.Envelope),
		fmt.Sprintf("Frankiert: %s (%s)", postage.Label, euro(postage.UnitCents)),
	}
	if service != nil {
		checks = append(checks, service.Label+": Einlieferungsbeleg aufbewahren")
	}
	checks = append(checks, "In Manduo als „Aufgegeben“ markiert")
	p.SetFont(font, "", 11.5)
	for _, c := range checks {
		y := p.GetY() + 1.5
		p.SetLineWidth(0.4)
		p.Rect(21, y, 5, 5, "D")
		p.SetXY(30, y-0.5)
		p.CellFormat(160, 6, c, "", 1, "L", false, 0, "")
		p.Ln(3)
	}

	p.SetXY(20, 280)
	p.SetFont(font, "", 8.5)
	p.SetTextColor(100, 116, 139)
	p.CellFormat(170, 5, "Trennseite des Manduo-Druckservice · Auftrag "+job.ID.String(), "", 0, "L", false, 0, "")

	if job.Duplex {
		p.AddPage() // leere Rückseite
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func plural1(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// JobPrintFile liefert die Druckdatei: Trennseite mit Packliste, danach der Brief.
func JobPrintFile(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (collab.File, error) {
	job, err := GetJob(ctx, tx, a, id)
	if err != nil {
		return collab.File{}, err
	}
	var (
		content   []byte
		key       *string
		quoteJSON []byte
	)
	err = tx.QueryRow(ctx, `SELECT content, content_key, quote FROM print_jobs
WHERE tenant_id = $1 AND id = $2 AND (content IS NOT NULL OR content_key IS NOT NULL)`,
		a.TenantID, id).Scan(&content, &key, &quoteJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return collab.File{}, customers.ErrNotFound
	}
	if err != nil {
		return collab.File{}, err
	}
	if content, err = blobs.Resolve(ctx, content, key); err != nil {
		return collab.File{}, err
	}
	var q Quote
	if err := json.Unmarshal(quoteJSON, &q); err != nil {
		return collab.File{}, err
	}
	var postage QuoteLine
	var service *QuoteLine
	for i, l := range q.Lines {
		switch l.Kind {
		case "postage":
			postage = l
		case "service":
			service = &q.Lines[i]
		}
	}
	separator, err := renderSeparator(job, postage, service)
	if err != nil {
		return collab.File{}, err
	}
	var merged bytes.Buffer
	if err := api.MergeRaw(ctx, []io.ReadSeeker{bytes.NewReader(separator), bytes.NewReader(content)}, &merged, false, model.NewDefaultConfiguration()); err != nil {
		return collab.File{}, fmt.Errorf("merge print file: %w", err)
	}
	return collab.File{
		Name:    "druck-" + jobCode(job.ID) + ".pdf",
		Mime:    "application/pdf",
		Content: merged.Bytes(),
	}, nil
}
