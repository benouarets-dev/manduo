package printing

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// CustomerMail ist eine E-Mail an einen Kunden, die der Meldungs-Worker nach der Transaktion versendet.
type CustomerMail struct {
	Email, Name, Subject, Text string
}

// LowCreditMail ist die E-Mail an einen Kunden, dessen Druckguthaben unter die Schwelle fällt.
func LowCreditMail(name, email string, balanceCents int64) CustomerMail {
	return CustomerMail{
		Email: email, Name: name, Subject: "Ihr Druckguthaben ist fast aufgebraucht",
		Text: "Guten Tag,\n\nIhr Guthaben für den Briefversand beträgt noch " + euro(balanceCents) +
			". Damit Ihre Briefe weiterhin ohne Verzögerung gedruckt und verschickt werden, laden Sie Ihr Guthaben bitte im Kundenportal unter „Briefversand“ auf.\n\nMit freundlichen Grüßen",
	}
}

// LowCredit warnt Kunden einmal, wenn ihr Druckguthaben unter die eingestellte Schwelle fällt:
// im Portal und per E-Mail an die Kundenadresse; die Verwaltung bekommt eine Meldung. Steigt das
// Guthaben wieder über die Schwelle, wird die Warnung für das nächste Mal freigegeben.
func LowCredit(ctx context.Context, tx pgx.Tx, a database.Actor) ([]CustomerMail, error) {
	var threshold int64
	if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT low_credit_cents FROM print_settings WHERE tenant_id = $1), 0)`, a.TenantID).Scan(&threshold); err != nil || threshold == 0 {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT b.customer_id, c.display_name, c.email, b.balance_cents
FROM print_credit_balances b JOIN customers c ON c.tenant_id = b.tenant_id AND c.id = b.customer_id
WHERE b.tenant_id = $1`, a.TenantID)
	if err != nil {
		return nil, err
	}
	type balance struct {
		id           uuid.UUID
		name, email  string
		balanceCents int64
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (b balance, err error) {
		err = r.Scan(&b.id, &b.name, &b.email, &b.balanceCents)
		return b, err
	})
	if err != nil {
		return nil, err
	}
	var mails []CustomerMail
	for _, b := range items {
		key := "print.credit_low:" + b.id.String()
		if b.balanceCents >= threshold {
			if _, err := database.ClearNotificationMark(ctx, tx, a.TenantID, key); err != nil {
				return nil, err
			}
			continue
		}
		notified, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, key, "print.credit_low", "Druckguthaben niedrig: "+b.name,
			"Noch "+euro(b.balanceCents)+" Guthaben (Warnschwelle "+euro(threshold)+"). Der Kunde wurde informiert.", "/print")
		if err != nil {
			return nil, err
		}
		if !notified {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
SELECT DISTINCT c.tenant_id, c.user_id, 'print.credit_low', 'Druckguthaben fast aufgebraucht', $3, '/print'
FROM contacts c WHERE c.tenant_id = $1 AND c.customer_id = $2 AND c.status = 'active' AND c.user_id IS NOT NULL`,
			a.TenantID, b.id, "Ihr Guthaben für den Briefversand beträgt noch "+euro(b.balanceCents)+
				". Laden Sie es im Portal auf, damit Ihre Briefe ohne Verzögerung verschickt werden."); err != nil {
			return nil, err
		}
		if strings.TrimSpace(b.email) != "" {
			mails = append(mails, LowCreditMail(b.name, b.email, b.balanceCents))
		}
	}
	return mails, nil
}
