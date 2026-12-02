package collab

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type DocumentAccessInput struct {
	Visibility string      `json:"visibility"`
	ContactIDs []uuid.UUID `json:"contactIds"`
}

type AccessContact struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Selected bool      `json:"selected"`
}

type DocumentAccess struct {
	Visibility string          `json:"visibility"`
	Contacts   []AccessContact `json:"contacts"`
}

func GetDocumentAccess(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (DocumentAccess, error) {
	d, err := GetDocument(ctx, tx, a, id)
	if err != nil {
		return DocumentAccess{}, err
	}
	if d.CustomerID == nil {
		return DocumentAccess{Visibility: "internal", Contacts: []AccessContact{}}, nil
	}
	rows, err := tx.Query(ctx, `SELECT c.id, c.first_name || ' ' || c.last_name, a.contact_id IS NOT NULL
FROM contacts c LEFT JOIN document_access a ON a.tenant_id = c.tenant_id AND a.document_id = $3 AND a.contact_id = c.id
WHERE c.tenant_id = $1 AND c.customer_id = $2 AND c.status = 'active'
ORDER BY c.last_name, c.first_name, c.id`, a.TenantID, *d.CustomerID, id)
	if err != nil {
		return DocumentAccess{}, err
	}
	contacts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AccessContact])
	if contacts == nil {
		contacts = []AccessContact{}
	}
	return DocumentAccess{Visibility: d.Visibility, Contacts: contacts}, err
}

func SetDocumentAccess(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in DocumentAccessInput) (DocumentAccess, error) {
	d, err := lockDocument(ctx, tx, a, id)
	if err != nil {
		return DocumentAccess{}, err
	}
	v := customers.ValidationError{}
	oneOf(v, "visibility", in.Visibility, "internal", "customer", "contacts")
	if d.CustomerID == nil && in.Visibility != "internal" {
		v["visibility"] = "Dokumente ohne zugeordneten Kunden bleiben immer intern."
	}
	if in.Visibility == "contacts" && len(in.ContactIDs) == 0 {
		v["contactIds"] = "Wähle mindestens einen Kontakt aus."
	}
	if in.Visibility != "contacts" && len(in.ContactIDs) > 0 {
		v["contactIds"] = "Kontakte lassen sich nur bei einer persönlichen Freigabe auswählen."
	}
	if err := checked(v); err != nil {
		return DocumentAccess{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_access WHERE tenant_id = $1 AND document_id = $2`, a.TenantID, id); err != nil {
		return DocumentAccess{}, err
	}
	if in.Visibility == "contacts" {
		slices.SortFunc(in.ContactIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		ids := slices.Compact(in.ContactIDs)
		tag, err := tx.Exec(ctx, `INSERT INTO document_access (tenant_id, customer_id, document_id, contact_id)
SELECT tenant_id, customer_id, $3, id FROM contacts
WHERE tenant_id = $1 AND customer_id = $2 AND id = ANY($4::uuid[]) AND status = 'active'`,
			a.TenantID, *d.CustomerID, id, ids)
		if err != nil {
			return DocumentAccess{}, err
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return DocumentAccess{}, customers.ValidationError{"contactIds": "Mindestens ein Kontakt hat keinen aktiven Zugang zu diesem Kunden."}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET visibility = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Visibility); err != nil {
		return DocumentAccess{}, err
	}
	if err := database.Audit(ctx, tx, a, "document.access_changed", "document", id); err != nil {
		return DocumentAccess{}, err
	}
	return GetDocumentAccess(ctx, tx, a, id)
}
