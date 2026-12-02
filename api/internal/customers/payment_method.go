package customers

import (
	"context"
	"errors"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SetPaymentMethod speichert die Zahlungsmethode unabhängig von den Kundenstammdaten.
func SetPaymentMethod(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, method *uuid.UUID) error {
	if method != nil {
		// Zuerst die Methode sperren, da ihre Löschung anschließend Kundenzeilen ändert.
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
SELECT id FROM payment_methods WHERE tenant_id = $1 AND id = $2 FOR KEY SHARE`, a.TenantID, *method).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ValidationError{"paymentMethodId": "Bitte wähle eine verfügbare Zahlungsmethode."}
		}
		if err != nil {
			return err
		}
	}
	if _, err := Lock(ctx, tx, a, customer); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
UPDATE customers SET payment_method_id = $3
WHERE tenant_id = $1 AND id = $2 AND payment_method_id IS DISTINCT FROM $3`, a.TenantID, customer, method)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return database.Audit(ctx, tx, a, "customer.payment_method_updated", "customer", customer)
}

// SetSubscriptionSEPAAllowed pflegt die Ausnahme für Abonnementrechnungen.
func SetSubscriptionSEPAAllowed(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, allowed bool) error {
	if _, err := Lock(ctx, tx, a, customer); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
UPDATE customers SET subscription_sepa_allowed = $3
WHERE tenant_id = $1 AND id = $2 AND subscription_sepa_allowed IS DISTINCT FROM $3`, a.TenantID, customer, allowed)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return database.Audit(ctx, tx, a, "customer.subscription_payment_updated", "customer", customer)
}
