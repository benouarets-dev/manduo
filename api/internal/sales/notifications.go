package sales

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

func quoteLabel(number *string, title string) string {
	if number != nil && *number != "" {
		if title == "" {
			return "Angebot " + *number
		}
		return fmt.Sprintf("Angebot %s (%s)", *number, title)
	}
	if title == "" {
		return "Angebot"
	}
	return fmt.Sprintf("Angebot „%s“", title)
}

// notifyCustomerContacts benachrichtigt alle aktiven Portalkontakte eines Kunden.
func notifyCustomerContacts(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `
INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
SELECT DISTINCT c.tenant_id, c.user_id, $3, $4, $5, $6
FROM contacts c
WHERE c.tenant_id = $1
  AND c.customer_id = $2
  AND c.status = 'active'
  AND c.user_id IS NOT NULL
  AND c.user_id IS DISTINCT FROM $7`,
		a.TenantID, customerID, kind, title, body, href, uuid.NullUUID{UUID: a.UserID, Valid: a.UserID != uuid.Nil})
	return err
}

// notifyContact benachrichtigt genau einen aktiven Ansprechpartner.
func notifyContact(ctx context.Context, tx pgx.Tx, a database.Actor, customerID, contactID uuid.UUID, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `
INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
SELECT c.tenant_id, c.user_id, $4, $5, $6, $7
FROM contacts c
WHERE c.tenant_id = $1
  AND c.customer_id = $2
  AND c.id = $3
  AND c.status = 'active'
  AND c.user_id IS NOT NULL
  AND c.user_id IS DISTINCT FROM $8`,
		a.TenantID, customerID, contactID, kind, title, body, href, uuid.NullUUID{UUID: a.UserID, Valid: a.UserID != uuid.Nil})
	return err
}

// notifyStaff benachrichtigt Vertrieb, Admins und Inhaber des Mandanten.
func notifyStaff(ctx context.Context, tx pgx.Tx, a database.Actor, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, $2, $3, $4, $5)`,
		a.TenantID, kind, title, body, href)
	return err
}
