package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// SignedAgreement beschreibt eine gültige, vollständig unterschriebene Vereinbarung
// (entweder über DocuSeal/Manduo-Signatur auf einem Dokument oder über eine Signaturanfrage).
type SignedAgreement struct {
	ID         uuid.UUID  `json:"id"`
	Source     string     `json:"source"` // docuseal | signature_request
	CustomerID uuid.UUID  `json:"customerId"`
	Customer   string     `json:"customer"`
	Title      string     `json:"title"`
	DocumentID *uuid.UUID `json:"documentId,omitempty"`
	SignedAt   time.Time  `json:"signedAt"`
}

const signedAgreementsQuery = `
SELECT id, source, customer_id, customer_name, title, document_id, signed_at
FROM (
  SELECT ds.id,
         'docuseal'::text AS source,
         ds.customer_id,
         c.display_name AS customer_name,
         ds.title,
         ds.document_id::uuid AS document_id,
         ds.completed_at AS signed_at
  FROM docuseal_submissions ds
  JOIN customers c ON c.tenant_id = ds.tenant_id AND c.id = ds.customer_id
  WHERE ds.tenant_id = $1 AND ds.status = 'completed' AND ds.completed_at IS NOT NULL
  UNION ALL
  SELECT sr.id,
         'signature_request'::text AS source,
         sr.customer_id,
         c.display_name AS customer_name,
         sr.title,
         CASE WHEN sr.scope_type = 'document' THEN sr.scope_id ELSE NULL END AS document_id,
         sr.signed_at
  FROM signature_requests sr
  JOIN customers c ON c.tenant_id = sr.tenant_id AND c.id = sr.customer_id
  WHERE sr.tenant_id = $1 AND sr.status = 'signed' AND sr.signed_at IS NOT NULL
) agreements
`

// ListSignedAgreements liefert alle gültigen und unterschriebenen Vereinbarungen (optional nach Kunde gefiltert).
func ListSignedAgreements(ctx context.Context, tx pgx.Tx, a database.Actor, customerID *uuid.UUID) ([]SignedAgreement, error) {
	q := signedAgreementsQuery + `WHERE ($2::uuid IS NULL OR customer_id = $2) ORDER BY signed_at DESC, id DESC LIMIT 200`
	rows, err := tx.Query(ctx, q, a.TenantID, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SignedAgreement])
}

// ValidateSignedAgreement prüft, ob die angegebene Ratenvereinbarung existiert,
// zum Kunden gehört und rechtsgültig unterschrieben ist.
func ValidateSignedAgreement(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, agreementID *uuid.UUID) (SignedAgreement, error) {
	if agreementID == nil || *agreementID == uuid.Nil {
		return SignedAgreement{}, customers.ValidationError{
			"installmentAgreementId": "Für eine Ratenrechnung ist eine gültige und unterschriebene Ratenvereinbarung erforderlich.",
		}
	}
	q := signedAgreementsQuery + `WHERE id = $2 AND customer_id = $3 LIMIT 1`
	rows, err := tx.Query(ctx, q, a.TenantID, *agreementID, customerID)
	if err != nil {
		return SignedAgreement{}, err
	}
	ag, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[SignedAgreement])
	if errors.Is(err, pgx.ErrNoRows) {
		return SignedAgreement{}, customers.ValidationError{
			"installmentAgreementId": "Die ausgewählte Ratenvereinbarung ist nicht gültig, nicht unterschrieben oder gehört zu einem anderen Kunden.",
		}
	}
	return ag, err
}
