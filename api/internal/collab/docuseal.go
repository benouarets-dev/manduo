package collab

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	enchex "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

// DocuSealConfigInput konfiguriert die mandanteneigene DocuSeal-Verbindung.
type DocuSealConfigInput struct {
	BaseURL        string `json:"baseUrl"`
	APIKey         string `json:"apiKey"`
	WebhookSecret  string `json:"webhookSecret"`
	SignatureLevel string `json:"signatureLevel"`
}

// DocuSealConfig zeigt den Verbindungsstatus ohne Geheimnisse an.
type DocuSealConfig struct {
	Connected      bool       `json:"connected"`
	Provider       string     `json:"provider"`
	BaseURL        string     `json:"baseUrl"`
	SignatureLevel string     `json:"signatureLevel"`
	WebhookPath    string     `json:"webhookPath"`
	LastTestedAt   *time.Time `json:"lastTestedAt"`
	LastTestError  string     `json:"lastTestError"`
	UpdatedAt      *time.Time `json:"updatedAt"`
}

// DocuSealConfigured gibt beim Speichern einmalig das Webhook-Secret zurück.
type DocuSealConfigured struct {
	Config        DocuSealConfig `json:"config"`
	WebhookSecret string         `json:"webhookSecret,omitempty"`
}

// DocuSealTestResult beschreibt das Ergebnis eines Verbindungstests.
type DocuSealTestResult struct {
	OK       bool      `json:"ok"`
	TestedAt time.Time `json:"testedAt"`
	Error    string    `json:"error,omitempty"`
}

// DocuSealSignerInput benennt eine unterzeichnende Partei.
type DocuSealSignerInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// DocuSealSubmissionInput startet eine Signaturanfrage aus einer festen Dokumentversion
// (wahlweise nativ in Manduo ohne externe Verbindung oder über DocuSeal).
type DocuSealSubmissionInput struct {
	Provider       string                `json:"provider"`
	Version        int                   `json:"version"`
	Title          string                `json:"title"`
	Message        string                `json:"message"`
	SignatureLevel string                `json:"signatureLevel"`
	SendEmail      *bool                 `json:"sendEmail"`
	Signers        []DocuSealSignerInput `json:"signers"`
	// Ordered: Parteien unterschreiben nacheinander in der Reihenfolge der Signers.
	Ordered bool `json:"ordered"`
}

// DocuSealSubmission bildet eine laufende oder abgeschlossene Signaturanfrage ab.
type DocuSealSubmission struct {
	ID                    uuid.UUID        `json:"id"`
	CustomerID            uuid.UUID        `json:"customerId"`
	DocumentID            uuid.UUID        `json:"documentId"`
	DocumentVersion       int              `json:"documentVersion"`
	DocumentSHA256        string           `json:"documentSha256"`
	Provider              string           `json:"provider"`
	SignatureLevel        string           `json:"signatureLevel"`
	ExternalSubmissionID  string           `json:"externalSubmissionId"`
	Title                 string           `json:"title"`
	Status                string           `json:"status"`
	Signers               []ProviderSigner `json:"signers"`
	Ordered               bool             `json:"ordered"`
	SignedDocumentVersion *int             `json:"signedDocumentVersion"`
	HasAuditLog           bool             `json:"hasAuditLog"`
	AuditLogFilename      string           `json:"auditLogFilename"`
	RequestedBy           string           `json:"requestedBy"`
	CompletedAt           *time.Time       `json:"completedAt"`
	CreatedAt             time.Time        `json:"createdAt"`
	UpdatedAt             time.Time        `json:"updatedAt"`
}

func docuSealWebhookPath(tenantID uuid.UUID) string {
	return "/v1/webhooks/signatures/docuseal/" + tenantID.String()
}

// GetDocuSealConfig liest den Verbindungsstatus des Mandanten (ohne API-Key oder Webhook-Secret).
func GetDocuSealConfig(ctx context.Context, tx pgx.Tx, a database.Actor) (DocuSealConfig, error) {
	out := DocuSealConfig{
		Connected:      false,
		Provider:       "docuseal",
		SignatureLevel: string(SignatureLevelSES),
		WebhookPath:    docuSealWebhookPath(a.TenantID),
	}
	var updatedAt time.Time
	err := tx.QueryRow(ctx, `
SELECT provider, base_url, signature_level, last_tested_at, last_test_error, updated_at
FROM docuseal_integrations
WHERE tenant_id = $1 AND active = true`, a.TenantID).
		Scan(&out.Provider, &out.BaseURL, &out.SignatureLevel, &out.LastTestedAt, &out.LastTestError, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return DocuSealConfig{}, err
	}
	out.Connected = true
	out.UpdatedAt = &updatedAt
	return out, nil
}

// ConfigureDocuSeal speichert die DocuSeal-Verbindung verschlüsselt je Mandant.
func ConfigureDocuSeal(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in DocuSealConfigInput) (DocuSealConfigured, error) {
	v := customers.ValidationError{}
	baseURL, err := normalizeDocuSealBaseURL(in.BaseURL)
	if err != nil {
		v["baseUrl"] = err.Error()
	}
	in.APIKey = strings.TrimSpace(in.APIKey)
	in.WebhookSecret = strings.TrimSpace(in.WebhookSecret)
	level := strings.ToLower(strings.TrimSpace(in.SignatureLevel))
	if level == "" {
		level = string(SignatureLevelSES)
	}
	if !ValidSignatureLevel(level) {
		v["signatureLevel"] = "Erlaubt sind ses, aes oder qes."
	}

	var existingKey, existingSecret []byte
	existErr := tx.QueryRow(ctx, `
SELECT api_key_encrypted, webhook_secret_encrypted
FROM docuseal_integrations
WHERE tenant_id = $1`, a.TenantID).Scan(&existingKey, &existingSecret)
	hasExisting := existErr == nil
	if existErr != nil && !errors.Is(existErr, pgx.ErrNoRows) {
		return DocuSealConfigured{}, existErr
	}

	if in.APIKey == "" && !hasExisting {
		v["apiKey"] = "API-Schlüssel erforderlich."
	} else if utf8.RuneCountInString(in.APIKey) > 400 {
		v["apiKey"] = "API-Schlüssel zu lang."
	}
	if utf8.RuneCountInString(in.WebhookSecret) > 300 {
		v["webhookSecret"] = "Webhook-Secret zu lang."
	}
	if len(v) > 0 {
		return DocuSealConfigured{}, v
	}

	aad := a.TenantID.String()
	encKey := existingKey
	if in.APIKey != "" {
		encKey = box.Seal(in.APIKey, aad)
	}

	returnedSecret := ""
	encSecret := existingSecret
	if in.WebhookSecret != "" {
		encSecret = box.Seal(in.WebhookSecret, aad)
		returnedSecret = in.WebhookSecret
	} else if !hasExisting {
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			return DocuSealConfigured{}, err
		}
		returnedSecret = "whsec_" + enchex.EncodeToString(raw)
		encSecret = box.Seal(returnedSecret, aad)
	}

	var (
		out       DocuSealConfig
		updatedAt time.Time
	)
	err = tx.QueryRow(ctx, `
INSERT INTO docuseal_integrations (
  tenant_id, provider, base_url, api_key_encrypted, webhook_secret_encrypted, signature_level, active, updated_at
) VALUES ($1, 'docuseal', $2, $3, $4, $5, true, now())
ON CONFLICT (tenant_id) DO UPDATE
SET base_url = EXCLUDED.base_url,
    api_key_encrypted = EXCLUDED.api_key_encrypted,
    webhook_secret_encrypted = EXCLUDED.webhook_secret_encrypted,
    signature_level = EXCLUDED.signature_level,
    active = true,
    updated_at = now()
RETURNING provider, base_url, signature_level, last_tested_at, last_test_error, updated_at`,
		a.TenantID, baseURL, encKey, encSecret, level).
		Scan(&out.Provider, &out.BaseURL, &out.SignatureLevel, &out.LastTestedAt, &out.LastTestError, &updatedAt)
	if err != nil {
		return DocuSealConfigured{}, err
	}
	out.Connected = true
	out.WebhookPath = docuSealWebhookPath(a.TenantID)
	out.UpdatedAt = &updatedAt
	if err := database.Audit(ctx, tx, a, "docuseal.configured", "tenant", a.TenantID); err != nil {
		return DocuSealConfigured{}, err
	}
	return DocuSealConfigured{Config: out, WebhookSecret: returnedSecret}, nil
}

// DisconnectDocuSeal löscht die DocuSeal-Verbindung und ihre Schlüssel des Mandanten.
func DisconnectDocuSeal(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	tag, err := tx.Exec(ctx, `DELETE FROM docuseal_integrations WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "docuseal.disconnected", "tenant", a.TenantID)
}

type docuSealCredentials struct {
	Provider       string
	BaseURL        string
	APIKey         string
	WebhookSecret  string
	SignatureLevel SignatureLevel
}

func loadDocuSealCredentials(ctx context.Context, tx pgx.Tx, box *secrets.Box, tenantID uuid.UUID) (docuSealCredentials, error) {
	var (
		provider  string
		baseURL   string
		encKey    []byte
		encSecret []byte
		level     string
	)
	err := tx.QueryRow(ctx, `
SELECT provider, base_url, api_key_encrypted, webhook_secret_encrypted, signature_level
FROM docuseal_integrations
WHERE tenant_id = $1 AND active = true`, tenantID).
		Scan(&provider, &baseURL, &encKey, &encSecret, &level)
	if errors.Is(err, pgx.ErrNoRows) {
		return docuSealCredentials{}, ErrSignatureProviderMissing
	}
	if err != nil {
		return docuSealCredentials{}, err
	}
	apiKey, err := box.Open(encKey, tenantID.String())
	if err != nil {
		return docuSealCredentials{}, ErrSignatureProviderFailed
	}
	webhookSecret, err := box.Open(encSecret, tenantID.String())
	if err != nil {
		return docuSealCredentials{}, ErrInvalidDocuSealWebhook
	}
	return docuSealCredentials{
		Provider:       provider,
		BaseURL:        baseURL,
		APIKey:         apiKey,
		WebhookSecret:  webhookSecret,
		SignatureLevel: SignatureLevel(level),
	}, nil
}

// TestDocuSealConnection prüft die konfigurierte DocuSeal-Instanz außerhalb einer DB-Transaktion
// und protokolliert Zeitstempel sowie einen eventuellen Fehler.
func TestDocuSealConnection(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, client *http.Client) (DocuSealTestResult, error) {
	var creds docuSealCredentials
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		var err error
		creds, err = loadDocuSealCredentials(ctx, tx, box, a.TenantID)
		return err
	})
	if err != nil {
		return DocuSealTestResult{}, err
	}

	provider, err := NewSignatureProvider(creds.Provider, creds.BaseURL, creds.APIKey, client)
	if err != nil {
		return DocuSealTestResult{}, err
	}

	testedAt := time.Now().UTC()
	testErr := provider.TestConnection(ctx)
	errMsg := ""
	if testErr != nil {
		errMsg = testErr.Error()
		if len(errMsg) > 500 {
			errMsg = errMsg[:500]
		}
	}

	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE docuseal_integrations
SET last_tested_at = $2, last_test_error = $3, updated_at = now()
WHERE tenant_id = $1`, a.TenantID, testedAt, errMsg); err != nil {
			return err
		}
		return database.Audit(ctx, tx, a, "docuseal.tested", "tenant", a.TenantID)
	}); err != nil {
		return DocuSealTestResult{}, err
	}

	return DocuSealTestResult{
		OK:       testErr == nil,
		TestedAt: testedAt,
		Error:    errMsg,
	}, nil
}

const selectDocuSealSubmission = `
SELECT s.id, s.customer_id, s.document_id, s.document_version, encode(s.document_sha256, 'hex'),
       s.provider, s.signature_level, s.external_submission_id, s.title, s.status, s.signers, s.ordered,
       s.signed_document_version, (s.audit_log_pdf IS NOT NULL), s.audit_log_filename,
       coalesce(u.display_name, ''), s.completed_at, s.created_at, s.updated_at
FROM docuseal_submissions s
JOIN documents d ON d.tenant_id = s.tenant_id AND d.id = s.document_id
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
LEFT JOIN users u ON u.id = s.requested_by
WHERE s.tenant_id = $1 AND ` + visible + ` `

func scanDocuSealSubmission(row pgx.CollectableRow) (DocuSealSubmission, error) {
	var (
		out        DocuSealSubmission
		signersRaw []byte
	)
	err := row.Scan(
		&out.ID, &out.CustomerID, &out.DocumentID, &out.DocumentVersion, &out.DocumentSHA256,
		&out.Provider, &out.SignatureLevel, &out.ExternalSubmissionID, &out.Title, &out.Status, &signersRaw, &out.Ordered,
		&out.SignedDocumentVersion, &out.HasAuditLog, &out.AuditLogFilename,
		&out.RequestedBy, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return DocuSealSubmission{}, err
	}
	if len(signersRaw) > 0 {
		if err := json.Unmarshal(signersRaw, &out.Signers); err != nil {
			return DocuSealSubmission{}, err
		}
	}
	if out.Signers == nil {
		out.Signers = []ProviderSigner{}
	}
	return out, nil
}

// ListDocuSealSubmissions listet DocuSeal-Signaturanfragen in Verwaltung oder Portal (RLS-geschützt).
func ListDocuSealSubmissions(ctx context.Context, tx pgx.Tx, a database.Actor, documentID uuid.UUID) ([]DocuSealSubmission, error) {
	query := selectDocuSealSubmission
	args := []any{a.TenantID}
	if documentID != uuid.Nil {
		query += ` AND s.document_id = $2`
		args = append(args, documentID)
	}
	query += ` ORDER BY s.created_at DESC, s.id DESC LIMIT 100`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanDocuSealSubmission)
	if items == nil {
		items = []DocuSealSubmission{}
	}
	return items, err
}

// GetDocuSealAuditLog liefert das archivierte Audit-Protokoll-PDF einer Signaturanfrage.
func GetDocuSealAuditLog(ctx context.Context, tx pgx.Tx, a database.Actor, submissionID uuid.UUID) (File, error) {
	var (
		filename string
		pdf      []byte
	)
	err := tx.QueryRow(ctx, `
SELECT s.audit_log_filename, s.audit_log_pdf
FROM docuseal_submissions s
JOIN documents d ON d.tenant_id = s.tenant_id AND d.id = s.document_id
JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE s.tenant_id = $1 AND s.id = $2 AND `+visible, a.TenantID, submissionID).Scan(&filename, &pdf)
	if errors.Is(err, pgx.ErrNoRows) || len(pdf) == 0 {
		return File{}, customers.ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	if strings.TrimSpace(filename) == "" {
		filename = "audit-protokoll.pdf"
	}
	return File{Name: filename, Mime: "application/pdf", Content: pdf}, nil
}

// CreateDocuSealSubmission startet eine DocuSeal-Signaturanfrage aus einer festen PDF-Dokumentversion.
func CreateDocuSealSubmission(
	ctx context.Context,
	pool *pgxpool.Pool,
	box *secrets.Box,
	a database.Actor,
	documentID uuid.UUID,
	in DocuSealSubmissionInput,
	client *http.Client,
) (DocuSealSubmission, error) {
	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel zu lang (max. 200 Zeichen)."
	}
	if utf8.RuneCountInString(in.Message) > 2000 {
		v["message"] = "Nachricht zu lang (max. 2000 Zeichen)."
	}
	if in.Version < 0 {
		v["version"] = "Ungültige Dokumentversion."
	}
	if len(in.Signers) == 0 {
		v["signers"] = "Mindestens eine unterzeichnende Person erforderlich."
	} else if len(in.Signers) > 10 {
		v["signers"] = "Maximal 10 unterzeichnende Personen pro Anfrage."
	}
	signers := make([]ProviderSigner, 0, len(in.Signers))
	seenEmails := make(map[string]bool, len(in.Signers))
	for i, s := range in.Signers {
		name := strings.TrimSpace(s.Name)
		email := strings.ToLower(strings.TrimSpace(s.Email))
		role := strings.TrimSpace(s.Role)
		if name == "" || utf8.RuneCountInString(name) > 150 {
			v[fmt.Sprintf("signers.%d.name", i)] = "Name erforderlich."
		}
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
			v[fmt.Sprintf("signers.%d.email", i)] = "Gültige E-Mail-Adresse erforderlich."
		} else if seenEmails[email] {
			v[fmt.Sprintf("signers.%d.email", i)] = "E-Mail-Adresse darf nicht doppelt vorkommen."
		} else {
			seenEmails[email] = true
		}
		if utf8.RuneCountInString(role) > 80 {
			v[fmt.Sprintf("signers.%d.role", i)] = "Rolle zu lang."
		}
		if role == "" {
			role = fmt.Sprintf("Unterzeichner %d", i+1)
		}
		signers = append(signers, ProviderSigner{
			Name:   name,
			Email:  email,
			Role:   role,
			Status: "pending",
		})
	}
	if in.SignatureLevel != "" && !ValidSignatureLevel(in.SignatureLevel) {
		v["signatureLevel"] = "Erlaubt sind ses, aes oder qes."
	}
	reqProvider := strings.ToLower(strings.TrimSpace(in.Provider))
	if reqProvider != "" && reqProvider != "manduo" && reqProvider != "docuseal" {
		v["provider"] = "Erlaubt sind manduo oder docuseal."
	}
	if len(v) > 0 {
		return DocuSealSubmission{}, v
	}

	var (
		creds    docuSealCredentials
		hasCreds bool
		doc      Document
		file     File
		version  int
	)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		var err error
		if reqProvider != "manduo" {
			creds, err = loadDocuSealCredentials(ctx, tx, box, a.TenantID)
			if err == nil {
				hasCreds = true
			} else if !errors.Is(err, ErrSignatureProviderMissing) || reqProvider == "docuseal" {
				return err
			}
		}
		doc, err = GetDocument(ctx, tx, a, documentID)
		if err != nil {
			return err
		}
		if doc.ArchivedAt != nil {
			return ErrArchived
		}
		if doc.CustomerID == nil {
			return customers.ValidationError{"customerId": "Für eine Signaturanfrage muss das Dokument einem Kunden zugeordnet sein."}
		}
		version, err = ResolveVersion(ctx, tx, a, documentID, in.Version)
		if err != nil {
			return err
		}
		file, err = Content(ctx, tx, a, documentID, version)
		return err
	})
	if err != nil {
		return DocuSealSubmission{}, err
	}

	if file.Mime != "application/pdf" && !bytes.HasPrefix(file.Content, []byte("%PDF-")) {
		return DocuSealSubmission{}, ErrDocumentNotPDF
	}

	useDocuSeal := reqProvider == "docuseal" || (reqProvider == "" && hasCreds)
	level := SignatureLevelSES
	if useDocuSeal && creds.SignatureLevel != "" {
		level = creds.SignatureLevel
	}
	if in.SignatureLevel != "" {
		level = SignatureLevel(strings.ToLower(strings.TrimSpace(in.SignatureLevel)))
	}

	title := in.Title
	if title == "" {
		title = fmt.Sprintf("%s (Version %d)", doc.Name, version)
	}
	sendEmail := true
	if in.SendEmail != nil {
		sendEmail = *in.SendEmail
	}
	docSum := sha256.Sum256(file.Content)

	subID, err := uuid.NewV7()
	if err != nil {
		return DocuSealSubmission{}, err
	}

	providerName := "manduo"
	created := ProviderSubmission{
		ExternalID: "manduo_" + subID.String(),
		Status:     "pending",
		Signers:    signers,
	}
	if useDocuSeal {
		provider, err := NewSignatureProvider(creds.Provider, creds.BaseURL, creds.APIKey, client)
		if err != nil {
			return DocuSealSubmission{}, err
		}
		supported := false
		for _, sl := range provider.SupportedLevels() {
			if sl == level {
				supported = true
				break
			}
		}
		if !supported {
			return DocuSealSubmission{}, ErrSignatureLevelUnsupported
		}
		created, err = provider.CreateSubmission(ctx, ProviderSubmissionRequest{
			Title:          title,
			Filename:       file.Name,
			PDFContent:     file.Content,
			Message:        in.Message,
			SendEmail:      sendEmail,
			SignatureLevel: level,
			Signers:        signers,
			ExternalRef:    subID.String(),
			Fields:         doc.SignatureFields,
			Ordered:        in.Ordered,
		})
		if err != nil {
			return DocuSealSubmission{}, err
		}
		providerName = provider.Name()
	}

	signersJSON, err := json.Marshal(created.Signers)
	if err != nil {
		return DocuSealSubmission{}, err
	}

	var out DocuSealSubmission
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO docuseal_submissions (
  id, tenant_id, customer_id, document_id, document_version, document_sha256,
  provider, signature_level, external_submission_id, title, status, signers, requested_by, ordered
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			subID, a.TenantID, *doc.CustomerID, doc.ID, version, docSum[:],
			providerName, string(level), created.ExternalID, title, created.Status, signersJSON, a.UserID, in.Ordered); err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, a, "docuseal.submission_created", "docuseal_submission", subID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, a.TenantID, subID)
		if err != nil {
			return err
		}
		out, err = one(rows, err, scanDocuSealSubmission)
		return err
	})
	return out, err
}

// SignDocuSealWebhook berechnet den HMAC-SHA256-Signatur-Header für eingehende DocuSeal-Webhooks.
func SignDocuSealWebhook(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + enchex.EncodeToString(mac.Sum(nil))
}

func verifyDocuSealWebhook(secret string, rawBody []byte, sigHeader, secretHeader string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false
	}
	if s := strings.TrimSpace(sigHeader); s != "" {
		expected := SignDocuSealWebhook(secret, rawBody)
		if hmac.Equal([]byte(s), []byte(expected)) {
			return true
		}
	}
	if s := strings.TrimSpace(secretHeader); s != "" {
		if subtle.ConstantTimeCompare([]byte(s), []byte(secret)) == 1 {
			return true
		}
	}
	return false
}

type docusealWebhookEnvelope struct {
	EventType string          `json:"event_type"`
	Timestamp string          `json:"timestamp"`
	Data      json.RawMessage `json:"data"`
}

type docusealWebhookData struct {
	ID           any `json:"id"`
	SubmissionID any `json:"submission_id"`
}

func signedFilename(orig string) string {
	base := path.Base(strings.ReplaceAll(orig, `\`, "/"))
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem = "dokument"
	}
	if strings.HasSuffix(strings.ToLower(stem), "-signiert") {
		return stem + ".pdf"
	}
	return stem + "-signiert.pdf"
}

// ProcessDocuSealWebhook verarbeitet signierte DocuSeal-Webhooks serverseitig geprüft und strikt idempotent:
// Bei submission.completed werden Endstatus, signiertes PDF und Audit-Protokoll direkt bei DocuSeal abgerufen
// und versioniert in Manduo archiviert.
func ProcessDocuSealWebhook(
	ctx context.Context,
	pool *pgxpool.Pool,
	box *secrets.Box,
	tenantID uuid.UUID,
	rawBody []byte,
	sigHeader, secretHeader string,
	client *http.Client,
) (DocuSealSubmission, error) {
	if tenantID == uuid.Nil {
		return DocuSealSubmission{}, customers.ErrNotFound
	}
	actor := database.Actor{TenantID: tenantID}

	var envelope docusealWebhookEnvelope
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return DocuSealSubmission{}, customers.ValidationError{"payload": "Ungültige JSON-Nutzlast."}
	}
	eventType := strings.ToLower(strings.TrimSpace(envelope.EventType))
	var data docusealWebhookData
	if len(envelope.Data) > 0 {
		_ = json.Unmarshal(envelope.Data, &data)
	}
	externalID := formatExternalID(data.SubmissionID)
	if externalID == "" {
		externalID = formatExternalID(data.ID)
	}
	if externalID == "" {
		return DocuSealSubmission{}, customers.ValidationError{"submissionId": "Externe Submission-ID erforderlich."}
	}

	// 1. Mandanten-Integration laden, Signatur prüfen und bestehende Anfrage lokalisieren.
	var (
		creds         docuSealCredentials
		submissionID  uuid.UUID
		customerID    uuid.UUID
		documentID    uuid.UUID
		currentStatus string
		signedVersion *int
		origFilename  string
	)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, actor); err != nil {
			return err
		}
		var err error
		creds, err = loadDocuSealCredentials(ctx, tx, box, tenantID)
		if err != nil {
			return err
		}
		if !verifyDocuSealWebhook(creds.WebhookSecret, rawBody, sigHeader, secretHeader) {
			return ErrInvalidDocuSealWebhook
		}
		err = tx.QueryRow(ctx, `
SELECT s.id, s.customer_id, s.document_id, s.status, s.signed_document_version, v.filename
FROM docuseal_submissions s
JOIN document_versions v
  ON v.tenant_id = s.tenant_id AND v.document_id = s.document_id AND v.version = s.document_version
WHERE s.tenant_id = $1 AND s.provider = $2 AND s.external_submission_id = $3`,
			tenantID, creds.Provider, externalID).
			Scan(&submissionID, &customerID, &documentID, &currentStatus, &signedVersion, &origFilename)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		return err
	})
	if err != nil {
		return DocuSealSubmission{}, err
	}

	// Bereits abgeschlossen & archiviert: wiederholte Zustellungen sofort idempotent quittieren.
	if currentStatus == "completed" && signedVersion != nil {
		var out DocuSealSubmission
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := database.Enter(ctx, tx, actor); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, tenantID, submissionID)
			if err != nil {
				return err
			}
			out, err = one(rows, err, scanDocuSealSubmission)
			return err
		})
		return out, err
	}

	// 2. Autoritativen Status direkt vom DocuSeal-Server bestätigen (nie blind dem Webhook vertrauen).
	provider, err := NewSignatureProvider(creds.Provider, creds.BaseURL, creds.APIKey, client)
	if err != nil {
		return DocuSealSubmission{}, err
	}
	remote, err := provider.GetSubmission(ctx, externalID)
	if err != nil {
		return DocuSealSubmission{}, err
	}

	var (
		signedPDF   []byte
		auditLogPDF []byte
		auditName   string
	)
	if remote.Status == "completed" {
		if remote.SignedDocumentURL == "" {
			return DocuSealSubmission{}, fmt.Errorf("%w: DocuSeal lieferte kein signiertes Dokument", ErrSignatureProviderFailed)
		}
		signedPDF, _, err = provider.DownloadArtifact(ctx, remote.SignedDocumentURL)
		if err != nil {
			return DocuSealSubmission{}, err
		}
		if err := scan(ctx, signedPDF); err != nil {
			return DocuSealSubmission{}, err
		}
		if remote.AuditLogURL != "" {
			auditLogPDF, auditName, err = provider.DownloadArtifact(ctx, remote.AuditLogURL)
			if err != nil {
				return DocuSealSubmission{}, err
			}
			if err := scan(ctx, auditLogPDF); err != nil {
				return DocuSealSubmission{}, err
			}
			if !strings.HasSuffix(strings.ToLower(auditName), ".pdf") {
				auditName = "audit-protokoll-" + externalID + ".pdf"
			}
		}
	}

	eventHash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%s", eventType, externalID, strings.TrimSpace(envelope.Timestamp)))
	eventKey := enchex.EncodeToString(eventHash[:])
	signersJSON, err := json.Marshal(remote.Signers)
	if err != nil {
		return DocuSealSubmission{}, err
	}

	// 3. Transaktional & gesperrt aktualisieren (strikt idempotent bei Parallel-/Wiederholungs-Webhooks).
	var out DocuSealSubmission
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, actor); err != nil {
			return err
		}

		// Webhook-Event für Nachvollziehbarkeit festhalten.
		if _, err := tx.Exec(ctx, `
INSERT INTO docuseal_webhook_events (tenant_id, event_key, event_type, external_submission_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, event_key) DO NOTHING`, tenantID, eventKey, eventType, externalID); err != nil {
			return err
		}

		var (
			lockedStatus        string
			lockedSignedVersion *int
			lockedTitle         string
		)
		err := tx.QueryRow(ctx, `
SELECT status, signed_document_version, title
FROM docuseal_submissions
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, tenantID, submissionID).Scan(&lockedStatus, &lockedSignedVersion, &lockedTitle)
		if err != nil {
			return err
		}

		// Endgültig abgeschlossene & archivierte Vorgänge nie überschreiben oder doppelt versionieren.
		if lockedStatus == "completed" && lockedSignedVersion != nil {
			rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, tenantID, submissionID)
			if err != nil {
				return err
			}
			out, err = one(rows, err, scanDocuSealSubmission)
			return err
		}

		var newVersion *int
		var auditHash []byte
		if remote.Status == "completed" {
			if _, err := tx.Exec(ctx, `SELECT 1 FROM documents WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, documentID); err != nil {
				return err
			}
			sum := sha256.Sum256(signedPDF)
			data, key := blobs.Offload(ctx, tenantID, "documents", signedPDF, "application/pdf")
			var ver int
			if err := tx.QueryRow(ctx, `
INSERT INTO document_versions (tenant_id, customer_id, document_id, version, filename, mime, size, sha256, content, content_key, side, author)
VALUES ($1, $2, $3, (SELECT coalesce(max(version), 0) + 1 FROM document_versions WHERE tenant_id = $1 AND document_id = $3), $4, $5, $6, $7, $8, $9, 'staff', 'DocuSeal')
RETURNING version`,
				tenantID, customerID, documentID, signedFilename(origFilename), sniff(signedFilename(origFilename), signedPDF), len(signedPDF), sum[:], data, key).
				Scan(&ver); err != nil {
				return err
			}
			newVersion = &ver
			if len(auditLogPDF) > 0 {
				aSum := sha256.Sum256(auditLogPDF)
				auditHash = aSum[:]
			}
		}

		completedAt := remote.CompletedAt
		if remote.Status == "completed" && completedAt == nil {
			now := time.Now().UTC()
			completedAt = &now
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
			tenantID, submissionID, remote.Status, signersJSON, newVersion, auditName, auditLogPDF, auditHash, completedAt); err != nil {
			return err
		}

		switch remote.Status {
		case "completed":
			if err := database.Audit(ctx, tx, actor, "docuseal.submission_completed", "docuseal_submission", submissionID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, 'docuseal.completed', $2, $3, $4)`,
				tenantID,
				"Dokument signiert: "+lockedTitle,
				fmt.Sprintf("Die signierte Fassung (Version %d) inkl. Audit-Protokoll wurde archiviert.", *newVersion),
				"/documents/"+documentID.String(),
			); err != nil {
				return err
			}
		case "declined":
			if lockedStatus != "declined" {
				if err := database.Audit(ctx, tx, actor, "docuseal.submission_declined", "docuseal_submission", submissionID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, 'docuseal.declined', $2, $3, $4)`,
					tenantID,
					"Unterschrift abgelehnt: "+lockedTitle,
					"Ein Unterzeichnender hat den Signaturvorgang abgelehnt oder abgebrochen.",
					"/documents/"+documentID.String(),
				); err != nil {
					return err
				}
			}
		case "expired":
			if lockedStatus != "expired" {
				if err := database.Audit(ctx, tx, actor, "docuseal.submission_expired", "docuseal_submission", submissionID); err != nil {
					return err
				}
			}
		}

		rows, err := tx.Query(ctx, selectDocuSealSubmission+` AND s.id = $2`, tenantID, submissionID)
		if err != nil {
			return err
		}
		out, err = one(rows, err, scanDocuSealSubmission)
		return err
	})
	return out, err
}
