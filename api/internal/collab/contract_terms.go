package collab

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ContractTerms ist die Laufzeit eines Vertrags samt Kündigungsfrist.
type ContractTerms struct {
	DocumentID uuid.UUID `json:"documentId"`
	ContractTermsInput
	Status      string     `json:"status"` // active, cancelled, ended
	CancelledAt *time.Time `json:"cancelledAt"`
	// NoticeDeadline ist der letzte Tag, an dem die Kündigung zum Laufzeitende eingehen muss.
	NoticeDeadline *string `json:"noticeDeadline"`
	Document       string  `json:"document"`
	Customer       string  `json:"customer"`
}

type ContractTermsInput struct {
	StartDate string  `json:"startDate"`
	EndDate   *string `json:"endDate"`
	// RenewalMonths: Ohne Kündigung verlängert sich der Vertrag um so viele Monate (0: endet).
	RenewalMonths int    `json:"renewalMonths"`
	NoticePeriod  int    `json:"noticePeriod"`
	NoticeUnit    string `json:"noticeUnit"` // days, weeks, months
	ReminderDays  int    `json:"reminderDays"`
	Note          string `json:"note"`
}

// addMonths verschiebt um Monate und kappt auf das Monatsende (31.12. minus drei Monate ist der
// 30.09., nicht der 01.10.).
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(t.Day(), last), 0, 0, 0, 0, t.Location())
}

// noticeDeadline rechnet die Kündigungsfrist vom Laufzeitende zurück.
func noticeDeadline(end time.Time, period int, unit string) time.Time {
	switch unit {
	case "days":
		return end.AddDate(0, 0, -period)
	case "weeks":
		return end.AddDate(0, 0, -7*period)
	default:
		return addMonths(end, -period)
	}
}

func (t *ContractTerms) derive() {
	if t.EndDate == nil {
		return
	}
	if end, err := time.Parse(time.DateOnly, *t.EndDate); err == nil {
		d := noticeDeadline(end, t.NoticePeriod, t.NoticeUnit).Format(time.DateOnly)
		t.NoticeDeadline = &d
	}
}

const selectTerms = `
SELECT t.document_id, to_char(t.start_date, 'YYYY-MM-DD'), to_char(t.end_date, 'YYYY-MM-DD'), t.renewal_months,
       t.notice_period, t.notice_unit, t.reminder_days, t.note, t.status, t.cancelled_at, d.name, coalesce(c.display_name, '')
FROM contract_terms t
JOIN documents d ON d.tenant_id = t.tenant_id AND d.id = t.document_id
LEFT JOIN customers c ON c.tenant_id = d.tenant_id AND c.id = d.customer_id
WHERE t.tenant_id = $1`

func scanTerms(row pgx.CollectableRow) (t ContractTerms, err error) {
	err = row.Scan(&t.DocumentID, &t.StartDate, &t.EndDate, &t.RenewalMonths, &t.NoticePeriod, &t.NoticeUnit,
		&t.ReminderDays, &t.Note, &t.Status, &t.CancelledAt, &t.Document, &t.Customer)
	t.derive()
	return t, err
}

// GetContractTerms liefert die Laufzeit eines Dokuments oder nil, wenn keine hinterlegt ist.
func GetContractTerms(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (*ContractTerms, error) {
	if _, err := GetDocument(ctx, tx, a, id); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, selectTerms+` AND t.document_id = $2`, a.TenantID, id)
	if err != nil {
		return nil, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanTerms)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

// SaveContractTerms legt die Laufzeit an oder ändert sie. Ein beendeter Vertrag wird mit einem
// späteren Laufzeitende wieder aktiv.
func SaveContractTerms(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in ContractTermsInput) (*ContractTerms, error) {
	if _, err := GetDocument(ctx, tx, a, id); err != nil {
		return nil, err
	}
	v := customers.ValidationError{}
	start, err := time.Parse(time.DateOnly, in.StartDate)
	if err != nil {
		v["startDate"] = "Bitte den Vertragsbeginn angeben."
	}
	var end *time.Time
	if in.EndDate != nil && strings.TrimSpace(*in.EndDate) != "" {
		e, err := time.Parse(time.DateOnly, *in.EndDate)
		if err != nil {
			v["endDate"] = "Ungültiges Laufzeitende."
		} else if e.Before(start) {
			v["endDate"] = "Das Laufzeitende liegt vor dem Beginn."
		} else {
			end = &e
		}
	}
	if in.NoticeUnit == "" {
		in.NoticeUnit = "months"
	}
	if in.NoticeUnit != "days" && in.NoticeUnit != "weeks" && in.NoticeUnit != "months" {
		v["noticeUnit"] = "Unbekannte Einheit."
	}
	if in.RenewalMonths < 0 || in.RenewalMonths > 120 {
		v["renewalMonths"] = "Verlängerung zwischen 0 und 120 Monaten."
	}
	if in.RenewalMonths > 0 && end == nil {
		v["renewalMonths"] = "Eine automatische Verlängerung braucht ein Laufzeitende."
	}
	if in.NoticePeriod < 0 || in.NoticePeriod > 365 {
		v["noticePeriod"] = "Kündigungsfrist zwischen 0 und 365."
	}
	if in.ReminderDays < 0 || in.ReminderDays > 365 {
		v["reminderDays"] = "Erinnerung zwischen 0 und 365 Tagen vorher."
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 2000 {
		v["note"] = "Höchstens 2000 Zeichen."
	}
	if len(v) > 0 {
		return nil, v
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO contract_terms (tenant_id, document_id, start_date, end_date, renewal_months, notice_period, notice_unit, reminder_days, note)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (tenant_id, document_id) DO UPDATE
SET start_date = EXCLUDED.start_date, end_date = EXCLUDED.end_date, renewal_months = EXCLUDED.renewal_months,
    notice_period = EXCLUDED.notice_period, notice_unit = EXCLUDED.notice_unit, reminder_days = EXCLUDED.reminder_days,
    note = EXCLUDED.note, updated_at = now(),
    status = CASE WHEN contract_terms.status = 'ended' AND (EXCLUDED.end_date IS NULL OR EXCLUDED.end_date >= current_date) THEN 'active' ELSE contract_terms.status END`,
		a.TenantID, id, start, end, in.RenewalMonths, in.NoticePeriod, in.NoticeUnit, in.ReminderDays, in.Note); err != nil {
		return nil, err
	}
	_ = database.Audit(ctx, tx, a, "contract.terms_saved", "document", id)
	return GetContractTerms(ctx, tx, a, id)
}

func DeleteContractTerms(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (*ContractTerms, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM contract_terms WHERE tenant_id = $1 AND document_id = $2`, a.TenantID, id); err != nil {
		return nil, err
	}
	return nil, nil
}

// CancelContract hält fest, dass der Vertrag gekündigt ist: Er verlängert sich nicht mehr und
// endet mit der laufenden Periode. Mit cancel=false wird die Kündigung zurückgenommen.
func CancelContract(cancel bool) func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (*ContractTerms, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (*ContractTerms, error) {
		from, to := "active", "cancelled"
		if !cancel {
			from, to = "cancelled", "active"
		}
		tag, err := tx.Exec(ctx, `
UPDATE contract_terms SET status = $4, cancelled_at = CASE WHEN $4 = 'cancelled' THEN now() END, updated_at = now()
WHERE tenant_id = $1 AND document_id = $2 AND status = $3`, a.TenantID, id, from, to)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, customers.ValidationError{"status": "Der Vertrag ist nicht " + map[bool]string{true: "aktiv", false: "gekündigt"}[cancel] + "."}
		}
		_ = database.Audit(ctx, tx, a, "contract."+to, "document", id)
		return GetContractTerms(ctx, tx, a, id)
	}
}

// ListContractTerms liefert laufende Verträge mit Laufzeitende, nach Kündigungsfrist sortiert.
func ListContractTerms(ctx context.Context, tx pgx.Tx, a database.Actor) ([]ContractTerms, error) {
	rows, err := tx.Query(ctx, selectTerms+` AND t.status <> 'ended' AND d.archived_at IS NULL ORDER BY t.end_date NULLS LAST, d.name`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanTerms)
	if items == nil {
		items = []ContractTerms{}
	}
	return items, err
}

func germanDate(t time.Time) string { return t.Format("02.01.2006") }

// ContractDeadlines erinnert vor Ablauf der Kündigungsfrist, verlängert Verträge ohne Kündigung
// automatisch und beendet gekündigte oder befristete Verträge. Läuft stündlich im Worker.
func ContractDeadlines(ctx context.Context, tx pgx.Tx, a database.Actor, now time.Time) error {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	rows, err := tx.Query(ctx, selectTerms+` AND t.status IN ('active', 'cancelled') AND t.end_date IS NOT NULL`, a.TenantID)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanTerms)
	if err != nil {
		return err
	}
	for _, t := range items {
		end, _ := time.Parse(time.DateOnly, *t.EndDate)
		href := "/documents/" + t.DocumentID.String()
		name := t.Document
		if t.Customer != "" {
			name += " (" + t.Customer + ")"
		}
		if end.Before(today) {
			if t.Status == "active" && t.RenewalMonths > 0 {
				next := end
				for next.Before(today) {
					next = addMonths(next, t.RenewalMonths)
				}
				if _, err := tx.Exec(ctx, `UPDATE contract_terms SET end_date = $3, updated_at = now() WHERE tenant_id = $1 AND document_id = $2`,
					a.TenantID, t.DocumentID, next); err != nil {
					return err
				}
				if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "contract.renewed:"+t.DocumentID.String()+":"+next.Format(time.DateOnly),
					"contract.renewed", "Vertrag verlängert: "+t.Document,
					fmt.Sprintf("%s läuft jetzt bis %s.", name, germanDate(next)), href); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE contract_terms SET status = 'ended', updated_at = now() WHERE tenant_id = $1 AND document_id = $2`,
				a.TenantID, t.DocumentID); err != nil {
				return err
			}
			if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "contract.ended:"+t.DocumentID.String()+":"+*t.EndDate,
				"contract.ended", "Vertrag beendet: "+t.Document, fmt.Sprintf("%s ist am %s ausgelaufen.", name, germanDate(end)), href); err != nil {
				return err
			}
			continue
		}
		if t.Status != "active" {
			continue
		}
		deadline := noticeDeadline(end, t.NoticePeriod, t.NoticeUnit)
		if today.After(deadline) || today.Before(deadline.AddDate(0, 0, -t.ReminderDays)) {
			continue
		}
		var title, body string
		if t.RenewalMonths > 0 {
			title = "Kündigungsfrist läuft ab: " + t.Document
			body = fmt.Sprintf("%s ist bis %s kündbar, sonst verlängert er sich um %d %s bis %s.", name, germanDate(deadline),
				t.RenewalMonths, map[bool]string{true: "Monat", false: "Monate"}[t.RenewalMonths == 1], germanDate(addMonths(end, t.RenewalMonths)))
		} else {
			title = "Vertrag läuft aus: " + t.Document
			body = fmt.Sprintf("%s endet am %s.", name, germanDate(end))
		}
		if _, err := database.NotifyStaffOnce(ctx, tx, a.TenantID, "contract.notice:"+t.DocumentID.String()+":"+*t.EndDate,
			"contract.notice", title, body, href); err != nil {
			return err
		}
	}
	return nil
}
