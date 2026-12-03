package collab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

var ErrLetterSent = errors.New("business letter already sent")

// BusinessLetterInput erstellt einen einzelnen persönlichen Geschäftsbrief oder einen Massenbrief
// an mehrere bzw. alle aktiven Kunden im einheitlichen DIN-5008-Branding.
type BusinessLetterInput struct {
	Kind               string      `json:"kind"` // "single" oder "bulk"
	BatchTitle         string      `json:"batchTitle"`
	CustomerID         uuid.UUID   `json:"customerId"`
	CustomerIDs        []uuid.UUID `json:"customerIds"`
	AllActiveCustomers bool        `json:"allActiveCustomers"`
	RecipientContact   string      `json:"recipientContact"`
	Subject            string      `json:"subject"`
	Salutation         string      `json:"salutation"`
	Body               string      `json:"body"`
	Closing            string      `json:"closing"`
	SenderName         string      `json:"senderName"`
	LetterDate         string      `json:"letterDate"`
	OurRef             string      `json:"ourRef"`
	Visibility         string      `json:"visibility"` // "internal" oder "customer"
}

// BusinessLetterUpdateInput aktualisiert einen noch nicht versendeten Geschäftsbrief (Entwurf).
type BusinessLetterUpdateInput struct {
	CustomerID       uuid.UUID `json:"customerId"`
	RecipientContact string    `json:"recipientContact"`
	Subject          string    `json:"subject"`
	Salutation       string    `json:"salutation"`
	Body             string    `json:"body"`
	Closing          string    `json:"closing"`
	SenderName       string    `json:"senderName"`
	LetterDate       string    `json:"letterDate"`
	OurRef           string    `json:"ourRef"`
	Visibility       string    `json:"visibility"`
}

// BusinessLetter repräsentiert ein gespeichertes Schreiben (Einzel- oder Serienbrief-Eintrag).
type BusinessLetter struct {
	ID               uuid.UUID  `json:"id"`
	BatchID          *uuid.UUID `json:"batchId"`
	BatchTitle       string     `json:"batchTitle"`
	CustomerID       uuid.UUID  `json:"customerId"`
	Customer         string     `json:"customer"`
	RecipientContact string     `json:"recipientContact"`
	Number           string     `json:"number"`
	Kind             string     `json:"kind"`
	Status           string     `json:"status"`
	SentAt           *time.Time `json:"sentAt"`
	Subject          string     `json:"subject"`
	Salutation       string     `json:"salutation"`
	Body             string     `json:"body"`
	Closing          string     `json:"closing"`
	SenderName       string     `json:"senderName"`
	LetterDate       string     `json:"letterDate"`
	OurRef           string     `json:"ourRef"`
	Visibility       string     `json:"visibility"`
	CreatedBy        string     `json:"createdBy"`
	CreatedAt        time.Time  `json:"createdAt"`
}

// CreateLettersResult gibt die erzeugten Schreiben samt optionaler Batch-ID (für Sammeldruck-PDF) zurück.
type CreateLettersResult struct {
	BatchID *uuid.UUID       `json:"batchId"`
	Count   int              `json:"count"`
	Items   []BusinessLetter `json:"items"`
}

const selectBusinessLetter = `
SELECT l.id, l.batch_id, l.batch_title, l.customer_id, c.display_name, l.recipient_contact, l.number, l.kind,
       l.status, l.sent_at,
       l.subject, l.salutation, l.body, l.closing, l.sender_name, to_char(l.letter_date, 'YYYY-MM-DD'),
       l.our_ref, l.visibility, coalesce(u.display_name, ''), l.created_at
FROM business_letters l
JOIN customers c ON c.tenant_id = l.tenant_id AND c.id = l.customer_id
LEFT JOIN users u ON u.id = l.created_by
WHERE l.tenant_id = $1 AND ` + visible + ` `

func scanBusinessLetter(row pgx.CollectableRow) (BusinessLetter, error) {
	var l BusinessLetter
	err := row.Scan(
		&l.ID, &l.BatchID, &l.BatchTitle, &l.CustomerID, &l.Customer, &l.RecipientContact, &l.Number, &l.Kind,
		&l.Status, &l.SentAt,
		&l.Subject, &l.Salutation, &l.Body, &l.Closing, &l.SenderName, &l.LetterDate,
		&l.OurRef, &l.Visibility, &l.CreatedBy, &l.CreatedAt,
	)
	return l, err
}

// ListBusinessLetters listet persönliche Schreiben und Massenbriefe (mit Suche & Filter).
func ListBusinessLetters(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[BusinessLetter], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: selectBusinessLetter,
		After:  "l.id < $%d",
		Order:  "l.letter_date DESC, l.id DESC",
		Search: []string{"l.number", "l.subject", "l.batch_title", "c.display_name"},
		Filters: map[string]string{
			"kind":       "l.kind",
			"customer":   "l.customer_id::text",
			"batch":      "l.batch_id::text",
			"visibility": "l.visibility",
		},
	}, []any{a.TenantID}, scanBusinessLetter, func(l BusinessLetter) uuid.UUID { return l.ID })
}

type letterRecipient struct {
	ID          uuid.UUID
	Number      string
	Name        string
	Kind        string
	ContactName string
	Street      string
	PostalCode  string
	City        string
	Country     string
}

const primaryContactSQL = `coalesce(CASE WHEN c.kind = 'organization' THEN (
  SELECT btrim(k.first_name || ' ' || k.last_name)
  FROM contacts k
  WHERE k.tenant_id = c.tenant_id AND k.customer_id = c.id AND k.customer_kind = 'organization'
  ORDER BY (k.role = 'admin') DESC, k.created_at ASC, k.id ASC
  LIMIT 1
) ELSE '' END, '')`

func resolveSalutation(template string, rec letterRecipient) string {
	base := strings.TrimSpace(template)
	auto := "Sehr geehrte Damen und Herren,"
	if rec.Kind == "person" && rec.Name != "" {
		auto = "Sehr geehrte(r) " + rec.Name + ","
	}
	if base == "" {
		return auto
	}
	r := strings.NewReplacer(
		"{{anrede}}", auto,
		"{{kunde}}", rec.Name,
		"{{kundennummer}}", rec.Number,
	)
	return r.Replace(base)
}

func interpolateLetterText(text string, rec letterRecipient) string {
	r := strings.NewReplacer(
		"{{kunde}}", rec.Name,
		"{{kundennummer}}", rec.Number,
	)
	return r.Replace(text)
}

func nextLetterNumber(ctx context.Context, tx pgx.Tx, a database.Actor) (string, error) {
	return database.Number(ctx, tx, a, "BR")
}

// CreateBusinessLetters erstellt einen persönlichen Brief oder einen Massenbrief (Serienbrief)
// mit personalisierter Anrede und DIN-5008-PDF für jeden Empfänger.
func CreateBusinessLetters(ctx context.Context, tx pgx.Tx, a database.Actor, in BusinessLetterInput) (CreateLettersResult, error) {
	v := customers.ValidationError{}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		if in.AllActiveCustomers || len(in.CustomerIDs) > 1 {
			kind = "bulk"
		} else {
			kind = "single"
		}
	}
	if kind != "single" && kind != "bulk" {
		v["kind"] = "Erlaubt sind single oder bulk."
	}
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Subject == "" || utf8.RuneCountInString(in.Subject) > 200 {
		v["subject"] = "Betreff erforderlich (max. 200 Zeichen)."
	}
	in.Body = pdfstyle.SanitizeRichHTML(in.Body)
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 40000 {
		v["body"] = "Brieftext erforderlich (max. 40.000 Zeichen)."
	}
	in.BatchTitle = strings.TrimSpace(in.BatchTitle)
	if utf8.RuneCountInString(in.BatchTitle) > 160 {
		v["batchTitle"] = "Bezeichnung zu lang."
	}
	in.Closing = strings.TrimSpace(in.Closing)
	if in.Closing == "" {
		in.Closing = "Mit freundlichen Grüßen"
	}
	in.SenderName = strings.TrimSpace(in.SenderName)
	in.OurRef = strings.TrimSpace(in.OurRef)
	vis := strings.ToLower(strings.TrimSpace(in.Visibility))
	if vis == "" {
		vis = "internal"
	}
	if vis != "internal" && vis != "customer" {
		v["visibility"] = "Erlaubt sind internal oder customer."
	}
	letterDate := strings.TrimSpace(in.LetterDate)
	var parsedDate time.Time
	if letterDate == "" {
		parsedDate = time.Now().UTC()
		letterDate = parsedDate.Format(time.DateOnly)
	} else {
		var err error
		parsedDate, err = time.Parse(time.DateOnly, letterDate)
		if err != nil {
			v["letterDate"] = "Ungültiges Datum (JJJJ-MM-TT)."
		}
	}

	// Empfängerliste bestimmen.
	var targetIDs []uuid.UUID
	seenID := map[uuid.UUID]bool{}
	addID := func(id uuid.UUID) {
		if id != uuid.Nil && !seenID[id] {
			seenID[id] = true
			targetIDs = append(targetIDs, id)
		}
	}
	if kind == "single" {
		if in.CustomerID != uuid.Nil {
			addID(in.CustomerID)
		} else if len(in.CustomerIDs) > 0 {
			addID(in.CustomerIDs[0])
		}
		if len(targetIDs) == 0 {
			v["customerId"] = "Bitte einen Empfänger wählen."
		}
	} else {
		for _, id := range in.CustomerIDs {
			addID(id)
		}
		if in.CustomerID != uuid.Nil {
			addID(in.CustomerID)
		}
		if !in.AllActiveCustomers && len(targetIDs) == 0 {
			v["customerIds"] = "Mindestens einen Empfänger auswählen oder alle aktiven Kunden aktivieren."
		}
	}
	if len(v) > 0 {
		return CreateLettersResult{}, v
	}

	// Kunden laden.
	var recipients []letterRecipient
	if kind == "bulk" && in.AllActiveCustomers {
		rows, err := tx.Query(ctx, `
SELECT c.id, coalesce(c.number, ''), c.display_name, c.kind, `+primaryContactSQL+`,
       coalesce(c.street, ''), coalesce(c.postal_code, ''), coalesce(c.city, ''), coalesce(c.country, 'DE')
FROM customers c
WHERE c.tenant_id = $1 AND c.archived_at IS NULL
ORDER BY c.display_name ASC, c.id ASC
LIMIT 500`, a.TenantID)
		if err != nil {
			return CreateLettersResult{}, err
		}
		recipients, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (r letterRecipient, err error) {
			err = row.Scan(&r.ID, &r.Number, &r.Name, &r.Kind, &r.ContactName, &r.Street, &r.PostalCode, &r.City, &r.Country)
			return r, err
		})
		if err != nil {
			return CreateLettersResult{}, err
		}
		if len(recipients) == 0 {
			return CreateLettersResult{}, customers.ValidationError{"customerIds": "Keine aktiven Kunden vorhanden."}
		}
	} else {
		rows, err := tx.Query(ctx, `
SELECT c.id, coalesce(c.number, ''), c.display_name, c.kind, `+primaryContactSQL+`,
       coalesce(c.street, ''), coalesce(c.postal_code, ''), coalesce(c.city, ''), coalesce(c.country, 'DE')
FROM customers c
WHERE c.tenant_id = $1 AND c.id = ANY($2)
ORDER BY c.display_name ASC, c.id ASC`, a.TenantID, targetIDs)
		if err != nil {
			return CreateLettersResult{}, err
		}
		recipients, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (r letterRecipient, err error) {
			err = row.Scan(&r.ID, &r.Number, &r.Name, &r.Kind, &r.ContactName, &r.Street, &r.PostalCode, &r.City, &r.Country)
			return r, err
		})
		if err != nil {
			return CreateLettersResult{}, err
		}
		if len(recipients) == 0 {
			return CreateLettersResult{}, customers.ValidationError{"customerId": "Unbekannter Kunde."}
		}
	}

	// Mandanten-Briefbogen laden & Nummernkreis sperren.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM tenants WHERE id = $1 FOR UPDATE`, a.TenantID); err != nil {
		return CreateLettersResult{}, err
	}
	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	if strings.TrimSpace(in.OurRef) == "" {
		in.OurRef = stationery.OurRef
	}
	senderName := in.SenderName
	if senderName == "" {
		senderName = stationery.ContactName
	}
	if senderName == "" && a.UserID != uuid.Nil {
		_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&senderName)
	}

	var batchID *uuid.UUID
	if kind == "bulk" {
		bid, err := uuid.NewV7()
		if err != nil {
			return CreateLettersResult{}, err
		}
		batchID = &bid
		if in.BatchTitle == "" {
			in.BatchTitle = in.Subject
		}
	}

	displayDate := parsedDate.Format("02.01.2006")
	items := make([]BusinessLetter, 0, len(recipients))
	for _, rec := range recipients {
		number, err := nextLetterNumber(ctx, tx, a)
		if err != nil {
			return CreateLettersResult{}, err
		}
		contactName := strings.TrimSpace(rec.ContactName)
		if kind == "single" && strings.TrimSpace(in.RecipientContact) != "" {
			contactName = strings.TrimSpace(in.RecipientContact)
		}
		rec.ContactName = contactName
		salutation := resolveSalutation(in.Salutation, rec)
		body := interpolateLetterText(in.Body, rec)
		subject := interpolateLetterText(in.Subject, rec)
		spec := buildLetterSpec(stationery, rec, number, displayDate, in.OurRef, senderName, subject, salutation, body, in.Closing)
		pdfBytes, err := renderSingleLetterPDF(stationery, number, subject, spec)
		if err != nil {
			return CreateLettersResult{}, err
		}

		pdfData, pdfKey := blobs.Offload(ctx, a.TenantID, "letters", pdfBytes, "application/pdf")
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
INSERT INTO business_letters (
  tenant_id, batch_id, batch_title, customer_id, recipient_contact, number, kind, status, subject, salutation, body,
  closing, sender_name, letter_date, our_ref, visibility, pdf_content, pdf_key, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, 'draft', $8, $9, $10, $11, $12, $13::date, $14, $15, $16, $17, $18)
RETURNING id`,
			a.TenantID, batchID, in.BatchTitle, rec.ID, contactName, number, kind, subject, salutation, body,
			in.Closing, senderName, letterDate, in.OurRef, vis, pdfData, pdfKey, a.UserID).Scan(&id); err != nil {
			return CreateLettersResult{}, err
		}
		rows, err := tx.Query(ctx, selectBusinessLetter+` AND l.id = $2`, a.TenantID, id)
		if err != nil {
			return CreateLettersResult{}, err
		}
		created, err := one(rows, err, scanBusinessLetter)
		if err != nil {
			return CreateLettersResult{}, err
		}
		items = append(items, created)
	}

	auditEntity := items[0].ID
	if batchID != nil {
		auditEntity = *batchID
	}
	if err := database.Audit(ctx, tx, a, "letter.created", "business_letter", auditEntity); err != nil {
		return CreateLettersResult{}, err
	}
	return CreateLettersResult{BatchID: batchID, Count: len(items), Items: items}, nil
}

func buildLetterSpec(
	s pdfstyle.Stationery,
	rec letterRecipient,
	number, displayDate, ourRef, senderName, subject, salutation, body, closing string,
) pdfstyle.LetterSpec {
	country := "Deutschland"
	if rec.Country != "" && rec.Country != "DE" {
		country = rec.Country
	}
	recipientLines := []string{
		rec.Name,
		rec.ContactName,
		rec.Street,
		strings.TrimSpace(rec.PostalCode + " " + rec.City),
		country,
	}
	meta := [][2]string{
		{"Referenz", number},
		{"Datum", displayDate},
	}
	if ourRef != "" {
		meta = append(meta, [2]string{"Unser Zeichen", ourRef})
	}
	if rec.Number != "" {
		meta = append(meta, [2]string{"Ihre Kundennummer", rec.Number})
	}
	if senderName != "" {
		meta = append(meta, [2]string{"Ihr Ansprechpartner", senderName})
	}
	return pdfstyle.LetterSpec{
		Recipient:  recipientLines,
		Meta:       meta,
		Subject:    subject,
		Salutation: salutation,
		Body:       body,
		Closing:    closing,
		SenderName: senderName,
	}
}

func renderSingleLetterPDF(s pdfstyle.Stationery, number, subject string, spec pdfstyle.LetterSpec) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	p.SetTitle(fmt.Sprintf("%s · %s", number, subject), true)
	p.SetAuthor(s.CompanyName, true)
	pdfstyle.SetupDIN5008(p, s)
	pdfstyle.RenderLetterPage(p, s, spec)
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// GetBusinessLetterPDF liefert das archivierte DIN-5008-PDF eines Schreibens (Verwaltung oder Portal).
func GetBusinessLetterPDF(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (File, error) {
	var (
		number string
		pdf    []byte
		key    *string
	)
	err := tx.QueryRow(ctx, `
SELECT l.number, l.pdf_content, l.pdf_key
FROM business_letters l
JOIN customers c ON c.tenant_id = l.tenant_id AND c.id = l.customer_id
WHERE l.tenant_id = $1 AND l.id = $2 AND `+visible, a.TenantID, id).Scan(&number, &pdf, &key)
	if errors.Is(err, pgx.ErrNoRows) || (len(pdf) == 0 && key == nil) {
		return File{}, customers.ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	if pdf, err = blobs.Resolve(ctx, pdf, key); err != nil {
		return File{}, err
	}
	return File{Name: number + ".pdf", Mime: "application/pdf", Content: pdf}, nil
}

// GetBusinessLetterBatchPDF rendert alle Schreiben eines Massenbrief-Laufs als druckfertiges Sammel-PDF.
func GetBusinessLetterBatchPDF(ctx context.Context, tx pgx.Tx, a database.Actor, batchID uuid.UUID) (File, error) {
	rows, err := tx.Query(ctx, `
SELECT l.number, l.batch_title, l.subject, l.salutation, l.body, l.closing, l.sender_name,
       to_char(l.letter_date, 'DD.MM.YYYY'), l.our_ref, l.recipient_contact,
       c.id, coalesce(c.number, ''), c.display_name, c.kind, `+primaryContactSQL+`,
       coalesce(c.street, ''), coalesce(c.postal_code, ''), coalesce(c.city, ''), coalesce(c.country, 'DE')
FROM business_letters l
JOIN customers c ON c.tenant_id = l.tenant_id AND c.id = l.customer_id
WHERE l.tenant_id = $1 AND l.batch_id = $2 AND `+visible+`
ORDER BY l.number ASC`, a.TenantID, batchID)
	if err != nil {
		return File{}, err
	}
	type entry struct {
		number, batchTitle, subject, salutation, body, closing, senderName, displayDate, ourRef, storedContact string
		rec                                                                                                    letterRecipient
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e entry, err error) {
		err = row.Scan(&e.number, &e.batchTitle, &e.subject, &e.salutation, &e.body, &e.closing, &e.senderName, &e.displayDate, &e.ourRef, &e.storedContact,
			&e.rec.ID, &e.rec.Number, &e.rec.Name, &e.rec.Kind, &e.rec.ContactName, &e.rec.Street, &e.rec.PostalCode, &e.rec.City, &e.rec.Country)
		if strings.TrimSpace(e.storedContact) != "" {
			e.rec.ContactName = strings.TrimSpace(e.storedContact)
		}
		return e, err
	})
	if err != nil {
		return File{}, err
	}
	if len(entries) == 0 {
		return File{}, customers.ErrNotFound
	}

	s := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	p := fpdf.New("P", "mm", "A4", "")
	p.SetLang("de-DE")
	title := entries[0].batchTitle
	if title == "" {
		title = "Massenbrief"
	}
	p.SetTitle(title, true)
	p.SetAuthor(s.CompanyName, true)
	pdfstyle.SetupDIN5008(p, s)
	for _, e := range entries {
		spec := buildLetterSpec(s, e.rec, e.number, e.displayDate, e.ourRef, e.senderName, e.subject, e.salutation, e.body, e.closing)
		pdfstyle.RenderLetterPage(p, s, spec)
	}
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return File{}, err
	}
	return File{Name: "massenbrief-" + batchID.String()[:8] + ".pdf", Mime: "application/pdf", Content: out.Bytes()}, nil
}

// UpdateBusinessLetter bearbeitet einen Geschäftsbrief im Entwurfsstatus und rendert das PDF neu.
func UpdateBusinessLetter(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in BusinessLetterUpdateInput) (BusinessLetter, error) {
	var (
		curCustomer uuid.UUID
		number      string
		status      string
	)
	err := tx.QueryRow(ctx, `
SELECT customer_id, number, status
FROM business_letters
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, id).Scan(&curCustomer, &number, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return BusinessLetter{}, customers.ErrNotFound
	}
	if err != nil {
		return BusinessLetter{}, err
	}
	if status != "draft" {
		return BusinessLetter{}, ErrLetterSent
	}

	v := customers.ValidationError{}
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Subject == "" || utf8.RuneCountInString(in.Subject) > 200 {
		v["subject"] = "Betreff erforderlich (max. 200 Zeichen)."
	}
	in.Body = pdfstyle.SanitizeRichHTML(in.Body)
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 40000 {
		v["body"] = "Brieftext erforderlich (max. 40.000 Zeichen)."
	}
	in.Closing = strings.TrimSpace(in.Closing)
	if in.Closing == "" {
		in.Closing = "Mit freundlichen Grüßen"
	}
	in.SenderName = strings.TrimSpace(in.SenderName)
	in.OurRef = strings.TrimSpace(in.OurRef)
	in.RecipientContact = strings.TrimSpace(in.RecipientContact)
	vis := strings.ToLower(strings.TrimSpace(in.Visibility))
	if vis == "" {
		vis = "internal"
	}
	if vis != "internal" && vis != "customer" {
		v["visibility"] = "Erlaubt sind internal oder customer."
	}
	letterDate := strings.TrimSpace(in.LetterDate)
	var parsedDate time.Time
	if letterDate == "" {
		parsedDate = time.Now().UTC()
		letterDate = parsedDate.Format(time.DateOnly)
	} else {
		parsedDate, err = time.Parse(time.DateOnly, letterDate)
		if err != nil {
			v["letterDate"] = "Ungültiges Datum (JJJJ-MM-TT)."
		}
	}
	if len(v) > 0 {
		return BusinessLetter{}, v
	}

	targetCustomer := curCustomer
	if in.CustomerID != uuid.Nil {
		targetCustomer = in.CustomerID
	}
	var rec letterRecipient
	err = tx.QueryRow(ctx, `
SELECT c.id, coalesce(c.number, ''), c.display_name, c.kind, `+primaryContactSQL+`,
       coalesce(c.street, ''), coalesce(c.postal_code, ''), coalesce(c.city, ''), coalesce(c.country, 'DE')
FROM customers c
WHERE c.tenant_id = $1 AND c.id = $2`, a.TenantID, targetCustomer).Scan(
		&rec.ID, &rec.Number, &rec.Name, &rec.Kind, &rec.ContactName, &rec.Street, &rec.PostalCode, &rec.City, &rec.Country,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return BusinessLetter{}, customers.ValidationError{"customerId": "Unbekannter Kunde."}
	}
	if err != nil {
		return BusinessLetter{}, err
	}
	if in.RecipientContact != "" {
		rec.ContactName = in.RecipientContact
	}

	stationery := pdfstyle.LoadStationeryForActor(ctx, tx, a.TenantID, a.UserID)
	if in.OurRef == "" {
		in.OurRef = stationery.OurRef
	}
	senderName := in.SenderName
	if senderName == "" {
		senderName = stationery.ContactName
	}

	displayDate := parsedDate.Format("02.01.2006")
	salutation := resolveSalutation(in.Salutation, rec)
	body := interpolateLetterText(in.Body, rec)
	subject := interpolateLetterText(in.Subject, rec)
	spec := buildLetterSpec(stationery, rec, number, displayDate, in.OurRef, senderName, subject, salutation, body, in.Closing)
	pdfBytes, err := renderSingleLetterPDF(stationery, number, subject, spec)
	if err != nil {
		return BusinessLetter{}, err
	}
	pdfData, pdfKey := blobs.Offload(ctx, a.TenantID, "letters", pdfBytes, "application/pdf")

	if _, err := tx.Exec(ctx, `
UPDATE business_letters
SET customer_id = $3,
    recipient_contact = $4,
    subject = $5,
    salutation = $6,
    body = $7,
    closing = $8,
    sender_name = $9,
    letter_date = $10::date,
    our_ref = $11,
    visibility = $12,
    pdf_content = $13,
    pdf_key = $14,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, rec.ID, rec.ContactName, subject, salutation, body, in.Closing, senderName, letterDate, in.OurRef, vis, pdfData, pdfKey); err != nil {
		return BusinessLetter{}, err
	}
	if err := database.Audit(ctx, tx, a, "letter.updated", "business_letter", id); err != nil {
		return BusinessLetter{}, err
	}
	rows, err := tx.Query(ctx, selectBusinessLetter+` AND l.id = $2`, a.TenantID, id)
	return one(rows, err, scanBusinessLetter)
}

// SendBusinessLetter markiert einen Geschäftsbrief als versendet und sperrt ihn gegen weitere Bearbeitung.
func SendBusinessLetter(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (BusinessLetter, error) {
	var status string
	err := tx.QueryRow(ctx, `
SELECT status FROM business_letters
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return BusinessLetter{}, customers.ErrNotFound
	}
	if err != nil {
		return BusinessLetter{}, err
	}
	if status != "draft" {
		return BusinessLetter{}, ErrLetterSent
	}
	if _, err := tx.Exec(ctx, `
UPDATE business_letters
SET status = 'sent', sent_at = now(), updated_at = now()
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return BusinessLetter{}, err
	}
	if err := database.Audit(ctx, tx, a, "letter.sent", "business_letter", id); err != nil {
		return BusinessLetter{}, err
	}
	rows, err := tx.Query(ctx, selectBusinessLetter+` AND l.id = $2`, a.TenantID, id)
	return one(rows, err, scanBusinessLetter)
}

// DeleteBusinessLetter löscht ein einzelnes Schreiben.
func DeleteBusinessLetter(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM business_letters WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "letter.deleted", "business_letter", id)
}
