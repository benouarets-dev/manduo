package customers

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrGDPRRequestProcessed = errors.New("gdpr request already processed")
	ErrGDPRAlreadyErased    = errors.New("customer already erased")
)

// RetentionReason beschreibt eine gesetzliche Aufbewahrungspflicht nach AO/HGB/GoBD.
type RetentionReason struct {
	Category       string `json:"category"`
	LegalBasis     string `json:"legalBasis"`
	Count          int    `json:"count"`
	RetentionUntil string `json:"retentionUntil"`
	Summary        string `json:"summary"`
}

// RetentionAssessment prüft, ob ein Kunde vollständig anonymisiert/gelöscht werden kann
// oder ob gesetzliche Aufbewahrungsfristen eine Einschränkung nach Art. 18 DSGVO erzwingen.
type RetentionAssessment struct {
	CustomerID          uuid.UUID         `json:"customerId"`
	CustomerName        string            `json:"customerName"`
	CanEraseCompletely  bool              `json:"canEraseCompletely"`
	EarliestErasureDate *string           `json:"earliestErasureDate,omitempty"`
	RestrictedAt        *time.Time        `json:"restrictedAt,omitempty"`
	ErasedAt            *time.Time        `json:"erasedAt,omitempty"`
	Reasons             []RetentionReason `json:"reasons"`
}

// GDPRRequest dokumentiert Auskunfts-/Export- und Löschanträge (Art. 15, 17, 18, 20 DSGVO).
type GDPRRequest struct {
	ID               uuid.UUID         `json:"id"`
	CustomerID       uuid.UUID         `json:"customerId"`
	CustomerName     string            `json:"customerName"`
	ContactID        *uuid.UUID        `json:"contactId,omitempty"`
	Kind             string            `json:"kind"`
	Status           string            `json:"status"`
	RequestedByRole  string            `json:"requestedByRole"`
	Reason           string            `json:"reason"`
	ResolutionNote   string            `json:"resolutionNote"`
	RetentionUntil   *string           `json:"retentionUntil,omitempty"`
	RetentionReasons []RetentionReason `json:"retentionReasons"`
	AnonymizedFields []string          `json:"anonymizedFields"`
	CreatedAt        time.Time         `json:"createdAt"`
	ProcessedAt      *time.Time        `json:"processedAt,omitempty"`
}

// GDPRErasureInput enthält Grund und optionale Notiz für einen Lösch-/Einschränkungsvorgang.
type GDPRErasureInput struct {
	Reason         string `json:"reason"`
	ResolutionNote string `json:"resolutionNote"`
}

// GDPRProcessInput steuert die Bearbeitung eines offenen Löschantrags durch Mandanten-Admins.
type GDPRProcessInput struct {
	Action         string `json:"action"` // execute | reject
	ResolutionNote string `json:"resolutionNote"`
}

func gdprTodayBerlin() string {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format(time.DateOnly)
}

// AssessRetention ermittelt alle laufenden GoBD-/AO-/HGB-Aufbewahrungsfristen eines Kunden.
func AssessRetention(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (RetentionAssessment, error) {
	var out RetentionAssessment
	out.CustomerID = customerID
	out.Reasons = []RetentionReason{}

	err := tx.QueryRow(ctx, `
SELECT display_name, gdpr_restricted_at, gdpr_erased_at
FROM customers
WHERE tenant_id = $1 AND id = $2`, a.TenantID, customerID).
		Scan(&out.CustomerName, &out.RestrictedAt, &out.ErasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RetentionAssessment{}, ErrNotFound
	}
	if err != nil {
		return RetentionAssessment{}, err
	}

	today := gdprTodayBerlin()
	maxUntil := ""
	addReason := func(r RetentionReason) {
		out.Reasons = append(out.Reasons, r)
		if r.RetentionUntil > maxUntil {
			maxUntil = r.RetentionUntil
		}
	}

	// 1. Rechnungen, Gutschriften, Stornos (§ 147 Abs. 3 AO / BEG IV: 8 Jahre ab Jahresende).
	var invCount int
	var invMax *string
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*)::int,
       MAX(to_char(COALESCE(retention_until, (date_trunc('year', invoice_date) + interval '1 year - 1 day' + interval '8 years')::date), 'YYYY-MM-DD'))
FROM invoices
WHERE tenant_id = $1
  AND customer_id = $2
  AND kind = 'invoice'
  AND removed_at IS NULL
  AND COALESCE(retention_until, (date_trunc('year', invoice_date) + interval '1 year - 1 day' + interval '8 years')::date) >= $3::date`,
		a.TenantID, customerID, today).Scan(&invCount, &invMax); err != nil {
		return RetentionAssessment{}, err
	}
	if invCount > 0 && invMax != nil && *invMax != "" {
		addReason(RetentionReason{
			Category:       "invoices",
			LegalBasis:     "§ 147 Abs. 1 Nr. 4, Abs. 3 AO / § 257 Abs. 1 Nr. 4 HGB (8 Jahre)",
			Count:          invCount,
			RetentionUntil: *invMax,
			Summary:        fmt.Sprintf("%d steuerrechtlich aufzubewahrende Buchungsbelege (Rechnungen, Gutschriften oder Stornos)", invCount),
		})
	}

	// 2. Angenommene Aufträge / Handelsbriefe (§ 257 HGB / § 147 AO: 6 Jahre ab Jahresende).
	var orderCount int
	var orderMax *string
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*)::int,
       MAX(to_char(make_date(EXTRACT(YEAR FROM accepted_at AT TIME ZONE 'Europe/Berlin')::int + 6, 12, 31), 'YYYY-MM-DD'))
FROM orders
WHERE tenant_id = $1
  AND customer_id = $2
  AND make_date(EXTRACT(YEAR FROM accepted_at AT TIME ZONE 'Europe/Berlin')::int + 6, 12, 31) >= $3::date`,
		a.TenantID, customerID, today).Scan(&orderCount, &orderMax); err != nil {
		return RetentionAssessment{}, err
	}
	if orderCount > 0 && orderMax != nil && *orderMax != "" {
		addReason(RetentionReason{
			Category:       "orders",
			LegalBasis:     "§ 147 Abs. 1 Nr. 2, Abs. 3 AO / § 257 HGB (6 Jahre)",
			Count:          orderCount,
			RetentionUntil: *orderMax,
			Summary:        fmt.Sprintf("%d verbindliche Aufträge mit gesetzlicher Handelsbrief-Aufbewahrung", orderCount),
		})
	}

	// 3. Dokumente mit aktiver Aufbewahrungsfrist (6, 8 oder 10 Jahre).
	var docCount int
	var docMax *string
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*)::int,
       MAX(to_char(make_date(EXTRACT(YEAR FROM created_at AT TIME ZONE 'Europe/Berlin')::int + retention, 12, 31), 'YYYY-MM-DD'))
FROM documents
WHERE tenant_id = $1
  AND customer_id = $2
  AND retention > 0
  AND make_date(EXTRACT(YEAR FROM created_at AT TIME ZONE 'Europe/Berlin')::int + retention, 12, 31) >= $3::date`,
		a.TenantID, customerID, today).Scan(&docCount, &docMax); err != nil {
		return RetentionAssessment{}, err
	}
	if docCount > 0 && docMax != nil && *docMax != "" {
		addReason(RetentionReason{
			Category:       "documents",
			LegalBasis:     "GoBD / § 147 AO (konfigurierte Aufbewahrungsfrist 6–10 Jahre)",
			Count:          docCount,
			RetentionUntil: *docMax,
			Summary:        fmt.Sprintf("%d archivierte Dokumente mit aktiver gesetzlicher Aufbewahrungsfrist", docCount),
		})
	}

	out.CanEraseCompletely = len(out.Reasons) == 0
	if maxUntil != "" {
		if t, err := time.Parse(time.DateOnly, maxUntil); err == nil {
			nextDay := t.AddDate(0, 0, 1).Format(time.DateOnly)
			out.EarliestErasureDate = &nextDay
		} else {
			out.EarliestErasureDate = &maxUntil
		}
	}
	return out, nil
}

// ExportCustomerGDPR erstellt ein maschinenlesbares DSGVO-Export-ZIP (Art. 15 & Art. 20 DSGVO).
// Interne Notizen und rein interne Dokumente werden nie exportiert.
func ExportCustomerGDPR(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID) (filename string, data []byte, err error) {
	cust, err := Get(ctx, tx, a, customerID)
	if err != nil {
		return "", nil, err
	}
	assessment, err := AssessRetention(ctx, tx, a, customerID)
	if err != nil {
		return "", nil, err
	}

	var tenantSlug, tenantName string
	if err := tx.QueryRow(ctx, `SELECT slug, name FROM tenants WHERE id = $1`, a.TenantID).Scan(&tenantSlug, &tenantName); err != nil {
		return "", nil, err
	}

	// Adressen
	addresses, err := ListAddresses(ctx, tx, a, customerID)
	if err != nil {
		return "", nil, err
	}

	// Kontakte
	contactRows, err := tx.Query(ctx, `
SELECT id, first_name, last_name, email, phone, role, approver, status, created_at
FROM contacts
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY created_at ASC, id ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type contactExport struct {
		ID        uuid.UUID `json:"id"`
		FirstName string    `json:"firstName"`
		LastName  string    `json:"lastName"`
		Email     string    `json:"email"`
		Phone     string    `json:"phone"`
		Role      string    `json:"role"`
		Approver  bool      `json:"approver"`
		Status    string    `json:"status"`
		CreatedAt time.Time `json:"createdAt"`
	}
	contactsOut := []contactExport{}
	for contactRows.Next() {
		var c contactExport
		if err := contactRows.Scan(&c.ID, &c.FirstName, &c.LastName, &c.Email, &c.Phone, &c.Role, &c.Approver, &c.Status, &c.CreatedAt); err != nil {
			contactRows.Close()
			return "", nil, err
		}
		contactsOut = append(contactsOut, c)
	}
	contactRows.Close()
	if err := contactRows.Err(); err != nil {
		return "", nil, err
	}

	// Rechnungen & Belege
	invRows, err := tx.Query(ctx, `
SELECT id, number, issuer, type, status, title, to_char(invoice_date, 'YYYY-MM-DD'),
       to_char(due_date, 'YYYY-MM-DD'), currency, net_cents, tax_cents, gross_cents, paid_cents,
       to_char(retention_until, 'YYYY-MM-DD')
FROM invoices
WHERE tenant_id = $1 AND customer_id = $2 AND kind = 'invoice' AND removed_at IS NULL
ORDER BY invoice_date ASC, number ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type invExport struct {
		ID             uuid.UUID `json:"id"`
		Number         string    `json:"number"`
		Issuer         string    `json:"issuer"`
		Type           string    `json:"type"`
		Status         string    `json:"status"`
		Title          string    `json:"title"`
		InvoiceDate    string    `json:"invoiceDate"`
		DueDate        *string   `json:"dueDate,omitempty"`
		Currency       string    `json:"currency"`
		NetCents       int64     `json:"netCents"`
		TaxCents       int64     `json:"taxCents"`
		GrossCents     int64     `json:"grossCents"`
		PaidCents      int64     `json:"paidCents"`
		RetentionUntil *string   `json:"retentionUntil,omitempty"`
	}
	invoicesOut := []invExport{}
	for invRows.Next() {
		var r invExport
		if err := invRows.Scan(&r.ID, &r.Number, &r.Issuer, &r.Type, &r.Status, &r.Title, &r.InvoiceDate,
			&r.DueDate, &r.Currency, &r.NetCents, &r.TaxCents, &r.GrossCents, &r.PaidCents, &r.RetentionUntil); err != nil {
			invRows.Close()
			return "", nil, err
		}
		invoicesOut = append(invoicesOut, r)
	}
	invRows.Close()
	if err := invRows.Err(); err != nil {
		return "", nil, err
	}

	// Angebote & Aufträge
	quoteRows, err := tx.Query(ctx, `
SELECT id, COALESCE(number, ''), status, revision, created_at
FROM quotes
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY created_at ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type quoteExport struct {
		ID        uuid.UUID `json:"id"`
		Number    string    `json:"number"`
		Status    string    `json:"status"`
		Revision  int       `json:"revision"`
		CreatedAt time.Time `json:"createdAt"`
	}
	quotesOut := []quoteExport{}
	for quoteRows.Next() {
		var q quoteExport
		if err := quoteRows.Scan(&q.ID, &q.Number, &q.Status, &q.Revision, &q.CreatedAt); err != nil {
			quoteRows.Close()
			return "", nil, err
		}
		quotesOut = append(quotesOut, q)
	}
	quoteRows.Close()
	if err := quoteRows.Err(); err != nil {
		return "", nil, err
	}

	orderRows, err := tx.Query(ctx, `
SELECT id, number, net_cents, tax_cents, gross_cents, accepted_at
FROM orders
WHERE tenant_id = $1 AND customer_id = $2
ORDER BY accepted_at ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type orderExport struct {
		ID         uuid.UUID `json:"id"`
		Number     string    `json:"number"`
		NetCents   int64     `json:"netCents"`
		TaxCents   int64     `json:"taxCents"`
		GrossCents int64     `json:"grossCents"`
		AcceptedAt time.Time `json:"acceptedAt"`
	}
	ordersOut := []orderExport{}
	for orderRows.Next() {
		var o orderExport
		if err := orderRows.Scan(&o.ID, &o.Number, &o.NetCents, &o.TaxCents, &o.GrossCents, &o.AcceptedAt); err != nil {
			orderRows.Close()
			return "", nil, err
		}
		ordersOut = append(ordersOut, o)
	}
	orderRows.Close()
	if err := orderRows.Err(); err != nil {
		return "", nil, err
	}

	// Tickets & ausschließlich öffentliche Nachrichten (nie interne Notizen!).
	ticketRows, err := tx.Query(ctx, `
SELECT t.id, t.number, t.type, t.subject, t.status, t.created_at
FROM tickets t
WHERE t.tenant_id = $1 AND t.customer_id = $2
ORDER BY t.created_at ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type ticketMessageExport struct {
		ID        uuid.UUID `json:"id"`
		Author    string    `json:"author"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"createdAt"`
	}
	type ticketExport struct {
		ID        uuid.UUID             `json:"id"`
		Number    string                `json:"number"`
		Type      string                `json:"type"`
		Subject   string                `json:"subject"`
		Status    string                `json:"status"`
		CreatedAt time.Time             `json:"createdAt"`
		Messages  []ticketMessageExport `json:"messages"`
	}
	ticketsOut := []ticketExport{}
	ticketIdx := map[uuid.UUID]int{}
	for ticketRows.Next() {
		var t ticketExport
		t.Messages = []ticketMessageExport{}
		if err := ticketRows.Scan(&t.ID, &t.Number, &t.Type, &t.Subject, &t.Status, &t.CreatedAt); err != nil {
			ticketRows.Close()
			return "", nil, err
		}
		ticketIdx[t.ID] = len(ticketsOut)
		ticketsOut = append(ticketsOut, t)
	}
	ticketRows.Close()
	if err := ticketRows.Err(); err != nil {
		return "", nil, err
	}

	if len(ticketsOut) > 0 {
		msgRows, err := tx.Query(ctx, `
SELECT m.ticket_id, m.id, m.author, m.body, m.created_at
FROM ticket_messages m
WHERE m.tenant_id = $1 AND m.customer_id = $2 AND m.internal = false
ORDER BY m.created_at ASC, m.id ASC`, a.TenantID, customerID)
		if err != nil {
			return "", nil, err
		}
		for msgRows.Next() {
			var tid uuid.UUID
			var m ticketMessageExport
			if err := msgRows.Scan(&tid, &m.ID, &m.Author, &m.Body, &m.CreatedAt); err != nil {
				msgRows.Close()
				return "", nil, err
			}
			if idx, ok := ticketIdx[tid]; ok {
				ticketsOut[idx].Messages = append(ticketsOut[idx].Messages, m)
			}
		}
		msgRows.Close()
		if err := msgRows.Err(); err != nil {
			return "", nil, err
		}
	}

	// Dokumente (Metadaten, nur nicht-interne Dokumente).
	docRows, err := tx.Query(ctx, `
SELECT id, name, folder, visibility, retention, created_at
FROM documents
WHERE tenant_id = $1 AND customer_id = $2 AND visibility <> 'internal'
ORDER BY created_at ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type docExport struct {
		ID         uuid.UUID `json:"id"`
		Name       string    `json:"name"`
		Folder     string    `json:"folder"`
		Visibility string    `json:"visibility"`
		Retention  int       `json:"retentionYears"`
		CreatedAt  time.Time `json:"createdAt"`
	}
	docsOut := []docExport{}
	for docRows.Next() {
		var d docExport
		if err := docRows.Scan(&d.ID, &d.Name, &d.Folder, &d.Visibility, &d.Retention, &d.CreatedAt); err != nil {
			docRows.Close()
			return "", nil, err
		}
		docsOut = append(docsOut, d)
	}
	docRows.Close()
	if err := docRows.Err(); err != nil {
		return "", nil, err
	}

	// Geschäftsbriefe (nur für Kunden sichtbar).
	letterRows, err := tx.Query(ctx, `
SELECT id, number, subject, to_char(letter_date, 'YYYY-MM-DD'), created_at
FROM business_letters
WHERE tenant_id = $1 AND customer_id = $2 AND visibility = 'customer'
ORDER BY letter_date ASC, created_at ASC`, a.TenantID, customerID)
	if err != nil {
		return "", nil, err
	}
	type letterExport struct {
		ID         uuid.UUID `json:"id"`
		Number     string    `json:"number"`
		Subject    string    `json:"subject"`
		LetterDate string    `json:"letterDate"`
		CreatedAt  time.Time `json:"createdAt"`
	}
	lettersOut := []letterExport{}
	for letterRows.Next() {
		var l letterExport
		if err := letterRows.Scan(&l.ID, &l.Number, &l.Subject, &l.LetterDate, &l.CreatedAt); err != nil {
			letterRows.Close()
			return "", nil, err
		}
		lettersOut = append(lettersOut, l)
	}
	letterRows.Close()
	if err := letterRows.Err(); err != nil {
		return "", nil, err
	}

	// Vorgang in gdpr_requests & Audit-Log protokollieren.
	role := "staff"
	var contactID *uuid.UUID
	if a.IsPortal() {
		role = "portal"
		if a.ContactID != uuid.Nil {
			cid := a.ContactID
			contactID = &cid
		}
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
INSERT INTO gdpr_requests (
  tenant_id, customer_id, contact_id, kind, status,
  requested_by_user_id, requested_by_role, reason, resolution_note,
  processed_at, processed_by_user_id
)
VALUES ($1, $2, $3, 'export', 'completed', $4, $5, 'Datenexport nach Art. 15 / Art. 20 DSGVO', 'Automatisch bereitgestellt', $6, $4)`,
		a.TenantID, customerID, contactID, a.UserID, role, now); err != nil {
		return "", nil, err
	}
	if err := database.Audit(ctx, tx, a, "gdpr.exported", "customer", customerID); err != nil {
		return "", nil, err
	}

	payload := map[string]any{
		"schemaVersion": "manduo-gdpr-export-v1",
		"legalBasis":    "Art. 15 & Art. 20 DSGVO",
		"exportedAt":    now.Format(time.RFC3339),
		"controller": map[string]any{
			"tenantId":   a.TenantID,
			"tenantSlug": tenantSlug,
			"tenantName": tenantName,
		},
		"customer":  cust,
		"addresses": addresses,
		"contacts":  contactsOut,
		"quotes":    quotesOut,
		"orders":    ordersOut,
		"invoices":  invoicesOut,
		"tickets":   ticketsOut,
		"documents": docsOut,
		"letters":   lettersOut,
		"retention": assessment,
	}
	dataJSON, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", nil, err
	}
	retentionJSON, err := json.MarshalIndent(assessment, "", "  ")
	if err != nil {
		return "", nil, err
	}

	dataSum := sha256.Sum256(dataJSON)
	retSum := sha256.Sum256(retentionJSON)
	readme := fmt.Sprintf(
		"DSGVO-Datenexport (Art. 15 & Art. 20 DSGVO)\n"+
			"==========================================\n\n"+
			"Verantwortlicher (Mandant): %s (%s)\n"+
			"Kunde: %s (%s)\n"+
			"Erstellt am (UTC): %s\n\n"+
			"Enthaltene Dateien:\n"+
			"- data.json (SHA-256: %s): Strukturierte, maschinenlesbare Zusammenstellung aller gespeicherten Stamm-, Kontakt-, Vertrags-, Beleg- und Kommunikationsdaten (ohne interne Mitarbeiternotizen).\n"+
			"- retention-assessment.json (SHA-256: %s): Übersicht über gesetzliche Aufbewahrungspflichten (GoBD / § 147 AO / § 257 HGB), die einer sofortigen Löschung ggf. vorgehen.\n",
		tenantName, tenantSlug, cust.DisplayName, cust.ID, now.Format(time.RFC3339),
		hex.EncodeToString(dataSum[:]), hex.EncodeToString(retSum[:]),
	)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeFile := func(name string, content []byte) error {
		hdr := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: now,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}
	if err := writeFile("README.txt", []byte(readme)); err != nil {
		return "", nil, err
	}
	if err := writeFile("data.json", dataJSON); err != nil {
		return "", nil, err
	}
	if err := writeFile("retention-assessment.json", retentionJSON); err != nil {
		return "", nil, err
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}

	filename = fmt.Sprintf("dsgvo-export-%s-%s.zip", tenantSlug, now.Format(time.DateOnly))
	return filename, buf.Bytes(), nil
}

// ExecuteCustomerGDPRErasure führt eine DSGVO-Löschung (Art. 17) oder – bei laufender
// GoBD-Aufbewahrungspflicht – eine Einschränkung der Verarbeitung (Art. 18) durch.
func ExecuteCustomerGDPRErasure(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in GDPRErasureInput) (GDPRRequest, error) {
	return executeErasure(ctx, tx, a, customerID, nil, in)
}

func executeErasure(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, existingReqID *uuid.UUID, in GDPRErasureInput) (GDPRRequest, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.ResolutionNote = strings.TrimSpace(in.ResolutionNote)
	v := ValidationError{}
	if utf8.RuneCountInString(in.Reason) > 500 {
		v["reason"] = "Höchstens 500 Zeichen."
	}
	if utf8.RuneCountInString(in.ResolutionNote) > 500 {
		v["resolutionNote"] = "Höchstens 500 Zeichen."
	}
	if len(v) > 0 {
		return GDPRRequest{}, v
	}
	if in.Reason == "" {
		in.Reason = "Löschantrag nach Art. 17 DSGVO"
	}

	// Serialize customer history writes with erasure.
	var locked uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		a.TenantID, customerID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return GDPRRequest{}, ErrNotFound
	}
	if err != nil {
		return GDPRRequest{}, err
	}

	assessment, err := AssessRetention(ctx, tx, a, customerID)
	if err != nil {
		return GDPRRequest{}, err
	}
	if assessment.ErasedAt != nil {
		return GDPRRequest{}, ErrGDPRAlreadyErased
	}

	now := time.Now().UTC()

	// Immer sofort: alle aktiven Portalzugänge sperren, offene Einladungen schließen, Kunden archivieren.
	if _, err := tx.Exec(ctx, `
UPDATE invitations
SET closed_at = COALESCE(closed_at, $3)
WHERE tenant_id = $1 AND customer_id = $2 AND closed_at IS NULL`,
		a.TenantID, customerID, now); err != nil {
		return GDPRRequest{}, err
	}
	if _, err := tx.Exec(ctx, `
UPDATE contacts
SET status = CASE WHEN status IN ('active', 'invited') THEN 'disabled' ELSE status END,
    gdpr_restricted_at = COALESCE(gdpr_restricted_at, $3),
    version = version + 1
WHERE tenant_id = $1 AND customer_id = $2`,
		a.TenantID, customerID, now); err != nil {
		return GDPRRequest{}, err
	}

	var status string
	var anonymizedFields []string
	var retentionUntil *string
	var note string

	if assessment.CanEraseCompletely {
		status = "completed"
		anonymizedFields = []string{
			"customer.displayName", "customer.email", "customer.phone",
			"customer.street", "customer.postalCode", "customer.city",
			"customer.vatId", "customer.leitwegId", "customer.addresses",
			"contacts.firstName", "contacts.lastName", "contacts.email", "contacts.phone",
		}
		if in.ResolutionNote != "" {
			note = in.ResolutionNote
		} else {
			note = "Keine gesetzliche Aufbewahrungspflicht aktiv. Personenbezogene Daten wurden vollständig anonymisiert und Zugänge gesperrt."
		}

		anonName := "Gelöschter Kunde (" + customerID.String()[:8] + ")"
		if _, err := tx.Exec(ctx, `
UPDATE customers
SET display_name = $3,
    email = '',
    phone = '',
    street = '',
    postal_code = '',
    city = '',
    vat_id = '',
    leitweg_id = '',
    archived_at = COALESCE(archived_at, $4),
    gdpr_restricted_at = COALESCE(gdpr_restricted_at, $4),
    gdpr_erased_at = $4,
    version = version + 1,
    updated_at = $4
WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, customerID, anonName, now); err != nil {
			return GDPRRequest{}, err
		}
		if _, err := tx.Exec(ctx, `
UPDATE contacts
SET first_name = 'Gelöscht',
    last_name = 'DSGVO',
    email = '',
    phone = '',
    gdpr_erased_at = $3,
    version = version + 1
WHERE tenant_id = $1 AND customer_id = $2`,
			a.TenantID, customerID, now); err != nil {
			return GDPRRequest{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM customer_addresses WHERE tenant_id = $1 AND customer_id = $2`,
			a.TenantID, customerID); err != nil {
			return GDPRRequest{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM customer_notes WHERE tenant_id = $1 AND customer_id = $2`, a.TenantID, customerID); err != nil {
			return GDPRRequest{}, err
		}
		anonymizedFields = append(anonymizedFields, "customer.contactHistory")
	} else {
		// GoBD-Aufbewahrungspflicht geht vor (Art. 17 Abs. 3 lit. b DSGVO, § 147 AO, § 257 HGB):
		// Einschränkung der Verarbeitung (Art. 18 DSGVO), Belege bleiben unverändert erhalten.
		status = "restricted"
		anonymizedFields = []string{"contacts.access", "contacts.phone", "invitations", "customer.addresses"}
		if assessment.EarliestErasureDate != nil {
			retentionUntil = assessment.EarliestErasureDate
		}
		if in.ResolutionNote != "" {
			note = in.ResolutionNote
		} else if retentionUntil != nil {
			note = fmt.Sprintf("Aufbewahrungspflicht nach AO/HGB/GoBD geht vor. Verarbeitung nach Art. 18 DSGVO eingeschränkt, Portalzugänge gesperrt; vollständige Löschung frühestens ab %s.", *retentionUntil)
		} else {
			note = "Aufbewahrungspflicht nach AO/HGB/GoBD geht vor. Verarbeitung nach Art. 18 DSGVO eingeschränkt und Portalzugänge gesperrt."
		}

		if _, err := tx.Exec(ctx, `
UPDATE customers
SET archived_at = COALESCE(archived_at, $3),
    gdpr_restricted_at = COALESCE(gdpr_restricted_at, $3),
    version = version + 1,
    updated_at = $3
WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, customerID, now); err != nil {
			return GDPRRequest{}, err
		}
		if _, err := tx.Exec(ctx, `
UPDATE contacts
SET phone = '',
    version = version + 1
WHERE tenant_id = $1 AND customer_id = $2`,
			a.TenantID, customerID); err != nil {
			return GDPRRequest{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM customer_addresses WHERE tenant_id = $1 AND customer_id = $2`,
			a.TenantID, customerID); err != nil {
			return GDPRRequest{}, err
		}
	}

	reasonsJSON, err := json.Marshal(assessment.Reasons)
	if err != nil {
		return GDPRRequest{}, err
	}
	fieldsJSON, err := json.Marshal(anonymizedFields)
	if err != nil {
		return GDPRRequest{}, err
	}

	var reqID uuid.UUID
	if existingReqID != nil {
		reqID = *existingReqID
		if _, err := tx.Exec(ctx, `
UPDATE gdpr_requests
SET status = $3,
    resolution_note = $4,
    retention_until = $5::date,
    retention_reasons = $6::jsonb,
    anonymized_fields = $7::jsonb,
    processed_at = $8,
    processed_by_user_id = $9
WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, reqID, status, note, retentionUntil, reasonsJSON, fieldsJSON, now, a.UserID); err != nil {
			return GDPRRequest{}, err
		}
	} else {
		if err := tx.QueryRow(ctx, `
INSERT INTO gdpr_requests (
  tenant_id, customer_id, kind, status,
  requested_by_user_id, requested_by_role, reason, resolution_note,
  retention_until, retention_reasons, anonymized_fields,
  processed_at, processed_by_user_id
)
VALUES ($1, $2, 'erasure', $3, $4, 'staff', $5, $6, $7::date, $8::jsonb, $9::jsonb, $10, $4)
RETURNING id`,
			a.TenantID, customerID, status, a.UserID, in.Reason, note, retentionUntil, reasonsJSON, fieldsJSON, now).
			Scan(&reqID); err != nil {
			return GDPRRequest{}, err
		}
	}

	auditAction := "gdpr.erased"
	if status == "restricted" {
		auditAction = "gdpr.restricted"
	}
	if err := database.Audit(ctx, tx, a, auditAction, "customer", customerID); err != nil {
		return GDPRRequest{}, err
	}

	return getGDPRRequest(ctx, tx, a, reqID)
}

// CreatePortalErasureRequest legt einen Löschantrag eines Endkunden im Portal an.
func CreatePortalErasureRequest(ctx context.Context, tx pgx.Tx, a database.Actor, reason string) (GDPRRequest, error) {
	if !a.IsPortal() {
		return GDPRRequest{}, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return GDPRRequest{}, ValidationError{"reason": "Höchstens 500 Zeichen."}
	}
	if reason == "" {
		reason = "Löschantrag nach Art. 17 DSGVO über das Kundenportal"
	}

	assessment, err := AssessRetention(ctx, tx, a, a.CustomerID)
	if err != nil {
		return GDPRRequest{}, err
	}
	reasonsJSON, err := json.Marshal(assessment.Reasons)
	if err != nil {
		return GDPRRequest{}, err
	}

	var contactID *uuid.UUID
	if a.ContactID != uuid.Nil {
		cid := a.ContactID
		contactID = &cid
	}
	var reqID uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO gdpr_requests (
  tenant_id, customer_id, contact_id, kind, status,
  requested_by_user_id, requested_by_role, reason,
  retention_until, retention_reasons
)
VALUES ($1, $2, $3, 'erasure', 'pending', $4, 'portal', $5, $6::date, $7::jsonb)
RETURNING id`,
		a.TenantID, a.CustomerID, contactID, a.UserID, reason, assessment.EarliestErasureDate, reasonsJSON).
		Scan(&reqID); err != nil {
		return GDPRRequest{}, err
	}

	if err := database.Audit(ctx, tx, a, "gdpr.erasure_requested", "customer", a.CustomerID); err != nil {
		return GDPRRequest{}, err
	}
	// Mandanten-Mitarbeiter über neuen DSGVO-Löschantrag benachrichtigen.
	_, _ = tx.Exec(ctx, `
SELECT notify_tenant_staff($1, 'gdpr_erasure_requested', $2, $3, '/settings?tab=privacy')`,
		a.TenantID,
		"Neuer DSGVO-Löschantrag",
		fmt.Sprintf("%s hat eine Löschung nach Art. 17 DSGVO beantragt.", assessment.CustomerName),
	)

	return getGDPRRequest(ctx, tx, a, reqID)
}

// ProcessGDPRRequest bearbeitet einen offenen Löschantrag (ausführen oder begründet ablehnen).
func ProcessGDPRRequest(ctx context.Context, tx pgx.Tx, a database.Actor, requestID uuid.UUID, in GDPRProcessInput) (GDPRRequest, error) {
	in.Action = strings.TrimSpace(in.Action)
	in.ResolutionNote = strings.TrimSpace(in.ResolutionNote)
	v := ValidationError{}
	if in.Action != "execute" && in.Action != "reject" {
		v["action"] = "Erlaubt sind execute oder reject."
	}
	if utf8.RuneCountInString(in.ResolutionNote) > 500 {
		v["resolutionNote"] = "Höchstens 500 Zeichen."
	}
	if in.Action == "reject" && in.ResolutionNote == "" {
		v["resolutionNote"] = "Bei einer Ablehnung ist eine Begründung erforderlich."
	}
	if len(v) > 0 {
		return GDPRRequest{}, v
	}

	var customerID uuid.UUID
	var status, reason string
	err := tx.QueryRow(ctx, `
SELECT customer_id, status, reason
FROM gdpr_requests
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, requestID).Scan(&customerID, &status, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return GDPRRequest{}, ErrNotFound
	}
	if err != nil {
		return GDPRRequest{}, err
	}
	if status != "pending" {
		return GDPRRequest{}, ErrGDPRRequestProcessed
	}

	if in.Action == "execute" {
		return executeErasure(ctx, tx, a, customerID, &requestID, GDPRErasureInput{
			Reason:         reason,
			ResolutionNote: in.ResolutionNote,
		})
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
UPDATE gdpr_requests
SET status = 'rejected',
    resolution_note = $3,
    processed_at = $4,
    processed_by_user_id = $5
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, requestID, in.ResolutionNote, now, a.UserID); err != nil {
		return GDPRRequest{}, err
	}
	if err := database.Audit(ctx, tx, a, "gdpr.erasure_rejected", "customer", customerID); err != nil {
		return GDPRRequest{}, err
	}
	return getGDPRRequest(ctx, tx, a, requestID)
}

func scanGDPRRequest(row pgx.Row) (GDPRRequest, error) {
	var r GDPRRequest
	var reasonsRaw, fieldsRaw []byte
	err := row.Scan(
		&r.ID, &r.CustomerID, &r.CustomerName, &r.ContactID, &r.Kind, &r.Status,
		&r.RequestedByRole, &r.Reason, &r.ResolutionNote, &r.RetentionUntil,
		&reasonsRaw, &fieldsRaw, &r.CreatedAt, &r.ProcessedAt,
	)
	if err != nil {
		return GDPRRequest{}, err
	}
	r.RetentionReasons = []RetentionReason{}
	if len(reasonsRaw) > 0 {
		_ = json.Unmarshal(reasonsRaw, &r.RetentionReasons)
	}
	r.AnonymizedFields = []string{}
	if len(fieldsRaw) > 0 {
		_ = json.Unmarshal(fieldsRaw, &r.AnonymizedFields)
	}
	return r, nil
}

func getGDPRRequest(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (GDPRRequest, error) {
	row := tx.QueryRow(ctx, `
SELECT g.id, g.customer_id, c.display_name, g.contact_id, g.kind, g.status,
       g.requested_by_role, g.reason, g.resolution_note, to_char(g.retention_until, 'YYYY-MM-DD'),
       g.retention_reasons, g.anonymized_fields, g.created_at, g.processed_at
FROM gdpr_requests g
JOIN customers c ON c.tenant_id = g.tenant_id AND c.id = g.customer_id
WHERE g.tenant_id = $1 AND g.id = $2`, a.TenantID, id)
	out, err := scanGDPRRequest(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return GDPRRequest{}, ErrNotFound
	}
	return out, err
}

// ListGDPRRequests liefert alle DSGVO-Vorgänge (mandantenweit für Mitarbeiter, kundenbezogen im Portal via RLS).
func ListGDPRRequests(ctx context.Context, tx pgx.Tx, a database.Actor, customerID *uuid.UUID) ([]GDPRRequest, error) {
	rows, err := tx.Query(ctx, `
SELECT g.id, g.customer_id, c.display_name, g.contact_id, g.kind, g.status,
       g.requested_by_role, g.reason, g.resolution_note, to_char(g.retention_until, 'YYYY-MM-DD'),
       g.retention_reasons, g.anonymized_fields, g.created_at, g.processed_at
FROM gdpr_requests g
JOIN customers c ON c.tenant_id = g.tenant_id AND c.id = g.customer_id
WHERE g.tenant_id = $1
  AND ($2::uuid IS NULL OR g.customer_id = $2::uuid)
ORDER BY g.created_at DESC, g.id DESC
LIMIT 200`, a.TenantID, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GDPRRequest{}
	for rows.Next() {
		item, err := scanGDPRRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
