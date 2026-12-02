package collab

import (
	"context"
	"crypto/sha256"
	enchex "encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var ErrAlreadySigned = errors.New("signature request already finalized")

// ErrNotSigner: Im Portal darf nur der eigene Unterschriftsplatz unterschrieben werden.
var ErrNotSigner = errors.New("not a signer of this submission")

type SignatureRequestInput struct {
	CustomerID  uuid.UUID `json:"customerId"`
	ScopeType   string    `json:"scopeType"`
	ScopeID     uuid.UUID `json:"scopeId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
}

type SignInput struct {
	SignerName string `json:"signerName"`
	Accept     bool   `json:"accept"`
}

type SignatureRequest struct {
	ID            uuid.UUID  `json:"id"`
	CustomerID    uuid.UUID  `json:"customerId"`
	ScopeType     string     `json:"scopeType"`
	ScopeID       uuid.UUID  `json:"scopeId"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	DocumentHash  string     `json:"documentHash"`
	Status        string     `json:"status"`
	RequestedBy   string     `json:"requestedBy"`
	SignerName    string     `json:"signerName"`
	SignerEmail   string     `json:"signerEmail"`
	SignatureHash string     `json:"signatureHash"`
	SignedAt      *time.Time `json:"signedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

func ListSignatureRequests(ctx context.Context, tx pgx.Tx, a database.Actor, scopeType string, scopeID uuid.UUID) ([]SignatureRequest, error) {
	query := `
SELECT s.id, s.customer_id, s.scope_type, s.scope_id, s.title, s.description,
       encode(s.document_hash, 'hex'), s.status, coalesce(u.display_name, ''),
       s.signer_name, s.signer_email, coalesce(encode(s.signature_hash, 'hex'), ''), s.signed_at, s.created_at
FROM signature_requests s
LEFT JOIN users u ON u.id = s.requested_by
WHERE s.tenant_id = $1`
	args := []any{a.TenantID}
	if scopeType != "" && scopeID != uuid.Nil {
		query += ` AND s.scope_type = $2 AND s.scope_id = $3`
		args = append(args, scopeType, scopeID)
	}
	query += ` ORDER BY s.created_at DESC, s.id DESC LIMIT 100`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r SignatureRequest, err error) {
		err = row.Scan(&r.ID, &r.CustomerID, &r.ScopeType, &r.ScopeID, &r.Title, &r.Description,
			&r.DocumentHash, &r.Status, &r.RequestedBy, &r.SignerName, &r.SignerEmail, &r.SignatureHash, &r.SignedAt, &r.CreatedAt)
		return r, err
	})
	if items == nil {
		items = []SignatureRequest{}
	}
	return items, err
}

func CreateSignatureRequest(ctx context.Context, tx pgx.Tx, a database.Actor, in SignatureRequestInput) (SignatureRequest, error) {
	v := customers.ValidationError{}
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Titel erforderlich (max. 200 Zeichen)."
	}
	if utf8.RuneCountInString(in.Description) > 4000 {
		v["description"] = "Beschreibung zu lang (max. 4000 Zeichen)."
	}
	switch in.ScopeType {
	case "document", "project", "quote":
	default:
		v["scopeType"] = "Erlaubt sind document, project und quote."
	}
	if in.ScopeID == uuid.Nil {
		v["scopeId"] = "Bezugsobjekt erforderlich."
	}
	if in.CustomerID == uuid.Nil {
		v["customerId"] = "Kunde erforderlich."
	}
	if len(v) > 0 {
		return SignatureRequest{}, v
	}

	if _, err := customers.Get(ctx, tx, a, in.CustomerID); err != nil {
		return SignatureRequest{}, err
	}
	docSum := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%s|%s|%s",
		a.TenantID.String(), in.ScopeType, in.ScopeID.String(), in.Title, in.Description))

	var out SignatureRequest
	err := tx.QueryRow(ctx, `
INSERT INTO signature_requests (tenant_id, customer_id, scope_type, scope_id, title, description, document_hash, requested_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, customer_id, scope_type, scope_id, title, description, encode(document_hash, 'hex'), status, signer_name, signer_email, coalesce(encode(signature_hash, 'hex'), ''), signed_at, created_at`,
		a.TenantID, in.CustomerID, in.ScopeType, in.ScopeID, in.Title, in.Description, docSum[:], a.UserID).
		Scan(&out.ID, &out.CustomerID, &out.ScopeType, &out.ScopeID, &out.Title, &out.Description,
			&out.DocumentHash, &out.Status, &out.SignerName, &out.SignerEmail, &out.SignatureHash, &out.SignedAt, &out.CreatedAt)
	if err != nil {
		return SignatureRequest{}, err
	}
	_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&out.RequestedBy)
	if err := database.Audit(ctx, tx, a, "signature.requested", "signature_request", out.ID); err != nil {
		return SignatureRequest{}, err
	}
	return out, nil
}

// SignRequest protokolliert Annahme oder Ablehnung unveränderlich mit SHA-256-Siegel.
func SignRequest(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in SignInput, ip, userAgent string) (SignatureRequest, error) {
	in.SignerName = strings.TrimSpace(in.SignerName)
	if in.SignerName == "" || utf8.RuneCountInString(in.SignerName) > 150 {
		return SignatureRequest{}, customers.ValidationError{"signerName": "Bitte vollständigen Namen angeben."}
	}

	var (
		status  string
		docHash []byte
	)
	err := tx.QueryRow(ctx, `
SELECT status, document_hash
FROM signature_requests
WHERE tenant_id = $1 AND id = $2
FOR UPDATE`, a.TenantID, id).Scan(&status, &docHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignatureRequest{}, customers.ErrNotFound
	}
	if err != nil {
		return SignatureRequest{}, err
	}
	if status != "pending" {
		return SignatureRequest{}, ErrAlreadySigned
	}

	var email string
	_ = tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, a.UserID).Scan(&email)

	nextStatus := "declined"
	auditAction := "signature.declined"
	if in.Accept {
		nextStatus = "signed"
		auditAction = "signature.signed"
	}
	signedAt := time.Now().UTC()
	sigSum := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%s|%s|%s|%s|%s",
		id.String(), enchex.EncodeToString(docHash), in.SignerName, email, signedAt.Format(time.RFC3339Nano), nextStatus, ip))

	var out SignatureRequest
	err = tx.QueryRow(ctx, `
UPDATE signature_requests
SET status = $3,
    signed_by = $4,
    signer_name = $5,
    signer_email = $6,
    signer_ip = $7,
    signer_user_agent = $8,
    signature_hash = $9,
    signed_at = $10
WHERE tenant_id = $1 AND id = $2
RETURNING id, customer_id, scope_type, scope_id, title, description, encode(document_hash, 'hex'), status, signer_name, signer_email, encode(signature_hash, 'hex'), signed_at, created_at`,
		a.TenantID, id, nextStatus, a.UserID, in.SignerName, email, ip, userAgent, sigSum[:], signedAt).
		Scan(&out.ID, &out.CustomerID, &out.ScopeType, &out.ScopeID, &out.Title, &out.Description,
			&out.DocumentHash, &out.Status, &out.SignerName, &out.SignerEmail, &out.SignatureHash, &out.SignedAt, &out.CreatedAt)
	if err != nil {
		return SignatureRequest{}, err
	}
	if err := database.Audit(ctx, tx, a, auditAction, "signature_request", out.ID); err != nil {
		return SignatureRequest{}, err
	}
	return out, nil
}
