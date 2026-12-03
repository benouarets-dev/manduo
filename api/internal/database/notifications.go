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

// NotifyStaff benachrichtigt die Verwaltung (Owner, Admin, Vertrieb) des Mandanten. Jeder
// Empfänger bekommt die Meldung nach seinen Einstellungen in der Glocke und/oder per E-Mail.
func NotifyStaff(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind, title, body, href string) error {
	_, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, $2, $3, $4, $5)`, tenant, kind, title, body, href)
	return err
}

// NotifyStaffOnce meldet ein Ereignis nur einmal je Schlüssel, etwa "invoice.overdue:<id>".
// Nach ClearNotificationMark darf es erneut gemeldet werden.
func NotifyStaffOnce(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, key, kind, title, body, href string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO notification_marks (tenant_id, key) VALUES ($1, $2) ON CONFLICT DO NOTHING`, tenant, key)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, NotifyStaff(ctx, tx, tenant, kind, title, body, href)
}

// ClearNotificationMark gibt ein einmaliges Ereignis wieder frei, etwa wenn ein Postfach wieder
// genug Platz hat oder eine Website wieder erreichbar ist.
func ClearNotificationMark(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, key string) (bool, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM notification_marks WHERE tenant_id = $1 AND key = $2`, tenant, key)
	return tag.RowsAffected() > 0, err
}

// NotificationCategories sind die Gruppen, die Mitarbeiter einzeln abbestellen oder zusätzlich
// per E-Mail bekommen können (Zuordnung in der SQL-Funktion notification_category).
var NotificationCategories = []string{"billing", "sales", "contracts", "tickets", "mail", "print", "websites", "requests", "system"}
