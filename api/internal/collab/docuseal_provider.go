package collab

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/netguard"
)

// SignatureLevel beschreibt die eIDAS-Signaturstufe (einfach, fortgeschritten, qualifiziert).
type SignatureLevel string

const (
	SignatureLevelSES SignatureLevel = "ses"
	SignatureLevelAES SignatureLevel = "aes"
	SignatureLevelQES SignatureLevel = "qes"
)

// ValidSignatureLevel prüft die zulässigen eIDAS-Signaturstufen.
func ValidSignatureLevel(level string) bool {
	switch SignatureLevel(strings.ToLower(strings.TrimSpace(level))) {
	case SignatureLevelSES, SignatureLevelAES, SignatureLevelQES:
		return true
	default:
		return false
	}
}

// ProviderSigner beschreibt eine unterzeichnende Person für den externen Signatur-Adapter.
type ProviderSigner struct {
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	ExternalID    string     `json:"externalId,omitempty"`
	EmbedURL      string     `json:"embedUrl,omitempty"`
	SignedAt      *time.Time `json:"signedAt,omitempty"`
	DeclinedAt    *time.Time `json:"declinedAt,omitempty"`
	SignerIP      string     `json:"signerIp,omitempty"`
	SignatureHash string     `json:"signatureHash,omitempty"`
	// RecordedBy: Mitarbeiter, der die Unterschrift vor Ort für diese Partei erfasst hat.
	RecordedBy string `json:"recordedBy,omitempty"`
	// FieldValues sind die beim nativen Signieren ausgefüllten Felder (Platzhalter → Wert).
	FieldValues map[string]string `json:"fieldValues,omitempty"`
}

// ProviderSubmissionRequest kapselt den Dokumentinhalt und die Unterzeichnenden.
type ProviderSubmissionRequest struct {
	Title          string
	Filename       string
	PDFContent     []byte
	Message        string
	SendEmail      bool
	SignatureLevel SignatureLevel
	Signers        []ProviderSigner
	ExternalRef    string
	// Fields sind Unterschrifts- und Ausfüllfelder mit ihrer Lage im PDF.
	Fields []SignatureField
	// Ordered lässt die Parteien nacheinander unterschreiben.
	Ordered bool
}

// ProviderSubmission ist das normierte Ergebnis eines Signaturanbieters.
type ProviderSubmission struct {
	ExternalID        string
	Title             string
	Status            string
	Signers           []ProviderSigner
	SignedDocumentURL string
	AuditLogURL       string
	CompletedAt       *time.Time
}

// SignatureProvider ist die austauschbare Adapter-Schnittstelle für DocuSeal (SES/AES)
// sowie zukünftige Vertrauensdiensteanbieter (AES/QES).
type SignatureProvider interface {
	Name() string
	SupportedLevels() []SignatureLevel
	TestConnection(ctx context.Context) error
	CreateSubmission(ctx context.Context, req ProviderSubmissionRequest) (ProviderSubmission, error)
	GetSubmission(ctx context.Context, externalID string) (ProviderSubmission, error)
	ListSubmissions(ctx context.Context, limit int) ([]ProviderSubmission, error)
	DownloadArtifact(ctx context.Context, artifactURL string) ([]byte, string, error)
}

var (
	ErrSignatureProviderMissing   = errors.New("signature provider not configured")
	ErrSignatureLevelUnsupported  = errors.New("signature level unsupported by provider")
	ErrInvalidDocuSealWebhook     = errors.New("invalid docuseal webhook signature")
	ErrSignatureProviderFailed    = errors.New("signature provider request failed")
	ErrDocumentNotPDF             = errors.New("document version is not a pdf")
	ErrSignatureExternallyManaged = errors.New("signature submission managed externally")
)

// NewSignatureProvider erzeugt den passenden Signatur-Adapter für den Mandanten.
func NewSignatureProvider(providerName, baseURL, apiKey string, client *http.Client) (SignatureProvider, error) {
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "", "docuseal":
		return NewDocuSealProvider(baseURL, apiKey, client)
	default:
		return nil, fmt.Errorf("%w: %s", ErrSignatureProviderMissing, providerName)
	}
}

// DocuSealProvider bindet die DocuSeal REST-API (EU Cloud oder selbst gehostet) an.
type DocuSealProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewDocuSealProvider erstellt einen geprüften DocuSeal-Client.
func NewDocuSealProvider(baseURL, apiKey string, client *http.Client) (*DocuSealProvider, error) {
	norm, err := normalizeDocuSealBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	if client == nil {
		// Die Adresse trägt der Mandant ein: nur öffentliche Ziele, keine fremden Weiterleitungen.
		client = netguard.Client(20 * time.Second)
	}
	return &DocuSealProvider{
		baseURL: norm,
		apiKey:  strings.TrimSpace(apiKey),
		client:  client,
	}, nil
}

func (p *DocuSealProvider) Name() string { return "docuseal" }

func (p *DocuSealProvider) SupportedLevels() []SignatureLevel {
	return []SignatureLevel{SignatureLevelSES, SignatureLevelAES, SignatureLevelQES}
}

func normalizeDocuSealBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("DocuSeal-URL erforderlich")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("Ungültige DocuSeal-URL")
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	isLocal := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if scheme != "https" && !(scheme == "http" && isLocal) {
		return "", errors.New("DocuSeal-URL muss HTTPS verwenden (lokal HTTP nur für localhost/127.0.0.1)")
	}
	if u.User != nil {
		return "", errors.New("DocuSeal-URL darf keine eingebetteten Zugangsdaten enthalten")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (p *DocuSealProvider) apiURL(endpoint string) string {
	endpoint = "/" + strings.TrimLeft(endpoint, "/")
	if strings.HasSuffix(p.baseURL, "/api") && strings.HasPrefix(endpoint, "/api/") {
		return p.baseURL + strings.TrimPrefix(endpoint, "/api")
	}
	return p.baseURL + endpoint
}

func (p *DocuSealProvider) doJSON(ctx context.Context, method, endpoint string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.apiURL(endpoint), reader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Auth-Token", p.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSignatureProviderFailed, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSignatureProviderFailed, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Nur DocuSeals eigene Fehlermeldung weitergeben, nie den rohen Antworttext.
		var problem struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(payload, &problem) == nil && problem.Error != "" {
			msg := []rune(strings.TrimSpace(problem.Error))
			if len(msg) > 200 {
				msg = msg[:200]
			}
			return fmt.Errorf("%w: HTTP %d (%s)", ErrSignatureProviderFailed, resp.StatusCode, string(msg))
		}
		return fmt.Errorf("%w: HTTP %d", ErrSignatureProviderFailed, resp.StatusCode)
	}
	if out != nil && len(bytes.TrimSpace(payload)) > 0 {
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("%w: ungültige JSON-Antwort: %v", ErrSignatureProviderFailed, err)
		}
	}
	return nil
}

func (p *DocuSealProvider) TestConnection(ctx context.Context) error {
	return p.doJSON(ctx, http.MethodGet, "/api/templates?limit=1", nil, nil)
}

type docusealCreatePDFRequest struct {
	Name       string                        `json:"name"`
	SendEmail  bool                          `json:"send_email"`
	Order      string                        `json:"order,omitempty"`
	Documents  []docusealDocumentPayload     `json:"documents"`
	Submitters []docusealSubmitterReqPayload `json:"submitters"`
	Message    *docusealMessagePayload       `json:"message,omitempty"`
}

type docusealDocumentPayload struct {
	Name   string                 `json:"name"`
	File   string                 `json:"file"`
	Fields []docusealFieldPayload `json:"fields,omitempty"`
}

type docusealFieldPayload struct {
	Name     string                `json:"name"`
	Type     string                `json:"type"`
	Role     string                `json:"role"`
	Required bool                  `json:"required"`
	Areas    []docusealAreaPayload `json:"areas"`
	Options  []string              `json:"options,omitempty"`
}

type docusealAreaPayload struct {
	Option string  `json:"option,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Page   int     `json:"page"`
}

// docusealFields überträgt die in Manduo platzierten Felder (Anteile der Seite, Seite ab 1).
// Felder gehen nur mit, wenn jede unterzeichnende Rolle mindestens ein Feld hat; sonst
// legt DocuSeal die Felder wie bisher selbst an.
func docusealFields(fields []SignatureField, roles []string) []docusealFieldPayload {
	byRole := map[string]string{}
	for _, r := range roles {
		byRole[strings.ToLower(r)] = r
	}
	covered := map[string]bool{}
	var out []docusealFieldPayload
	index := map[string]int{}
	for _, f := range fields {
		role, ok := byRole[strings.ToLower(strings.TrimSpace(f.Role))]
		if !ok {
			continue
		}
		name := f.Label
		if f.Key != "" {
			name = f.Key
		}
		if name == "" {
			name = f.ID
		}
		area := docusealAreaPayload{X: f.XPct / 100, Y: f.YPct / 100, W: f.WPct / 100, H: f.HPct / 100, Page: max(f.Page, 1)}
		// Gleicher Platzhalter mehrfach im Text: ein Feld mit mehreren Bereichen.
		if i, seen := index[role+"\x00"+name]; seen {
			out[i].Areas = append(out[i].Areas, area)
			continue
		}
		typ := f.Type
		// Den Ort gibt es bei DocuSeal nicht; dort wird er als Text abgefragt.
		if !slices.Contains(SignatureFieldTypes, typ) || typ == "location" {
			typ = "text"
		}
		// Eine Auswahl mit Bereichen je Option ist bei DocuSeal eine Radio-Gruppe; dort hat select
		// nur einen Bereich.
		if typ == "select" && len(f.OptionAreas) > 0 && len(f.OptionAreas) == len(f.Options) {
			typ = "radio"
		}
		field := docusealFieldPayload{Name: name, Type: typ, Role: role, Required: f.Required, Areas: []docusealAreaPayload{area}}
		switch typ {
		case "select":
			field.Options = f.Options
		case "radio", "multiple":
			// DocuSeal erwartet je Option einen eigenen Bereich: die gesetzten Bereiche, sonst
			// wird das Feld untereinander geteilt.
			if len(f.OptionAreas) == len(f.Options) && len(f.Options) > 0 {
				field.Areas = make([]docusealAreaPayload, len(f.Options))
				for j, a := range f.OptionAreas {
					field.Areas[j] = docusealAreaPayload{X: a.XPct / 100, Y: a.YPct / 100, W: a.WPct / 100, H: a.HPct / 100, Page: a.Page, Option: f.Options[j]}
				}
			} else if n := len(f.Options); n > 0 {
				field.Areas = make([]docusealAreaPayload, n)
				for j, option := range f.Options {
					a := area
					a.H = area.H / float64(n)
					a.Y = area.Y + a.H*float64(j)
					a.Option = option
					field.Areas[j] = a
				}
			}
		}
		index[role+"\x00"+name] = len(out)
		out = append(out, field)
		covered[role] = true
	}
	for _, r := range roles {
		if !covered[r] {
			return nil
		}
	}
	return out
}

type docusealSubmitterReqPayload struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	Role       string `json:"role,omitempty"`
	ExternalID string `json:"external_id,omitempty"`
}

type docusealMessagePayload struct {
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
}

type docusealSubmissionResponse struct {
	ID                  any                         `json:"id"`
	SubmissionID        any                         `json:"submission_id"`
	Name                string                      `json:"name"`
	Template            *docusealTemplateMeta       `json:"template"`
	Status              string                      `json:"status"`
	AuditLogURL         string                      `json:"audit_log_url"`
	CombinedDocumentURL string                      `json:"combined_document_url"`
	CompletedAt         *time.Time                  `json:"completed_at"`
	Documents           []docusealDocumentLink      `json:"documents"`
	Submitters          []docusealSubmitterResponse `json:"submitters"`
}

type docusealTemplateMeta struct {
	Name string `json:"name"`
}

type docusealDocumentLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type docusealSubmitterResponse struct {
	ID         any        `json:"id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Status     string     `json:"status"`
	EmbedSrc   string     `json:"embed_src"`
	Slug       string     `json:"slug"`
	Completed  *time.Time `json:"completed_at"`
	DeclinedAt *time.Time `json:"declined_at"`
}

func formatExternalID(raw any) string {
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case int:
		return strconv.Itoa(v)
	case json.Number:
		return v.String()
	default:
		return ""
	}
}

func (p *DocuSealProvider) CreateSubmission(ctx context.Context, req ProviderSubmissionRequest) (ProviderSubmission, error) {
	submitters := make([]docusealSubmitterReqPayload, 0, len(req.Signers))
	for i, s := range req.Signers {
		role := strings.TrimSpace(s.Role)
		if role == "" {
			role = fmt.Sprintf("Unterzeichner %d", i+1)
		}
		submitters = append(submitters, docusealSubmitterReqPayload{
			Name:       s.Name,
			Email:      s.Email,
			Role:       role,
			ExternalID: req.ExternalRef,
		})
	}
	roles := make([]string, 0, len(submitters))
	for _, s := range submitters {
		roles = append(roles, s.Role)
	}
	order := "random"
	if req.Ordered {
		order = "preserved"
	}
	payload := docusealCreatePDFRequest{
		Name:      req.Title,
		SendEmail: req.SendEmail,
		Order:     order,
		Documents: []docusealDocumentPayload{
			{
				Name:   req.Filename,
				File:   base64.StdEncoding.EncodeToString(req.PDFContent),
				Fields: docusealFields(req.Fields, roles),
			},
		},
		Submitters: submitters,
	}
	if strings.TrimSpace(req.Message) != "" {
		payload.Message = &docusealMessagePayload{
			Subject: req.Title,
			Body:    strings.TrimSpace(req.Message),
		}
	}

	var resp docusealSubmissionResponse
	if err := p.doJSON(ctx, http.MethodPost, "/api/submissions/pdf", payload, &resp); err != nil {
		return ProviderSubmission{}, err
	}
	return p.normalizeSubmission(resp, req.Signers)
}

func (p *DocuSealProvider) GetSubmission(ctx context.Context, externalID string) (ProviderSubmission, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return ProviderSubmission{}, fmt.Errorf("%w: fehlende Submission-ID", ErrSignatureProviderFailed)
	}
	var resp docusealSubmissionResponse
	if err := p.doJSON(ctx, http.MethodGet, "/api/submissions/"+url.PathEscape(externalID), nil, &resp); err != nil {
		return ProviderSubmission{}, err
	}
	return p.normalizeSubmission(resp, nil)
}

// ListSubmissions lädt bestehende DocuSeal-Vorgänge für die Migration nach Manduo.
func (p *DocuSealProvider) ListSubmissions(ctx context.Context, limit int) ([]ProviderSubmission, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	var raw json.RawMessage
	if err := p.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/submissions?limit=%d", limit), nil, &raw); err != nil {
		return nil, err
	}
	var entries []docusealSubmissionResponse
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []ProviderSubmission{}, nil
	}
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return nil, fmt.Errorf("%w: ungültige Submissions-Liste: %v", ErrSignatureProviderFailed, err)
		}
	} else {
		var wrapped struct {
			Data []docusealSubmissionResponse `json:"data"`
		}
		if err := json.Unmarshal(trimmed, &wrapped); err != nil {
			return nil, fmt.Errorf("%w: ungültige Submissions-Antwort: %v", ErrSignatureProviderFailed, err)
		}
		entries = wrapped.Data
	}
	out := make([]ProviderSubmission, 0, len(entries))
	for _, entry := range entries {
		norm, err := p.normalizeSubmission(entry, nil)
		if err != nil {
			continue
		}
		out = append(out, norm)
	}
	return out, nil
}

func (p *DocuSealProvider) normalizeSubmission(resp docusealSubmissionResponse, fallbackSigners []ProviderSigner) (ProviderSubmission, error) {
	extID := formatExternalID(resp.ID)
	if extID == "" {
		extID = formatExternalID(resp.SubmissionID)
	}
	if extID == "" {
		return ProviderSubmission{}, fmt.Errorf("%w: DocuSeal lieferte keine Submission-ID", ErrSignatureProviderFailed)
	}

	signers := make([]ProviderSigner, 0, len(resp.Submitters))
	for _, s := range resp.Submitters {
		embed := strings.TrimSpace(s.EmbedSrc)
		if embed == "" && strings.TrimSpace(s.Slug) != "" {
			embed = strings.TrimRight(p.baseURL, "/") + "/s/" + url.PathEscape(strings.TrimSpace(s.Slug))
		}
		signers = append(signers, ProviderSigner{
			Name:       strings.TrimSpace(s.Name),
			Email:      strings.TrimSpace(s.Email),
			Role:       strings.TrimSpace(s.Role),
			Status:     normalizeSignerStatus(s.Status),
			ExternalID: formatExternalID(s.ID),
			EmbedURL:   embed,
			SignedAt:   s.Completed,
			DeclinedAt: s.DeclinedAt,
		})
	}
	if len(signers) == 0 && len(fallbackSigners) > 0 {
		signers = append(signers, fallbackSigners...)
	}

	signedURL := strings.TrimSpace(resp.CombinedDocumentURL)
	if signedURL == "" && len(resp.Documents) > 0 {
		signedURL = strings.TrimSpace(resp.Documents[0].URL)
	}

	title := strings.TrimSpace(resp.Name)
	if title == "" && resp.Template != nil {
		title = strings.TrimSpace(resp.Template.Name)
	}
	if title == "" && len(resp.Documents) > 0 {
		title = strings.TrimSpace(resp.Documents[0].Name)
	}
	status := deriveSubmissionStatus(resp.Status, signers)
	return ProviderSubmission{
		ExternalID:        extID,
		Title:             title,
		Status:            status,
		Signers:           signers,
		SignedDocumentURL: signedURL,
		AuditLogURL:       strings.TrimSpace(resp.AuditLogURL),
		CompletedAt:       resp.CompletedAt,
	}, nil
}

func normalizeSignerStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "completed", "signed":
		return "completed"
	case "declined", "rejected", "voided":
		return "declined"
	case "opened", "viewed":
		return "opened"
	case "sent", "awaiting", "pending", "":
		return "pending"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func deriveSubmissionStatus(rawStatus string, signers []ProviderSigner) string {
	switch strings.ToLower(strings.TrimSpace(rawStatus)) {
	case "completed":
		return "completed"
	case "declined", "archived", "voided":
		return "declined"
	case "expired":
		return "expired"
	}
	if len(signers) == 0 {
		return "pending"
	}
	completed := 0
	for _, s := range signers {
		if s.Status == "declined" {
			return "declined"
		}
		if s.Status == "completed" {
			completed++
		}
	}
	if completed == len(signers) {
		return "completed"
	}
	if completed > 0 {
		return "partially_signed"
	}
	return "pending"
}

// DownloadArtifact lädt das signierte PDF oder Audit-Protokoll von DocuSeal mit Origin-Prüfung.
func (p *DocuSealProvider) DownloadArtifact(ctx context.Context, artifactURL string) ([]byte, string, error) {
	artifactURL = strings.TrimSpace(artifactURL)
	if artifactURL == "" {
		return nil, "", fmt.Errorf("%w: fehlende Artefakt-URL", ErrSignatureProviderFailed)
	}
	u, err := url.Parse(artifactURL)
	if err != nil {
		return nil, "", fmt.Errorf("%w: ungültige Artefakt-URL", ErrSignatureProviderFailed)
	}
	baseU, _ := url.Parse(p.baseURL)
	if !u.IsAbs() {
		u = baseU.ResolveReference(u)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	isLocal := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if scheme != "https" && !(scheme == "http" && isLocal) {
		return nil, "", fmt.Errorf("%w: unsichere Artefakt-URL", ErrSignatureProviderFailed)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	// API-Schlüssel nur an denselben Origin wie die konfigurierte DocuSeal-Instanz senden.
	if strings.EqualFold(u.Host, baseU.Host) && strings.EqualFold(u.Scheme, baseU.Scheme) {
		req.Header.Set("X-Auth-Token", p.apiKey)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrSignatureProviderFailed, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("%w: Artefakt-Download HTTP %d", ErrSignatureProviderFailed, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxUpload+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrSignatureProviderFailed, err)
	}
	if len(data) == 0 || len(data) > MaxUpload {
		return nil, "", fmt.Errorf("%w: ungültige Artefaktgröße", ErrSignatureProviderFailed)
	}
	// Signiertes Dokument und Prüfprotokoll sind PDFs; alles andere wird nicht gespeichert.
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, "", fmt.Errorf("%w: Artefakt ist kein PDF", ErrSignatureProviderFailed)
	}
	name := path.Base(u.Path)
	if name == "" || name == "." || name == "/" {
		name = "dokument.pdf"
	}
	return data, name, nil
}
