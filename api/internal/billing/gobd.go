package billing

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type gobdManifest struct {
	SchemaVersion  string                     `json:"schemaVersion"`
	Standard       string                     `json:"standard"`
	ExportedAt     string                     `json:"exportedAt"`
	TenantID       uuid.UUID                  `json:"tenantId"`
	TenantSlug     string                     `json:"tenantSlug"`
	TenantName     string                     `json:"tenantName"`
	From           string                     `json:"from,omitempty"`
	To             string                     `json:"to,omitempty"`
	BillingProfile *Profile                   `json:"billingProfile,omitempty"`
	AuditChain     database.AuditVerification `json:"auditChain"`
	Counts         gobdCounts                 `json:"counts"`
	Files          []gobdManifestFile         `json:"files"`
}

type gobdCounts struct {
	Invoices          int `json:"invoices"`
	InvoiceItems      int `json:"invoiceItems"`
	Payments          int `json:"payments"`
	Customers         int `json:"customers"`
	AuditEvents       int `json:"auditEvents"`
	ArchivedDocuments int `json:"archivedDocuments"`
}

type gobdManifestFile struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ExportGoBD erstellt ein GDPdU/GoBD-konformes Prüferexport-ZIP für den Mandanten
// (index.xml, CSV-Tabellen, archivierte Belegdateien, Audit-Hashkette und Prüf-Manifest).
func ExportGoBD(ctx context.Context, tx pgx.Tx, a database.Actor, from, to string) (filename string, data []byte, err error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	v := customers.ValidationError{}
	if from != "" {
		if _, err := time.Parse(time.DateOnly, from); err != nil {
			v["from"] = "Ungültiges Startdatum (JJJJ-MM-TT)."
		}
	}
	if to != "" {
		if _, err := time.Parse(time.DateOnly, to); err != nil {
			v["to"] = "Ungültiges Enddatum (JJJJ-MM-TT)."
		}
	}
	if len(v) == 0 && from != "" && to != "" && from > to {
		v["to"] = "Das Enddatum muss am oder nach dem Startdatum liegen."
	}
	if len(v) > 0 {
		return "", nil, v
	}

	// Exportvorgang vor dem Auslesen im revisionssicheren Audit-Protokoll vermerken.
	if err := database.Audit(ctx, tx, a, "gobd.exported", "tenant", a.TenantID); err != nil {
		return "", nil, err
	}

	var (
		tenantSlug string
		tenantName string
		profile    *Profile
	)
	if err := tx.QueryRow(ctx, `SELECT slug, name, billing_profile FROM tenants WHERE id = $1`, a.TenantID).
		Scan(&tenantSlug, &tenantName, &profile); err != nil {
		return "", nil, err
	}

	auditCheck, err := database.VerifyAuditChain(ctx, tx, a)
	if err != nil {
		return "", nil, err
	}

	// 1. Rechnungen, Teil-/Abschlagsrechnungen, Stornos und Gutschriften
	var fromArg, toArg *string
	if from != "" {
		fromArg = &from
	}
	if to != "" {
		toArg = &to
	}
	invRows, err := tx.Query(ctx, `
SELECT i.id, i.number, i.issuer, i.type, i.status, i.customer_id, c.display_name, i.title,
       to_char(i.invoice_date, 'YYYY-MM-DD'), to_char(i.due_date, 'YYYY-MM-DD'),
       to_char(i.service_date, 'YYYY-MM-DD'), to_char(i.advance_received_on, 'YYYY-MM-DD'),
       i.tax_regime, i.currency, i.net_cents, i.tax_cents, i.gross_cents, i.paid_cents,
       i.cancelled_invoice_id, to_char(i.retention_until, 'YYYY-MM-DD'),
       i.content_hash, i.document_hash, i.items
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND ($2::date IS NULL OR i.invoice_date >= $2::date)
  AND ($3::date IS NULL OR i.invoice_date <= $3::date)
ORDER BY i.invoice_date ASC, i.number ASC, i.id ASC`, a.TenantID, fromArg, toArg)
	if err != nil {
		return "", nil, err
	}
	type invRow struct {
		id, customerID              uuid.UUID
		number, issuer, typ, status string
		customerName, title         string
		date                        string
		dueDate, serviceDate        *string
		advanceDate, retentionUntil *string
		taxRegime, currency         string
		net, tax, gross, paid       int64
		cancelledID                 uuid.NullUUID
		contentHash, docHash        []byte
		items                       []Item
	}
	var invoices []invRow
	invoiceIDs := make([]uuid.UUID, 0)
	invoiceNumByID := map[uuid.UUID]string{}
	for invRows.Next() {
		var r invRow
		if err := invRows.Scan(
			&r.id, &r.number, &r.issuer, &r.typ, &r.status, &r.customerID, &r.customerName, &r.title,
			&r.date, &r.dueDate, &r.serviceDate, &r.advanceDate,
			&r.taxRegime, &r.currency, &r.net, &r.tax, &r.gross, &r.paid,
			&r.cancelledID, &r.retentionUntil, &r.contentHash, &r.docHash, &r.items,
		); err != nil {
			invRows.Close()
			return "", nil, err
		}
		invoices = append(invoices, r)
		invoiceIDs = append(invoiceIDs, r.id)
		invoiceNumByID[r.id] = r.number
	}
	invRows.Close()
	if err := invRows.Err(); err != nil {
		return "", nil, err
	}

	// 2. Kundenstamm des Mandanten
	custRows, err := tx.Query(ctx, `
SELECT id, number, kind, display_name, street, postal_code, city, country, vat_id, leitweg_id, email, source,
       to_char(archived_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
FROM customers
WHERE tenant_id = $1
ORDER BY number ASC, display_name ASC, id ASC`, a.TenantID)
	if err != nil {
		return "", nil, err
	}
	var customerRecords [][]string
	for custRows.Next() {
		var (
			id                                             uuid.UUID
			number, kind, name, street, zip, city, country string
			vatID, leitwegID, email, source                string
			archivedAt                                     *string
		)
		if err := custRows.Scan(&id, &number, &kind, &name, &street, &zip, &city, &country, &vatID, &leitwegID, &email, &source, &archivedAt); err != nil {
			custRows.Close()
			return "", nil, err
		}
		customerRecords = append(customerRecords, []string{
			id.String(), number, kind, name, street, zip, city, country, vatID, leitwegID, email, source, derefStr(archivedAt),
		})
	}
	custRows.Close()
	if err := custRows.Err(); err != nil {
		return "", nil, err
	}

	// 3. Online-Zahlungen zu den exportierten Rechnungen
	var paymentRecords [][]string
	if len(invoiceIDs) > 0 {
		payRows, err := tx.Query(ctx, `
SELECT p.id, p.invoice_id, i.number, p.provider, p.external_id, p.status,
       p.amount_cents, p.fee_cents, p.refunded_cents, p.currency,
       to_char(p.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
       to_char(p.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
FROM online_payments p
JOIN invoices i ON i.tenant_id = p.tenant_id AND i.id = p.invoice_id
WHERE p.tenant_id = $1 AND p.invoice_id = ANY($2)
ORDER BY p.created_at ASC, p.id ASC`, a.TenantID, invoiceIDs)
		if err != nil {
			return "", nil, err
		}
		for payRows.Next() {
			var (
				id, invoiceID                   uuid.UUID
				invNum, provider, extID, status string
				amount, fee, refunded           int64
				currency                        string
				paidAt                          *string
				createdAt                       string
			)
			if err := payRows.Scan(&id, &invoiceID, &invNum, &provider, &extID, &status,
				&amount, &fee, &refunded, &currency, &paidAt, &createdAt); err != nil {
				payRows.Close()
				return "", nil, err
			}
			paymentRecords = append(paymentRecords, []string{
				id.String(), invoiceID.String(), invNum, provider, extID, status,
				formatCentsDecimal(amount), formatCentsDecimal(fee), formatCentsDecimal(refunded),
				currency, derefStr(paidAt), createdAt,
			})
		}
		payRows.Close()
		if err := payRows.Err(); err != nil {
			return "", nil, err
		}
	}

	// 4. Vollständige Audit-Hashkette des Mandanten
	auditRows, err := tx.Query(ctx, `
SELECT seq, to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
       actor_user_id, action, object_type, object_id, prev_hash, event_hash
FROM audit_events
WHERE tenant_id = $1
ORDER BY seq ASC`, a.TenantID)
	if err != nil {
		return "", nil, err
	}
	var auditRecords [][]string
	for auditRows.Next() {
		var (
			seq                 int64
			createdAt           string
			actorID             uuid.NullUUID
			action, objType     string
			objID               uuid.UUID
			prevHash, eventHash []byte
		)
		if err := auditRows.Scan(&seq, &createdAt, &actorID, &action, &objType, &objID, &prevHash, &eventHash); err != nil {
			auditRows.Close()
			return "", nil, err
		}
		actorStr := ""
		if actorID.Valid {
			actorStr = actorID.UUID.String()
		}
		auditRecords = append(auditRecords, []string{
			strconv.FormatInt(seq, 10), createdAt, actorStr, action, objType, objID.String(),
			hex.EncodeToString(prevHash), hex.EncodeToString(eventHash),
		})
	}
	auditRows.Close()
	if err := auditRows.Err(); err != nil {
		return "", nil, err
	}

	// 5. Archivierte Belegdateien (PDF/A-3, XRechnung-XML, sevDesk-PDF)
	type archivedFile struct {
		path      string
		invoiceID uuid.UUID
		number    string
		format    string
		sha256Hex string
		fetchedAt string
		content   []byte
	}
	var archivedDocs []archivedFile
	if len(invoiceIDs) > 0 {
		docRows, err := tx.Query(ctx, `
SELECT d.invoice_id, d.format, d.sha256, d.content,
       to_char(d.fetched_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
FROM invoice_documents d
WHERE d.tenant_id = $1 AND d.invoice_id = ANY($2)
ORDER BY d.invoice_id ASC, d.format ASC, d.id ASC`, a.TenantID, invoiceIDs)
		if err != nil {
			return "", nil, err
		}
		usedPaths := map[string]int{}
		for docRows.Next() {
			var (
				invID     uuid.UUID
				format    string
				shaBytes  []byte
				content   []byte
				fetchedAt string
			)
			if err := docRows.Scan(&invID, &format, &shaBytes, &content, &fetchedAt); err != nil {
				docRows.Close()
				return "", nil, err
			}
			num := sanitizeArchiveName(invoiceNumByID[invID])
			if num == "" {
				num = invID.String()
			}
			ext := "pdf"
			suffix := ""
			switch format {
			case "zugferd_pdf":
				suffix = "-zugferd"
				ext = "pdf"
			case "xrechnung_xml":
				suffix = "-xrechnung"
				ext = "xml"
			case "facturx_xml":
				suffix = "-facturx"
				ext = "xml"
			}
			base := fmt.Sprintf("belege/%s%s.%s", num, suffix, ext)
			usedPaths[base]++
			filePath := base
			if usedPaths[base] > 1 {
				filePath = fmt.Sprintf("belege/%s%s-%d.%s", num, suffix, usedPaths[base], ext)
			}
			archivedDocs = append(archivedDocs, archivedFile{
				path:      filePath,
				invoiceID: invID,
				number:    invoiceNumByID[invID],
				format:    format,
				sha256Hex: hex.EncodeToString(shaBytes),
				fetchedAt: fetchedAt,
				content:   content,
			})
		}
		docRows.Close()
		if err := docRows.Err(); err != nil {
			return "", nil, err
		}
	}

	// CSV-Dateien erzeugen
	invCSVRows := make([][]string, 0, len(invoices))
	var itemCSVRows [][]string
	for _, r := range invoices {
		cancelledStr := ""
		if r.cancelledID.Valid {
			cancelledStr = r.cancelledID.UUID.String()
		}
		invCSVRows = append(invCSVRows, []string{
			r.id.String(), r.number, r.issuer, r.typ, r.status,
			r.customerID.String(), r.customerName, r.title,
			r.date, derefStr(r.dueDate), derefStr(r.serviceDate), derefStr(r.advanceDate),
			r.taxRegime, r.currency,
			formatCentsDecimal(r.net), formatCentsDecimal(r.tax), formatCentsDecimal(r.gross), formatCentsDecimal(r.paid),
			cancelledStr, derefStr(r.retentionUntil),
			hex.EncodeToString(r.contentHash), hex.EncodeToString(r.docHash),
		})
		for idx, it := range r.items {
			if it.Optional {
				continue
			}
			itemCSVRows = append(itemCSVRows, []string{
				r.id.String(), r.number, strconv.Itoa(idx + 1),
				it.Name, it.Text, it.Unit,
				fmt.Sprintf("%.3f", float64(it.QuantityMilli)/1000.0),
				formatCentsDecimal(it.PriceCents),
				formatCentsDecimal(it.TaxRate),
				formatCentsDecimal(it.NetCents),
			})
		}
	}
	docHashRows := make([][]string, 0, len(archivedDocs))
	for _, d := range archivedDocs {
		docHashRows = append(docHashRows, []string{
			d.invoiceID.String(), d.number, d.format, d.path, d.sha256Hex, strconv.Itoa(len(d.content)), d.fetchedAt,
		})
	}

	invoicesCSV, err := encodeGoBDCSV([]string{
		"id", "number", "issuer", "type", "status", "customer_id", "customer_name", "title",
		"invoice_date", "due_date", "service_date", "advance_received_on",
		"tax_regime", "currency", "net_amount", "tax_amount", "gross_amount", "paid_amount",
		"cancelled_invoice_id", "retention_until", "content_hash_sha256", "document_hash_sha256",
	}, invCSVRows)
	if err != nil {
		return "", nil, err
	}
	itemsCSV, err := encodeGoBDCSV([]string{
		"invoice_id", "invoice_number", "line_no", "name", "description", "unit",
		"quantity", "unit_price_net", "tax_rate_percent", "line_net_amount",
	}, itemCSVRows)
	if err != nil {
		return "", nil, err
	}
	paymentsCSV, err := encodeGoBDCSV([]string{
		"id", "invoice_id", "invoice_number", "provider", "external_id", "status",
		"amount", "fee", "refunded", "currency", "paid_at", "created_at",
	}, paymentRecords)
	if err != nil {
		return "", nil, err
	}
	customersCSV, err := encodeGoBDCSV([]string{
		"id", "number", "kind", "display_name", "street", "postal_code", "city", "country",
		"vat_id", "leitweg_id", "email", "source", "archived_at",
	}, customerRecords)
	if err != nil {
		return "", nil, err
	}
	auditCSV, err := encodeGoBDCSV([]string{
		"seq", "created_at", "actor_user_id", "action", "object_type", "object_id",
		"prev_hash_sha256", "event_hash_sha256",
	}, auditRecords)
	if err != nil {
		return "", nil, err
	}
	docHashesCSV, err := encodeGoBDCSV([]string{
		"invoice_id", "invoice_number", "format", "archive_path", "sha256", "bytes", "archived_at",
	}, docHashRows)
	if err != nil {
		return "", nil, err
	}

	indexXML, err := buildGDPdUIndexXML(tenantName, from, to)
	if err != nil {
		return "", nil, err
	}

	// ZIP-Archiv zusammensetzen und Prüfsummen für manifest.json berechnen.
	now := time.Now().UTC().Truncate(time.Second)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	manifestFiles := make([]gobdManifestFile, 0, 8+len(archivedDocs))
	addEntry := func(entryPath string, content []byte) error {
		clean := path.Clean(entryPath)
		hdr := &zip.FileHeader{
			Name:     clean,
			Method:   zip.Deflate,
			Modified: now,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := w.Write(content); err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		manifestFiles = append(manifestFiles, gobdManifestFile{
			Path:   clean,
			Bytes:  len(content),
			SHA256: hex.EncodeToString(sum[:]),
		})
		return nil
	}

	staticFiles := []struct {
		name string
		data []byte
	}{
		{"index.xml", indexXML},
		{"invoices.csv", invoicesCSV},
		{"invoice_items.csv", itemsCSV},
		{"payments.csv", paymentsCSV},
		{"customers.csv", customersCSV},
		{"audit_events.csv", auditCSV},
		{"document_hashes.csv", docHashesCSV},
	}
	for _, f := range staticFiles {
		if err := addEntry(f.name, f.data); err != nil {
			return "", nil, err
		}
	}
	for _, d := range archivedDocs {
		if err := addEntry(d.path, d.content); err != nil {
			return "", nil, err
		}
	}

	sort.Slice(manifestFiles, func(i, j int) bool { return manifestFiles[i].Path < manifestFiles[j].Path })
	manifest := gobdManifest{
		SchemaVersion:  "1.0",
		Standard:       "GoBD/GDPdU",
		ExportedAt:     now.Format(time.RFC3339),
		TenantID:       a.TenantID,
		TenantSlug:     tenantSlug,
		TenantName:     tenantName,
		From:           from,
		To:             to,
		BillingProfile: profile,
		AuditChain:     auditCheck,
		Counts: gobdCounts{
			Invoices:          len(invoices),
			InvoiceItems:      len(itemCSVRows),
			Payments:          len(paymentRecords),
			Customers:         len(customerRecords),
			AuditEvents:       len(auditRecords),
			ArchivedDocuments: len(archivedDocs),
		},
		Files: manifestFiles,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", nil, err
	}
	manifestBytes = append(manifestBytes, '\n')
	mw, err := zw.CreateHeader(&zip.FileHeader{Name: "manifest.json", Method: zip.Deflate, Modified: now})
	if err != nil {
		return "", nil, err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		return "", nil, err
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}

	name := fmt.Sprintf("manduo-gobd-export-%s-%s.zip", sanitizeArchiveName(tenantSlug), now.Format("2006-01-02"))
	return name, zipBuf.Bytes(), nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sanitizeArchiveName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func encodeGoBDCSV(header []string, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

type gdpduDataSet struct {
	XMLName    xml.Name        `xml:"DataSet"`
	Version    string          `xml:"Version"`
	DataSource gdpduDataSource `xml:"DataSupplier"`
	Media      gdpduMedia      `xml:"Media"`
}

type gdpduDataSource struct {
	Name     string `xml:"Name"`
	Location string `xml:"Location"`
	Comment  string `xml:"Comment"`
}

type gdpduMedia struct {
	Name   string       `xml:"Name"`
	Tables []gdpduTable `xml:"Table"`
}

type gdpduTable struct {
	URL            string         `xml:"URL"`
	Name           string         `xml:"Name"`
	Description    string         `xml:"Description"`
	UTF8           struct{}       `xml:"UTF8"`
	DecimalSymbol  string         `xml:"DecimalSymbol"`
	DigitGrouping  string         `xml:"DigitGroupingSymbol"`
	SkipNumBytes   int            `xml:"SkipNumBytes"`
	Range          gdpduRange     `xml:"Range"`
	VariableLength gdpduVarLength `xml:"VariableLength"`
}

type gdpduRange struct {
	From int `xml:"From"`
}

type gdpduVarLength struct {
	ColumnDelimiter  string        `xml:"ColumnDelimiter"`
	RecordDelimiter  string        `xml:"RecordDelimiter"`
	TextEncapsulator string        `xml:"TextEncapsulator"`
	Columns          []gdpduColumn `xml:"VariableColumn"`
}

type gdpduColumn struct {
	Name        string        `xml:"Name"`
	Description string        `xml:"Description,omitempty"`
	Alpha       *struct{}     `xml:"AlphaNumeric,omitempty"`
	Numeric     *gdpduNumeric `xml:"Numeric,omitempty"`
	Date        *gdpduDate    `xml:"Date,omitempty"`
}

type gdpduNumeric struct {
	Accuracy int `xml:"Accuracy"`
}

type gdpduDate struct {
	Format string `xml:"Format"`
}

func buildGDPdUIndexXML(tenantName, from, to string) ([]byte, error) {
	alpha := func(name string) gdpduColumn { return gdpduColumn{Name: name, Alpha: &struct{}{}} }
	num := func(name string, acc int) gdpduColumn {
		return gdpduColumn{Name: name, Numeric: &gdpduNumeric{Accuracy: acc}}
	}
	date := func(name string) gdpduColumn { return gdpduColumn{Name: name, Date: &gdpduDate{Format: "YYYY-MM-DD"}} }

	makeTable := func(file, name, desc string, cols []gdpduColumn) gdpduTable {
		return gdpduTable{
			URL:           file,
			Name:          name,
			Description:   desc,
			DecimalSymbol: ".",
			Range:         gdpduRange{From: 2},
			VariableLength: gdpduVarLength{
				ColumnDelimiter:  ";",
				RecordDelimiter:  "&#13;&#10;",
				TextEncapsulator: `"`,
				Columns:          cols,
			},
		}
	}

	comment := "GoBD-Prüferexport aus Manduo"
	if from != "" || to != "" {
		comment = fmt.Sprintf("GoBD-Prüferexport aus Manduo (%s bis %s)", from, to)
	}
	ds := gdpduDataSet{
		Version: "1.0",
		DataSource: gdpduDataSource{
			Name:     tenantName,
			Location: "DE",
			Comment:  comment,
		},
		Media: gdpduMedia{
			Name: "Manduo GoBD-Export",
			Tables: []gdpduTable{
				makeTable("invoices.csv", "Rechnungen", "Festgeschriebene Rechnungen, Abschläge, Teilrechnungen, Stornos und Gutschriften", []gdpduColumn{
					alpha("id"), alpha("number"), alpha("issuer"), alpha("type"), alpha("status"),
					alpha("customer_id"), alpha("customer_name"), alpha("title"),
					date("invoice_date"), date("due_date"), date("service_date"), date("advance_received_on"),
					alpha("tax_regime"), alpha("currency"),
					num("net_amount", 2), num("tax_amount", 2), num("gross_amount", 2), num("paid_amount", 2),
					alpha("cancelled_invoice_id"), date("retention_until"),
					alpha("content_hash_sha256"), alpha("document_hash_sha256"),
				}),
				makeTable("invoice_items.csv", "Rechnungspositionen", "Einzelpositionen der exportierten Belege", []gdpduColumn{
					alpha("invoice_id"), alpha("invoice_number"), num("line_no", 0),
					alpha("name"), alpha("description"), alpha("unit"),
					num("quantity", 3), num("unit_price_net", 2), num("tax_rate_percent", 2), num("line_net_amount", 2),
				}),
				makeTable("payments.csv", "Zahlungen", "Erfasste Online-Zahlungen, Gebühren und Erstattungen", []gdpduColumn{
					alpha("id"), alpha("invoice_id"), alpha("invoice_number"), alpha("provider"), alpha("external_id"), alpha("status"),
					num("amount", 2), num("fee", 2), num("refunded", 2), alpha("currency"),
					alpha("paid_at"), alpha("created_at"),
				}),
				makeTable("customers.csv", "Kundenstamm", "Stammdaten der Endkunden", []gdpduColumn{
					alpha("id"), alpha("number"), alpha("kind"), alpha("display_name"),
					alpha("street"), alpha("postal_code"), alpha("city"), alpha("country"),
					alpha("vat_id"), alpha("leitweg_id"), alpha("email"), alpha("source"), alpha("archived_at"),
				}),
				makeTable("audit_events.csv", "AuditProtokoll", "Unveränderliche SHA-256-verkettete Änderungsprotokolle", []gdpduColumn{
					num("seq", 0), alpha("created_at"), alpha("actor_user_id"), alpha("action"),
					alpha("object_type"), alpha("object_id"), alpha("prev_hash_sha256"), alpha("event_hash_sha256"),
				}),
				makeTable("document_hashes.csv", "Belegarchiv", "Prüfsummen und Dateipfade aller archivierten Originalbelege", []gdpduColumn{
					alpha("invoice_id"), alpha("invoice_number"), alpha("format"), alpha("archive_path"),
					alpha("sha256"), num("bytes", 0), alpha("archived_at"),
				}),
			},
		},
	}
	raw, err := xml.MarshalIndent(ds, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), raw...), nil
}
