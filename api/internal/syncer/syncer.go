// Package syncer gleicht sevDesk regelmäßig ab. sevDesk führt Stammdaten und Rechnungen;
// neue Firmen und Ansprechpartner dürfen auch in Manduo entstehen.
package syncer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
	"github.com/benouarets-dev/manduo/api/internal/telemetry"
)

const (
	Interval = 15 * time.Minute
	lease    = 30 * time.Minute
	maxPDF   = 20 << 20
)

var (
	errLease    = errors.New("der Sync wurde durch eine neue Verbindung abgelöst")
	errUnmapped = errors.New("contact cannot be mapped")
	errAccount  = errors.New("der Token gehört zu einem anderen sevDesk-Konto als die bisherigen Daten")
)

type Stats struct {
	Customers int `json:"customers"`
	// Pushed zählt nach sevDesk übertragene Firmen und Ansprechpartner.
	Pushed int `json:"pushed"`
	// Decisions zählt übertragene Annahmen und Ablehnungen.
	Decisions int `json:"decisions"`
	// Drafts zählt angelegte Rechnungsentwürfe.
	Drafts int `json:"drafts"`
	// Commands zählt nach sevDesk übertragene Rechnungs- und Stornoaufträge.
	Commands int `json:"commands"`
	// Payments zählt nach sevDesk gemeldete Online-Zahlungen.
	Payments  int `json:"payments"`
	Refreshed int `json:"refreshed"`
	Archived  int `json:"archived"`
	// Numbers zählt geänderte Kundennummern.
	Numbers  int `json:"numbers"`
	Contacts int `json:"contacts"`
	// Quotes zählt neue und geänderte Angebote.
	Quotes            int `json:"quotes"`
	ExternalDocuments int `json:"externalDocuments"`
	// Articles zählt neue, geänderte und automatisch archivierte Artikel.
	Articles             int `json:"articles"`
	ArticlesSkipped      int `json:"articlesSkipped"`
	New                  int `json:"new"`
	Updated              int `json:"updated"`
	Removed              int `json:"removed"`
	Documents            int `json:"documents"`
	ExternalDocumentPDFs int `json:"externalDocumentPdfs"`
	XMLDocuments         int `json:"xmlDocuments"`
	// Skipped zählt Datensätze, die nicht übernommen werden konnten.
	Skipped int `json:"skipped"`
}

type Syncer struct {
	Pool    *pgxpool.Pool
	Box     *secrets.Box
	Log     *slog.Logger
	Metrics *telemetry.Worker
	// Client erlaubt Tests einen eigenen Server.
	Client func(token string) *sevdesk.Client
}

type job struct {
	tenant, lease uuid.UUID
	secret        []byte
	// started ist die Uhr der Datenbank, wie alle Fälligkeiten.
	started time.Time
}

// Run arbeitet fällige Verbindungen ab, bis ctx endet.
func (s *Syncer) Run(ctx context.Context) error {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		for {
			worked, err := s.Once(ctx)
			if ctx.Err() != nil {
				return nil
			}
			s.Metrics.Cycle("sevdesk", worked, err)
			if err != nil {
				s.Log.Error("sync worker", "error", err)
			}
			if !worked || err != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Once führt höchstens einen fälligen Sync aus. Mehrere Worker stören sich nicht.
func (s *Syncer) Once(ctx context.Context) (bool, error) {
	j, err := s.claim(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	stats, syncErr := s.sync(ctx, j)
	// Auch beim Beenden des Workers wird der Lauf freigegeben.
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return true, s.finish(done, j, stats, syncErr)
}

func (s *Syncer) claim(ctx context.Context) (j job, err error) {
	j.lease = uuid.New()
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
UPDATE integrations SET lease_id = $1, lease_until = now() + make_interval(secs => $2)
WHERE (tenant_id, provider) = (
  SELECT tenant_id, provider FROM integrations
  WHERE secret IS NOT NULL AND (lease_until IS NULL OR lease_until < now())
    AND (next_run_at <= now() OR next_run_at IS NOT NULL AND EXISTS (
      SELECT 1 FROM outbox o WHERE o.tenant_id = integrations.tenant_id AND o.done_at IS NULL AND o.next_attempt_at <= now()
      UNION ALL SELECT 1 FROM external_decisions d WHERE d.tenant_id = integrations.tenant_id AND d.transfer = 'pending' AND d.next_attempt_at <= now()
      UNION ALL SELECT 1 FROM invoice_drafts d WHERE d.tenant_id = integrations.tenant_id AND d.status = 'pending' AND d.next_attempt_at <= now()
      UNION ALL SELECT 1 FROM sevdesk_commands c WHERE c.tenant_id = integrations.tenant_id AND c.status = 'pending' AND c.next_attempt_at <= now()
      UNION ALL SELECT 1 FROM online_payments p JOIN invoices i ON i.tenant_id = p.tenant_id AND i.id = p.invoice_id
        JOIN payment_providers pp ON pp.tenant_id = p.tenant_id AND pp.provider = p.provider
        WHERE p.tenant_id = integrations.tenant_id AND i.issuer = 'sevdesk' AND p.status IN ('paid', 'partially_refunded', 'refunded') AND NOT p.sevdesk_synced AND btrim(pp.clearing_account) <> ''))
  ORDER BY next_run_at LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING tenant_id, secret, now()`, j.lease, lease.Seconds()).Scan(&j.tenant, &j.secret, &j.started)
	})
	return j, err
}

// inTenant hält die Verbindung gesperrt, damit ein neuer Token alte Läufe sofort ablöst.
func (s *Syncer) inTenant(ctx context.Context, j job, fn func(pgx.Tx, database.Actor) error) error {
	return database.WithWorkerTenant(ctx, s.Pool, j.tenant, func(tx pgx.Tx, a database.Actor) error {
		var current *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT lease_id FROM integrations WHERE tenant_id = $1 AND provider = $2 FOR UPDATE`, j.tenant, billing.Provider).Scan(&current); err != nil {
			return err
		}
		if current == nil || *current != j.lease {
			return errLease
		}
		return fn(tx, a)
	})
}

func (s *Syncer) finish(ctx context.Context, j job, stats Stats, syncErr error) error {
	var message *string
	if syncErr != nil {
		text := publicError(syncErr)
		message = &text
		s.Log.Error("sync failed", "tenant", j.tenant, "error", syncErr)
	} else {
		s.Log.Info("sync finished", "tenant", j.tenant, "duration_ms", time.Since(j.started).Milliseconds())
	}
	err := s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
		// Ein abgelehnter Token wird erst nach einer neuen Verbindung wieder verwendet. Ein
		// während des Laufs angeforderter Sync bleibt fällig.
		_, err := tx.Exec(ctx, `
UPDATE integrations SET lease_id = NULL, lease_until = NULL, error = $3,
  next_run_at = CASE WHEN $4 THEN NULL WHEN next_run_at > $5 THEN next_run_at ELSE $6::timestamptz END,
  last_success_at = CASE WHEN $3::text IS NULL THEN now() ELSE last_success_at END
WHERE tenant_id = $1 AND provider = $2`, j.tenant, billing.Provider, message, errors.Is(syncErr, sevdesk.ErrUnauthorized), j.started, j.started.Add(Interval))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO sync_runs (tenant_id, provider, started_at, error, stats) VALUES ($1, $2, $3, $4, $5)`, j.tenant, billing.Provider, j.started, message, stats)
		return err
	})
	if errors.Is(err, errLease) {
		return nil
	}
	if err == nil {
		if syncErr == nil {
			s.Metrics.Outcome("sevdesk", "success")
		} else {
			s.Metrics.Outcome("sevdesk", "failed")
		}
	}
	return err
}

// userError darf in der Oberfläche erscheinen.
type userError struct{ error }

func (u userError) Unwrap() error { return u.error }

func publicError(err error) string {
	var u userError
	if errors.As(err, &u) {
		return u.Error()
	}
	return "Interner Fehler beim Abgleich."
}

func (s *Syncer) sync(ctx context.Context, j job) (Stats, error) {
	var stats Stats
	token, err := s.Box.Open(j.secret, billing.SecretContext(j.tenant))
	if err != nil {
		return stats, err
	}
	client := s.Client(token)
	if err := s.push(ctx, j, client, &stats); err != nil {
		return stats, err
	}
	if err := s.decisions(ctx, j, client, &stats); err != nil {
		return stats, err
	}
	if err := s.drafts(ctx, j, client, &stats); err != nil {
		return stats, err
	}
	if err := s.commands(ctx, j, client, &stats); err != nil {
		return stats, err
	}
	if err := s.syncPayments(ctx, j, client, &stats); err != nil {
		return stats, err
	}
	pushed := stats
	remote, err := fetch(ctx, client)
	if err != nil {
		return stats, userError{err}
	}
	err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error { return apply(ctx, tx, a, remote, j.started, &stats) })
	if err != nil {
		return pushed, err
	}
	return stats, s.documents(ctx, j, client, &stats)
}

type remoteData struct {
	parts        []sevdesk.Part
	account      string
	contacts     []sevdesk.Contact
	addresses    map[string]sevdesk.Address
	emails       map[string]string
	phones       map[string]string
	invoices     []invoice
	externalDocs []externalDoc
	// skipped sind nicht lesbare Rechnungen; ihr bisheriger Stand bleibt.
	skipped       []string
	skippedQuotes []string
	skippedDocs   []string
}

// fetch lädt alles vor der Transaktion, damit nie ein Teilstand gespeichert wird.
func fetch(ctx context.Context, c *sevdesk.Client) (r remoteData, err error) {
	r = remoteData{addresses: map[string]sevdesk.Address{}, emails: map[string]string{}, phones: map[string]string{}}
	if r.contacts, err = c.Contacts(ctx); err != nil {
		return r, err
	}
	addresses, err := c.Addresses(ctx)
	if err != nil {
		return r, err
	}
	for _, a := range addresses {
		if a.Contact != nil {
			if _, ok := r.addresses[a.Contact.ID]; !ok {
				r.addresses[a.Contact.ID] = a
			}
		}
	}
	ways, err := c.CommunicationWays(ctx)
	if err != nil {
		return r, err
	}
	for _, w := range ways {
		if w.Contact == nil {
			continue
		}
		target, value := r.phones, clean(w.Value, 200)
		switch w.Type {
		case "EMAIL":
			target, value = r.emails, cleanEmail(w.Value)
		case "PHONE", "MOBILE":
		default:
			continue
		}
		if value != "" && (target[w.Contact.ID] == "" || w.Main == "1") {
			target[w.Contact.ID] = value
		}
	}
	list, err := c.Invoices(ctx)
	if err != nil {
		return r, err
	}
	pos, err := c.Positions(ctx)
	if err != nil {
		return r, err
	}
	items := positions(pos, func(p sevdesk.Position) *sevdesk.Ref { return p.Invoice })
	orders, err := c.Orders(ctx)
	if err != nil {
		return r, err
	}
	orderPos, err := c.OrderPositions(ctx)
	if err != nil {
		return r, err
	}
	orderItems := positions(orderPos, func(p sevdesk.Position) *sevdesk.Ref { return p.Order })
	for _, o := range orders {
		if out, ok, err := convertQuote(o); err != nil {
			r.skippedQuotes = append(r.skippedQuotes, o.ID)
		} else if ok {
			if out.items = orderItems[o.ID]; out.items == nil {
				out.items = []billing.Item{}
			}
			r.invoices = append(r.invoices, out)
			continue
		}
		if doc, ok, err := convertOrderDocument(o); err != nil {
			r.skippedDocs = append(r.skippedDocs, o.ID)
		} else if ok {
			if doc.items = orderItems[o.ID]; doc.items == nil {
				doc.items = []billing.Item{}
			}
			r.externalDocs = append(r.externalDocs, doc)
		}
	}
	cancelled := map[string]bool{}
	for _, i := range list {
		if i.Type == "SR" && i.Status != "100" && i.Origin != nil && i.Origin.ObjectName == "Invoice" {
			cancelled[i.Origin.ID] = true
		}
	}
	for _, i := range list {
		out, ok, err := convert(i, cancelled)
		if err != nil {
			r.skipped = append(r.skipped, i.ID)
		} else if ok {
			if out.items = items[i.ID]; out.items == nil {
				out.items = []billing.Item{}
			}
			r.invoices = append(r.invoices, out)
		}
	}
	r.parts, err = c.Parts(ctx)
	if err != nil {
		return r, fmt.Errorf("Artikelstamm: %w", err)
	}
	accountIDs := accounts(r.contacts, func(c sevdesk.Contact) string { return c.SevClient.ID })
	accountIDs = append(accountIDs, accounts(list, func(i sevdesk.Invoice) string { return i.SevClient.ID })...)
	accountIDs = append(accountIDs, accounts(r.parts, func(p sevdesk.Part) string { return string(p.SevClient.ID) })...)
	for _, id := range accountIDs {
		if r.account != "" && r.account != id {
			return r, errors.New("sevDesk lieferte Daten mehrerer Konten")
		}
		r.account = id
	}
	return r, nil
}

func accounts[T any](list []T, id func(T) string) (out []string) {
	for _, x := range list {
		if v := id(x); v != "" {
			out = append(out, v)
		}
	}
	return out
}

const customerCategory = "3"

func apply(ctx context.Context, tx pgx.Tx, a database.Actor, r remoteData, started time.Time, stats *Stats) error {
	var wipe bool
	var previousAccount string
	if err := tx.QueryRow(ctx, `SELECT wipe_pending, coalesce(account_id, '') FROM integrations WHERE tenant_id = $1 AND provider = $2`, a.TenantID, billing.Provider).Scan(&wipe, &previousAccount); err != nil {
		return err
	}
	if wipe {
		// In derselben Transaktion wie der Import: scheitert er, bleibt alles erhalten.
		if _, err := tx.Exec(ctx, `SELECT wipe_tenant()`); err != nil {
			return err
		}
		if previousAccount != r.account {
			if _, err := tx.Exec(ctx, `DELETE FROM articles WHERE tenant_id = $1 AND sevdesk_id IS NOT NULL`, a.TenantID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE integrations SET wipe_pending = false, account_id = NULL WHERE tenant_id = $1 AND provider = $2`, a.TenantID, billing.Provider); err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, a, "integration.data_wiped", "tenant", a.TenantID); err != nil {
			return err
		}
	}
	if r.account != "" {
		var account string
		err := tx.QueryRow(ctx, `UPDATE integrations SET account_id = coalesce(account_id, $3) WHERE tenant_id = $1 AND provider = $2 RETURNING account_id`, a.TenantID, billing.Provider, r.account).Scan(&account)
		if err != nil {
			return err
		}
		if account != r.account {
			return userError{errAccount}
		}
	}
	m := mapper{ctx: ctx, tx: tx, a: a, r: r, stats: stats, refs: map[string]uuid.UUID{}, contacts: map[string]uuid.UUID{}, byID: map[string]sevdesk.Contact{}}
	if err := m.load(); err != nil {
		return err
	}
	for _, c := range r.contacts {
		if c.Category != nil && c.Category.ID == customerCategory {
			if _, err := m.customer(c.ID, 0); errors.Is(err, errUnmapped) {
				stats.Skipped++
			} else if err != nil {
				return err
			}
		}
	}
	if err := m.refresh(); err != nil {
		return err
	}
	if err := m.numbers(); err != nil {
		return err
	}
	if err := m.missing(started); err != nil {
		return err
	}
	seen := map[string][]string{"invoice": append([]string{}, r.skipped...), "quote": append([]string{}, r.skippedQuotes...)}
	stats.Skipped += len(r.skipped) + len(r.skippedQuotes)
	for _, i := range r.invoices {
		seen[i.document] = append(seen[i.document], i.externalID)
		customer, err := m.customer(i.contactID, 0)
		if errors.Is(err, errUnmapped) {
			stats.Skipped++
			continue
		} else if err != nil {
			return err
		}
		if err := upsert(ctx, tx, a, i, customer, stats); err != nil {
			return err
		}
	}
	for kind, ids := range seen {
		tag, err := tx.Exec(ctx, `UPDATE invoices SET removed_at = now() WHERE tenant_id = $1 AND issuer = $2 AND kind = $3 AND removed_at IS NULL AND external_id <> ALL($4)`, a.TenantID, billing.Provider, kind, ids)
		if err != nil {
			return err
		}
		stats.Removed += int(tag.RowsAffected())
	}
	seenDocs := append([]string{}, r.skippedDocs...)
	for _, d := range r.externalDocs {
		seenDocs = append(seenDocs, d.externalID)
		customer, err := m.customer(d.contactID, 0)
		if errors.Is(err, errUnmapped) {
			stats.Skipped++
			continue
		} else if err != nil {
			return err
		}
		if err := upsertExternalDoc(ctx, tx, a, d, customer, stats); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE external_documents SET removed_at = now()
WHERE tenant_id = $1 AND provider = $2 AND removed_at IS NULL AND external_id <> ALL($3)`,
		a.TenantID, billing.Provider, seenDocs); err != nil {
		return err
	}
	if err := syncArticles(ctx, tx, a, r.parts, stats); err != nil {
		return err
	}
	return deletedDrafts(ctx, tx, a, started, seen["invoice"])
}

func upsertExternalDoc(ctx context.Context, tx pgx.Tx, a database.Actor, d externalDoc, customer uuid.UUID, stats *Stats) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO external_documents AS e (
  tenant_id, customer_id, provider, doc_type, external_id, number, status, title,
  doc_date, currency, net_cents, tax_cents, gross_cents, items, content_hash
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (tenant_id, provider, doc_type, external_id) DO UPDATE SET
  customer_id = $2, number = $6, status = $7, title = $8, doc_date = $9, currency = $10,
  net_cents = $11, tax_cents = $12, gross_cents = $13, items = $14, content_hash = $15,
  removed_at = NULL, synced_at = now()
WHERE (e.customer_id, e.status, e.content_hash, e.items, e.removed_at IS NULL) IS DISTINCT FROM ($2, $7, $15, $14::jsonb, true)
RETURNING id`,
		a.TenantID, customer, billing.Provider, d.docType, d.externalID, d.number, d.status, d.title,
		d.date, d.currency, d.net, d.tax, d.gross, d.items, d.hash[:]).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	stats.ExternalDocuments++
	return database.Audit(ctx, tx, a, "external_document.synced", "external_document", id)
}

func upsert(ctx context.Context, tx pgx.Tx, a database.Actor, i invoice, customer uuid.UUID, stats *Stats) error {
	var inserted bool
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO invoices AS i (tenant_id, customer_id, issuer, external_id, number, type, status, title, invoice_date, due_date, currency, net_cents, tax_cents, gross_cents, paid_cents, content_hash, items, kind)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (tenant_id, issuer, kind, external_id) DO UPDATE SET
  customer_id = $2, number = $5, type = $6, status = $7, title = $8, invoice_date = $9, due_date = $10, currency = $11,
  net_cents = $12, tax_cents = $13, gross_cents = $14, paid_cents = $15, content_hash = $16, items = $17, removed_at = NULL, synced_at = now()
WHERE (i.customer_id, i.status, i.paid_cents, i.content_hash, i.items, i.removed_at IS NULL) IS DISTINCT FROM ($2, $7, $15, $16, $17::jsonb, true)
RETURNING id, xmax = 0`,
		a.TenantID, customer, billing.Provider, i.externalID, i.number, i.kind, i.status, i.title, i.date, i.due, i.currency, i.net, i.tax, i.gross, i.paid, i.hash[:], i.items, i.document).Scan(&id, &inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	action := ".updated"
	if inserted {
		action = ".imported"
	}
	switch {
	case i.document == "quote":
		stats.Quotes++
	case inserted:
		stats.New++
	default:
		stats.Updated++
	}
	return database.Audit(ctx, tx, a, i.document+action, i.document, id)
}

// mapper ordnet sevDesk-Kontakte Kunden zu.
type mapper struct {
	ctx   context.Context
	tx    pgx.Tx
	a     database.Actor
	r     remoteData
	stats *Stats
	// refs führt zum Kunden, contacts zum Ansprechpartner.
	refs     map[string]uuid.UUID
	contacts map[string]uuid.UUID
	byID     map[string]sevdesk.Contact
}

func (m *mapper) load() error {
	for _, c := range m.r.contacts {
		m.byID[c.ID] = c
	}
	rows, err := m.tx.Query(m.ctx, `SELECT external_id, customer_id, contact_id FROM external_contacts WHERE tenant_id = $1 AND provider = $2`, m.a.TenantID, billing.Provider)
	if err != nil {
		return err
	}
	var id string
	var customer uuid.UUID
	var contact *uuid.UUID
	_, err = pgx.ForEachRow(rows, []any{&id, &customer, &contact}, func() error {
		m.refs[id] = customer
		if contact != nil {
			m.contacts[id] = *contact
		}
		return nil
	})
	return err
}

// pushed erkennt einen von Manduo angelegten Kontakt, dessen Zuordnung verloren ging.
func (m *mapper) pushed(c sevdesk.Contact, table string) (uuid.UUID, error) {
	id := parseMarker(c.Description)
	if id == uuid.Nil {
		return id, nil
	}
	err := m.tx.QueryRow(m.ctx, `SELECT id FROM `+table+` WHERE tenant_id = $1 AND id = $2`, m.a.TenantID, id).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	return id, err
}

// refresh übernimmt geänderte Stammdaten. Was noch auf dem Weg nach sevDesk ist, bleibt unberührt.
func (m *mapper) refresh() error {
	pending := map[uuid.UUID]bool{}
	rows, err := m.tx.Query(m.ctx, `SELECT coalesce(contact_id, customer_id) FROM outbox WHERE tenant_id = $1 AND done_at IS NULL`, m.a.TenantID)
	if err != nil {
		return err
	}
	var id uuid.UUID
	if _, err := pgx.ForEachRow(rows, []any{&id}, func() error { pending[id] = true; return nil }); err != nil {
		return err
	}
	for _, c := range m.r.contacts {
		customer, ok := m.refs[c.ID]
		if !ok || pending[customer] {
			continue
		}
		var changed bool
		if contact, ok := m.contacts[c.ID]; ok {
			if pending[contact] {
				continue
			}
			changed, err = customers.RefreshContact(m.ctx, m.tx, m.a, customer, contact, m.contactInput(c))
		} else if c.Name != "" || c.Parent == nil {
			changed, err = customers.Import(m.ctx, m.tx, m.a, customer, m.input(c))
		}
		if err != nil {
			return err
		}
		if changed {
			m.stats.Refreshed++
		}
	}
	return nil
}

func (m *mapper) contactInput(c sevdesk.Contact) customers.ContactInput {
	return customers.ContactInput{FirstName: clean(c.Surename, 200), LastName: clean(c.Familyname, 200), Email: m.r.emails[c.ID], Phone: m.r.phones[c.ID], Role: identity.ContactEmployee}
}

func (m *mapper) save(id string, customer uuid.UUID, contact *uuid.UUID) error {
	m.refs[id] = customer
	if _, err := m.tx.Exec(m.ctx, `INSERT INTO external_contacts (tenant_id, provider, external_id, customer_id, contact_id) VALUES ($1, $2, $3, $4, $5)`, m.a.TenantID, billing.Provider, id, customer, contact); err != nil {
		return err
	}
	if contact != nil {
		m.contacts[id] = *contact
		_, err := m.tx.Exec(m.ctx, `UPDATE contacts SET source = 'sevdesk' WHERE tenant_id = $1 AND id = $2`, m.a.TenantID, contact)
		return err
	}
	if _, err := m.tx.Exec(m.ctx, `UPDATE contacts SET source = 'sevdesk' WHERE tenant_id = $1 AND customer_id = $2 AND customer_kind = 'person'`, m.a.TenantID, customer); err != nil {
		return err
	}
	_, err := m.tx.Exec(m.ctx, `UPDATE customers SET source = 'sevdesk' WHERE tenant_id = $1 AND id = $2`, m.a.TenantID, customer)
	return err
}

// customer liefert den Kunden zu einem Kontakt und legt ihn bei Bedarf an. Bestehende
// Stammdaten werden nicht überschrieben.
func (m *mapper) customer(id string, depth int) (uuid.UUID, error) {
	if ref, ok := m.refs[id]; ok {
		return ref, nil
	}
	c, ok := m.byID[id]
	if !ok || depth > 3 {
		return uuid.Nil, errUnmapped
	}
	if c.Name == "" && c.Parent != nil {
		return m.employee(c, depth)
	}
	in := m.input(c)
	if err := in.Validate(); err != nil {
		return uuid.Nil, errUnmapped
	}
	if existing, err := m.pushed(c, "customers"); err != nil || existing != uuid.Nil {
		if err == nil {
			err = m.save(id, existing, nil)
		}
		return existing, err
	}
	created, err := customers.Create(m.ctx, m.tx, m.a, in)
	if err != nil {
		return uuid.Nil, err
	}
	m.stats.Customers++
	return created.ID, m.save(id, created.ID, nil)
}

// numbers übernimmt die Kundennummern, die sevDesk führt. Eine Nummer, die ein anderer Kunde
// bereits hat, wird übersprungen.
func (m *mapper) numbers() error {
	want := map[uuid.UUID]string{}
	for _, c := range m.r.contacts {
		// Ansprechpartner tragen die Nummer ihrer Organisation.
		if c.Name == "" && c.Parent != nil {
			continue
		}
		if customer, ok := m.refs[c.ID]; ok {
			if number := clean(c.CustomerNumber, 200); number != "" || want[customer] == "" {
				want[customer] = number
			}
		}
	}
	var changed []uuid.UUID
	for customer, number := range want {
		var current string
		if err := m.tx.QueryRow(m.ctx, `SELECT number FROM customers WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, m.a.TenantID, customer).Scan(&current); err != nil {
			return err
		}
		if current != number {
			changed = append(changed, customer)
		}
	}
	// Erst freigeben, damit auch getauschte Nummern gelingen.
	if _, err := m.tx.Exec(m.ctx, `UPDATE customers SET number = '' WHERE tenant_id = $1 AND id = ANY($2)`, m.a.TenantID, changed); err != nil {
		return err
	}
	for _, customer := range changed {
		tag, err := m.tx.Exec(m.ctx, `
UPDATE customers SET number = $3, version = version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND ($3 = '' OR NOT EXISTS (SELECT 1 FROM customers WHERE tenant_id = $1 AND number = $3))`, m.a.TenantID, customer, want[customer])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			m.stats.Skipped++
			continue
		}
		m.stats.Numbers++
		if err := database.Audit(m.ctx, m.tx, m.a, "customer.number_synced", "customer", customer); err != nil {
			return err
		}
	}
	return nil
}

// employee ordnet eine Person ihrer Organisation zu, ohne Portalzugang.
func (m *mapper) employee(c sevdesk.Contact, depth int) (uuid.UUID, error) {
	customer, err := m.customer(c.Parent.ID, depth+1)
	if err != nil {
		return customer, err
	}
	in := m.contactInput(c)
	if in.FirstName == "" || in.LastName == "" {
		// Ohne vollständigen Namen kein Ansprechpartner, die Rechnungen bleiben zugeordnet.
		return customer, m.save(c.ID, customer, nil)
	}
	if existing, err := m.pushed(c, "contacts"); err != nil {
		return customer, err
	} else if existing != uuid.Nil {
		return customer, m.save(c.ID, customer, &existing)
	}
	contact, err := customers.ImportContact(m.ctx, m.tx, m.a, customer, in)
	if err != nil {
		return customer, err
	}
	m.stats.Contacts++
	return customer, m.save(c.ID, customer, &contact)
}

func (m *mapper) input(c sevdesk.Contact) customers.Input {
	address := m.r.addresses[c.ID]
	in := customers.Input{
		Kind: customers.Person, FirstName: clean(c.Surename, 200), LastName: clean(c.Familyname, 200),
		Email: m.r.emails[c.ID], Phone: m.r.phones[c.ID],
		Street: clean(address.Street, 200), PostalCode: clean(address.Zip, 200), City: clean(address.City, 200),
	}
	if address.Country != nil {
		if code := strings.ToUpper(clean(address.Country.Code, 10)); len(code) == 2 {
			in.Country = code
		}
	}
	if name := clean(c.Name, 200); name != "" {
		in.Kind, in.Name, in.FirstName, in.LastName = customers.Organization, name, "", ""
		in.VATID = clean(c.VATNumber, 200)
		if c.GovernmentAgency == "1" {
			in.LeitwegID = clean(c.BuyerReference, 200)
		}
	}
	return in
}

// documents lädt fehlende oder veraltete PDF-Dateien, jede in eigener Transaktion.
func (s *Syncer) documents(ctx context.Context, j job, client *sevdesk.Client, stats *Stats) error {
	type pending struct {
		id       uuid.UUID
		kind     string
		external string
		hash     []byte
	}
	var list []pending
	err := s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT id, kind, external_id, content_hash FROM invoices
WHERE tenant_id = $1 AND issuer = $2 AND status <> 'draft' AND removed_at IS NULL AND document_hash IS DISTINCT FROM content_hash
ORDER BY invoice_date DESC`, j.tenant, billing.Provider)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (p pending, err error) {
			err = row.Scan(&p.id, &p.kind, &p.external, &p.hash)
			return p, err
		})
		return err
	})
	if err != nil {
		return err
	}
	// Vor Ablauf der Sperre aufhören; der Rest folgt beim nächsten Lauf.
	deadline := j.started.Add(lease - 5*time.Minute)
	for _, p := range list {
		if time.Now().After(deadline) {
			return nil
		}
		fetch := client.InvoicePDF
		if p.kind == "quote" {
			fetch = client.OrderPDF
		}
		pdf, err := fetch(ctx, p.external)
		if err != nil {
			return userError{err}
		}
		if len(pdf) > maxPDF {
			s.Log.Warn("document too large", "tenant", j.tenant, "invoice", p.id)
			continue
		}
		var xmlBytes []byte
		if p.kind == "invoice" {
			if fetchedXML, xErr := client.InvoiceXML(ctx, p.external); xErr == nil && len(fetchedXML) > 0 && len(fetchedXML) <= maxPDF {
				xmlBytes = fetchedXML
			} else if errors.Is(xErr, sevdesk.ErrUnauthorized) {
				return userError{xErr}
			}
		}
		sum := sha256.Sum256(pdf)
		err = s.inTenant(ctx, j, func(tx pgx.Tx, a database.Actor) error {
			if _, err := tx.Exec(ctx, `INSERT INTO invoice_documents (tenant_id, invoice_id, sha256, content, format) VALUES ($1, $2, $3, $4, 'pdf') ON CONFLICT DO NOTHING`, j.tenant, p.id, sum[:], pdf); err != nil {
				return err
			}
			if len(xmlBytes) > 0 {
				xmlSum := sha256.Sum256(xmlBytes)
				if _, err := tx.Exec(ctx, `INSERT INTO invoice_documents (tenant_id, invoice_id, sha256, content, format) VALUES ($1, $2, $3, $4, 'xrechnung_xml') ON CONFLICT DO NOTHING`, j.tenant, p.id, xmlSum[:], xmlBytes); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, `UPDATE invoices SET document_hash = $3 WHERE tenant_id = $1 AND id = $2`, j.tenant, p.id, p.hash)
			return err
		})
		if err != nil {
			return err
		}
		stats.Documents++
		if len(xmlBytes) > 0 {
			stats.XMLDocuments++
		}
	}
	// PDFs für Auftragsbestätigungen (AB) und Lieferscheine (LI) nachladen.
	var pendingDocs []struct {
		id       uuid.UUID
		external string
	}
	err = s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT id, external_id FROM external_documents
WHERE tenant_id = $1 AND provider = $2 AND status <> 'draft' AND removed_at IS NULL AND pdf_content IS NULL
ORDER BY doc_date DESC LIMIT 50`, j.tenant, billing.Provider)
		if err != nil {
			return err
		}
		pendingDocs, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d struct {
			id       uuid.UUID
			external string
		}, err error) {
			err = row.Scan(&d.id, &d.external)
			return d, err
		})
		return err
	})
	if err != nil {
		return err
	}
	for _, d := range pendingDocs {
		if time.Now().After(deadline) {
			return nil
		}
		pdf, err := client.OrderPDF(ctx, d.external)
		if err != nil {
			if errors.Is(err, sevdesk.ErrUnauthorized) {
				return userError{err}
			}
			continue
		}
		if len(pdf) > maxPDF {
			continue
		}
		sum := sha256.Sum256(pdf)
		if err := s.inTenant(ctx, j, func(tx pgx.Tx, _ database.Actor) error {
			_, err := tx.Exec(ctx, `UPDATE external_documents SET pdf_sha256 = $3, pdf_content = $4 WHERE tenant_id = $1 AND id = $2`,
				j.tenant, d.id, sum[:], pdf)
			return err
		}); err != nil {
			return err
		}
		stats.ExternalDocumentPDFs++
	}
	return nil
}
