package printing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

const (
	// PairingLifetime: So lange gilt ein Kopplungscode.
	PairingLifetime = 15 * time.Minute
	// HeartbeatSeconds: Takt der Lebenszeichen; nach drei verpassten gilt ein Gateway als offline.
	HeartbeatSeconds = 30
	// MaxAttempts: Nach so vielen Druckfehlern bleibt ein Auftrag für die Verwaltung liegen.
	MaxAttempts = 3
	tokenPrefix = "mpg_"
)

var (
	// ErrGatewayAuth: Kopplungscode oder Zugang ungültig, abgelaufen oder widerrufen.
	ErrGatewayAuth = errors.New("print gateway authentication failed")
)

// Printer ist ein Drucker an einem Gateway.
type Printer struct {
	GatewayID    uuid.UUID        `json:"gatewayId"`
	PrinterID    string           `json:"printerId"`
	Name         string           `json:"name"`
	URI          string           `json:"uri"`
	Color        bool             `json:"color"`
	Duplex       bool             `json:"duplex"`
	State        string           `json:"state"`
	StateMessage string           `json:"stateMessage"`
	Supplies     map[string]int32 `json:"supplies"`
	IsDefault    bool             `json:"isDefault"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// Gateway ist ein Druck-Gateway beim Mandanten.
type Gateway struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	Status           string     `json:"status"`
	Version          string     `json:"version"`
	Hostname         string     `json:"hostname"`
	LastSeenAt       *time.Time `json:"lastSeenAt"`
	Online           bool       `json:"online"`
	PairingExpiresAt *time.Time `json:"pairingExpiresAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	Printers         []Printer  `json:"printers"`
}

// Pairing ist ein neuer Kopplungscode; er wird nur einmal angezeigt.
type Pairing struct {
	Gateway   Gateway   `json:"gateway"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func hashSecret(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// newPairingCode erzeugt einen gut abtippbaren Code wie „K7QM-3XPA“ (ohne 0/O/1/I).
func newPairingCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 0, 9)
	for i, v := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(v)%len(alphabet)])
	}
	return string(out), nil
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
}

// ListGateways liefert alle Gateways mit Druckern (Verwaltung).
func ListGateways(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Gateway, error) {
	rows, err := tx.Query(ctx, `
SELECT id, name, status, version, hostname, last_seen_at, pairing_expires_at, created_at
FROM print_gateways WHERE tenant_id = $1 AND status <> 'revoked' ORDER BY created_at, id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	gateways, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g Gateway, err error) {
		err = row.Scan(&g.ID, &g.Name, &g.Status, &g.Version, &g.Hostname, &g.LastSeenAt, &g.PairingExpiresAt, &g.CreatedAt)
		g.Online = g.LastSeenAt != nil && time.Since(*g.LastSeenAt) < 3*HeartbeatSeconds*time.Second
		if g.PairingExpiresAt != nil && g.PairingExpiresAt.Before(time.Now()) {
			g.PairingExpiresAt = nil
		}
		g.Printers = []Printer{}
		return g, err
	})
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `
SELECT gateway_id, printer_id, name, uri, color, duplex, state, state_message, supplies, is_default, updated_at
FROM print_printers WHERE tenant_id = $1 ORDER BY name, printer_id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	printers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Printer, err error) {
		var supplies []byte
		err = row.Scan(&p.GatewayID, &p.PrinterID, &p.Name, &p.URI, &p.Color, &p.Duplex, &p.State, &p.StateMessage, &supplies, &p.IsDefault, &p.UpdatedAt)
		p.Supplies = map[string]int32{}
		_ = json.Unmarshal(supplies, &p.Supplies)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	for i := range gateways {
		for _, p := range printers {
			if p.GatewayID == gateways[i].ID {
				gateways[i].Printers = append(gateways[i].Printers, p)
			}
		}
	}
	return gateways, nil
}

func getGateway(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Gateway, error) {
	list, err := ListGateways(ctx, tx, a)
	if err != nil {
		return Gateway{}, err
	}
	for _, g := range list {
		if g.ID == id {
			return g, nil
		}
	}
	return Gateway{}, customers.ErrNotFound
}

// CreateGateway legt ein Gateway an und liefert den Kopplungscode (15 Minuten gültig).
func CreateGateway(ctx context.Context, tx pgx.Tx, a database.Actor, name string) (Pairing, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return Pairing{}, customers.ValidationError{"name": "Name mit höchstens 100 Zeichen angeben."}
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO print_gateways (tenant_id, name) VALUES ($1, $2) RETURNING id`,
		a.TenantID, name).Scan(&id); err != nil {
		return Pairing{}, err
	}
	if err := database.Audit(ctx, tx, a, "print.gateway_created", "print_gateway", id); err != nil {
		return Pairing{}, err
	}
	return NewPairingCode(ctx, tx, a, id)
}

// NewPairingCode erzeugt einen neuen Kopplungscode, z. B. für eine Neuinstallation. Ein bereits
// gekoppeltes Gateway behält seinen Zugang, bis es mit dem neuen Code koppelt.
func NewPairingCode(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Pairing, error) {
	code, err := newPairingCode()
	if err != nil {
		return Pairing{}, err
	}
	expires := time.Now().Add(PairingLifetime).Truncate(time.Second)
	tag, err := tx.Exec(ctx, `
UPDATE print_gateways SET pairing_code_hash = $3, pairing_expires_at = $4
WHERE tenant_id = $1 AND id = $2 AND status <> 'revoked'`, a.TenantID, id, hashSecret(normalizeCode(code)), expires)
	if err != nil {
		return Pairing{}, err
	}
	if tag.RowsAffected() == 0 {
		return Pairing{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "print.gateway_pairing_code", "print_gateway", id); err != nil {
		return Pairing{}, err
	}
	g, err := getGateway(ctx, tx, a, id)
	return Pairing{Gateway: g, Code: code, ExpiresAt: expires}, err
}

// RevokeGateway sperrt ein Gateway; zugewiesene Aufträge gehen zurück in die Warteschlange.
func RevokeGateway(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
UPDATE print_gateways SET status = 'revoked', secret_hash = NULL, pairing_code_hash = NULL, pairing_expires_at = NULL
WHERE tenant_id = $1 AND id = $2 AND status <> 'revoked'`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM print_printers WHERE tenant_id = $1 AND gateway_id = $2`, a.TenantID, id); err != nil {
		return err
	}
	if err := requeueGatewayJobs(ctx, tx, a, id, nil, "Gateway gesperrt"); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "print.gateway_revoked", "print_gateway", id)
}

// SetDefaultPrinter legt den Drucker fest, an den Aufträge gehen.
func SetDefaultPrinter(ctx context.Context, tx pgx.Tx, a database.Actor, gateway uuid.UUID, printer string) error {
	if _, err := tx.Exec(ctx, `UPDATE print_printers SET is_default = false WHERE tenant_id = $1 AND is_default`, a.TenantID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE print_printers SET is_default = true WHERE tenant_id = $1 AND gateway_id = $2 AND printer_id = $3`,
		a.TenantID, gateway, printer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "print.default_printer", "print_gateway", gateway)
}

// PairResult sind die Zugangsdaten nach erfolgreicher Kopplung (Geheimnis nur einmal).
type PairResult struct {
	GatewayID uuid.UUID `json:"gatewayId"`
	TenantID  uuid.UUID `json:"tenantId"`
	Secret    string    `json:"secret"`
	Token     string    `json:"token"`
}

// findAsWorker liest Gateways ohne Mandantenkontext (Kopplung und Anmeldung).
func findAsWorker(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) (uuid.UUID, uuid.UUID, []byte, string, error) {
	var tenant, id uuid.UUID
	var secret []byte
	var status string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.worker', 'on', true)`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, query, args...).Scan(&tenant, &id, &secret, &status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrGatewayAuth
	}
	return tenant, id, secret, status, err
}

// PairGateway tauscht einen Kopplungscode gegen Zugangsdaten.
func PairGateway(ctx context.Context, pool *pgxpool.Pool, code, hostname, version string) (PairResult, error) {
	tenant, id, _, _, err := findAsWorker(ctx, pool, `
SELECT tenant_id, id, coalesce(secret_hash, ''::bytea), status FROM print_gateways
WHERE pairing_code_hash = $1 AND pairing_expires_at > now() AND status <> 'revoked'`, hashSecret(normalizeCode(code)))
	if err != nil {
		return PairResult{}, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return PairResult{}, err
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	err = database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		tag, err := tx.Exec(ctx, `
UPDATE print_gateways SET status = 'active', secret_hash = $3, pairing_code_hash = NULL, pairing_expires_at = NULL,
  hostname = left($4, 200), version = left($5, 100), last_seen_at = now()
WHERE tenant_id = $1 AND id = $2 AND pairing_expires_at > now()`, tenant, id, hashSecret(secret), hostname, version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrGatewayAuth
		}
		return database.Audit(ctx, tx, a, "print.gateway_paired", "print_gateway", id)
	})
	if err != nil {
		return PairResult{}, err
	}
	return PairResult{GatewayID: id, TenantID: tenant, Secret: secret, Token: tokenPrefix + id.String() + "_" + secret}, nil
}

// AuthenticateGateway prüft „mpg_<gatewayId>_<secret>“ und liefert Mandant und Gateway.
func AuthenticateGateway(ctx context.Context, pool *pgxpool.Pool, token string) (uuid.UUID, uuid.UUID, error) {
	rest, ok := strings.CutPrefix(token, tokenPrefix)
	if !ok || len(rest) < 38 || rest[36] != '_' {
		return uuid.Nil, uuid.Nil, ErrGatewayAuth
	}
	id, err := uuid.Parse(rest[:36])
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrGatewayAuth
	}
	tenant, _, stored, status, err := findAsWorker(ctx, pool, `
SELECT tenant_id, id, coalesce(secret_hash, ''::bytea), status FROM print_gateways WHERE id = $1`, id)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if status != "active" || len(stored) == 0 || subtle.ConstantTimeCompare(stored, hashSecret(rest[37:])) != 1 {
		return uuid.Nil, uuid.Nil, ErrGatewayAuth
	}
	return tenant, id, nil
}

// requireActive: Ein gesperrtes Gateway darf in einer noch offenen Verbindung nichts mehr ändern
// (keine Drucker melden, keine Aufträge bekommen oder als gedruckt markieren).
func requireActive(ctx context.Context, tx pgx.Tx, tenant, gateway uuid.UUID) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT status = 'active' FROM print_gateways WHERE tenant_id = $1 AND id = $2 FOR SHARE`,
		tenant, gateway).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !active {
		return ErrGatewayAuth
	}
	return err
}

// GatewayPrinter ist der Druckerzustand, wie ihn das Gateway meldet.
type GatewayPrinter struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	URI          string           `json:"uri"`
	Color        bool             `json:"color"`
	Duplex       bool             `json:"duplex"`
	State        string           `json:"state"`
	StateMessage string           `json:"stateMessage"`
	Supplies     map[string]int32 `json:"supplies"`
}

func printerState(s string) string {
	switch s {
	case "PRINTER_STATE_IDLE":
		return "idle"
	case "PRINTER_STATE_PRINTING":
		return "printing"
	case "PRINTER_STATE_STOPPED":
		return "stopped"
	case "PRINTER_STATE_OFFLINE":
		return "offline"
	}
	return "unknown"
}

// ReportPrinters speichert Lebenszeichen und Drucker; nicht mehr gemeldete Drucker entfallen.
func ReportPrinters(ctx context.Context, pool *pgxpool.Pool, tenant, gateway uuid.UUID, printers []GatewayPrinter, hostname, version string) error {
	return database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		if err := requireActive(ctx, tx, tenant, gateway); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE print_gateways SET last_seen_at = now(),
  hostname = CASE WHEN $3 <> '' THEN left($3, 200) ELSE hostname END,
  version = CASE WHEN $4 <> '' THEN left($4, 100) ELSE version END
WHERE tenant_id = $1 AND id = $2`, tenant, gateway, hostname, version); err != nil {
			return err
		}
		if len(printers) > 50 {
			printers = printers[:50]
		}
		ids := make([]string, 0, len(printers))
		for _, p := range printers {
			id := strings.TrimSpace(p.ID)
			if id == "" || len(id) > 200 {
				continue
			}
			ids = append(ids, id)
			supplies, err := json.Marshal(p.Supplies)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO print_printers (tenant_id, gateway_id, printer_id, name, uri, color, duplex, state, state_message, supplies, updated_at)
VALUES ($1, $2, $3, left($4, 200), left($5, 500), $6, $7, $8, left($9, 500), $10, now())
ON CONFLICT (tenant_id, gateway_id, printer_id) DO UPDATE SET
  name = EXCLUDED.name, uri = EXCLUDED.uri, color = EXCLUDED.color, duplex = EXCLUDED.duplex,
  state = EXCLUDED.state, state_message = EXCLUDED.state_message, supplies = EXCLUDED.supplies, updated_at = now()`,
				tenant, gateway, id, p.Name, p.URI, p.Color, p.Duplex, printerState(p.State), p.StateMessage, supplies); err != nil {
				return err
			}
			p.ID = id
			if err := notifySupplies(ctx, tx, tenant, gateway, p); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `DELETE FROM print_printers WHERE tenant_id = $1 AND gateway_id = $2 AND NOT (printer_id = ANY($3))`,
			tenant, gateway, ids)
		return err
	})
}

// requeueGatewayJobs stellt Aufträge eines Gateways zurück (außer den genannten aktiven).
func requeueGatewayJobs(ctx context.Context, tx pgx.Tx, a database.Actor, gateway uuid.UUID, keep []uuid.UUID, note string) error {
	rows, err := tx.Query(ctx, `
UPDATE print_jobs SET status = 'queued', status_note = $4, gateway_id = NULL, printer_id = NULL, assigned_at = NULL
WHERE tenant_id = $1 AND gateway_id = $2 AND status = 'printing' AND NOT (id = ANY($3))
RETURNING id`, a.TenantID, gateway, keep, note)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := addEvent(ctx, tx, a, id, JobQueued, "gateway", note, uuid.Nil); err != nil {
			return err
		}
	}
	return nil
}

// HelloGateway gleicht nach dem Verbindungsaufbau ab: Aufträge, die das Gateway nicht mehr
// kennt, gehen zurück in die Warteschlange.
func HelloGateway(ctx context.Context, pool *pgxpool.Pool, tenant, gateway uuid.UUID, printers []GatewayPrinter, hostname, version string, active []string) error {
	if err := ReportPrinters(ctx, pool, tenant, gateway, printers, hostname, version); err != nil {
		return err
	}
	keep := []uuid.UUID{}
	for _, raw := range active {
		if id, err := uuid.Parse(raw); err == nil {
			keep = append(keep, id)
		}
	}
	return database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		return requeueGatewayJobs(ctx, tx, a, gateway, keep, "Gateway neu verbunden, Auftrag wird erneut gedruckt")
	})
}

// Assignment ist ein Auftrag für das Gateway (AssignJob im Vertrag).
type Assignment struct {
	JobID     string `json:"jobId"`
	PrinterID string `json:"printerId"`
	FileURL   string `json:"fileUrl"`
	SHA256    string `json:"sha256"`
	Pages     int32  `json:"pages"`
	Color     bool   `json:"color"`
	Duplex    bool   `json:"duplex"`
	Copies    int32  `json:"copies"`
	Title     string `json:"title"`
}

// NextAssignment weist dem Gateway den ältesten wartenden Auftrag zu – höchstens einen
// gleichzeitig je Gateway. Die Druckdatei (Trennseite und Brief) wird dabei erzeugt und
// gespeichert, damit Prüfsumme und Abruf übereinstimmen.
func NextAssignment(ctx context.Context, pool *pgxpool.Pool, tenant, gateway uuid.UUID) (*Assignment, error) {
	var out *Assignment
	err := database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		if err := requireActive(ctx, tx, tenant, gateway); err != nil {
			return err
		}
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM print_jobs WHERE tenant_id = $1 AND gateway_id = $2 AND status = 'printing')`,
			tenant, gateway).Scan(&busy); err != nil || busy {
			return err
		}
		// Standarddrucker, wenn er an diesem Gateway hängt und bereit ist; sonst der erste bereite.
		var printer string
		var color bool
		err := tx.QueryRow(ctx, `
SELECT printer_id, color FROM print_printers
WHERE tenant_id = $1 AND gateway_id = $2 AND state IN ('idle', 'printing', 'unknown')
ORDER BY is_default DESC, name, printer_id LIMIT 1`, tenant, gateway).Scan(&printer, &color)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
SELECT id FROM print_jobs
WHERE tenant_id = $1 AND status = 'queued' AND content IS NOT NULL AND attempts < $2 AND (NOT color OR $3)
ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`, tenant, MaxAttempts, color).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		file, err := JobPrintFile(ctx, tx, a, id)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(file.Content)
		pages, err := inspectPDF(ctx, file.Content)
		if err != nil {
			return err
		}
		var job Job
		if job, err = GetJob(ctx, tx, a, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE print_jobs SET status = 'printing', status_note = '', printing_at = now(), gateway_id = $3, printer_id = $4,
  assigned_at = now(), print_file = $5, print_sha256 = $6
WHERE tenant_id = $1 AND id = $2`, tenant, id, gateway, printer, file.Content, sum[:]); err != nil {
			return err
		}
		if err := addEvent(ctx, tx, a, id, JobPrinting, "gateway", "An Drucker "+printer+" übergeben", uuid.Nil); err != nil {
			return err
		}
		out = &Assignment{
			JobID: id.String(), PrinterID: printer, FileURL: "/v1/print-gateway/jobs/" + id.String() + "/file",
			SHA256: hex.EncodeToString(sum[:]), Pages: int32(pages), Color: job.Color, Duplex: job.Duplex, Copies: 1, Title: job.Title,
		}
		return nil
	})
	return out, err
}

// GatewayFile liefert die zugewiesene Druckdatei – nur dem Gateway, dem der Auftrag gehört.
func GatewayFile(ctx context.Context, pool *pgxpool.Pool, tenant, gateway, job uuid.UUID) ([]byte, error) {
	var content []byte
	err := database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT print_file FROM print_jobs WHERE tenant_id = $1 AND id = $2 AND gateway_id = $3 AND status = 'printing' AND print_file IS NOT NULL`,
			tenant, job, gateway).Scan(&content)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = customers.ErrNotFound
	}
	return content, err
}

// StillAssigned prüft, ob ein Auftrag noch bei diesem Gateway liegt (sonst CancelJob senden).
func StillAssigned(ctx context.Context, pool *pgxpool.Pool, tenant, gateway, job uuid.UUID) (bool, error) {
	var ok bool
	err := database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM print_jobs WHERE tenant_id = $1 AND id = $2 AND gateway_id = $3 AND status = 'printing')`,
			tenant, job, gateway).Scan(&ok)
	})
	return ok, err
}

// GatewayJobUpdate verarbeitet eine Rückmeldung: gedruckt, oder bei Fehler zurück in die
// Warteschlange (nach MaxAttempts Fehlversuchen entscheidet die Verwaltung).
func GatewayJobUpdate(ctx context.Context, pool *pgxpool.Pool, tenant, gateway, job uuid.UUID, state, message string) error {
	message = strings.TrimSpace(message)
	if utf8.RuneCountInString(message) > 500 {
		message = string([]rune(message)[:500])
	}
	return database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		if err := requireActive(ctx, tx, tenant, gateway); err != nil {
			return err
		}
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM print_jobs WHERE tenant_id = $1 AND id = $2 AND gateway_id = $3 FOR UPDATE`,
			tenant, job, gateway).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != JobPrinting) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		switch state {
		case "JOB_STATE_ACCEPTED", "JOB_STATE_PRINTING":
			return nil
		case "JOB_STATE_PRINTED":
			if _, err := tx.Exec(ctx, `UPDATE print_jobs SET status = 'printed', printed_at = now(), status_note = '' WHERE tenant_id = $1 AND id = $2`,
				tenant, job); err != nil {
				return err
			}
			return addEvent(ctx, tx, a, job, JobPrinted, "gateway", message, uuid.Nil)
		case "JOB_STATE_FAILED", "JOB_STATE_REJECTED":
			note := "Druckfehler"
			if message != "" {
				note += ": " + message
			}
			var attempts int
			if err := tx.QueryRow(ctx, `
UPDATE print_jobs SET status = 'queued', attempts = attempts + 1, status_note = $3,
  gateway_id = NULL, printer_id = NULL, assigned_at = NULL
WHERE tenant_id = $1 AND id = $2 RETURNING attempts`, tenant, job, note).Scan(&attempts); err != nil {
				return err
			}
			if attempts >= MaxAttempts {
				note = fmt.Sprintf("%s (nach %d Versuchen angehalten, bitte prüfen)", note, attempts)
				var title string
				if err := tx.QueryRow(ctx, `UPDATE print_jobs SET status_note = $3 WHERE tenant_id = $1 AND id = $2 RETURNING title`,
					tenant, job, note).Scan(&title); err != nil {
					return err
				}
				if err := notifyStaff(ctx, tx, tenant, "print.job_held", "Druckauftrag angehalten: "+title, note, "/print"); err != nil {
					return err
				}
			}
			return addEvent(ctx, tx, a, job, JobQueued, "gateway", note, uuid.Nil)
		}
		return customers.ValidationError{"state": "Unbekannter Status."}
	})
}
