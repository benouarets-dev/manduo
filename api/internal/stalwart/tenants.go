package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/jackc/pgx/v5"
)

type Tenant struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	CreatedAt      *time.Time        `json:"createdAt"`
	UsedDiskQuota  uint64            `json:"usedDiskQuota"`
	Quotas         map[string]uint64 `json:"quotas,omitempty"`
	MailboxQuotaMB int64             `json:"mailboxQuotaMb"`
	DomainCount    int               `json:"domainCount"`
	AutoQuota      bool              `json:"autoQuota"`
}

type TenantDirectory struct {
	Status string   `json:"status"`
	Items  []Tenant `json:"items"`
}

type TenantInput struct {
	Name string `json:"name"`
}

var (
	ErrTenantDisconnected = errors.New("Stalwart is not connected")
	ErrTenantUnsupported  = errors.New("Stalwart tenant management is not supported")
	ErrTenantForbidden    = errors.New("Stalwart tenant creation is forbidden")
	ErrTenantUnavailable  = errors.New("Stalwart did not confirm tenant creation")
)

func CreateTenant(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in TenantInput) (Tenant, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 200 {
		return Tenant{}, customers.ValidationError{"name": "Gib einen Tenant-Namen mit höchstens 200 Zeichen ein."}
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil {
		return Tenant{}, err
	}
	if client == nil {
		return Tenant{}, ErrTenantDisconnected
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return client.createTenant(ctx, in)
}

func (c *apiClient) createTenant(ctx context.Context, in TenantInput) (Tenant, error) {
	const method, callID, creationID = "x:Tenant/set", "ts", "new1"
	quotas := map[string]uint64{}
	res, status, err := c.callJMAP(ctx, [][]any{
		{method, map[string]any{
			"create": map[string]any{creationID: map[string]any{
				"name": in.Name, "quotas": quotas,
			}},
		}, callID},
	})
	switch {
	case errors.Is(err, errJMAPNotSupported):
		return Tenant{}, ErrTenantUnsupported
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Tenant{}, ErrTenantForbidden
	case err != nil:
		return Tenant{}, ErrTenantUnavailable
	}

	var out jmapSetResult
	if err := decodeJMAPResult(res, callID, method, &out); err != nil {
		return Tenant{}, tenantCreateError(res[callID])
	}
	if denied, ok := out.NotCreated[creationID]; ok {
		return Tenant{}, tenantCreateError(jmapResult{Name: "error", Args: denied})
	}
	id, err := out.createdID(creationID)
	if err != nil {
		return Tenant{}, ErrTenantUnavailable
	}
	return Tenant{ID: id, Name: in.Name, Quotas: quotas, AutoQuota: true}, nil
}

func tenantCreateError(result jmapResult) error {
	var problem struct {
		Type string `json:"type"`
	}
	if result.Name == "error" && json.Unmarshal(result.Args, &problem) == nil {
		switch problem.Type {
		case "unknownMethod":
			return ErrTenantUnsupported
		case "forbidden", "accountNotFound", "accountNotSupportedByMethod", "accountReadOnly":
			return ErrTenantForbidden
		case "alreadyExists":
			return customers.ValidationError{"name": "Ein Tenant mit diesem Namen existiert bereits."}
		case "invalidProperties":
			return customers.ValidationError{"name": "Stalwart hat Name oder Speicherlimit abgelehnt."}
		}
	}
	return ErrTenantUnavailable
}

func ListTenants(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (TenantDirectory, error) {
	client, err := loadClient(ctx, tx, a, box)
	if errors.Is(err, ErrUnreadableSecret) {
		// Die Seite zeigt dann einen Hinweis statt eines Fehlers.
		return TenantDirectory{Status: "credentials", Items: []Tenant{}}, nil
	}
	if err != nil {
		return TenantDirectory{}, err
	}
	directory := TenantDirectory{Status: "disconnected", Items: []Tenant{}}
	if client == nil {
		return directory, nil
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	items, status := client.fetchTenants(ctx)
	directory.Status = status
	if status == "ready" {
		sort.Slice(items, func(i, j int) bool {
			if items[i].Name == items[j].Name {
				return items[i].ID < items[j].ID
			}
			return items[i].Name < items[j].Name
		})
		domains, err := listDomainsForQuery(ctx, tx, a.TenantID, nil)
		if err != nil {
			return TenantDirectory{}, err
		}
		byID := make(map[string]*Tenant, len(items))
		for i := range items {
			items[i].AutoQuota = true
			byID[items[i].ID] = &items[i]
		}
		for _, domain := range domains {
			if domain.MemberTenantID != nil {
				if tenant := byID[*domain.MemberTenantID]; tenant != nil {
					tenant.DomainCount++
					tenant.MailboxQuotaMB += domain.QuotaStorageMB
				}
			}
		}
		directory.Items = items
	}
	return directory, nil
}

func (c *apiClient) fetchTenants(ctx context.Context) ([]Tenant, string) {
	items := []Tenant{}
	for position := 0; ; {
		const queryMethod, getMethod = "x:Tenant/query", "x:Tenant/get"
		res, status, err := c.callJMAP(ctx, [][]any{
			{queryMethod, map[string]any{"position": position, "limit": 100, "calculateTotal": true}, "tq"},
			{getMethod, map[string]any{
				"properties": []string{"id", "name", "createdAt", "usedDiskQuota", "quotas"},
				"#ids":       map[string]any{"resultOf": "tq", "name": queryMethod, "path": "/ids"},
			}, "tg"},
		})
		switch {
		case errors.Is(err, errJMAPNotSupported):
			return nil, "unsupported"
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return nil, "forbidden"
		case err != nil:
			return nil, "unavailable"
		}

		var query struct {
			IDs      []string `json:"ids"`
			Position int      `json:"position"`
			Total    *int     `json:"total"`
		}
		if err := decodeJMAPResult(res, "tq", queryMethod, &query); err != nil {
			return nil, tenantMethodStatus(res["tq"])
		}
		if query.IDs == nil || query.Position != position {
			return nil, "unavailable"
		}
		if len(query.IDs) == 0 {
			return items, "ready"
		}

		var page struct {
			List []Tenant `json:"list"`
		}
		if err := decodeJMAPResult(res, "tg", getMethod, &page); err != nil {
			return nil, tenantMethodStatus(res["tg"])
		}
		if page.List == nil {
			return nil, "unavailable"
		}
		items = append(items, page.List...)
		position += len(query.IDs)
		if query.Total != nil && position >= *query.Total {
			return items, "ready"
		}
	}
}

func tenantMethodStatus(result jmapResult) string {
	var problem struct {
		Type string `json:"type"`
	}
	if result.Name == "error" && json.Unmarshal(result.Args, &problem) == nil {
		switch problem.Type {
		case "unknownMethod":
			return "unsupported"
		case "forbidden", "accountNotFound", "accountNotSupportedByMethod":
			return "forbidden"
		}
	}
	return "unavailable"
}

// Derive all tenant limits from a complete upstream account snapshot.
func syncTenantQuotas(ctx context.Context, tx pgx.Tx, a database.Actor, client *apiClient, domains []jmapDomain, accounts []jmapAccount, started time.Time) error {
	var changed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
SELECT 1 FROM stalwart_domains WHERE tenant_id=$1 AND last_synced_at>$2
UNION ALL SELECT 1 FROM customer_stalwart_mailboxes WHERE tenant_id=$1 AND last_synced_at>$2)`, a.TenantID, started).Scan(&changed); err != nil {
		return err
	}
	if changed {
		return nil
	}
	domainTenants := make(map[string]string)
	for _, domain := range domains {
		if domain.MemberTenantID != nil {
			domainTenants[domain.ID] = *domain.MemberTenantID
		}
	}
	domainIDs := make(map[string]string, len(domains))
	for _, domain := range domains {
		domainIDs[strings.ToLower(domain.Name)] = domain.ID
	}
	total := make(map[string]uint64)
	incomplete := make(map[string]bool)
	for _, account := range accounts {
		domainID := account.DomainID
		if domainID == "" {
			domainID = domainIDs[extractEmailDomain(account.resolveEmail(nil))]
		}
		id, scoped := domainTenants[domainID]
		enabled := account.enabled()
		if !scoped || !account.isMailbox() || (enabled != nil && !*enabled) {
			continue
		}
		quota := account.quotaBytes()
		if quota <= 0 || uint64(quota) > math.MaxUint64-total[id] {
			incomplete[id] = true
			continue
		}
		total[id] += uint64(quota)
	}
	if len(total) == 0 {
		return nil
	}
	items, status := client.fetchTenants(ctx)
	if status != "ready" {
		slog.Warn("could not read Stalwart tenants for automatic quotas", "status", status)
		return nil
	}
	for _, item := range items {
		quota := total[item.ID]
		if incomplete[item.ID] || quota == 0 || quota < item.UsedDiskQuota || quota == item.Quotas["maxDiskQuota"] {
			continue
		}
		patch := map[string]any{"quotas/maxDiskQuota": quota}
		if err := client.updateJMAP(ctx, "x:Tenant/set", item.ID, patch); err != nil {
			slog.Warn("could not update automatic Stalwart tenant quota", "tenant", a.TenantID, "stalwartTenant", item.ID)
		}
	}
	return nil
}
