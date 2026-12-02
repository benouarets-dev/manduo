// Package projects verwaltet Projekte, Aufgaben und Zeiten.
package projects

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrCompleted       = errors.New("project is completed")
	ErrRunning         = errors.New("a timer is already running")
	ErrArchived        = errors.New("project is archived")
	ErrNotAccepted     = errors.New("quote is not accepted")
	ErrExists          = errors.New("project already exists")
	ErrNoTimer         = errors.New("no timer is running")
	ErrTimerChanged    = errors.New("the requested timer is not running")
	ErrMemberRefExists = errors.New("employee number or external reference already exists")
)

// billable rundet jeden Eintrag auf angefangene 15 Minuten auf. Nur dieser Wert verlässt den
// Auftragnehmer, nie Beginn und Ende.
const billable = `(ceil(extract(epoch FROM e.ended_at - e.started_at) / 900) * 15)::bigint`

type Input struct {
	CustomerID uuid.UUID `json:"customerId"`
	Title      string    `json:"title"`
	Billing    string    `json:"billing"`
	// ExternalQuoteID verknüpft ein Angebot aus sevDesk desselben Kunden.
	ExternalQuoteID *uuid.UUID `json:"externalQuoteId"`
}

type UpdateInput struct {
	Title           string     `json:"title"`
	ExternalQuoteID *uuid.UUID `json:"externalQuoteId"`
	BudgetMinutes   *int       `json:"budgetMinutes"`
	BudgetCents     *int64     `json:"budgetCents"`
}

type Project struct {
	ID uuid.UUID `json:"id"`
	Input
	Customer string     `json:"customer"`
	Number   string     `json:"number"`
	Status   string     `json:"status"`
	OrderID  *uuid.UUID `json:"orderId"`
	Order    *string    `json:"order"`
	QuoteID  *uuid.UUID `json:"quoteId"`
	// ExternalQuote ist die Nummer des verknüpften Angebots.
	ExternalQuote *string    `json:"externalQuote"`
	CreatedAt     time.Time  `json:"createdAt"`
	ArchivedAt    *time.Time `json:"archivedAt"`
	// RetainedUntil: bis dahin ist das Projekt aufzubewahren.
	RetainedUntil *string `json:"retainedUntil"`
	// Seconds sind die genauen Zeiten; im Portal immer null.
	Seconds *int64 `json:"seconds"`
	// BillableMinutes ist bei Festpreis im Portal null.
	BillableMinutes *int64 `json:"billableMinutes"`
	BudgetMinutes   *int   `json:"budgetMinutes"`
	BudgetCents     *int64 `json:"budgetCents"`
}

type TaskInput struct {
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Status        string     `json:"status"`
	Priority      string     `json:"priority"`
	DueDate       *string    `json:"dueDate"`
	AssigneeID    *uuid.UUID `json:"assigneeId"`
	Public        bool       `json:"public"`
	BoardColumnID *uuid.UUID `json:"boardColumnId"`
}

type Task struct {
	ID uuid.UUID `json:"id"`
	TaskInput
	Number   int     `json:"number"`
	Assignee *string `json:"assignee"`
	Version  int     `json:"version"`
}

// MoveInput: neue Spalte und die Aufgabe, vor der eingefügt wird; ohne Angabe am Ende.
type MoveInput struct {
	Status        string     `json:"status"`
	Before        *uuid.UUID `json:"before"`
	BoardColumnID *uuid.UUID `json:"boardColumnId"`
}

type EntryInput struct {
	TaskID      *uuid.UUID `json:"taskId"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     time.Time  `json:"endedAt"`
	Description string     `json:"description"`
	Billable    *bool      `json:"billable,omitempty"`
	ExtraWork   *bool      `json:"extraWork,omitempty"`
}

type Entry struct {
	ID              uuid.UUID  `json:"id"`
	ProjectID       uuid.UUID  `json:"projectId"`
	Project         string     `json:"project"`
	TaskID          *uuid.UUID `json:"taskId"`
	Task            *string    `json:"task"`
	User            string     `json:"user"`
	Own             bool       `json:"own"`
	StartedAt       time.Time  `json:"startedAt"`
	EndedAt         *time.Time `json:"endedAt"`
	Seconds         *int64     `json:"seconds"`
	BillableMinutes *int64     `json:"billableMinutes"`
	Billable        bool       `json:"billable"`
	ExtraWork       bool       `json:"extraWork"`
	InvoiceID       *uuid.UUID `json:"invoiceId"`
	Description     string     `json:"description"`
	// Invoiced: abgerechnet und damit gesperrt.
	Invoiced bool `json:"invoiced"`
	Version  int  `json:"version"`
}

// CustomerEntry ist alles, was ein Kunde von einer Zeit sieht.
type CustomerEntry struct {
	ID              uuid.UUID `json:"id"`
	Date            string    `json:"date"`
	Description     string    `json:"description"`
	BillableMinutes int64     `json:"billableMinutes"`
}

type Timer struct {
	Entry *Entry `json:"entry"`
}

type TimerInput struct {
	TaskID      *uuid.UUID `json:"taskId"`
	Description string     `json:"description"`
	Billable    *bool      `json:"billable,omitempty"`
	ExtraWork   *bool      `json:"extraWork,omitempty"`
}

type StopTimerInput struct {
	EntryID     *uuid.UUID `json:"entryId,omitempty"`
	Description *string    `json:"description,omitempty"`
	Billable    *bool      `json:"billable,omitempty"`
	ExtraWork   *bool      `json:"extraWork,omitempty"`
}

func text(v customers.ValidationError, field string, value *string, limit int, required bool) {
	*value = strings.TrimSpace(*value)
	if required && *value == "" {
		v[field] = "Pflichtfeld."
	} else if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
		v[field] = "Der Text ist zu lang oder ungültig."
	}
}

func checked(v customers.ValidationError) error {
	if len(v) > 0 {
		return v
	}
	return nil
}

// selectProject blendet Zeiten je nach Sicht aus; die Policy auf time_entries sichert das zusätzlich.
func selectProject(a database.Actor) string {
	seconds, minutes, retained := `t.seconds`, `t.minutes`, `project_retained_until(p.id)::text`
	if a.IsPortal() {
		retained = `NULL::text`
		seconds, minutes = `NULL::bigint`, `CASE WHEN p.billing = 'hourly' THEN t.minutes END`
	}
	return `
SELECT p.id, p.customer_id, p.title, p.billing, c.display_name, p.number, p.status, p.order_id, o.number, o.quote_id, p.external_quote_id, x.number, p.created_at, p.archived_at, ` + retained + `, ` + seconds + `, ` + minutes + `, p.budget_minutes, p.budget_cents
FROM projects p
JOIN customers c ON c.tenant_id = p.tenant_id AND c.id = p.customer_id
LEFT JOIN orders o ON o.tenant_id = p.tenant_id AND o.id = p.order_id
LEFT JOIN invoices x ON x.tenant_id = p.tenant_id AND x.id = p.external_quote_id
CROSS JOIN LATERAL (
  SELECT coalesce(sum(extract(epoch FROM e.ended_at - e.started_at)), 0)::bigint AS seconds,
         coalesce(sum(CASE WHEN e.billable THEN ` + billable + ` ELSE 0 END), 0)::bigint AS minutes
  FROM time_entries e WHERE e.tenant_id = p.tenant_id AND e.project_id = p.id AND e.ended_at IS NOT NULL AND e.deleted_at IS NULL) t
WHERE p.tenant_id = $1 AND (c.source = 'sevdesk' OR NOT app_managed()) `
}

func scanProject(row pgx.CollectableRow) (p Project, err error) {
	err = row.Scan(&p.ID, &p.CustomerID, &p.Title, &p.Billing, &p.Customer, &p.Number, &p.Status, &p.OrderID, &p.Order, &p.QuoteID, &p.ExternalQuoteID, &p.ExternalQuote, &p.CreatedAt, &p.ArchivedAt, &p.RetainedUntil, &p.Seconds, &p.BillableMinutes, &p.BudgetMinutes, &p.BudgetCents)
	return p, err
}

func List(ctx context.Context, tx pgx.Tx, a database.Actor, p database.Paging) (database.List[Project], error) {
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectProject(a), After: "p.id < $%d", Order: "p.id DESC",
		Search:   []string{"p.number", "p.title", "c.display_name", "coalesce(x.number, '')"},
		Filters:  map[string]string{"status": "p.status", "billing": "p.billing", "customer": "p.customer_id::text", "archived": "(p.archived_at IS NOT NULL)::text"},
		Defaults: map[string]string{"archived": "false"},
	},
		[]any{a.TenantID}, scanProject, func(x Project) uuid.UUID { return x.ID })
}

func one[T any](rows pgx.Rows, err error, scan pgx.RowToFunc[T]) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return out, err
}

func Get(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, error) {
	rows, err := tx.Query(ctx, selectProject(a)+`AND p.id = $2`, a.TenantID, id)
	return one(rows, err, scanProject)
}

// Insert legt ein Projekt mit optionaler Auftragsverknüpfung an.
func Insert(ctx context.Context, tx pgx.Tx, a database.Actor, in Input, order *uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	number, err := database.Number(ctx, tx, a, "PR")
	if err != nil {
		return id, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO projects (tenant_id, customer_id, order_id, number, title, billing, external_quote_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		a.TenantID, in.CustomerID, order, number, in.Title, in.Billing, in.ExternalQuoteID).Scan(&id)
	if err != nil {
		return id, linkError(err)
	}
	return id, database.Audit(ctx, tx, a, "project.created", "project", id)
}

type QuoteInput struct {
	Title   string `json:"title"`
	Billing string `json:"billing"`
}

// CreateFromQuote legt das Projekt zu einem angenommenen Angebot aus sevDesk an, höchstens eines.
func CreateFromQuote(ctx context.Context, tx pgx.Tx, a database.Actor, quote uuid.UUID, in QuoteInput) (Project, error) {
	var customer uuid.UUID
	var accepted bool
	err := tx.QueryRow(ctx, `SELECT i.customer_id, i.status IN ('accepted', 'partially_invoiced', 'invoiced') OR i.status = 'open' AND EXISTS (
  SELECT 1 FROM external_decisions d WHERE d.tenant_id = i.tenant_id AND d.invoice_id = i.id AND d.accepted AND d.transfer <> 'rejected' AND d.revision = quote_revision(i.content_hash, i.items))
FROM invoices i WHERE i.tenant_id = $1 AND i.id = $2 AND i.kind = 'quote' AND i.removed_at IS NULL`, a.TenantID, quote).Scan(&customer, &accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, customers.ErrNotFound
	} else if err != nil {
		return Project{}, err
	}
	if !accepted {
		return Project{}, ErrNotAccepted
	}
	return Create(ctx, tx, a, Input{CustomerID: customer, Title: in.Title, Billing: in.Billing, ExternalQuoteID: &quote})
}

func linkError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && strings.Contains(pgErr.ConstraintName, "external_quote_id") && pgErr.Code == "23505" {
		return ErrExists
	}
	return err
}

// checkQuote lässt nur sichtbare Angebote desselben Kunden zu.
func checkQuote(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, quote *uuid.UUID) error {
	if quote == nil {
		return nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE tenant_id = $1 AND customer_id = $2 AND id = $3 AND kind = 'quote' AND removed_at IS NULL)`, a.TenantID, customer, quote).Scan(&ok)
	if err == nil && !ok {
		err = customers.ValidationError{"externalQuoteId": "Das Angebot gehört nicht zu diesem Kunden."}
	}
	return err
}

// Update ändert Titel und Verknüpfung. Die Abrechnungsart bleibt, weil sie bestimmt, was der Kunde sieht.
func Update(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in UpdateInput) (Project, error) {
	v := customers.ValidationError{}
	text(v, "title", &in.Title, 200, true)
	if err := checked(v); err != nil {
		return Project{}, err
	}
	p, err := lock(ctx, tx, a, id)
	if err != nil {
		return p, err
	}
	if p.ArchivedAt != nil {
		return p, ErrArchived
	}
	if err := checkQuote(ctx, tx, a, p.CustomerID, in.ExternalQuoteID); err != nil {
		return p, err
	}
	if p.ExternalQuoteID != nil && (in.ExternalQuoteID == nil || *in.ExternalQuoteID != *p.ExternalQuoteID) {
		var invoiced bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_drafts WHERE tenant_id = $1 AND project_id = $2 AND kind = 'fixed' AND status IN ('pending', 'created'))`, a.TenantID, id).Scan(&invoiced); err != nil {
			return p, err
		}
		if invoiced {
			return p, customers.ValidationError{"externalQuoteId": "Zu diesem Angebot gibt es bereits eine Rechnung."}
		}
	}
	if in.BudgetMinutes != nil && *in.BudgetMinutes <= 0 {
		return p, customers.ValidationError{"budgetMinutes": "Muss größer als 0 sein."}
	}
	if in.BudgetCents != nil && *in.BudgetCents <= 0 {
		return p, customers.ValidationError{"budgetCents": "Muss größer als 0 sein."}
	}
	if _, err := tx.Exec(ctx, `UPDATE projects SET title = $3, external_quote_id = $4, budget_minutes = $5, budget_cents = $6 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Title, in.ExternalQuoteID, in.BudgetMinutes, in.BudgetCents); err != nil {
		return p, linkError(err)
	}
	if err := database.Audit(ctx, tx, a, "project.updated", "project", id); err != nil {
		return p, err
	}
	return Get(ctx, tx, a, id)
}

func Create(ctx context.Context, tx pgx.Tx, a database.Actor, in Input) (Project, error) {
	v := customers.ValidationError{}
	text(v, "title", &in.Title, 200, true)
	if in.Billing != "fixed" && in.Billing != "hourly" {
		v["billing"] = "Erlaubt sind fixed und hourly."
	}
	if err := checked(v); err != nil {
		return Project{}, err
	}
	if _, err := customers.Lock(ctx, tx, a, in.CustomerID); errors.Is(err, customers.ErrNotFound) {
		return Project{}, customers.ValidationError{"customerId": "Unbekannter Kunde."}
	} else if err != nil {
		return Project{}, err
	}
	if err := checkQuote(ctx, tx, a, in.CustomerID, in.ExternalQuoteID); err != nil {
		return Project{}, err
	}
	id, err := Insert(ctx, tx, a, in, nil)
	if err != nil {
		return Project{}, err
	}
	return Get(ctx, tx, a, id)
}

// SetStatus schließt ein Projekt ab oder öffnet es wieder. Laufende Zeiten verhindern den Abschluss.
func SetStatus(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status string) (Project, error) {
	p, err := lock(ctx, tx, a, id)
	if err != nil {
		return p, err
	}
	if p.ArchivedAt != nil {
		return p, ErrArchived
	}
	if status == "completed" {
		var running bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM time_entries WHERE tenant_id = $1 AND project_id = $2 AND ended_at IS NULL AND deleted_at IS NULL)`, a.TenantID, id).Scan(&running); err != nil {
			return p, err
		}
		if running {
			return p, ErrRunning
		}
	}
	if p.Status != status {
		if _, err := tx.Exec(ctx, `UPDATE projects SET status = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status); err != nil {
			return p, err
		}
		if err := database.Audit(ctx, tx, a, "project."+status, "project", id); err != nil {
			return p, err
		}
	}
	return Get(ctx, tx, a, id)
}

// Archive blendet ein Projekt aus und sperrt es. Laufende Zeiten verhindern das.
func Archive(archived bool) func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (Project, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, error) {
		p, err := lock(ctx, tx, a, id)
		if err != nil {
			return p, err
		}
		var running bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM time_entries WHERE tenant_id = $1 AND project_id = $2 AND ended_at IS NULL AND deleted_at IS NULL)`, a.TenantID, id).Scan(&running); err != nil {
			return p, err
		}
		if archived && running {
			return p, ErrRunning
		}
		if _, err := tx.Exec(ctx, `UPDATE projects SET archived_at = CASE WHEN $3 THEN now() END WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, archived); err != nil {
			return p, err
		}
		action := "project.restored"
		if archived {
			action = "project.archived"
		}
		if err := database.Audit(ctx, tx, a, action, "project", id); err != nil {
			return p, err
		}
		return Get(ctx, tx, a, id)
	}
}

func lock(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM projects WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id); err != nil {
		return Project{}, err
	}
	return Get(ctx, tx, a, id)
}

func lockOpen(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Project, error) {
	p, err := lock(ctx, tx, a, id)
	if err == nil && p.ArchivedAt != nil {
		return p, ErrArchived
	}
	if err == nil && p.Status != "open" {
		err = ErrCompleted
	}
	return p, err
}

func scanTask(row pgx.CollectableRow) (t Task, err error) {
	err = row.Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.DueDate, &t.AssigneeID, &t.Public, &t.Number, &t.Assignee, &t.Version, &t.BoardColumnID)
	return t, err
}

// Beschreibung und Zuständigkeit bleiben intern.
const selectTask = `
SELECT t.id, t.title, CASE WHEN app_customer_id() IS NULL THEN t.description ELSE '' END, t.status, t.priority, to_char(t.due_date, 'YYYY-MM-DD'),
       CASE WHEN app_customer_id() IS NULL THEN t.assignee_id END, t.public, t.number, u.display_name, t.version,
       CASE WHEN app_customer_id() IS NULL THEN t.board_column_id END
FROM project_tasks t LEFT JOIN users u ON u.id = t.assignee_id AND app_customer_id() IS NULL
WHERE t.tenant_id = $1 AND t.project_id = $2 `

const taskOrder = "array_position(ARRAY['todo', 'doing', 'review', 'done'], t.status), t.board_column_id NULLS FIRST, t.position, t.id"

func ListTasks(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, p database.Paging) (database.List[Task], error) {
	if _, err := Get(ctx, tx, a, project); err != nil {
		return database.List[Task]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectTask, Order: taskOrder,
		Search: []string{"t.title"}, Filters: map[string]string{"status": "t.status"}}, []any{a.TenantID, project}, scanTask, nil)
}

// Board liefert alle Aufgaben in Spaltenreihenfolge.
func Board(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID) (BoardData, error) {
	var board BoardData
	if _, err := Get(ctx, tx, a, project); err != nil {
		return board, err
	}
	// Aufgaben und Spalten müssen zum gleichen Stand gehören.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM projects WHERE tenant_id = $1 AND id = $2 FOR SHARE`, a.TenantID, project); err != nil {
		return board, err
	}
	rows, err := tx.Query(ctx, selectTask+`ORDER BY `+taskOrder, a.TenantID, project)
	if err != nil {
		return board, err
	}
	board.Items, err = pgx.CollectRows(rows, scanTask)
	if err != nil {
		return board, err
	}
	board.Columns, err = boardColumns(ctx, tx, a, project)
	return board, err
}

func getTask(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) (Task, error) {
	rows, err := tx.Query(ctx, selectTask+`AND t.id = $3`, a.TenantID, project, id)
	return one(rows, err, scanTask)
}

func validStatus(s string) bool { return s == "todo" || s == "doing" || s == "review" || s == "done" }

func (in *TaskInput) validate() error {
	v := customers.ValidationError{}
	text(v, "title", &in.Title, 200, true)
	text(v, "description", &in.Description, 5000, false)
	if in.Status == "" {
		in.Status = "todo"
	}
	if !validStatus(in.Status) {
		v["status"] = "Unbekannter Status."
	}
	if in.Priority == "" {
		in.Priority = "medium"
	}
	if in.Priority != "low" && in.Priority != "medium" && in.Priority != "high" {
		v["priority"] = "Unbekannte Priorität."
	}
	if in.DueDate != nil {
		if d, err := time.Parse(time.DateOnly, *in.DueDate); err != nil || d.Year() < 2000 || d.Year() > 2200 {
			v["dueDate"] = "Bitte ein Datum angeben."
		}
	}
	return checked(v)
}

func assigneeError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && strings.Contains(pgErr.ConstraintName, "assignee") {
		return customers.ValidationError{"assigneeId": "Diese Person gehört nicht zum Team."}
	}
	return err
}

// end ist die Position hinter der letzten Aufgabe einer Spalte.
const end = `(SELECT coalesce(max(position), 0) + 1 FROM project_tasks WHERE tenant_id = $1 AND project_id = $2 AND status = $3 AND board_column_id IS NOT DISTINCT FROM $11)`

func CreateTask(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, in TaskInput) (Task, error) {
	if err := in.validate(); err != nil {
		return Task{}, err
	}
	// Die Sperre des Projekts macht Nummer und Position eindeutig.
	p, err := lockOpen(ctx, tx, a, project)
	if err != nil {
		return Task{}, err
	}
	if err := checkBoardColumn(ctx, tx, a, project, in.Status, in.BoardColumnID); err != nil {
		return Task{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
INSERT INTO project_tasks (tenant_id, project_id, status, customer_id, title, description, priority, due_date, assignee_id, public, number, position, board_column_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::text::date, $9, $10, (SELECT coalesce(max(number), 0) + 1 FROM project_tasks WHERE tenant_id = $1 AND project_id = $2), `+end+`, $11) RETURNING id`,
		a.TenantID, project, in.Status, p.CustomerID, in.Title, in.Description, in.Priority, in.DueDate, in.AssigneeID, in.Public, in.BoardColumnID).Scan(&id)
	if err != nil {
		return Task{}, assigneeError(err)
	}
	if err := database.Audit(ctx, tx, a, "task.created", "task", id); err != nil {
		return Task{}, err
	}
	return getTask(ctx, tx, a, project, id)
}

func UpdateTask(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID, version int, in TaskInput) (Task, error) {
	if err := in.validate(); err != nil {
		return Task{}, err
	}
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return Task{}, err
	}
	current, err := getTask(ctx, tx, a, project, id)
	if err != nil {
		return Task{}, err
	}
	if current.Version != version {
		return Task{}, customers.ErrStale
	}
	if in.BoardColumnID == nil && in.Status == current.Status {
		in.BoardColumnID = current.BoardColumnID
	}
	if err := checkBoardColumn(ctx, tx, a, project, in.Status, in.BoardColumnID); err != nil {
		return Task{}, err
	}
	_, err = tx.Exec(ctx, `
UPDATE project_tasks SET title = $5, description = $6, priority = $7, due_date = $8::text::date, assignee_id = $9, public = $10, version = version + 1,
  position = CASE WHEN status = $3 AND board_column_id IS NOT DISTINCT FROM $11 THEN position ELSE `+end+` END,
  status = $3, board_column_id = $11
WHERE tenant_id = $1 AND project_id = $2 AND id = $4`,
		a.TenantID, project, in.Status, id, in.Title, in.Description, in.Priority, in.DueDate, in.AssigneeID, in.Public, in.BoardColumnID)
	if err != nil {
		return Task{}, assigneeError(err)
	}
	if err := database.Audit(ctx, tx, a, "task.updated", "task", id); err != nil {
		return Task{}, err
	}
	return getTask(ctx, tx, a, project, id)
}

// MoveTask verschiebt eine Aufgabe auf dem Board und nummeriert die Zielspalte neu.
func MoveTask(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID, in MoveInput) (Task, error) {
	if !validStatus(in.Status) {
		return Task{}, customers.ValidationError{"status": "Unbekannter Status."}
	}
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return Task{}, err
	}
	current, err := getTask(ctx, tx, a, project, id)
	if err != nil {
		return Task{}, err
	}
	if err := checkBoardColumn(ctx, tx, a, project, in.Status, in.BoardColumnID); err != nil {
		return Task{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM project_tasks WHERE tenant_id = $1 AND project_id = $2 AND status = $3 AND id <> $4 AND board_column_id IS NOT DISTINCT FROM $5 ORDER BY position, id`, a.TenantID, project, in.Status, id, in.BoardColumnID)
	if err != nil {
		return Task{}, err
	}
	column, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return Task{}, err
	}
	index := len(column)
	if in.Before != nil {
		// Inzwischen verschoben: dann ans Ende.
		if found := slices.Index(column, *in.Before); found >= 0 {
			index = found
		}
	}
	column = slices.Insert(column, index, id)
	if _, err := tx.Exec(ctx, `UPDATE project_tasks t SET position = o.position, status = $3, board_column_id = $5 FROM unnest($4::uuid[]) WITH ORDINALITY o (id, position) WHERE t.tenant_id = $1 AND t.project_id = $2 AND t.id = o.id`, a.TenantID, project, in.Status, column, in.BoardColumnID); err != nil {
		return Task{}, err
	}
	if current.Status != in.Status || !sameBoardColumn(current.BoardColumnID, in.BoardColumnID) {
		if _, err := tx.Exec(ctx, `UPDATE project_tasks SET version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
			return Task{}, err
		}
		if err := database.Audit(ctx, tx, a, "task.moved", "task", id); err != nil {
			return Task{}, err
		}
	}
	return getTask(ctx, tx, a, project, id)
}

type Member struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	EmployeeNumber int       `json:"employeeNumber"`
	ExternalRef    string    `json:"externalRef"`
}

type MemberRefInput struct {
	EmployeeNumber int    `json:"employeeNumber"`
	ExternalRef    string `json:"externalRef"`
}

// Members sind die Mitarbeiter, denen Aufgaben zugewiesen werden können.
func Members(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Member, error) {
	rows, err := tx.Query(ctx, `
SELECT u.id, u.display_name, u.email, m.role::text, m.employee_number, m.external_ref
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = $1 AND m.role <> 'readonly'
ORDER BY u.display_name, u.id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
}

// AllMembers liefert alle Mitarbeiter eines Mandanten inkl. Mitarbeiternummer und externem Zeichen (z. B. BB-1000).
func AllMembers(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Member, error) {
	rows, err := tx.Query(ctx, `
SELECT u.id, u.display_name, u.email, m.role::text, m.employee_number, m.external_ref
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = $1
ORDER BY m.employee_number ASC, u.display_name ASC, u.id ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
}

// UpdateMemberRef ändert Mitarbeiternummer und externes Zeichen (z. B. BB-1000) eines Mitarbeiters.
// Ein leeres ExternalRef lässt den Trigger das Zeichen automatisch aus Initialen + Mitarbeiternummer neu bilden.
func UpdateMemberRef(ctx context.Context, tx pgx.Tx, a database.Actor, userID uuid.UUID, in MemberRefInput) (Member, error) {
	v := customers.ValidationError{}
	if in.EmployeeNumber < 1 || in.EmployeeNumber > 9_999_999 {
		v["employeeNumber"] = "Bitte eine gültige Mitarbeiternummer (ab 1) angeben."
	}
	ref := strings.ToUpper(strings.TrimSpace(in.ExternalRef))
	if utf8.RuneCountInString(ref) > 32 {
		v["externalRef"] = "Das externe Zeichen darf höchstens 32 Zeichen lang sein."
	}
	for _, r := range ref {
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '/') {
			v["externalRef"] = "Erlaubt sind Buchstaben (A–Z), Ziffern sowie -, _, . und /."
			break
		}
	}
	if err := checked(v); err != nil {
		return Member{}, err
	}

	tag, err := tx.Exec(ctx, `
UPDATE memberships
SET employee_number = $3,
    external_ref = $4
WHERE tenant_id = $1 AND user_id = $2`, a.TenantID, userID, in.EmployeeNumber, ref)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Member{}, ErrMemberRefExists
		}
		return Member{}, err
	}
	if tag.RowsAffected() == 0 {
		return Member{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "member.external_ref_updated", "membership", userID); err != nil {
		return Member{}, err
	}
	rows, err := tx.Query(ctx, `
SELECT u.id, u.display_name, u.email, m.role::text, m.employee_number, m.external_ref
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = $1 AND m.user_id = $2`, a.TenantID, userID)
	return one(rows, err, pgx.RowToStructByPos[Member])
}

const selectEntry = `
SELECT e.id, e.project_id, p.title, e.task_id, k.title, u.display_name, e.user_id = $2, e.started_at, e.ended_at,
       extract(epoch FROM e.ended_at - e.started_at)::bigint,
       CASE WHEN e.ended_at IS NULL THEN NULL WHEN e.billable THEN ` + billable + ` ELSE 0 END,
       e.billable, e.extra_work, e.invoice_id, e.description, (e.draft_id IS NOT NULL OR e.invoice_id IS NOT NULL), e.version
FROM time_entries e
JOIN projects p ON p.tenant_id = e.tenant_id AND p.id = e.project_id
JOIN users u ON u.id = e.user_id
LEFT JOIN project_tasks k ON k.tenant_id = e.tenant_id AND k.id = e.task_id
WHERE e.tenant_id = $1 AND e.deleted_at IS NULL `

func scanEntry(row pgx.CollectableRow) (e Entry, err error) {
	err = row.Scan(&e.ID, &e.ProjectID, &e.Project, &e.TaskID, &e.Task, &e.User, &e.Own, &e.StartedAt, &e.EndedAt, &e.Seconds, &e.BillableMinutes, &e.Billable, &e.ExtraWork, &e.InvoiceID, &e.Description, &e.Invoiced, &e.Version)
	return e, err
}

// resolveWorkFlags führt billable und extraWork konsistent zusammen (eine Zusatzleistung ist immer abrechenbar).
func resolveWorkFlags(billableIn, extraIn *bool, defaultBillable, defaultExtra bool) (bool, bool, error) {
	if billableIn != nil && !*billableIn && extraIn != nil && *extraIn {
		return false, false, customers.ValidationError{"extraWork": "Eine Zusatzleistung muss abrechenbar sein."}
	}
	isBillable := defaultBillable
	isExtra := defaultExtra
	if billableIn != nil {
		isBillable = *billableIn
		if !isBillable {
			isExtra = false
		}
	}
	if extraIn != nil {
		isExtra = *extraIn
		if isExtra {
			isBillable = true
		}
	}
	return isBillable, isExtra, nil
}

func ListEntries(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, p database.Paging) (database.List[Entry], error) {
	if _, err := Get(ctx, tx, a, project); err != nil {
		return database.List[Entry]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{Select: selectEntry + `AND e.project_id = $3`, Order: "e.started_at DESC, e.id DESC",
		Search:  []string{"e.description", "u.display_name", "coalesce(k.title, '')"},
		Filters: map[string]string{"user": "e.user_id::text", "invoiced": "(e.draft_id IS NOT NULL OR e.invoice_id IS NOT NULL)::text", "task": "e.task_id::text", "extra": "e.extra_work::text"},
	},
		[]any{a.TenantID, a.UserID, project}, scanEntry, nil)
}

// ListCustomerEntries ist der Leistungsnachweis im Portal, nur bei Stundenabrechnung.
func ListCustomerEntries(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, p database.Paging) (database.List[CustomerEntry], error) {
	current, err := Get(ctx, tx, a, project)
	if err != nil {
		return database.List[CustomerEntry]{}, err
	}
	if current.Billing != "hourly" {
		return database.List[CustomerEntry]{}, customers.ErrNotFound
	}
	// Sortiert wird nach Tag und Kennung: die Reihenfolge verrät keine Uhrzeiten genauer als nötig.
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select: `
SELECT e.id, to_char(e.started_at AT TIME ZONE 'Europe/Berlin', 'YYYY-MM-DD') AS day, e.description, ` + billable + `
FROM time_entries e WHERE e.tenant_id = $1 AND e.project_id = $2 AND e.ended_at IS NOT NULL AND e.deleted_at IS NULL AND e.billable`,
		Order:  "day DESC, e.id DESC",
		Search: []string{"e.description"},
	}, []any{a.TenantID, project}, func(row pgx.CollectableRow) (e CustomerEntry, err error) {
		err = row.Scan(&e.ID, &e.Date, &e.Description, &e.BillableMinutes)
		return e, err
	}, nil)
}

func getEntry(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Entry, error) {
	rows, err := tx.Query(ctx, selectEntry+`AND e.id = $3`, a.TenantID, a.UserID, id)
	return one(rows, err, scanEntry)
}

func (in *EntryInput) validate() error {
	v := customers.ValidationError{}
	text(v, "description", &in.Description, 1000, false)
	switch {
	case in.StartedAt.IsZero() || in.EndedAt.IsZero() || !in.EndedAt.After(in.StartedAt):
		v["endedAt"] = "Das Ende muss nach dem Beginn liegen."
	case in.EndedAt.Sub(in.StartedAt) > 24*time.Hour:
		v["endedAt"] = "Höchstens 24 Stunden je Eintrag."
	case in.EndedAt.After(time.Now().Add(time.Minute)):
		v["endedAt"] = "Das Ende darf nicht in der Zukunft liegen."
	}
	return checked(v)
}

func taskError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return customers.ValidationError{"taskId": "Unbekannte Aufgabe."}
	}
	return err
}

func CreateEntry(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, in EntryInput) (Entry, error) {
	if err := in.validate(); err != nil {
		return Entry{}, err
	}
	isBillable, isExtra, err := resolveWorkFlags(in.Billable, in.ExtraWork, true, false)
	if err != nil {
		return Entry{}, err
	}
	p, err := lockOpen(ctx, tx, a, project)
	if err != nil {
		return Entry{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO time_entries (tenant_id, customer_id, project_id, task_id, user_id, started_at, ended_at, description, billable, extra_work) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		a.TenantID, p.CustomerID, project, in.TaskID, a.UserID, in.StartedAt, in.EndedAt, in.Description, isBillable, isExtra).Scan(&id)
	if err != nil {
		return Entry{}, taskError(err)
	}
	if err := database.Audit(ctx, tx, a, "time.created", "time_entry", id); err != nil {
		return Entry{}, err
	}
	return getEntry(ctx, tx, a, id)
}

// editable lädt einen Eintrag zur Änderung: eigene, für Inhaber und Admins alle.
func editable(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) (Entry, error) {
	if _, err := lockOpen(ctx, tx, a, project); err != nil {
		return Entry{}, err
	}
	e, err := getEntry(ctx, tx, a, id)
	if err != nil {
		return e, err
	}
	if e.ProjectID != project {
		return e, customers.ErrNotFound
	}
	if e.Invoiced {
		return e, ErrInvoiced
	}
	if !e.Own && !a.Role.CanManage() {
		return e, database.ErrNoAccess
	}
	return e, nil
}

func UpdateEntry(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID, version int, in EntryInput) (Entry, error) {
	if err := in.validate(); err != nil {
		return Entry{}, err
	}
	e, err := editable(ctx, tx, a, project, id)
	if err != nil {
		return e, err
	}
	if e.EndedAt == nil {
		return e, ErrRunning
	}
	isBillable, isExtra, err := resolveWorkFlags(in.Billable, in.ExtraWork, e.Billable, e.ExtraWork)
	if err != nil {
		return e, err
	}
	tag, err := tx.Exec(ctx, `UPDATE time_entries SET task_id = $4, started_at = $5, ended_at = $6, description = $7, billable = $8, extra_work = $9, version = version + 1 WHERE tenant_id = $1 AND id = $2 AND version = $3`,
		a.TenantID, id, version, in.TaskID, in.StartedAt, in.EndedAt, in.Description, isBillable, isExtra)
	if err != nil {
		return e, taskError(err)
	}
	if tag.RowsAffected() == 0 {
		return e, customers.ErrStale
	}
	if err := database.Audit(ctx, tx, a, "time.updated", "time_entry", id); err != nil {
		return e, err
	}
	return getEntry(ctx, tx, a, id)
}

func DeleteEntry(ctx context.Context, tx pgx.Tx, a database.Actor, project, id uuid.UUID) (Entry, error) {
	e, err := editable(ctx, tx, a, project, id)
	if err != nil {
		return e, err
	}
	if _, err := tx.Exec(ctx, `UPDATE time_entries SET deleted_at = now() WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return e, err
	}
	return e, database.Audit(ctx, tx, a, "time.deleted", "time_entry", id)
}

func GetTimer(ctx context.Context, tx pgx.Tx, a database.Actor) (Timer, error) {
	rows, err := tx.Query(ctx, selectEntry+`AND e.user_id = $2 AND e.ended_at IS NULL`, a.TenantID, a.UserID)
	e, err := one(rows, err, scanEntry)
	if errors.Is(err, customers.ErrNotFound) {
		return Timer{}, nil
	} else if err != nil {
		return Timer{}, err
	}
	return Timer{&e}, nil
}

func StartTimer(ctx context.Context, tx pgx.Tx, a database.Actor, project uuid.UUID, in TimerInput) (Timer, error) {
	v := customers.ValidationError{}
	text(v, "description", &in.Description, 1000, false)
	if err := checked(v); err != nil {
		return Timer{}, err
	}
	isBillable, isExtra, err := resolveWorkFlags(in.Billable, in.ExtraWork, true, false)
	if err != nil {
		return Timer{}, err
	}
	p, err := lockOpen(ctx, tx, a, project)
	if err != nil {
		return Timer{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO time_entries (tenant_id, customer_id, project_id, task_id, user_id, started_at, description, billable, extra_work) VALUES ($1, $2, $3, $4, $5, now(), $6, $7, $8) RETURNING id`,
		a.TenantID, p.CustomerID, project, in.TaskID, a.UserID, in.Description, isBillable, isExtra).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "time_entries_running" {
		return Timer{}, ErrRunning
	} else if err != nil {
		return Timer{}, taskError(err)
	}
	if err := database.Audit(ctx, tx, a, "time.started", "time_entry", id); err != nil {
		return Timer{}, err
	}
	return GetTimer(ctx, tx, a)
}

func StopTimer(ctx context.Context, tx pgx.Tx, a database.Actor, in StopTimerInput) (Entry, error) {
	if in.Description != nil {
		v := customers.ValidationError{}
		text(v, "description", in.Description, 1000, false)
		if err := checked(v); err != nil {
			return Entry{}, err
		}
	}
	var (
		id       uuid.UUID
		curBill  bool
		curExtra bool
	)
	err := tx.QueryRow(ctx, `
SELECT id, billable, extra_work
FROM time_entries
WHERE tenant_id = $1 AND user_id = $2 AND ended_at IS NULL AND deleted_at IS NULL
  AND ($3::uuid IS NULL OR id = $3)
FOR UPDATE`, a.TenantID, a.UserID, in.EntryID).Scan(&id, &curBill, &curExtra)
	if errors.Is(err, pgx.ErrNoRows) {
		if in.EntryID != nil {
			return Entry{}, ErrTimerChanged
		}
		return Entry{}, ErrNoTimer
	} else if err != nil {
		return Entry{}, err
	}
	isBillable, isExtra, err := resolveWorkFlags(in.Billable, in.ExtraWork, curBill, curExtra)
	if err != nil {
		return Entry{}, err
	}
	// Mindestens eine Sekunde, damit Beginn und Ende sich unterscheiden.
	_, err = tx.Exec(ctx, `
UPDATE time_entries
SET ended_at = greatest(now(), started_at + interval '1 second'),
    description = coalesce($3, description),
    billable = $4,
    extra_work = $5,
    version = version + 1
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Description, isBillable, isExtra)
	if err != nil {
		return Entry{}, err
	}
	if err := database.Audit(ctx, tx, a, "time.stopped", "time_entry", id); err != nil {
		return Entry{}, err
	}
	return getEntry(ctx, tx, a, id)
}
