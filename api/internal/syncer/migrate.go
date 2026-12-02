package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

var validMigrationPrefixRe = regexp.MustCompile(`^[A-Z0-9]{1,8}$`)

// MigrationInput startet eine einmalige Übernahme bestehender sevDesk-Inhalte nach Manduo,
// ohne sevDesk dauerhaft zu verbinden oder bestehende Manduo-Daten zu löschen.
type MigrationInput struct {
	Token        string `json:"token"`
	CutoverDate  string `json:"cutoverDate"`
	NumberPrefix string `json:"numberPrefix"`
}

// MigrationResult beschreibt das Ergebnis der einmaligen sevDesk-Migration nach Manduo.
type MigrationResult struct {
	Stats        Stats  `json:"stats"`
	NumberPrefix string `json:"numberPrefix"`
	CutoverDate  string `json:"cutoverDate"`
	Disconnected bool   `json:"disconnected"`
}

// MigrateOnce übernimmt Kunden, Kontakte, Artikel, Angebote, Rechnungen, PDFs, AB und Lieferscheine
// einmalig aus sevDesk nach Manduo, ohne den Token zu speichern oder Manduo auf sevDesk-Führung umzustellen.
func MigrateOnce(
	ctx context.Context,
	pool *pgxpool.Pool,
	a database.Actor,
	in MigrationInput,
	client *sevdesk.Client,
) (MigrationResult, error) {
	v := customers.ValidationError{}
	token := strings.TrimSpace(in.Token)
	if !sevdesk.ValidToken(token) {
		v["token"] = "Bitte einen gültigen sevDesk-API-Token angeben."
	}
	cutoverDate := strings.TrimSpace(in.CutoverDate)
	if cutoverDate == "" {
		cutoverDate = time.Now().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, cutoverDate); err != nil {
		v["cutoverDate"] = "Ungültiges Stichtagsdatum (JJJJ-MM-TT)."
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.NumberPrefix))
	if prefix != "" && !validMigrationPrefixRe.MatchString(prefix) {
		v["numberPrefix"] = "Nur 1 bis 8 Großbuchstaben oder Ziffern erlaubt."
	}
	if len(v) > 0 {
		return MigrationResult{}, v
	}

	if client == nil {
		client = sevdesk.New(sevdesk.BaseURL, token)
	}
	started := time.Now().UTC()
	remote, err := fetch(ctx, client)
	if err != nil {
		return MigrationResult{}, err
	}

	var stats Stats
	var effectivePrefix string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		// Integrationszeile ohne Token & ohne Wipe anlegen, damit apply() sauber importiert
		// und sevDesk nicht dauerhaft verbunden wird.
		if _, err := tx.Exec(ctx, `
INSERT INTO integrations (tenant_id, provider, secret, next_run_at, wipe_pending)
VALUES ($1, $2, NULL, NULL, false)
ON CONFLICT (tenant_id, provider) DO UPDATE
SET wipe_pending = false`, a.TenantID, billing.Provider); err != nil {
			return err
		}
		if err := apply(ctx, tx, a, remote, started, &stats); err != nil {
			return err
		}
		if prefix != "" {
			if _, err := tx.Exec(ctx, `UPDATE tenants SET invoice_prefix = $2 WHERE id = $1`, a.TenantID, prefix); err != nil {
				return err
			}
			effectivePrefix = prefix
		} else {
			_ = tx.QueryRow(ctx, `SELECT invoice_prefix FROM tenants WHERE id = $1`, a.TenantID).Scan(&effectivePrefix)
		}
		if effectivePrefix == "" {
			effectivePrefix = "RE"
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO billing_cutovers (tenant_id, from_master, to_master, cutover_date, number_prefix, executed_by)
VALUES ($1, 'sevdesk', 'manduo', $2::date, $3, $4)`, a.TenantID, cutoverDate, effectivePrefix, a.UserID); err != nil {
			return err
		}
		return database.Audit(ctx, tx, a, "sevdesk.migrated_to_manduo", "tenant", a.TenantID)
	})
	if err != nil {
		return MigrationResult{}, err
	}

	// PDFs & XMLs der importierten Rechnungen und Angebote nachladen.
	_ = fetchMigratedDocuments(ctx, pool, a, client, &stats)

	// Lauf im Synchronisationsverlauf dokumentieren.
	rawStats, _ := json.Marshal(stats)
	_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
INSERT INTO sync_runs (tenant_id, provider, started_at, finished_at, error, stats)
VALUES ($1, $2, $3, now(), NULL, $4)`, a.TenantID, billing.Provider, started, rawStats)
		return err
	})

	return MigrationResult{
		Stats:        stats,
		NumberPrefix: effectivePrefix,
		CutoverDate:  cutoverDate,
		Disconnected: true,
	}, nil
}

func fetchMigratedDocuments(ctx context.Context, pool *pgxpool.Pool, a database.Actor, client *sevdesk.Client, stats *Stats) error {
	type pending struct {
		id       uuid.UUID
		kind     string
		external string
		hash     []byte
	}
	var list []pending
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT id, kind, external_id, content_hash FROM invoices
WHERE tenant_id = $1 AND issuer = $2 AND status <> 'draft' AND removed_at IS NULL AND document_hash IS DISTINCT FROM content_hash
ORDER BY invoice_date DESC`, a.TenantID, billing.Provider)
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
	for _, p := range list {
		var (
			pdf []byte
			err error
		)
		if p.kind == "quote" {
			pdf, err = client.OrderPDF(ctx, p.external)
		} else {
			pdf, err = client.InvoicePDF(ctx, p.external)
		}
		if err != nil || len(pdf) == 0 || len(pdf) > maxPDF {
			continue
		}
		sum := sha256.Sum256(pdf)
		_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := database.Enter(ctx, tx, a); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO invoice_documents (tenant_id, invoice_id, format, sha256, content)
VALUES ($1, $2, 'pdf', $3, $4)`, a.TenantID, p.id, sum[:], pdf); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE invoices SET document_hash = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, p.id, p.hash)
			if err == nil {
				stats.Documents++
			}
			return err
		})
	}
	return nil
}
