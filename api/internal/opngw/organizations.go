// Package opngw synchronisiert Manduo-Mandanten als Organizations im opngw-Nutzerverzeichnis.
package opngw

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/jobs"
)

// JobKindSyncOrg ist der Outbox-Job-Typ zum Anlegen/Aktualisieren einer Mandanten-Organization in opngw.
const JobKindSyncOrg = "opngw.organization.sync"

// Organization entspricht dem Antwortobjekt der opngw Management-API (/organizations).
type Organization struct {
	ID         uuid.UUID  `json:"id"`
	RealmID    uuid.UUID  `json:"realm_id"`
	Name       string     `json:"name"`
	Members    int64      `json:"members"`
	DisabledAt *time.Time `json:"disabled_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type organizationInput struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
}

type organizationPage struct {
	Organizations []Organization `json:"organizations"`
	Total         int64          `json:"total"`
}

// Client spricht die opngw Management-API für ein bestimmtes Nutzerverzeichnis (Realm).
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient erzeugt einen Client für /api/v1/tenants/{tenant}/realms/{realm}.
func NewClient(controlURL string, tenantID, realmID uuid.UUID, token, caFile string) (*Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read opngw CA file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid PEM in opngw CA file")
		}
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}
	}
	base := fmt.Sprintf("%s/api/v1/tenants/%s/realms/%s",
		strings.TrimRight(controlURL, "/"), tenantID.String(), realmID.String())
	return &Client{
		baseURL: base,
		token:   token,
		http:    &http.Client{Timeout: 15 * time.Second, Transport: transport},
	}, nil
}

// normalizeOrgName bereinigt den Mandantennamen auf opngws 1–100 Zeichen ohne Steuerzeichen.
func normalizeOrgName(raw string) (string, error) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	runes := []rune(strings.TrimSpace(b.String()))
	if len(runes) == 0 {
		return "", errors.New("organization name is empty")
	}
	if len(runes) > 100 {
		runes = runes[:100]
	}
	return string(runes), nil
}

// EnsureOrganization legt eine Organization im opngw-Verzeichnis an oder aktualisiert sie idempotent.
// Bei einer bestehenden Verknüpfung (existingID != nil) wird der Name per PUT aktualisiert.
// Meldet POST wegen eines früheren Versuchs oder einer vorhandenen Firma HTTP 409, wird die
// bestehende Organization per Namenssuche ermittelt und übernommen.
func (c *Client) EnsureOrganization(ctx context.Context, existingID *uuid.UUID, rawName string) (Organization, error) {
	name, err := normalizeOrgName(rawName)
	if err != nil {
		return Organization{}, err
	}
	if existingID != nil && *existingID != uuid.Nil {
		org, status, err := c.putOrganization(ctx, *existingID, name)
		if err == nil {
			return org, nil
		}
		if status != http.StatusNotFound {
			return Organization{}, err
		}
	}

	org, status, err := c.createOrganization(ctx, name)
	if err == nil {
		return org, nil
	}
	if status != http.StatusConflict {
		return Organization{}, err
	}
	found, err := c.findOrganizationByName(ctx, name)
	if err != nil {
		return Organization{}, fmt.Errorf("organization %q already exists in opngw, lookup failed: %w", name, err)
	}
	return found, nil
}

func (c *Client) createOrganization(ctx context.Context, name string) (Organization, int, error) {
	return c.doJSON(ctx, http.MethodPost, c.baseURL+"/organizations", organizationInput{Name: name, Disabled: false}, http.StatusCreated)
}

func (c *Client) putOrganization(ctx context.Context, id uuid.UUID, name string) (Organization, int, error) {
	return c.doJSON(ctx, http.MethodPut, c.baseURL+"/organizations/"+id.String(), organizationInput{Name: name, Disabled: false}, http.StatusOK)
}

func (c *Client) findOrganizationByName(ctx context.Context, name string) (Organization, error) {
	endpoint := c.baseURL + "/organizations?q=" + url.QueryEscape(name) + "&limit=100"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Organization{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return Organization{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Organization{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Organization{}, fmt.Errorf("opngw list organizations returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var page organizationPage
	if err := json.Unmarshal(body, &page); err != nil {
		return Organization{}, fmt.Errorf("decode opngw organizations page: %w", err)
	}
	for _, org := range page.Organizations {
		if strings.EqualFold(strings.TrimSpace(org.Name), name) {
			return org, nil
		}
	}
	return Organization{}, fmt.Errorf("organization %q not found in opngw directory", name)
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, payload any, wantStatus int) (Organization, int, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Organization{}, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return Organization{}, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return Organization{}, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Organization{}, resp.StatusCode, err
	}
	if resp.StatusCode != wantStatus {
		return Organization{}, resp.StatusCode, fmt.Errorf("opngw %s %s returned HTTP %d: %s",
			method, endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var org Organization
	if err := json.Unmarshal(body, &org); err != nil {
		return Organization{}, resp.StatusCode, fmt.Errorf("decode opngw organization: %w", err)
	}
	if org.ID == uuid.Nil {
		return Organization{}, resp.StatusCode, errors.New("opngw returned empty organization id")
	}
	return org, resp.StatusCode, nil
}

// EnqueueOrganizationSync merkt die Synchronisation des Mandanten mit opngw transaktional in outbox_jobs vor.
func EnqueueOrganizationSync(ctx context.Context, tx pgx.Tx, a database.Actor) (uuid.UUID, error) {
	return jobs.Enqueue(ctx, tx, a, jobs.Input{
		Kind:        JobKindSyncOrg,
		DedupeKey:   "tenant:" + a.TenantID.String(),
		Payload:     map[string]any{"tenantId": a.TenantID},
		MaxAttempts: 6,
	})
}

// SyncHandler erzeugt den jobs.Handler, der einen Mandanten samt Mitgliedern, Rollen,
// Gruppen und Profilfeldern im opngw-Verzeichnis anlegt bzw. abgleicht.
func SyncHandler(client *Client, oidcIssuer string, log *slog.Logger) jobs.Handler {
	issuer := strings.TrimSpace(oidcIssuer)
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, _ jobs.Job) error {
		if client == nil {
			return errors.New("opngw management client is not configured")
		}
		if issuer == "" {
			return errors.New("OIDC issuer is required to link opngw organization")
		}
		var slug, name, currentIssuer string
		var currentOrg uuid.NullUUID
		if err := tx.QueryRow(ctx, `
SELECT slug, name, coalesce(opngw_issuer, ''), opngw_organization_id
FROM tenants
WHERE id = $1
FOR UPDATE`, a.TenantID).Scan(&slug, &name, &currentIssuer, &currentOrg); err != nil {
			return err
		}
		if currentOrg.Valid && currentIssuer != "" && currentIssuer != issuer {
			return fmt.Errorf("tenant %s is already linked to a different issuer %q", a.TenantID, currentIssuer)
		}
		var existing *uuid.UUID
		if currentOrg.Valid {
			id := currentOrg.UUID
			existing = &id
		}
		org, err := client.EnsureOrganization(ctx, existing, name)
		if err != nil {
			return err
		}
		if !currentOrg.Valid || currentOrg.UUID != org.ID || currentIssuer != issuer {
			if _, err := tx.Exec(ctx, `
UPDATE tenants
SET opngw_issuer = $2, opngw_organization_id = $3
WHERE id = $1`, a.TenantID, issuer, org.ID); err != nil {
				return err
			}
		}
		people, err := loadTenantPeople(ctx, tx, a.TenantID, issuer)
		if err != nil {
			return err
		}
		if err := syncTenantDirectory(ctx, client, log, org.ID, slug, people); err != nil {
			return err
		}
		return database.Audit(ctx, tx, a, "tenant.opngw_organization_synced", "tenant", a.TenantID)
	}
}

// EnqueueMissing findet alle noch unverknüpften Mandanten und merkt sie idempotent in outbox_jobs vor.
// Mandanten mit einem erst kürzlich endgültig fehlgeschlagenen Versuch werden vorübergehend übersprungen.
func EnqueueMissing(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var unlinked []uuid.UUID
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.opngw_org_worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT id FROM tenants
WHERE opngw_organization_id IS NULL AND sandbox_of IS NULL
ORDER BY created_at, id`)
		if err != nil {
			return err
		}
		unlinked, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return 0, err
	}
	queued := 0
	for _, tenantID := range unlinked {
		var enqueued bool
		err := database.WithWorkerTenant(ctx, pool, tenantID, func(tx pgx.Tx, a database.Actor) error {
			var skip bool
			if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM outbox_jobs
  WHERE tenant_id = $1 AND kind = $2
    AND (status = 'pending' OR (status = 'failed' AND created_at > now() - interval '1 hour'))
)`, a.TenantID, JobKindSyncOrg).Scan(&skip); err != nil {
				return err
			}
			if skip {
				return nil
			}
			if _, err := EnqueueOrganizationSync(ctx, tx, a); err != nil {
				return err
			}
			enqueued = true
			return nil
		})
		if err != nil {
			return queued, err
		}
		if enqueued {
			queued++
		}
	}
	return queued, nil
}

// ReconcileLoop führt beim Start den Zero-Hands-Bootstrap (Rollen, Gruppen, Profilfelder)
// aus und prüft danach periodisch auf unverknüpfte Mandanten und fehlende Schema-Elemente.
func ReconcileLoop(ctx context.Context, client *Client, pool *pgxpool.Pool, log *slog.Logger, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	bootstrapped := false
	run := func() {
		if client != nil && !bootstrapped {
			_, queued, err := Bootstrap(ctx, client, pool, log)
			if err != nil {
				if ctx.Err() == nil && log != nil {
					log.Error("opngw directory bootstrap", "error", err)
				}
				return
			}
			// Ein unvollständiges Schema wird nicht jede Minute neu versucht: Der Management-Zugang
			// einer Anwendung erreicht die Profilfelder nie, und der Sync je Mandant legt fehlende
			// Definitionen ohnehin an, sobald die Rechte reichen.
			bootstrapped = true
			if queued > 0 && log != nil {
				log.Info("queued tenants for opngw directory sync", "count", queued)
			}
			return
		}
		queued, err := EnqueueMissing(ctx, pool)
		if err != nil {
			if ctx.Err() == nil && log != nil {
				log.Error("opngw organization reconcile", "error", err)
			}
			return
		}
		if queued > 0 && log != nil {
			log.Info("queued unlinked tenants for opngw organization sync", "count", queued)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
