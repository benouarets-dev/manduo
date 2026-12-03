package printing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ErrNoGateway: Für eigene Post muss ein Druck-Gateway eingerichtet sein.
var ErrNoGateway = errors.New("no print gateway set up")

// OwnJobInput ist ein Brief der Verwaltung an einen Kunden, etwa eine Rechnung.
type OwnJobInput struct {
	CustomerID uuid.UUID
	Title      string
	Recipient  string
	Filename   string
	Content    []byte
}

// CreateOwnJob reiht ein Dokument der Verwaltung zum Druck über das Gateway ein. Der Auftrag
// wird dem Kunden nicht berechnet und erscheint nicht in dessen Portal.
func CreateOwnJob(ctx context.Context, tx pgx.Tx, a database.Actor, in OwnJobInput) (Job, error) {
	if a.IsPortal() {
		return Job{}, database.ErrNoAccess
	}
	var gateways bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM print_gateways WHERE tenant_id = $1 AND status = 'active')`, a.TenantID).Scan(&gateways); err != nil {
		return Job{}, err
	}
	if !gateways {
		return Job{}, ErrNoGateway
	}
	job := JobInput{Title: in.Title, Recipient: in.Recipient, Duplex: false}
	if err := job.validate(); err != nil {
		return Job{}, err
	}
	pages, err := inspectPDF(ctx, in.Content)
	if err != nil {
		return Job{}, err
	}
	q, err := QuoteOwnMail(ctx, tx, a, pages)
	if err != nil {
		return Job{}, err
	}
	quoteJSON, err := json.Marshal(q)
	if err != nil {
		return Job{}, err
	}
	sum := sha256.Sum256(in.Content)
	data, key := blobs.Offload(ctx, a.TenantID, "print-uploads", in.Content, "application/pdf")
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO print_jobs (tenant_id, customer_id, requested_by, title, filename, size_bytes, sha256, content, content_key, recipient,
  pages, sheets, duplex, color, service, envelope, postal_format, size, weight_g, total_cents, booking_name, booking_text, quote,
  status, origin)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $17, $9, $10, $11, false, false, '', $12, $13, $14, $15, 0, 'Eigene Post', $4, $16, 'queued', 'staff')
RETURNING id`,
		a.TenantID, in.CustomerID, a.UserID, job.Title, in.Filename, len(in.Content), sum[:], data, job.Recipient,
		q.Pages, q.Sheets, q.Envelope, q.PostalFormat, q.Size, q.WeightG, quoteJSON, key).Scan(&id); err != nil {
		return Job{}, err
	}
	if err := addEvent(ctx, tx, a, id, JobQueued, "staff", "Eigene Post", a.UserID); err != nil {
		return Job{}, err
	}
	if err := database.Audit(ctx, tx, a, "print.own_job_created", "print_job", id); err != nil {
		return Job{}, err
	}
	return GetJob(ctx, tx, a, id)
}
