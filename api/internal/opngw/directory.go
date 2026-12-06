package opngw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

// Role entspricht einer Rolle im opngw-Nutzerverzeichnis (ADR-0050).
type Role struct {
	ID            uuid.UUID `json:"id"`
	RealmID       uuid.UUID `json:"realm_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Kind          string    `json:"kind"`
	Permissions   []string  `json:"permissions"`
	ManageMembers bool      `json:"manage_members"`
}

// RoleInput beschreibt das Anlegen/Aktualisieren einer Rolle in opngw.
type RoleInput struct {
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Kind          string   `json:"kind"`
	Permissions   []string `json:"permissions"`
	ManageMembers bool     `json:"manage_members"`
}

// Attribute entspricht einem benutzerdefinierten Profilfeld in opngw.
type Attribute struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type attributeInput struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

// DirectorySchema beschreibt die aktuell im opngw-Verzeichnis verfügbaren Rollen, Gruppen und Profilfelder.
type DirectorySchema struct {
	Roles             map[string]Role
	Groups            map[string]bool
	Attributes        map[string]Attribute
	CreatedRoles      []string
	CreatedGroups     []string
	CreatedAttributes []string
	MissingRoles      []string
	MissingGroups     []string
	MissingAttributes []string
}

// Complete meldet, ob alle Manduo-Standarddefinitionen im opngw-Verzeichnis vorhanden sind.
func (s DirectorySchema) Complete() bool {
	return len(s.MissingRoles) == 0 && len(s.MissingGroups) == 0 && len(s.MissingAttributes) == 0
}

// Changed meldet, ob beim Lauf neue Definitionen angelegt wurden.
func (s DirectorySchema) Changed() bool {
	return len(s.CreatedRoles) > 0 || len(s.CreatedGroups) > 0 || len(s.CreatedAttributes) > 0
}

// TenantPerson beschreibt einen verifizierten Mandanten-Mitarbeiter oder aktiven Portalkontakt.
type TenantPerson struct {
	UserID       uuid.UUID
	Subject      string
	StaffRole    *string
	CustomerID   *uuid.UUID
	CustomerName *string
	ContactRole  *string
	Approver     bool
}

// StandardRoles liefert die Manduo-Standardrollen für opngw-Organizations.
func StandardRoles() []RoleInput {
	allStaff := []string{
		"customers:read", "customers:write",
		"sales:read", "sales:write",
		"billing:read", "billing:write",
		"projects:read", "projects:write",
		"documents:read", "documents:write",
		"tickets:read", "tickets:write",
		"settings:manage",
	}
	return []RoleInput{
		{Name: string(identity.Owner), Description: "Manduo Inhaber mit Vollzugriff", Kind: "organization", Permissions: allStaff, ManageMembers: true},
		{Name: string(identity.Admin), Description: "Manduo Administrator mit Vollzugriff", Kind: "organization", Permissions: allStaff, ManageMembers: true},
		{Name: string(identity.Accounting), Description: "Manduo Buchhaltung und Abrechnung", Kind: "organization", Permissions: []string{"customers:read", "customers:write", "billing:read", "billing:write", "projects:read", "documents:read"}},
		{Name: string(identity.Sales), Description: "Manduo Vertrieb, Angebote und Kunden", Kind: "organization", Permissions: []string{"customers:read", "customers:write", "sales:read", "sales:write", "billing:read", "projects:read", "projects:write", "documents:read", "documents:write"}},
		{Name: string(identity.Support), Description: "Manduo Support, Tickets und Projekte", Kind: "organization", Permissions: []string{"customers:read", "projects:read", "projects:write", "documents:read", "documents:write", "tickets:read", "tickets:write"}},
		{Name: string(identity.ReadOnly), Description: "Manduo Mitarbeiter (nur Lesen)", Kind: "organization", Permissions: []string{"customers:read", "projects:read", "documents:read", "tickets:read"}},
		{Name: "portal-admin", Description: "Kundenportal Administrator", Kind: "organization", Permissions: []string{"portal:access", "portal:order", "portal:approve", "portal:billing", "portal:members"}, ManageMembers: true},
		{Name: "portal-employee", Description: "Kundenportal Mitarbeiter", Kind: "organization", Permissions: []string{"portal:access", "portal:order"}},
		{Name: "portal-accounting", Description: "Kundenportal Buchhaltung", Kind: "organization", Permissions: []string{"portal:access", "portal:billing"}},
		{Name: "portal-readonly", Description: "Kundenportal nur Lesen", Kind: "organization", Permissions: []string{"portal:access"}},
		{Name: "portal-approver", Description: "Kundenportal Freigabeberechtigter", Kind: "organization", Permissions: []string{"portal:approve"}},
	}
}

// StandardGroups liefert die Manduo-Standardgruppen im opngw-Verzeichnis.
func StandardGroups(tenantSlug string) []string {
	groups := []string{
		"manduo-staff",
		"manduo-portal",
		"manduo-approver",
		"manduo-owner",
		"manduo-admin",
		"manduo-accounting",
		"manduo-sales",
		"manduo-support",
		"manduo-readonly",
		"manduo-portal-admin",
		"manduo-portal-employee",
		"manduo-portal-accounting",
		"manduo-portal-readonly",
	}
	if s := strings.TrimSpace(tenantSlug); s != "" {
		groups = append(groups, "manduo-tenant-"+s)
	}
	return groups
}

// StandardAttributes liefert die Manduo-Profilfelder im opngw-Verzeichnis.
func StandardAttributes() []Attribute {
	return []Attribute{
		{Key: "manduo-user-id", Label: "Manduo Benutzer-ID", Kind: "text"},
		{Key: "manduo-tenant-slug", Label: "Manduo Mandant", Kind: "text"},
		{Key: "manduo-kind", Label: "Manduo Benutzertyp", Kind: "text"},
		{Key: "manduo-role", Label: "Manduo Rolle", Kind: "text"},
		{Key: "manduo-customer-id", Label: "Manduo Kunden-ID", Kind: "text"},
		{Key: "manduo-customer-name", Label: "Manduo Kundenname", Kind: "text"},
		{Key: "manduo-approver", Label: "Manduo Freigabeberechtigt", Kind: "boolean"},
	}
}

// EnsureDirectorySchema lädt bestehende Rollen, Gruppen und Profilfelder und versucht fehlende
// Manduo-Definitionen anzulegen. Lehnt opngw Schema-Änderungen mit HTTP 403 ab (z. B. weil
// persönliche API-Tokens nur people:manage und kein MembersManage besitzen), bleibt der Sync
// für bestehende Definitionen und Mitgliedschaften dennoch funktionsfähig.
func (c *Client) EnsureDirectorySchema(ctx context.Context, tenantSlug string) (DirectorySchema, error) {
	schema := DirectorySchema{
		Roles:      map[string]Role{},
		Groups:     map[string]bool{},
		Attributes: map[string]Attribute{},
	}

	roles, err := c.ListRoles(ctx)
	if err != nil {
		return schema, err
	}
	for _, r := range roles {
		schema.Roles[r.Name] = r
	}
	for _, want := range StandardRoles() {
		if _, ok := schema.Roles[want.Name]; ok {
			continue
		}
		created, status, err := c.CreateRole(ctx, want)
		if err == nil {
			schema.Roles[created.Name] = created
			schema.CreatedRoles = append(schema.CreatedRoles, created.Name)
			continue
		}
		if status == http.StatusForbidden {
			schema.MissingRoles = append(schema.MissingRoles, want.Name)
			continue
		}
		if status == http.StatusConflict {
			continue
		}
		return schema, err
	}

	groups, err := c.ListGroups(ctx)
	if err != nil {
		return schema, err
	}
	for _, g := range groups {
		schema.Groups[g] = true
	}
	for _, want := range StandardGroups(tenantSlug) {
		if schema.Groups[want] {
			continue
		}
		status, err := c.CreateGroup(ctx, want)
		if err == nil {
			schema.Groups[want] = true
			schema.CreatedGroups = append(schema.CreatedGroups, want)
			continue
		}
		if status == http.StatusConflict {
			schema.Groups[want] = true
			continue
		}
		if status == http.StatusForbidden {
			schema.MissingGroups = append(schema.MissingGroups, want)
			continue
		}
		return schema, err
	}

	attrs, status, err := c.ListAttributes(ctx)
	if status == http.StatusForbidden {
		// Ältere opngw-Versionen lassen den Management-Zugang einer Anwendung (kind:
		// management_access) die Profilfelder nicht lesen; anlegen darf er sie nie (403 beim PUT
		// unten). Dann bleiben sie aus, Rollen, Gruppen und Mitgliedschaften laufen weiter.
		for _, want := range StandardAttributes() {
			schema.MissingAttributes = append(schema.MissingAttributes, want.Key)
		}
		return schema, nil
	}
	if err != nil {
		return schema, err
	}
	for _, a := range attrs {
		schema.Attributes[a.Key] = a
	}
	for _, want := range StandardAttributes() {
		if _, ok := schema.Attributes[want.Key]; ok {
			continue
		}
		saved, status, err := c.SaveAttribute(ctx, want)
		if err == nil {
			schema.Attributes[saved.Key] = saved
			schema.CreatedAttributes = append(schema.CreatedAttributes, saved.Key)
			continue
		}
		if status == http.StatusForbidden {
			schema.MissingAttributes = append(schema.MissingAttributes, want.Key)
			continue
		}
		return schema, err
	}

	return schema, nil
}

func (c *Client) ListRoles(ctx context.Context) ([]Role, error) {
	var out []Role
	if _, err := c.requestJSON(ctx, http.MethodGet, c.baseURL+"/roles", nil, http.StatusOK, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateRole(ctx context.Context, in RoleInput) (Role, int, error) {
	var out Role
	status, err := c.requestJSON(ctx, http.MethodPost, c.baseURL+"/roles", in, http.StatusCreated, &out)
	return out, status, err
}

func (c *Client) ListGroups(ctx context.Context) ([]string, error) {
	var out []string
	if _, err := c.requestJSON(ctx, http.MethodGet, c.baseURL+"/groups", nil, http.StatusOK, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateGroup(ctx context.Context, name string) (int, error) {
	var out string
	return c.requestJSON(ctx, http.MethodPost, c.baseURL+"/groups", map[string]string{"name": name}, http.StatusCreated, &out)
}

func (c *Client) ListAttributes(ctx context.Context) ([]Attribute, int, error) {
	var out []Attribute
	status, err := c.requestJSON(ctx, http.MethodGet, c.baseURL+"/attributes", nil, http.StatusOK, &out)
	if err != nil {
		return nil, status, err
	}
	return out, status, nil
}

func (c *Client) SaveAttribute(ctx context.Context, attr Attribute) (Attribute, int, error) {
	var out Attribute
	status, err := c.requestJSON(ctx, http.MethodPut, c.baseURL+"/attributes/"+attr.Key,
		attributeInput{Label: attr.Label, Kind: attr.Kind}, http.StatusOK, &out)
	return out, status, err
}

// SetOrganizationMember ordnet einen Nutzer der Organization zu und setzt dessen Organisationsrollen.
func (c *Client) SetOrganizationMember(ctx context.Context, orgID, userID uuid.UUID, roleIDs []uuid.UUID) (int, error) {
	if roleIDs == nil {
		roleIDs = []uuid.UUID{}
	}
	return c.requestJSON(ctx, http.MethodPut,
		fmt.Sprintf("%s/organizations/%s/members/%s", c.baseURL, orgID, userID),
		map[string]any{"roles": roleIDs}, http.StatusNoContent, nil)
}

// SetUserGroups ersetzt die Gruppenmitgliedschaften eines Nutzers im Verzeichnis.
func (c *Client) SetUserGroups(ctx context.Context, userID uuid.UUID, groups []string) (int, error) {
	if groups == nil {
		groups = []string{}
	}
	return c.requestJSON(ctx, http.MethodPut,
		fmt.Sprintf("%s/users/%s/groups", c.baseURL, userID),
		map[string]any{"groups": groups}, http.StatusNoContent, nil)
}

// SetUserAttributes ersetzt die benutzerdefinierten Profilwerte eines Nutzers im Verzeichnis.
func (c *Client) SetUserAttributes(ctx context.Context, userID uuid.UUID, values map[string]any) (int, error) {
	if values == nil {
		values = map[string]any{}
	}
	return c.requestJSON(ctx, http.MethodPut,
		fmt.Sprintf("%s/users/%s/attributes", c.baseURL, userID),
		values, http.StatusNoContent, nil)
}

func (c *Client) requestJSON(ctx context.Context, method, endpoint string, payload any, wantStatus int, target any) (int, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode != wantStatus {
		return resp.StatusCode, fmt.Errorf("opngw %s %s returned HTTP %d: %s",
			method, endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if target != nil && len(body) > 0 {
		if err := json.Unmarshal(body, target); err != nil {
			return resp.StatusCode, fmt.Errorf("decode opngw %s %s: %w", method, endpoint, err)
		}
	}
	return resp.StatusCode, nil
}

func desiredRoleNames(p TenantPerson) []string {
	var names []string
	if p.StaffRole != nil && *p.StaffRole != "" {
		names = append(names, *p.StaffRole)
	}
	if p.ContactRole != nil && *p.ContactRole != "" {
		names = append(names, "portal-"+*p.ContactRole)
		if p.Approver || *p.ContactRole == string(identity.ContactAdmin) {
			names = append(names, "portal-approver")
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func desiredGroupNames(tenantSlug string, p TenantPerson) []string {
	var groups []string
	if s := strings.TrimSpace(tenantSlug); s != "" {
		groups = append(groups, "manduo-tenant-"+s)
	}
	if p.StaffRole != nil && *p.StaffRole != "" {
		groups = append(groups, "manduo-staff", "manduo-"+*p.StaffRole)
	}
	if p.ContactRole != nil && *p.ContactRole != "" {
		groups = append(groups, "manduo-portal", "manduo-portal-"+*p.ContactRole)
		if p.Approver || *p.ContactRole == string(identity.ContactAdmin) {
			groups = append(groups, "manduo-approver")
		}
	}
	slices.Sort(groups)
	return slices.Compact(groups)
}

func desiredProfileAttributes(tenantSlug string, p TenantPerson) map[string]any {
	kind := "portal"
	role := ""
	switch {
	case p.StaffRole != nil && *p.StaffRole != "" && p.ContactRole != nil && *p.ContactRole != "":
		kind = "staff+portal"
		role = *p.StaffRole
	case p.StaffRole != nil && *p.StaffRole != "":
		kind = "staff"
		role = *p.StaffRole
	case p.ContactRole != nil && *p.ContactRole != "":
		role = "portal-" + *p.ContactRole
	}
	vals := map[string]any{
		"manduo-user-id":     p.UserID.String(),
		"manduo-tenant-slug": tenantSlug,
		"manduo-kind":        kind,
		"manduo-approver":    p.Approver || (p.ContactRole != nil && *p.ContactRole == string(identity.ContactAdmin)),
	}
	if role != "" {
		vals["manduo-role"] = role
	}
	if p.CustomerID != nil {
		vals["manduo-customer-id"] = p.CustomerID.String()
	}
	if p.CustomerName != nil && strings.TrimSpace(*p.CustomerName) != "" {
		vals["manduo-customer-name"] = strings.TrimSpace(*p.CustomerName)
	}
	return vals
}

func loadTenantPeople(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, issuer string) ([]TenantPerson, error) {
	rows, err := tx.Query(ctx, `
SELECT user_id, subject, staff_role, customer_id, customer_name, contact_role, approver
FROM opngw_tenant_people($1, $2)`, tenantID, issuer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p TenantPerson, err error) {
		err = row.Scan(&p.UserID, &p.Subject, &p.StaffRole, &p.CustomerID, &p.CustomerName, &p.ContactRole, &p.Approver)
		return p, err
	})
}

func syncTenantDirectory(ctx context.Context, client *Client, log *slog.Logger, orgID uuid.UUID, tenantSlug string, people []TenantPerson) error {
	schema, err := client.EnsureDirectorySchema(ctx, tenantSlug)
	if err != nil {
		return err
	}
	if log != nil && (len(schema.MissingRoles) > 0 || len(schema.MissingGroups) > 0 || len(schema.MissingAttributes) > 0) {
		log.Warn("opngw directory schema incomplete (token lacks MembersManage; define missing items in opngw console)",
			"missing_roles", schema.MissingRoles,
			"missing_groups", schema.MissingGroups,
			"missing_attributes", schema.MissingAttributes)
	}
	for _, person := range people {
		remoteUserID, err := uuid.Parse(person.Subject)
		if err != nil || remoteUserID == uuid.Nil {
			continue
		}

		// 1. Organization-Mitgliedschaft & passende Organisationsrollen setzen.
		roleIDs := make([]uuid.UUID, 0, 3)
		for _, roleName := range desiredRoleNames(person) {
			if r, ok := schema.Roles[roleName]; ok && r.Kind == "organization" {
				roleIDs = append(roleIDs, r.ID)
			}
		}
		if status, err := client.SetOrganizationMember(ctx, orgID, remoteUserID, roleIDs); err != nil {
			if status == http.StatusNotFound {
				continue
			}
			return err
		}

		// 2. Gruppen synchronisieren (nur im Verzeichnis vorhandene Gruppen).
		if len(schema.Groups) > 0 {
			var groups []string
			for _, g := range desiredGroupNames(tenantSlug, person) {
				if schema.Groups[g] {
					groups = append(groups, g)
				}
			}
			if status, err := client.SetUserGroups(ctx, remoteUserID, groups); err != nil && status != http.StatusNotFound {
				return err
			}
		}

		// 3. Benutzerdefinierte Profilfelder synchronisieren (nur im Verzeichnis definierte Felder).
		if len(schema.Attributes) > 0 {
			attrs := map[string]any{}
			for k, v := range desiredProfileAttributes(tenantSlug, person) {
				def, ok := schema.Attributes[k]
				if !ok {
					continue
				}
				switch def.Kind {
				case "text":
					if s, ok := v.(string); ok && s != "" {
						attrs[k] = s
					}
				case "boolean":
					if b, ok := v.(bool); ok {
						attrs[k] = b
					}
				case "integer":
					if n, ok := v.(int64); ok {
						attrs[k] = n
					}
				}
			}
			if len(attrs) > 0 {
				if status, err := client.SetUserAttributes(ctx, remoteUserID, attrs); err != nil && status != http.StatusNotFound {
					return err
				}
			}
		}
	}
	return nil
}

// EnqueueIfLinked merkt einen Verzeichnis-Sync nur vor, wenn der Mandant bereits an opngw gebunden ist.
func EnqueueIfLinked(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT opngw_organization_id IS NOT NULL FROM tenants WHERE id = $1`, a.TenantID).Scan(&linked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if !linked {
		return nil
	}
	_, err := EnqueueOrganizationSync(ctx, tx, a)
	return err
}

// Bootstrap legt beim ersten Start (Zero-Hands-Deployment) alle Manduo-Standardrollen,
// Standardgruppen (inkl. manduo-tenant-<slug>) und Profilfelder im opngw-Verzeichnis an.
// Werden neue Schema-Elemente angelegt oder fehlen Mandantenverknüpfungen, werden die
// betroffenen Mandanten automatisch für den Mitglieder-/Rollen-/Attribut-Sync eingereiht.
func Bootstrap(ctx context.Context, client *Client, pool *pgxpool.Pool, log *slog.Logger) (DirectorySchema, int, error) {
	type tenantRef struct {
		id     uuid.UUID
		slug   string
		linked bool
	}
	var tenants []tenantRef
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.opngw_org_worker', 'on', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT id, slug, opngw_organization_id IS NOT NULL
FROM tenants
ORDER BY created_at, id`)
		if err != nil {
			return err
		}
		tenants, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (t tenantRef, err error) {
			err = row.Scan(&t.id, &t.slug, &t.linked)
			return t, err
		})
		return err
	})
	if err != nil {
		return DirectorySchema{}, 0, err
	}

	schema, err := client.EnsureDirectorySchema(ctx, "")
	if err != nil {
		return schema, 0, err
	}
	for _, t := range tenants {
		groupName := "manduo-tenant-" + t.slug
		if schema.Groups[groupName] {
			continue
		}
		status, err := client.CreateGroup(ctx, groupName)
		if err == nil {
			schema.Groups[groupName] = true
			schema.CreatedGroups = append(schema.CreatedGroups, groupName)
			continue
		}
		if status == http.StatusConflict {
			schema.Groups[groupName] = true
			continue
		}
		if status == http.StatusForbidden {
			schema.MissingGroups = append(schema.MissingGroups, groupName)
			continue
		}
		return schema, 0, err
	}

	if log != nil {
		if schema.Complete() {
			log.Info("opngw directory bootstrap complete",
				"roles", len(schema.Roles),
				"groups", len(schema.Groups),
				"attributes", len(schema.Attributes),
				"created_roles", len(schema.CreatedRoles),
				"created_groups", len(schema.CreatedGroups),
				"created_attributes", len(schema.CreatedAttributes))
		} else {
			log.Warn("opngw directory bootstrap incomplete (token lacks MembersManage)",
				"missing_roles", schema.MissingRoles,
				"missing_groups", schema.MissingGroups,
				"missing_attributes", schema.MissingAttributes)
		}
	}

	// Bei neu angelegten Schema-Definitionen alle Mandanten für den Mitglieder-/Rollen-Sync vormerken,
	// sonst mindestens alle noch unverknüpften Mandanten.
	queued := 0
	for _, t := range tenants {
		if t.linked && !schema.Changed() {
			continue
		}
		var enqueued bool
		err := database.WithWorkerTenant(ctx, pool, t.id, func(tx pgx.Tx, a database.Actor) error {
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
			return schema, queued, err
		}
		if enqueued {
			queued++
		}
	}
	return schema, queued, nil
}
