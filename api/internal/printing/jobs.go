package printing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

func init() {
	// pdfcpu soll keine Konfiguration im Benutzerverzeichnis anlegen.
	api.DisableConfigDir()
}

// Status eines Druckauftrags.
const (
	// JobApproval: über der Betragsgrenze des Kunden, wartet auf Freigabe (Preis ist reserviert).
	JobApproval  = "approval"
	JobQueued    = "queued"
	JobPrinting  = "printing"
	JobPrinted   = "printed"
	JobPosted    = "posted"
	JobCancelled = "cancelled"
	JobFailed    = "failed"
)

// MaxJobBytes begrenzt das hochgeladene PDF.
const MaxJobBytes = 20 << 20

var (
	// ErrJobLocked: Der Auftrag wird bereits gedruckt und kann nicht mehr storniert werden.
	ErrJobLocked = errors.New("print job already printing")
	// ErrJobTransition: Dieser Statuswechsel ist nicht erlaubt.
	ErrJobTransition = errors.New("print job transition not allowed")
	// ErrJobPriceChanged: Der berechnete Preis weicht von der Anzeige beim Kunden ab.
	ErrJobPriceChanged = errors.New("print job price changed")
)

// JobInput beschreibt einen Druckauftrag; die Datei kommt als Rumpf der Anfrage.
type JobInput struct {
	Title     string `json:"title"`
	Recipient string `json:"recipient"`
	Duplex    bool   `json:"duplex"`
	Color     bool   `json:"color"`
	Service   string `json:"service"`
	// ExpectedTotalCents ist der Preis, den der Kunde bestätigt hat (optional).
	ExpectedTotalCents *int64 `json:"expectedTotalCents"`
}

// JobEvent ist ein Eintrag im Statusverlauf.
type JobEvent struct {
	Status    string    `json:"status"`
	Source    string    `json:"source"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

// Job ist ein Druckauftrag.
type Job struct {
	ID           uuid.UUID `json:"id"`
	CustomerID   uuid.UUID `json:"customerId"`
	Customer     string    `json:"customer"`
	Title        string    `json:"title"`
	Filename     string    `json:"filename"`
	SizeBytes    int       `json:"sizeBytes"`
	HasFile      bool      `json:"hasFile"`
	Recipient    string    `json:"recipient"`
	Pages        int       `json:"pages"`
	Sheets       int       `json:"sheets"`
	Duplex       bool      `json:"duplex"`
	Color        bool      `json:"color"`
	Service      string    `json:"service"`
	Envelope     string    `json:"envelope"`
	PostalFormat string    `json:"postalFormat"`
	Size         string    `json:"size"`
	WeightG      float64   `json:"weightG"`
	TotalCents   int64     `json:"totalCents"`
	BookingName  string    `json:"bookingName"`
	BookingText  string    `json:"bookingText"`
	Status       string    `json:"status"`
	StatusNote   string    `json:"statusNote"`
	CanCancel    bool      `json:"canCancel"`
	// CanDecide: Die anfragende Person darf über die Freigabe entscheiden (nur Portal).
	CanDecide   bool       `json:"canDecide"`
	RequestedBy string     `json:"requestedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	PrintedAt   *time.Time `json:"printedAt"`
	PostedAt    *time.Time `json:"postedAt"`
	CancelledAt *time.Time `json:"cancelledAt"`
	Events      []JobEvent `json:"events"`
	// Held: nach MaxAttempts Druckfehlern angehalten, bis die Verwaltung ihn wieder freigibt.
	Held bool `json:"held"`
	// Attempts: Versuchsverlauf am Gateway (nur Verwaltung): Fehler und Umbuchungen je Drucker.
	Attempts []JobAttempt `json:"attempts"`

	requester uuid.UUID
	failures  int
}

// JobAttempt ist ein gescheiterter oder umgebuchter Druckversuch.
type JobAttempt struct {
	Gateway   string    `json:"gateway"`
	Printer   string    `json:"printer"`
	Result    string    `json:"result"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

const jobSelect = `
SELECT j.id, j.customer_id, coalesce(c.display_name, ''), j.title, j.filename, j.size_bytes, (j.content IS NOT NULL OR j.content_key IS NOT NULL),
       j.recipient, j.pages, j.sheets, j.duplex, j.color, j.service, j.envelope, j.postal_format, j.size,
       j.weight_g::float8, j.total_cents, j.booking_name, j.booking_text, j.status, j.status_note,
       j.created_at, j.printed_at, j.posted_at, j.cancelled_at,
       coalesce(u.display_name, ''), j.requested_by, j.attempts
FROM print_jobs j
LEFT JOIN customers c ON c.tenant_id = j.tenant_id AND c.id = j.customer_id
LEFT JOIN users u ON u.id = j.requested_by
WHERE j.tenant_id = $1`

func scanJob(row pgx.CollectableRow) (j Job, err error) {
	err = row.Scan(&j.ID, &j.CustomerID, &j.Customer, &j.Title, &j.Filename, &j.SizeBytes, &j.HasFile,
		&j.Recipient, &j.Pages, &j.Sheets, &j.Duplex, &j.Color, &j.Service, &j.Envelope, &j.PostalFormat, &j.Size,
		&j.WeightG, &j.TotalCents, &j.BookingName, &j.BookingText, &j.Status, &j.StatusNote,
		&j.CreatedAt, &j.PrintedAt, &j.PostedAt, &j.CancelledAt, &j.RequestedBy, &j.requester, &j.failures)
	j.CanCancel = j.Status == JobQueued || j.Status == JobApproval
	j.Events = []JobEvent{}
	j.Attempts = []JobAttempt{}
	return j, err
}

// a4 prüft eine Seite auf DIN A4 (hoch oder quer), 3 mm Toleranz.
func a4(width, height float64) bool {
	const w, h, tol = 595.28, 841.89, 8.5
	near := func(a, b float64) bool { return math.Abs(a-b) <= tol }
	return (near(width, w) && near(height, h)) || (near(width, h) && near(height, w))
}

// inspectPDF liefert die Seitenzahl und prüft, dass alle Seiten DIN A4 sind.
func inspectPDF(ctx context.Context, content []byte) (int, error) {
	v := customers.ValidationError{}
	if !bytes.HasPrefix(content, []byte("%PDF-")) {
		v["file"] = "Bitte eine PDF-Datei hochladen."
		return 0, v
	}
	conf := model.NewDefaultConfiguration()
	dims, err := api.PageDims(ctx, bytes.NewReader(content), conf)
	if err != nil || len(dims) == 0 {
		v["file"] = "Das PDF lässt sich nicht lesen. Ist es verschlüsselt oder beschädigt?"
		return 0, v
	}
	for i, d := range dims {
		if !a4(d.Width, d.Height) {
			v["file"] = fmt.Sprintf("Seite %d ist nicht im Format DIN A4.", i+1)
			return 0, v
		}
	}
	return len(dims), nil
}

func (in *JobInput) validate() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Recipient = strings.TrimSpace(strings.ReplaceAll(in.Recipient, "\r\n", "\n"))
	in.Service = strings.TrimSpace(in.Service)
	v := customers.ValidationError{}
	if utf8.RuneCountInString(in.Title) > 200 {
		v["title"] = "Höchstens 200 Zeichen."
	}
	lines := strings.Split(in.Recipient, "\n")
	if in.Recipient == "" || len(lines) < 2 || len(lines) > 6 || utf8.RuneCountInString(in.Recipient) > 500 {
		v["recipient"] = "Bitte die Empfängeranschrift mit 2 bis 6 Zeilen angeben (Name, Straße, PLZ Ort)."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

// CreateJob nimmt einen Druckauftrag aus dem Portal an: PDF prüfen, Preis berechnen und
// sofort vom Guthaben abbuchen.
func CreateJob(ctx context.Context, tx pgx.Tx, a database.Actor, in JobInput, filename string, content []byte) (Job, error) {
	if !a.IsPortal() {
		return Job{}, database.ErrNoAccess
	}
	if err := in.validate(); err != nil {
		return Job{}, err
	}
	if len(content) == 0 || len(content) > MaxJobBytes {
		return Job{}, customers.ValidationError{"file": "Bitte ein PDF mit höchstens 20 MB hochladen."}
	}
	pages, err := inspectPDF(ctx, content)
	if err != nil {
		return Job{}, err
	}
	if err := collab.ScanFile(ctx, content); err != nil {
		return Job{}, err
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = "brief.pdf"
	}
	if in.Title == "" {
		in.Title = strings.TrimSuffix(filename, ".pdf")
	}

	q, err := QuotePrint(ctx, tx, a, QuoteInput{Pages: pages, Duplex: in.Duplex, Color: in.Color, Service: in.Service})
	if err != nil {
		return Job{}, err
	}
	if in.ExpectedTotalCents != nil && *in.ExpectedTotalCents != q.TotalCents {
		return Job{}, ErrJobPriceChanged
	}
	// Freigaberegel des Kunden (wie bei Angeboten): ab der Grenze erst nach Freigabe drucken.
	rule, err := sales.GetRule(ctx, tx, a, a.CustomerID)
	if err != nil {
		return Job{}, err
	}
	status, statusNote := JobQueued, ""
	if rule.Enabled && q.TotalCents >= rule.ThresholdCents && !(canApprove(a) && rule.AllowSelf) {
		status = JobApproval
		statusNote = fmt.Sprintf("Freigabe ab %s erforderlich", euro(rule.ThresholdCents))
	}
	quoteJSON, err := json.Marshal(q)
	if err != nil {
		return Job{}, err
	}
	sum := sha256.Sum256(content)

	var id uuid.UUID
	err = withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		data, key := blobs.Offload(ctx, staff.TenantID, "print-uploads", content, "application/pdf")
		if err := tx.QueryRow(ctx, `
INSERT INTO print_jobs (tenant_id, customer_id, requested_by, title, filename, size_bytes, sha256, content, content_key, recipient,
  pages, sheets, duplex, color, service, envelope, postal_format, size, weight_g, total_cents, booking_name, booking_text, quote,
  status, status_note)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $25, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
RETURNING id`,
			staff.TenantID, a.CustomerID, a.UserID, in.Title, filename, len(content), sum[:], data, in.Recipient,
			q.Pages, q.Sheets, in.Duplex, in.Color, in.Service, q.Envelope, q.PostalFormat, q.Size, q.WeightG,
			q.TotalCents, q.InvoiceName, q.InvoiceText, quoteJSON, status, statusNote, key).Scan(&id); err != nil {
			return err
		}
		if err := addEvent(ctx, tx, staff, id, status, "portal", statusNote, a.UserID); err != nil {
			return err
		}
		if status == JobApproval {
			return database.Audit(ctx, tx, staff, "print.job_created", "print_job", id)
		}
		// Ohne verbundenes Gateway druckt die Verwaltung selbst: dann Bescheid geben.
		online, err := gatewayOnline(ctx, tx, staff.TenantID)
		if err != nil {
			return err
		}
		if !online {
			var customer string
			if err := tx.QueryRow(ctx, `SELECT display_name FROM customers WHERE tenant_id = $1 AND id = $2`, staff.TenantID, a.CustomerID).Scan(&customer); err != nil {
				return err
			}
			if err := notifyStaff(ctx, tx, staff.TenantID, "print.job_new", "Neuer Druckauftrag: "+in.Title,
				customer+" · "+q.InvoiceName+" · "+q.InvoiceText+". Kein Gateway verbunden – bitte über die Warteschlange drucken.", "/print"); err != nil {
				return err
			}
		}
		return database.Audit(ctx, tx, staff, "print.job_created", "print_job", id)
	})
	if err != nil {
		return Job{}, err
	}
	if q.TotalCents > 0 {
		if _, err := ChargeCredit(ctx, tx, a, a.CustomerID, q.TotalCents, &id, q.InvoiceName+" · "+in.Title); err != nil {
			return Job{}, err
		}
	}
	return GetJob(ctx, tx, a, id)
}

func addEvent(ctx context.Context, tx pgx.Tx, staff database.Actor, job uuid.UUID, status, source, note string, user uuid.UUID) error {
	var createdBy *uuid.UUID
	if user != uuid.Nil {
		createdBy = &user
	}
	_, err := tx.Exec(ctx, `
INSERT INTO print_job_events (tenant_id, job_id, status, source, note, created_by) VALUES ($1, $2, $3, $4, $5, $6)`,
		staff.TenantID, job, status, source, note, createdBy)
	return err
}

// GetJob liefert einen Auftrag mit Verlauf (Portal: nur eigene).
func GetJob(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Job, error) {
	rows, err := tx.Query(ctx, jobSelect+` AND j.id = $2`, a.TenantID, id)
	if err != nil {
		return Job{}, err
	}
	j, err := pgx.CollectExactlyOneRow(rows, scanJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, customers.ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	rows, err = tx.Query(ctx, `
SELECT status, source, note, created_at FROM print_job_events
WHERE tenant_id = $1 AND job_id = $2 ORDER BY created_at, id`, a.TenantID, id)
	if err != nil {
		return Job{}, err
	}
	j.Events, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (e JobEvent, err error) {
		err = row.Scan(&e.Status, &e.Source, &e.Note, &e.CreatedAt)
		return e, err
	})
	if err != nil {
		return j, err
	}
	list := []Job{j}
	err = decorateForActor(ctx, tx, a, list)
	return list[0], err
}

// ListJobs liefert Aufträge (Verwaltung: alle, optional nach Status; Portal: eigene).
func ListJobs(ctx context.Context, tx pgx.Tx, a database.Actor, status string) ([]Job, error) {
	query := jobSelect
	args := []any{a.TenantID}
	if status != "" {
		query += ` AND j.status = $2`
		args = append(args, status)
	}
	rows, err := tx.Query(ctx, query+` ORDER BY j.created_at DESC, j.id DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	jobs, err := pgx.CollectRows(rows, scanJob)
	if err != nil {
		return nil, err
	}
	return jobs, decorateForActor(ctx, tx, a, jobs)
}

// JobFile liefert das PDF eines Auftrags (solange es noch gespeichert ist).
func JobFile(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (collab.File, error) {
	var f collab.File
	var key *string
	err := tx.QueryRow(ctx, `SELECT filename, content, content_key FROM print_jobs
WHERE tenant_id = $1 AND id = $2 AND (content IS NOT NULL OR content_key IS NOT NULL)`,
		a.TenantID, id).Scan(&f.Name, &f.Content, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, customers.ErrNotFound
	}
	if err != nil {
		return f, err
	}
	f.Mime = "application/pdf"
	f.Content, err = blobs.Resolve(ctx, f.Content, key)
	return f, err
}

// CancelJob storniert einen Auftrag und erstattet das Guthaben – nur solange er noch nicht
// gedruckt wird (Status queued).
func CancelJob(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Job, error) {
	source := "staff"
	if a.IsPortal() {
		source = "portal"
	}
	err := withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var status string
		var customer uuid.UUID
		query := `SELECT status, customer_id FROM print_jobs WHERE tenant_id = $1 AND id = $2`
		args := []any{staff.TenantID, id}
		if a.IsPortal() {
			query += ` AND customer_id = $3`
			args = append(args, a.CustomerID)
		}
		err := tx.QueryRow(ctx, query+` FOR UPDATE`, args...).Scan(&status, &customer)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != JobQueued && status != JobApproval {
			return ErrJobLocked
		}
		return closeWithRefund(ctx, tx, staff, id, customer, JobCancelled, source, "", a.UserID)
	})
	if err != nil {
		return Job{}, err
	}
	return GetJob(ctx, tx, a, id)
}

// closeWithRefund beendet einen Auftrag (storniert oder fehlgeschlagen) und schreibt den Preis gut.
func closeWithRefund(ctx context.Context, tx pgx.Tx, staff database.Actor, id, customer uuid.UUID, status, source, note string, user uuid.UUID) error {
	var total int64
	var name string
	if err := tx.QueryRow(ctx, `
UPDATE print_jobs SET status = $3, status_note = $4, finished_at = now(),
  cancelled_at = CASE WHEN $3 = 'cancelled' THEN now() ELSE cancelled_at END
WHERE tenant_id = $1 AND id = $2 RETURNING total_cents, booking_name`, staff.TenantID, id, status, note).Scan(&total, &name); err != nil {
		return err
	}
	if total > 0 {
		reference := "Erstattung " + name
		if status == JobCancelled {
			reference = "Storno " + name
		}
		if _, err := applyLedger(ctx, tx, staff, customer, total, "refund", nil, &id, reference, note); err != nil {
			return err
		}
	}
	if err := addEvent(ctx, tx, staff, id, status, source, note, user); err != nil {
		return err
	}
	return database.Audit(ctx, tx, staff, "print.job_"+status, "print_job", id)
}

// JobStatusInput ändert den Status in der Verwaltung (später auch durch das Gateway).
type JobStatusInput struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

// allowedTransitions: vorwärts durch den Ablauf; fehlgeschlagen nur vor dem Versand.
var allowedTransitions = map[string][]string{
	// queued → queued: nach angehaltenen Druckfehlern erneut versuchen.
	JobQueued:   {JobPrinting, JobFailed, JobQueued},
	JobPrinting: {JobPrinted, JobFailed, JobQueued},
	JobPrinted:  {JobPosted, JobFailed},
}

// SetJobStatus führt einen Auftrag weiter (Verwaltung). Fehlgeschlagene Aufträge werden erstattet.
func SetJobStatus(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in JobStatusInput, source string) (Job, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return Job{}, customers.ValidationError{"note": "Höchstens 500 Zeichen."}
	}
	var status string
	var customer uuid.UUID
	err := tx.QueryRow(ctx, `SELECT status, customer_id FROM print_jobs WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		a.TenantID, id).Scan(&status, &customer)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, customers.ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	allowed := false
	for _, next := range allowedTransitions[status] {
		if next == in.Status {
			allowed = true
		}
	}
	if !allowed {
		return Job{}, ErrJobTransition
	}
	if in.Status == JobFailed {
		if in.Note == "" {
			return Job{}, customers.ValidationError{"note": "Bitte den Grund angeben; der Kunde sieht ihn."}
		}
		if err := closeWithRefund(ctx, tx, a, id, customer, JobFailed, source, in.Note, a.UserID); err != nil {
			return Job{}, err
		}
		return GetJob(ctx, tx, a, id)
	}
	// Angehaltene Aufträge gibt die Verwaltung mit queued → queued wieder frei.
	var held bool
	if status == JobQueued && in.Status == JobQueued {
		if err := tx.QueryRow(ctx, `SELECT attempts >= $3 FROM print_jobs WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, id, MaxAttempts).Scan(&held); err != nil {
			return Job{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE print_jobs SET status = $3, status_note = $4,
  printing_at = CASE WHEN $3 = 'printing' THEN now() ELSE printing_at END,
  printed_at = CASE WHEN $3 = 'printed' THEN now() ELSE printed_at END,
  posted_at = CASE WHEN $3 = 'posted' THEN now() ELSE posted_at END,
  finished_at = CASE WHEN $3 = 'posted' THEN now() ELSE finished_at END,
  -- Zurück in die Warteschlange: Gateway-Zuweisung lösen, Fehlversuche zurücksetzen.
  gateway_id = CASE WHEN $3 = 'queued' THEN NULL ELSE gateway_id END,
  printer_id = CASE WHEN $3 = 'queued' THEN NULL ELSE printer_id END,
  assigned_at = CASE WHEN $3 = 'queued' THEN NULL ELSE assigned_at END,
  attempts = CASE WHEN $3 = 'queued' THEN 0 ELSE attempts END
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, in.Status, in.Note); err != nil {
		return Job{}, err
	}
	note := in.Note
	if held && note == "" {
		note = "Wieder freigegeben"
	}
	if err := addEvent(ctx, tx, a, id, in.Status, source, note, a.UserID); err != nil {
		return Job{}, err
	}
	action := "print.job_" + in.Status
	if held {
		action = "print.job_released"
	}
	if err := database.Audit(ctx, tx, a, action, "print_job", id); err != nil {
		return Job{}, err
	}
	return GetJob(ctx, tx, a, id)
}

// MaxBatch begrenzt Sammelaktionen und Sammeldruck.
const MaxBatch = 50

// BatchStatusInput führt mehrere Aufträge gemeinsam weiter (alles oder nichts).
type BatchStatusInput struct {
	IDs    []uuid.UUID `json:"ids"`
	Status string      `json:"status"`
	Note   string      `json:"note"`
}

// SetJobsStatus wendet einen Statuswechsel auf mehrere Aufträge in einer Transaktion an.
func SetJobsStatus(ctx context.Context, tx pgx.Tx, a database.Actor, in BatchStatusInput) ([]Job, error) {
	if len(in.IDs) == 0 || len(in.IDs) > MaxBatch {
		return nil, customers.ValidationError{"ids": fmt.Sprintf("1 bis %d Aufträge auswählen.", MaxBatch)}
	}
	if in.Status == JobFailed {
		return nil, customers.ValidationError{"status": "Fehlschläge bitte einzeln mit Grund erfassen."}
	}
	out := make([]Job, 0, len(in.IDs))
	for _, id := range in.IDs {
		job, err := SetJobStatus(ctx, tx, a, id, JobStatusInput{Status: in.Status, Note: in.Note}, "staff")
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, nil
}

// BatchPrintFile fügt mehrere Aufträge zu einer Druckdatei zusammen, jeweils mit Trennseite.
func BatchPrintFile(ctx context.Context, tx pgx.Tx, a database.Actor, ids []uuid.UUID) (collab.File, error) {
	if len(ids) == 0 || len(ids) > MaxBatch {
		return collab.File{}, customers.ValidationError{"ids": fmt.Sprintf("1 bis %d Aufträge auswählen.", MaxBatch)}
	}
	parts := make([]io.ReadSeeker, 0, len(ids))
	for _, id := range ids {
		f, err := JobPrintFile(ctx, tx, a, id)
		if err != nil {
			return collab.File{}, err
		}
		parts = append(parts, bytes.NewReader(f.Content))
	}
	var merged bytes.Buffer
	if err := api.MergeRaw(ctx, parts, &merged, false, model.NewDefaultConfiguration()); err != nil {
		return collab.File{}, fmt.Errorf("merge batch: %w", err)
	}
	return collab.File{
		Name:    fmt.Sprintf("druck-sammlung-%s.pdf", time.Now().In(berlin()).Format("2006-01-02-1504")),
		Mime:    "application/pdf",
		Content: merged.Bytes(),
	}, nil
}

// RetentionDays: So lange bleibt das PDF nach Abschluss eines Auftrags gespeichert.
const RetentionDays = 30

// Worker löscht Druckdateien abgeschlossener Aufträge nach Ablauf der Frist.
type Worker struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
}

// Run prüft jede Minute auf ausgefallene Gateways (melden, Aufträge umbuchen) und stündlich auf
// abgelaufene Dateien.
func (w Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var lastPurge time.Time
	for {
		if _, err := w.NotifyOfflineGateways(ctx); err != nil {
			w.Log.Error("print gateway check", "err", err)
		}
		if n, err := w.RebookLostJobs(ctx); err != nil {
			w.Log.Error("print rebook", "err", err)
		} else if n > 0 {
			w.Log.Info("print jobs rebooked", "count", n)
		}
		if time.Since(lastPurge) >= time.Hour {
			lastPurge = time.Now()
			if n, err := w.Purge(ctx); err != nil {
				w.Log.Error("print retention", "err", err)
			} else if n > 0 {
				w.Log.Info("print files removed", "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Purge löscht abgelaufene Druckdateien (Metadaten, Hash und Verlauf bleiben).
func (w Worker) Purge(ctx context.Context) (int, error) {
	var due []struct{ Tenant, ID uuid.UUID }
	err := pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT tenant_id, id FROM print_jobs
WHERE (content IS NOT NULL OR print_file IS NOT NULL OR content_key IS NOT NULL OR print_file_key IS NOT NULL)
  AND finished_at < now() - make_interval(days => $1)
ORDER BY finished_at LIMIT 200`, RetentionDays)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item struct{ Tenant, ID uuid.UUID }
			if err := rows.Scan(&item.Tenant, &item.ID); err != nil {
				return err
			}
			due = append(due, item)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, item := range due {
		err := database.WithWorkerTenant(ctx, w.Pool, item.Tenant, func(tx pgx.Tx, a database.Actor) error {
			// Objekte ohne Verweis löscht der Blob-Worker beim nächsten Aufräumen.
			tag, err := tx.Exec(ctx, `UPDATE print_jobs SET content = NULL, print_file = NULL, content_key = NULL, print_file_key = NULL
WHERE tenant_id = $1 AND id = $2
  AND (content IS NOT NULL OR print_file IS NOT NULL OR content_key IS NOT NULL OR print_file_key IS NOT NULL)`, a.TenantID, item.ID)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			removed++
			return addEvent(ctx, tx, a, item.ID, "file_removed", "system", fmt.Sprintf("PDF nach %d Tagen gelöscht", RetentionDays), uuid.Nil)
		})
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// canApprove: Kunden-Admins und freigabeberechtigte Kontakte (wie bei Angeboten).
func canApprove(a database.Actor) bool {
	return a.IsPortal() && (a.ContactRole == identity.ContactAdmin || a.Approver)
}

// decorateForActor setzt, ob die angemeldete Person über die Freigabe entscheiden darf.
func decorateForActor(ctx context.Context, tx pgx.Tx, a database.Actor, jobs []Job) error {
	if !a.IsPortal() {
		return decorateForStaff(ctx, tx, a, jobs)
	}
	if !canApprove(a) {
		return nil
	}
	rule, err := sales.GetRule(ctx, tx, a, a.CustomerID)
	if err != nil {
		return err
	}
	for i := range jobs {
		j := &jobs[i]
		j.CanDecide = j.Status == JobApproval && (j.requester != a.UserID || rule.AllowSelf)
	}
	return nil
}

// decorateForStaff ergänzt „angehalten“ und den Versuchsverlauf (Gateway, Drucker, Ergebnis).
func decorateForStaff(ctx context.Context, tx pgx.Tx, a database.Actor, jobs []Job) error {
	ids := make([]uuid.UUID, 0, len(jobs))
	index := map[uuid.UUID]int{}
	for i := range jobs {
		jobs[i].Held = jobs[i].Status == JobQueued && jobs[i].failures >= MaxAttempts
		ids = append(ids, jobs[i].ID)
		index[jobs[i].ID] = i
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
SELECT f.job_id, coalesce(g.name, ''), coalesce(nullif(p.name, ''), f.printer_id), f.result, f.note, f.created_at
FROM print_job_attempts f
LEFT JOIN print_gateways g ON g.tenant_id = f.tenant_id AND g.id = f.gateway_id
LEFT JOIN print_printers p ON p.tenant_id = f.tenant_id AND p.gateway_id = f.gateway_id AND p.printer_id = f.printer_id
WHERE f.tenant_id = $1 AND f.job_id = ANY($2) ORDER BY f.created_at, f.id`, a.TenantID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var job uuid.UUID
		var at JobAttempt
		if err := rows.Scan(&job, &at.Gateway, &at.Printer, &at.Result, &at.Note, &at.CreatedAt); err != nil {
			return err
		}
		j := &jobs[index[job]]
		j.Attempts = append(j.Attempts, at)
	}
	return rows.Err()
}

// DecisionInput gibt einen Druckauftrag frei oder lehnt ihn ab.
type DecisionInput struct {
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

// DecideJob entscheidet im Portal über einen Auftrag mit Freigabepflicht. Freigegeben geht er in
// die Warteschlange; abgelehnt wird er storniert und das reservierte Guthaben erstattet.
func DecideJob(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in DecisionInput) (Job, error) {
	if !canApprove(a) {
		return Job{}, database.ErrNoAccess
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if utf8.RuneCountInString(in.Comment) > 500 {
		return Job{}, customers.ValidationError{"comment": "Höchstens 500 Zeichen."}
	}
	if !in.Approve && in.Comment == "" {
		return Job{}, customers.ValidationError{"comment": "Bitte einen Grund für die Ablehnung angeben."}
	}
	rule, err := sales.GetRule(ctx, tx, a, a.CustomerID)
	if err != nil {
		return Job{}, err
	}
	var approver string
	if err := tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&approver); err != nil {
		return Job{}, err
	}
	err = withStaffScope(ctx, tx, a, func(staff database.Actor) error {
		var status, title string
		var requester uuid.UUID
		err := tx.QueryRow(ctx, `SELECT status, requested_by, title FROM print_jobs
WHERE tenant_id = $1 AND id = $2 AND customer_id = $3 FOR UPDATE`, staff.TenantID, id, a.CustomerID).Scan(&status, &requester, &title)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != JobApproval {
			return ErrJobTransition
		}
		if requester == a.UserID && !rule.AllowSelf {
			return sales.ErrSelfApproval
		}
		if !in.Approve {
			return closeWithRefund(ctx, tx, staff, id, a.CustomerID, JobCancelled, "portal", "Abgelehnt von "+approver+": "+in.Comment, a.UserID)
		}
		note := "Freigegeben von " + approver
		if in.Comment != "" {
			note += ": " + in.Comment
		}
		if _, err := tx.Exec(ctx, `UPDATE print_jobs SET status = 'queued', status_note = '', decided_by = $3, decided_at = now()
WHERE tenant_id = $1 AND id = $2`, staff.TenantID, id, a.UserID); err != nil {
			return err
		}
		if err := addEvent(ctx, tx, staff, id, JobQueued, "portal", note, a.UserID); err != nil {
			return err
		}
		online, err := gatewayOnline(ctx, tx, staff.TenantID)
		if err != nil {
			return err
		}
		if !online {
			if err := notifyStaff(ctx, tx, staff.TenantID, "print.job_new", "Neuer Druckauftrag: "+title,
				note+". Kein Gateway verbunden – bitte über die Warteschlange drucken.", "/print"); err != nil {
				return err
			}
		}
		return database.Audit(ctx, tx, staff, "print.job_approved", "print_job", id)
	})
	if err != nil {
		return Job{}, err
	}
	return GetJob(ctx, tx, a, id)
}
