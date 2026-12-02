package stalwart

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrMailboxService = errors.New("stalwart mailbox self-service unavailable")

// The directory and native billing use staff RLS. Portal callers bind every
// customer resource to the current actor before entering this scope.
func withPortalMailStaffScope(ctx context.Context, tx pgx.Tx, a database.Actor, fn func(database.Actor) error) error {
	staff := a
	staff.CustomerID = uuid.Nil
	if err := database.Enter(ctx, tx, staff); err != nil {
		return err
	}
	if err := fn(staff); err != nil {
		return err
	}
	return database.Enter(ctx, tx, a)
}

func PortalMailOverview(ctx context.Context, tx pgx.Tx, a database.Actor, email string) (CustomerOverview, error) {
	out, err := GetCustomerOverview(ctx, tx, a, a.CustomerID)
	if err != nil {
		return out, err
	}
	out.UsedMailboxes, out.AllocatedStorageMB, out.UsedStorageMB = 0, 0, 0
	ownDomains := make(map[string]bool)
	out.Mailboxes = slices.DeleteFunc(out.Mailboxes, func(m Mailbox) bool {
		return a.ContactRole != identity.ContactAdmin && (email == "" || !strings.EqualFold(m.Email, email))
	})
	for i := range out.Mailboxes {
		m := &out.Mailboxes[i]
		if a.ContactRole != identity.ContactAdmin {
			m.ExportUntil = nil
		}
		m.SelfService = email != "" && strings.EqualFold(m.Email, email) && m.Status == "active" && out.Configured
		ownDomains[m.Domain] = true
		if m.Status == "active" {
			out.UsedMailboxes++
			out.AllocatedStorageMB += m.QuotaMB
		}
		out.UsedStorageMB += m.UsedMB
	}
	if a.ContactRole == identity.ContactEmployee {
		for i := range out.Subscriptions {
			out.Subscriptions[i].NextPaymentOn = nil
		}
	}
	if a.ContactRole != identity.ContactAdmin {
		out.Domains = slices.DeleteFunc(out.Domains, func(d Domain) bool { return !ownDomains[d.Name] })
		for i := range out.Domains {
			d := &out.Domains[i]
			d.MailboxCount, d.QuotaStorageMB, d.UsedStorageMB = out.UsedMailboxes, out.AllocatedStorageMB, out.UsedStorageMB
		}
		out.TotalMailboxQuota, out.RemainingMailboxes, out.TotalStorageMB, out.RemainingStorageMB = 0, 0, 0, 0
	} else {
		out.RemainingStorageMB = max(0, out.TotalStorageMB-out.AllocatedStorageMB)
		out.MailboxLicenses, err = portalMailboxLicenses(ctx, tx, a)
		if err != nil {
			return CustomerOverview{}, err
		}
	}
	return out, nil
}

func portalMailbox(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, email string) (Mailbox, error) {
	var m Mailbox
	admin := a.ContactRole == identity.ContactAdmin
	if email == "" && !admin {
		return m, customers.ErrNotFound
	}
	err := tx.QueryRow(ctx, `
SELECT id, email, principal_name, quota_mb FROM customer_stalwart_mailboxes
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active'
  AND ($5 OR lower(email)=lower($4))`, a.TenantID, a.CustomerID, id, email, admin).
		Scan(&m.ID, &m.Email, &m.PrincipalName, &m.QuotaMB)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, customers.ErrNotFound
	}
	return m, err
}

type AppPassword struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

type CreatedAppPassword struct {
	AppPassword
	Secret string `json:"secret"`
}

// mailboxAccount checks the upstream ID against the primary address before using it.
func (c *apiClient) mailboxAccount(ctx context.Context, m Mailbox, extraProperties ...string) (jmapAccount, error) {
	var result struct{ List []jmapAccount }
	properties := append([]string{"id", "@type", "name", "domainId", "emailAddress", "enable", "quotas"}, extraProperties...)
	res, _, err := c.callJMAP(ctx, [][]any{{"x:Account/get", map[string]any{
		"ids": []string{m.PrincipalName}, "properties": properties,
	}, "account"}})
	if err != nil || decodeJMAPResult(res, "account", "x:Account/get", &result) != nil ||
		len(result.List) != 1 || result.List[0].ID != m.PrincipalName || result.List[0].Type == "" || !result.List[0].isMailbox() {
		return jmapAccount{}, ErrMailboxService
	}
	account := result.List[0]
	if enabled := account.enabled(); enabled != nil && !*enabled && m.Status != "suspended" {
		return jmapAccount{}, ErrMailboxService
	}
	domains := map[string]string{}
	if account.DomainID != "" && account.resolveEmail(nil) == "" {
		_, domain, _ := strings.Cut(m.Email, "@")
		domainID, err := c.findDomainIDJMAP(ctx, domain)
		if err != nil || domainID != account.DomainID {
			return jmapAccount{}, ErrMailboxService
		}
		domains[domainID] = domain
	}
	if !strings.EqualFold(account.resolveEmail(domains), m.Email) {
		return jmapAccount{}, ErrMailboxService
	}
	return account, nil
}

func appPasswordCall(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailbox uuid.UUID, email, method string, args map[string]any, out any) error {
	m, err := portalMailbox(ctx, tx, a, mailbox, email)
	if err != nil {
		return err
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil || client == nil {
		return ErrMailboxService
	}
	account, err := client.mailboxAccount(ctx, m)
	if err != nil {
		return err
	}
	args["accountId"] = account.ID
	results, _, err := client.callJMAP(ctx, [][]any{{method, args, "app"}})
	if err != nil || decodeJMAPResult(results, "app", method, out) != nil {
		return ErrMailboxService
	}
	return nil
}

func ListAppPasswords(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailbox uuid.UUID, email string) ([]AppPassword, error) {
	out := struct{ List []AppPassword }{List: []AppPassword{}}
	err := appPasswordCall(ctx, tx, a, box, mailbox, email, "x:AppPassword/get",
		map[string]any{"properties": []string{"id", "description"}}, &out)
	return out.List, err
}

func CreateAppPassword(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailbox uuid.UUID, email, description string) (CreatedAppPassword, error) {
	description = strings.TrimSpace(description)
	if description == "" || utf8.RuneCountInString(description) > 80 {
		return CreatedAppPassword{}, customers.ValidationError{"description": "Bitte gib einen Namen mit 1 bis 80 Zeichen an."}
	}
	var out struct{ Created map[string]CreatedAppPassword }
	err := appPasswordCall(ctx, tx, a, box, mailbox, email, "x:AppPassword/set", map[string]any{
		"create": map[string]any{"password": map[string]any{"description": description, "permissions": map[string]string{"@type": "Inherit"}}},
	}, &out)
	if err != nil {
		return CreatedAppPassword{}, err
	}
	password := out.Created["password"]
	if password.ID == "" || password.Secret == "" {
		return CreatedAppPassword{}, ErrMailboxService
	}
	password.Description = description
	return password, database.Audit(ctx, tx, a, "stalwart.app_password_created", "stalwart_mailbox", mailbox)
}

func DeleteAppPassword(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, mailbox uuid.UUID, email, id string) error {
	var out jmapSetResult
	err := appPasswordCall(ctx, tx, a, box, mailbox, email, "x:AppPassword/set",
		map[string]any{"destroy": []string{id}}, &out)
	if err != nil {
		return err
	}
	if !slices.Contains(out.Destroyed, id) {
		return ErrMailboxService
	}
	return database.Audit(ctx, tx, a, "stalwart.app_password_revoked", "stalwart_mailbox", mailbox)
}
