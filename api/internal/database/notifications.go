package database

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// NotifyCustomerApprovers benachrichtigt alle aktiven Freigabeberechtigten und Kunden-Admins außer dem Anfordernden.
func NotifyCustomerApprovers(ctx context.Context, tx pgx.Tx, a Actor, customerID uuid.UUID, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `
INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
SELECT DISTINCT c.tenant_id, c.user_id, $3, $4, $5, $6
FROM contacts c
WHERE c.tenant_id = $1
  AND c.customer_id = $2
  AND c.status = 'active'
  AND c.user_id IS NOT NULL
  AND (c.role = 'admin' OR c.approver)
  AND c.id <> $7
  AND c.user_id IS DISTINCT FROM $8`,
		a.TenantID, customerID, kind, title, body, href, a.ContactID, uuid.NullUUID{UUID: a.UserID, Valid: a.UserID != uuid.Nil})
	return err
}
