package collab

import (
	"bytes"
	"context"
	"crypto/sha256"
	enchex "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

// NativeSignSubmissionInput erfasst die Unterschrift oder Ablehnung einer Partei direkt in Manduo.
type NativeSignSubmissionInput struct {
	SignerEmail string `json:"signerEmail"`
	SignerName  string `json:"signerName"`
	Accept      bool   `json:"accept"`
	// FieldValues füllt die Ausfüllfelder der unterzeichnenden Person (Platzhalter → Wert).
	FieldValues map[string]string `json:"fieldValues"`
}

// DocuSealMigrationInput steuert die Übernahme bestehender Vorgänge aus DocuSeal nach Manduo.
// Funktioniert sowohl mit einer bestehenden Verbindung als auch unabhängig davon per Einmal-Zugangsdaten.
type DocuSealMigrationInput struct {
	BaseURL         string     `json:"baseUrl"`
	APIKey          string     `json:"apiKey"`
	CustomerID      *uuid.UUID `json:"customerId"`
	DisconnectAfter bool       `json:"disconnectAfter"`
}

// DocuSealMigrationResult fasst die Übernahme bestehender DocuSeal-Inhalte nach Manduo zusammen.
type DocuSealMigrationResult struct {
	Imported     int                  `json:"imported"`
	Skipped      int                  `json:"skipped"`
	Failed       int                  `json:"failed"`
	Disconnected bool                 `json:"disconnected"`
	Items        []DocuSealSubmission `json:"items"`
}

// SignNativeDocumentSubmission ermöglicht den vollständigen Mehrparteien-Signaturprozess direkt in Manduo
// ohne externe DocuSeal-Verbindung, inklusive automatischer Archivierung von signiertem PDF und Audit-Protokoll.
func SignNativeDocumentSubmission(
	ctx context.Context,
	tx pgx.Tx,
	a database.Actor,
	submissionID uuid.UUID,
	in NativeSignSubmissionInput,
	ip, userAgent string,
) (DocuSealSubmission, error) {
	in.SignerName = strings.TrimSpace(in.SignerName)
	in.SignerEmail = strings.ToLower(strings.TrimSpace(in.SignerEmail))
	if in.SignerName == "" || utf8.RuneCountInString(in.SignerName) > 150 {
		return DocuSealSubmission{}, customers.ValidationError{"signerName": "Bitte vollständigen Namen angeben."}
	}

	var (
		provider      string
		status        string
		customerID    uuid.UUID
		documentID    uuid.UUID
		docVersion    int
		docSHA        []byte
		sigLevel      string
		title         string
		signersRaw    []byte
		signedVersion *int
		origFilename  string
		ordered       bool
	)
	err := tx.QueryRow(ctx, `
SELECT s.provider, s.status, s.customer_id, s.document_id, s.document_version, s.document_sha256,
       s.signature_level, s.title, s.signers, s.signed_document_version, v.filename, s.ordered
FROM docuseal_submissions s
JOIN documents d ON d.tenant_id = s.tenant_id AND d.id = s.document_id
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
JOIN document_versions v
  ON v.tenant_id = s.tenant_id AND v.document_id = s.document_id AND v.version = s.document_version
WHERE s.tenant_id = $1 AND s.id = $2 AND `+visible+`
FOR UPDATE OF s`, a.TenantID, submissionID).
		Scan(&provider, &status, &customerID, &documentID, &docVersion, &docSHA,
			&sigLevel, &title, &signersRaw, &signedVersion, &origFilename, &ordered)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocuSealSubmission{}, customers.ErrNotFound
	}
	if err != nil {
		return DocuSealSubmission{}, err
	}
	if provider != "manduo" {
		return DocuSealSubmission{}, ErrSignatureExternallyManaged
	}
	if status == "completed" || status == "declined" || status == "expired" {
		return DocuSealSubmission{}, ErrAlreadySigned
	}

	var signers []ProviderSigner
	if len(signersRaw) > 0 {
		if err := json.Unmarshal(signersRaw, &signers); err != nil {
			return DocuSealSubmission{}, err
		}
	}
	if len(signers) == 0 {
		return DocuSealSubmission{}, ErrAlreadySigned
	}

	var userEmail, userName string
	if a.UserID != uuid.Nil {
		_ = tx.QueryRow(ctx, `SELECT lower(email), display_name FROM users WHERE id = $1`, a.UserID).Scan(&userEmail, &userName)
	}
	open := func(s ProviderSigner) bool { return s.Status != "completed" && s.Status != "declined" }
	matchIdx := -1
	recordedBy := ""
	if a.IsPortal() {
		// Kunden unterschreiben nur ihren eigenen Platz (E-Mail des Kontakts oder der Anmeldung),
		// nie den des Auftragnehmers oder einer anderen Person.
		var contactEmail string
		_ = tx.QueryRow(ctx, `SELECT lower(email) FROM contacts WHERE tenant_id = $1 AND id = $2`, a.TenantID, a.ContactID).Scan(&contactEmail)
		own := func(email string) bool {
			email = strings.ToLower(strings.TrimSpace(email))
			return email != "" && (email == contactEmail || email == userEmail)
		}
		if in.SignerEmail != "" && !own(in.SignerEmail) {
			return DocuSealSubmission{}, ErrNotSigner
		}
		for i, s := range signers {
			if own(s.Email) && open(s) {
				matchIdx = i
				break
			}
		}
		if matchIdx == -1 {
			return DocuSealSubmission{}, ErrNotSigner
		}
	} else {
		// Verwaltung: Unterschrift vor Ort für eine andere Partei ist erlaubt, wird aber mit der
		// erfassenden Person im Nachweis und im Audit-Protokoll festgehalten.
		targetEmail := in.SignerEmail
		if targetEmail == "" {
			targetEmail = userEmail
		}
		for i, s := range signers {
			if targetEmail != "" && strings.EqualFold(s.Email, targetEmail) && open(s) {
				matchIdx = i
				break
			}
		}
		if matchIdx == -1 {
			for i, s := range signers {
				if open(s) {
					matchIdx = i
					break
				}
			}
		}
		if matchIdx == -1 {
			return DocuSealSubmission{}, ErrAlreadySigned
		}
		if !strings.EqualFold(signers[matchIdx].Email, userEmail) {
			recordedBy = strings.TrimSpace(userName + " <" + userEmail + ">")
		}
	}
	if ordered && in.Accept {
		for _, s := range signers[:matchIdx] {
			if s.Status != "completed" {
				return DocuSealSubmission{}, ErrSigningOrder
			}
		}
	}

	// Ausfüllfelder dieser Person prüfen und übernehmen.
	var fieldsRaw []byte
	if err := tx.QueryRow(ctx, `SELECT signature_fields FROM documents WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, documentID).Scan(&fieldsRaw); err != nil {
		return DocuSealSubmission{}, err
	}
	var docFields []SignatureField
	_ = json.Unmarshal(fieldsRaw, &docFields)
	labels := map[string]string{}
	if in.Accept {
		values := map[string]string{}
		v := customers.ValidationError{}
		for _, f := range SignerTextFields(docFields, signers, matchIdx) {
			key := f.ValueKey()
			value := strings.TrimSpace(in.FieldValues[key])
			if utf8.RuneCountInString(value) > 500 {
				v["fieldValues."+key] = "Höchstens 500 Zeichen."
			} else if value == "" && f.Required {
				v["fieldValues."+key] = "Bitte „" + f.Label + "“ ausfüllen."
			}
			values[key] = value
		}
		// Datumsfelder mit automatischem Datum erhalten den Tag der Unterschrift.
		for _, f := range docFields {
			if f.Type == "date" && f.AutoDate && fieldForSigner(f, signers, matchIdx) {
				values[f.ValueKey()] = time.Now().In(berlin()).Format("02.01.2006")
			}
		}
		if len(v) > 0 {
			return DocuSealSubmission{}, v
		}
		if len(values) > 0 {
			signers[matchIdx].FieldValues = values
		}
	}
	for _, f := range docFields {
		labels[f.ValueKey()] = f.Label
	}

	now := time.Now().UTC()
	docHex := enchex.EncodeToString(docSHA)
	decision := "declined"
	if in.Accept {
		decision = "completed"
	}
	sealInput := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s",
		submissionID.String(), docHex, signers[matchIdx].Email, in.SignerName, now.Format(time.RFC3339Nano), decision, ip, userAgent)
	if recordedBy != "" {
		sealInput += "|recorded-by:" + recordedBy
	}
	seal := sha256.Sum256([]byte(sealInput))
	signers[matchIdx].RecordedBy = recordedBy

	signers[matchIdx].Name = in.SignerName
	signers[matchIdx].Status = decision
	signers[matchIdx].SignerIP = ip
	signers[matchIdx].SignatureHash = enchex.EncodeToString(seal[:])
	if in.Accept {
		signers[matchIdx].SignedAt = &now
	} else {
		signers[matchIdx].DeclinedAt = &now
	}

	nextStatus := deriveSubmissionStatus("", signers)
	signersJSON, err := json.Marshal(signers)
	if err != nil {
		return DocuSealSubmission{}, err
	}

	var (
		newVersion  *int
		auditName   string
		auditPDF    []byte
		auditHash   []byte
		completedAt *time.Time
	)
	if nextStatus == "completed" {
		completedAt = &now
		var tenantName string
		_ = tx.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, a.TenantID).Scan(&tenantName)

		// Geschriebene Verträge: Vertrag mit den Eingaben und Unterschriftsvermerken, dahinter der
		// Signaturnachweis. Sonst wie bisher nur der Nachweis.
		base, isContract, err := signedContractPDF(ctx, tx, a, documentID, docVersion, signers)
		if err != nil {
			return DocuSealSubmission{}, err
		}
		if !isContract {
			base = nil
		}
		signedCertPDF, err := renderNativeSignaturePDF(base, tenantName, title, origFilename, docVersion, docHex, sigLevel, signers, labels, now, false)
		if err != nil {
			return DocuSealSubmission{}, err
		}
		auditPDF, err = renderNativeSignaturePDF(nil, tenantName, title, origFilename, docVersion, docHex, sigLevel, signers, labels, now, true)
		if err != nil {
			return DocuSealSubmission{}, err
		}
		if err := scan(ctx, signedCertPDF); err != nil {
			return DocuSealSubmission{}, err
		}
		if err := scan(ctx, auditPDF); err != nil {
			return DocuSealSubmission{}, err
		}

		if _, err := tx.Exec(ctx, `SELECT 1 FROM documents WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, documentID); err != nil {
			return DocuSealSubmission{}, err
		}
		sum := sha256.Sum256(signedCertPDF)
		side := "staff"
		if a.IsPortal() {
			side = "customer"
		}
		data, key := blobs.Offload(ctx, a.TenantID, "documents", signedCertPDF, "application/pdf")
		var ver int
		if err := tx.QueryRow(ctx, `
INSERT INTO document_versions (tenant_id, customer_id, document_id, version, filename, mime, size, sha256, content, content_key, side, author)
VALUES ($1, $2, $3, (SELECT coalesce(max(version), 0) + 1 FROM document_versions WHERE tenant_id = $1 AND document_id = $3), $4, 'application/pdf', $5, $6, $7, $8, $9, 'Manduo Signatur')
RETURNING version`,
			a.TenantID, customerID, documentID, signedFilename(origFilename), len(signedCertPDF), sum[:], data, key, side).Scan(&ver); err != nil {
			return DocuSealSubmission{}, err
		}
		newVersion = &ver
		aSum := sha256.Sum256(auditPDF)
		auditHash = aSum[:]
		auditName = "audit-protokoll-" + submissionID.String()[:8] + ".pdf"
	}

	if _, err := tx.Exec(ctx, `
UPDATE docuseal_submissions
SET status = $3,
    signers = $4,
    signed_document_version = COALESCE($5, signed_document_version),
    audit_log_filename = CASE WHEN $6 <> '' THEN $6 ELSE audit_log_filename END,
    audit_log_pdf = COALESCE($7, audit_log_pdf),
    audit_log_sha256 = COALESCE($8, audit_log_sha256),
    completed_at = COALESCE($9, completed_at),
    updated_at = now()
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, submissionID, nextStatus, signersJSON, newVersion, auditName, auditPDF, auditHash, completedAt); err != nil {
		return DocuSealSubmission{}, err
	}

	switch nextStatus {
	case "completed":
		if err := database.Audit(ctx, tx, a, "docuseal.submission_completed", "docuseal_submission", submissionID); err != nil {
			return DocuSealSubmission{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, 'docuseal.completed', $2, $3, $4)`,
			a.TenantID,
			"Dokument nativ signiert: "+title,
			fmt.Sprintf("Die signierte Fassung (Version %d) samt Audit-Protokoll wurde direkt in Manduo archiviert.", *newVersion),
			"/documents/"+documentID.String(),
		); err != nil {
			return DocuSealSubmission{}, err
		}
	case "declined":
		if err := database.Audit(ctx, tx, a, "docuseal.submission_declined", "docuseal_submission", submissionID); err != nil {
			return DocuSealSubmission{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, 'docuseal.declined', $2, $3, $4)`,
			a.TenantID,
			"Unterschrift abgelehnt: "+title,
			fmt.Sprintf("%s hat den nativen Signaturvorgang abgelehnt.", in.SignerName),
			"/documents/"+documentID.String(),
		); err != nil {
			return DocuSealSubmission{}, err
		}
	default:
		if err := database.Audit(ctx, tx, a, "docuseal.signer_completed", "docuseal_submission", submissionID); err != nil {
			return DocuSealSubmission{}, err
		}
	}

	rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, a.TenantID, submissionID)
	if err != nil {
		return DocuSealSubmission{}, err
	}
	return one(rows, err, scanDocuSealSubmission)
}

// renderNativeSignaturePDF erzeugt den Signaturnachweis; mit base wird er an das
// Vertrags-PDF angehängt.
func renderNativeSignaturePDF(
	base *fpdf.Fpdf,
	tenantName, title, origFilename string,
	sourceVersion int,
	sourceSHA256, sigLevel string,
	signers []ProviderSigner,
	fieldLabels map[string]string,
	completedAt time.Time,
	isAuditLog bool,
) ([]byte, error) {
	docHeading := "Signiertes Dokument – Signaturnachweis"
	if isAuditLog {
		docHeading = "Audit-Protokoll · Elektronische Signatur"
	}
	p := base
	if p == nil {
		p = fpdf.New("P", "mm", "A4", "")
		p.SetLang("de-DE")
		p.SetTitle(docHeading+" · "+title, true)
		p.SetMargins(18, 18, 18)
		p.SetAutoPageBreak(true, 20)
		pdfstyle.RegisterDocumentFonts(p)
	}
	p.AddPage()

	if tenantName != "" {
		p.SetFont(pdfstyle.FontFamily, "B", 10)
		p.SetTextColor(30, 58, 95)
		p.CellFormat(174, 5.5, tenantName+" · Manduo Signatur", "", 1, "L", false, 0, "")
		p.Ln(2)
	}

	p.SetFont(pdfstyle.FontFamily, "B", 16)
	p.SetTextColor(20, 30, 46)
	p.CellFormat(174, 9, docHeading, "", 1, "L", false, 0, "")

	p.SetFont(pdfstyle.FontFamily, "", 10.5)
	p.SetTextColor(55, 68, 86)
	p.CellFormat(174, 6, title, "", 1, "L", false, 0, "")
	p.Ln(4)

	// Metadaten-Box
	p.SetFillColor(244, 247, 251)
	p.SetDrawColor(214, 222, 232)
	p.SetFont(pdfstyle.FontFamily, "", 9)
	p.SetTextColor(28, 38, 52)
	metaLines := []string{
		fmt.Sprintf("Ausgangsdokument: %s (Version %d)", origFilename, sourceVersion),
		fmt.Sprintf("SHA-256 Ausgangsdokument: %s", sourceSHA256),
		fmt.Sprintf("Signaturstufe (eIDAS): %s · Anbieter: Manduo (nativ)", strings.ToUpper(sigLevel)),
		fmt.Sprintf("Abgeschlossen am: %s UTC", completedAt.UTC().Format("02.01.2006 15:04:05")),
	}
	for _, line := range metaLines {
		p.CellFormat(174, 6, "  "+line, "LR", 1, "L", true, 0, "")
	}
	p.Ln(6)

	p.SetFont(pdfstyle.FontFamily, "B", 11)
	p.SetTextColor(20, 30, 46)
	p.CellFormat(174, 7, "Unterzeichnende Parteien & kryptografische Siegel", "", 1, "L", false, 0, "")
	p.Ln(1)

	for i, s := range signers {
		p.SetFont(pdfstyle.FontFamily, "B", 9.5)
		p.SetTextColor(20, 30, 46)
		p.CellFormat(174, 5.5, fmt.Sprintf("%d. %s (%s) – %s", i+1, s.Name, s.Role, strings.ToUpper(s.Status)), "", 1, "L", false, 0, "")
		p.SetFont(pdfstyle.FontFamily, "", 8.5)
		p.SetTextColor(75, 88, 106)
		ts := "–"
		if s.SignedAt != nil {
			ts = s.SignedAt.UTC().Format("02.01.2006 15:04:05") + " UTC"
		}
		p.CellFormat(174, 4.5, fmt.Sprintf("    E-Mail: %s   ·   Zeitpunkt: %s   ·   IP: %s", s.Email, ts, s.SignerIP), "", 1, "L", false, 0, "")
		if s.RecordedBy != "" {
			p.CellFormat(174, 4.5, "    Vor Ort erfasst durch: "+s.RecordedBy, "", 1, "L", false, 0, "")
		}
		if s.SignatureHash != "" {
			p.CellFormat(174, 4.5, "    SHA-256 Siegel: "+s.SignatureHash, "", 1, "L", false, 0, "")
		}
		for _, key := range sortedKeys(s.FieldValues) {
			label := fieldLabels[key]
			if label == "" {
				label = key
			}
			p.MultiCell(174, 4.5, "    Angabe „"+label+"“: "+s.FieldValues[key], "", "L", false)
		}
		p.Ln(2.5)
	}

	p.Ln(6)
	p.SetFont(pdfstyle.FontFamily, "", 8)
	p.SetTextColor(100, 112, 128)
	p.MultiCell(174, 4.2, "Dieses Protokoll wurde unveränderlich in Manduo erzeugt und revisionssicher mit dem kryptografischen Fingerabdruck (SHA-256) der unterzeichneten Ausgangsversion verknüpft.", "", "L", false)

	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// MigrateFromDocuSeal übernimmt bestehende DocuSeal-Signaturvorgänge (signierte PDFs & Audit-Protokolle)
// idempotent in den Manduo-Dokumentenbestand und kann DocuSeal danach optional trennen.
func MigrateFromDocuSeal(
	ctx context.Context,
	pool *pgxpool.Pool,
	box *secrets.Box,
	a database.Actor,
	in DocuSealMigrationInput,
	client *http.Client,
) (DocuSealMigrationResult, error) {
	var (
		creds            docuSealCredentials
		usedStoredCreds  bool
		fallbackCustomer uuid.UUID
		contactByEmail   = map[string]uuid.UUID{}
		existingExternal = map[string]bool{}
	)
	oneTimeURL := strings.TrimSpace(in.BaseURL)
	oneTimeKey := strings.TrimSpace(in.APIKey)
	if oneTimeURL != "" || oneTimeKey != "" {
		v := customers.ValidationError{}
		normURL, urlErr := normalizeDocuSealBaseURL(oneTimeURL)
		if urlErr != nil {
			v["baseUrl"] = urlErr.Error()
		}
		if oneTimeKey == "" || utf8.RuneCountInString(oneTimeKey) > 400 {
			v["apiKey"] = "API-Schlüssel erforderlich."
		}
		if len(v) > 0 {
			return DocuSealMigrationResult{}, v
		}
		creds = docuSealCredentials{
			Provider:       "docuseal",
			BaseURL:        normURL,
			APIKey:         oneTimeKey,
			SignatureLevel: SignatureLevelSES,
		}
	}

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		if creds.APIKey == "" {
			var err error
			creds, err = loadDocuSealCredentials(ctx, tx, box, a.TenantID)
			if err != nil {
				return err
			}
			usedStoredCreds = true
		}
		if in.CustomerID != nil && *in.CustomerID != uuid.Nil {
			if _, err := customers.Get(ctx, tx, a, *in.CustomerID); err != nil {
				return customers.ValidationError{"customerId": "Unbekannter Zielkunde für die Migration."}
			}
			fallbackCustomer = *in.CustomerID
		} else {
			_ = tx.QueryRow(ctx, `SELECT id FROM customers WHERE tenant_id = $1 AND archived_at IS NULL ORDER BY created_at ASC LIMIT 1`, a.TenantID).Scan(&fallbackCustomer)
		}

		cRows, err := tx.Query(ctx, `SELECT lower(email), customer_id FROM contacts WHERE tenant_id = $1 AND email <> ''`, a.TenantID)
		if err == nil {
			defer cRows.Close()
			for cRows.Next() {
				var em string
				var cid uuid.UUID
				if cRows.Scan(&em, &cid) == nil && em != "" {
					contactByEmail[em] = cid
				}
			}
		}

		eRows, err := tx.Query(ctx, `SELECT external_submission_id FROM docuseal_submissions WHERE tenant_id = $1`, a.TenantID)
		if err == nil {
			defer eRows.Close()
			for eRows.Next() {
				var ext string
				if eRows.Scan(&ext) == nil {
					existingExternal[ext] = true
				}
			}
		}
		return nil
	})
	if err != nil {
		return DocuSealMigrationResult{}, err
	}

	provider, err := NewSignatureProvider(creds.Provider, creds.BaseURL, creds.APIKey, client)
	if err != nil {
		return DocuSealMigrationResult{}, err
	}
	remoteList, err := provider.ListSubmissions(ctx, 100)
	if err != nil {
		return DocuSealMigrationResult{}, err
	}

	res := DocuSealMigrationResult{Items: []DocuSealSubmission{}}
	for _, remote := range remoteList {
		if existingExternal[remote.ExternalID] {
			res.Skipped++
			continue
		}

		// Zielkunde anhand einer Unterzeichner-E-Mail bestimmen, sonst Fallback-Kunde nutzen.
		targetCustomer := fallbackCustomer
		for _, s := range remote.Signers {
			if cid, ok := contactByEmail[strings.ToLower(strings.TrimSpace(s.Email))]; ok {
				targetCustomer = cid
				break
			}
		}
		if targetCustomer == uuid.Nil {
			res.Failed++
			continue
		}

		var (
			docPDF    []byte
			docName   string
			auditPDF  []byte
			auditName string
		)
		if remote.SignedDocumentURL != "" {
			data, name, dlErr := provider.DownloadArtifact(ctx, remote.SignedDocumentURL)
			if dlErr != nil {
				res.Failed++
				continue
			}
			if err := scan(ctx, data); err != nil {
				res.Failed++
				continue
			}
			docPDF = data
			docName = name
		}
		if remote.AuditLogURL != "" {
			data, name, dlErr := provider.DownloadArtifact(ctx, remote.AuditLogURL)
			if dlErr == nil && scan(ctx, data) == nil {
				auditPDF = data
				auditName = name
				if !strings.HasSuffix(strings.ToLower(auditName), ".pdf") {
					auditName = "audit-protokoll-" + remote.ExternalID + ".pdf"
				}
			}
		}

		title := strings.TrimSpace(remote.Title)
		if title == "" {
			title = "DocuSeal-Dokument #" + remote.ExternalID
		}
		if len(docPDF) == 0 {
			// Fallback: bei noch nicht abgeschlossenen Vorgängen ohne PDF ein Nachweis-PDF anlegen.
			now := time.Now().UTC()
			docPDF, err = renderNativeSignaturePDF(nil, "", title, "docuseal-"+remote.ExternalID+".pdf", 1, "", string(creds.SignatureLevel), remote.Signers, nil, now, false)
			if err != nil {
				res.Failed++
				continue
			}
			docName = "docuseal-" + remote.ExternalID + ".pdf"
		}
		if !strings.HasSuffix(strings.ToLower(docName), ".pdf") {
			docName = "docuseal-" + remote.ExternalID + ".pdf"
		}

		signersJSON, err := json.Marshal(remote.Signers)
		if err != nil {
			res.Failed++
			continue
		}

		var imported DocuSealSubmission
		txErr := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := database.Enter(ctx, tx, a); err != nil {
				return err
			}
			var docID uuid.UUID
			if err := tx.QueryRow(ctx, `
INSERT INTO documents (tenant_id, customer_id, kind, name, folder, visibility, retention)
VALUES ($1, $2, 'document', $3, 'DocuSeal-Migration', 'customer', 8)
RETURNING id`, a.TenantID, targetCustomer, title).Scan(&docID); err != nil {
				return err
			}
			docSum := sha256.Sum256(docPDF)
			docData, docKey := blobs.Offload(ctx, a.TenantID, "documents", docPDF, "application/pdf")
			if _, err := tx.Exec(ctx, `
INSERT INTO document_versions (tenant_id, customer_id, document_id, version, filename, mime, size, sha256, content, content_key, side, author)
VALUES ($1, $2, $3, 1, $4, 'application/pdf', $5, $6, $7, $8, 'staff', 'DocuSeal Migration')`,
				a.TenantID, targetCustomer, docID, docName, len(docPDF), docSum[:], docData, docKey); err != nil {
				return err
			}

			var signedVer *int
			if remote.Status == "completed" {
				v1 := 1
				signedVer = &v1
			}
			var auditHash []byte
			if len(auditPDF) > 0 {
				aSum := sha256.Sum256(auditPDF)
				auditHash = aSum[:]
			}
			subID, err := uuid.NewV7()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO docuseal_submissions (
  id, tenant_id, customer_id, document_id, document_version, document_sha256,
  provider, signature_level, external_submission_id, title, status, signers,
  signed_document_version, audit_log_filename, audit_log_pdf, audit_log_sha256,
  requested_by, completed_at
) VALUES ($1, $2, $3, $4, 1, $5, 'manduo', $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
				subID, a.TenantID, targetCustomer, docID, docSum[:],
				string(creds.SignatureLevel), remote.ExternalID, title, remote.Status, signersJSON,
				signedVer, auditName, auditPDF, auditHash, a.UserID, remote.CompletedAt); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, a.TenantID, subID)
			if err != nil {
				return err
			}
			imported, err = one(rows, err, scanDocuSealSubmission)
			return err
		})
		if txErr != nil {
			res.Failed++
			continue
		}
		existingExternal[remote.ExternalID] = true
		res.Imported++
		res.Items = append(res.Items, imported)
	}

	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		if usedStoredCreds && in.DisconnectAfter && res.Failed == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM docuseal_integrations WHERE tenant_id = $1`, a.TenantID); err != nil {
				return err
			}
			res.Disconnected = true
		}
		return database.Audit(ctx, tx, a, "docuseal.migrated", "tenant", a.TenantID)
	}); err != nil {
		return DocuSealMigrationResult{}, err
	}

	return res, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// fieldForSigner meldet, ob die Person an Position idx das Feld ausfüllt: Felder ihrer Rolle;
// Felder ohne passende Rolle übernimmt die erste Person.
func fieldForSigner(f SignatureField, signers []ProviderSigner, idx int) bool {
	if strings.EqualFold(strings.TrimSpace(f.Role), strings.TrimSpace(signers[idx].Role)) {
		return true
	}
	if idx != 0 {
		return false
	}
	for _, s := range signers {
		if strings.EqualFold(strings.TrimSpace(s.Role), strings.TrimSpace(f.Role)) {
			return false
		}
	}
	return true
}

// SignerTextFields liefert die Felder, die die Person an Position idx beim Signieren eingibt (je
// Schlüssel einmal): Ausfüllfelder aus Verträgen und Ortsfelder.
func SignerTextFields(fields []SignatureField, signers []ProviderSigner, idx int) []SignatureField {
	seen := map[string]bool{}
	var out []SignatureField
	for _, f := range fields {
		asked := (f.Type == "text" && f.Key != "") || f.Type == "location"
		if !asked || seen[f.ValueKey()] || !fieldForSigner(f, signers, idx) {
			continue
		}
		seen[f.ValueKey()] = true
		out = append(out, f)
	}
	return out
}
