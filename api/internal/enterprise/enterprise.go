// Package enterprise bildet M13 Enterprise-Funktionen ab: individuelle Rollen je Mandant,
// revisionssicheren Audit-Log-Export (CSV/JSON inkl. Hashkette) sowie SSO-/SCIM- & Gruppen-Mapping-Konfiguration.
package enterprise

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate name or group")
)

var domainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// ValidPermissions listet alle zulässigen granularen Berechtigungen für individuelle Rollen.
var ValidPermissions = map[string]string{
	"customers:read":  "Kunden lesen",
	"customers:write": "Kunden bearbeiten",
	"sales:read":      "Anfragen, Angebote & Aufträge lesen",
	"sales:write":     "Anfragen, Angebote & Aufträge bearbeiten",
	"billing:read":    "Rechnungen & Zahlungen lesen",
	"billing:write":   "Rechnungen, Gutschriften & Mahnungen erstellen",
	"projects:read":   "Projekte & Zeiten lesen",
	"projects:write":  "Projekte, Aufgaben & Zeiten bearbeiten",
	"documents:read":  "Dokumente & Briefe lesen",
	"documents:write": "Dokumente, Briefe & Signaturen verwalten",
	"tickets:read":    "Tickets & Chat lesen",
	"tickets:write":   "Tickets & Chat bearbeiten",
	"audit:export":    "Audit-Log exportieren",
	"settings:manage": "Mandanten-Einstellungen verwalten",
}

type CustomRole struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	BaseRole    string    `json:"baseRole"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CustomRoleInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	BaseRole    string   `json:"baseRole"`
	Permissions []string `json:"permissions"`
}

type SSOConfig struct {
	Protocol        string   `json:"protocol"`
	Enforced        bool     `json:"enforced"`
	IdPName         string   `json:"idpName"`
	IssuerURL       string   `json:"issuerUrl"`
	MetadataURL     string   `json:"metadataUrl"`
	ClientID        string   `json:"clientId"`
	HasClientSecret bool     `json:"hasClientSecret"`
	AllowedDomains  []string `json:"allowedDomains"`
	SCIMEnabled     bool     `json:"scimEnabled"`
	SCIMTokenPrefix string   `json:"scimTokenPrefix"`
	UpdatedAt       *string  `json:"updatedAt,omitempty"`
}

type SSOConfigInput struct {
	Protocol       string   `json:"protocol"`
	Enforced       bool     `json:"enforced"`
	IdPName        string   `json:"idpName"`
	IssuerURL      string   `json:"issuerUrl"`
	MetadataURL    string   `json:"metadataUrl"`
	ClientID       string   `json:"clientId"`
	ClientSecret   string   `json:"clientSecret"`
	AllowedDomains []string `json:"allowedDomains"`
	SCIMEnabled    bool     `json:"scimEnabled"`
}

type SCIMTokenResult struct {
	Token  string `json:"token"`
	Prefix string `json:"prefix"`
}

type GroupMapping struct {
	ID             uuid.UUID  `json:"id"`
	IdPGroup       string     `json:"idpGroup"`
	TargetRole     string     `json:"targetRole"`
	CustomRoleID   *uuid.UUID `json:"customRoleId,omitempty"`
	CustomRoleName string     `json:"customRoleName,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type GroupMappingInput struct {
	IdPGroup     string     `json:"idpGroup"`
	TargetRole   string     `json:"targetRole"`
	CustomRoleID *uuid.UUID `json:"customRoleId,omitempty"`
}

type AuditEventRow struct {
	Seq         int64     `json:"seq"`
	ID          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"createdAt"`
	ActorUserID uuid.UUID `json:"actorUserId"`
	Action      string    `json:"action"`
	ObjectType  string    `json:"objectType"`
	ObjectID    uuid.UUID `json:"objectId"`
	PrevHash    string    `json:"prevHash"`
	EventHash   string    `json:"eventHash"`
}

func validateBaseRole(role string) bool {
	switch role {
	case "admin", "accounting", "sales", "support", "readonly":
		return true
	default:
		return false
	}
}

func normalizeRoleInput(in *CustomRoleInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.BaseRole = strings.ToLower(strings.TrimSpace(in.BaseRole))
	if in.BaseRole == "" {
		in.BaseRole = "readonly"
	}

	v := customers.ValidationError{}
	if in.Name == "" {
		v["name"] = "Rollenname ist erforderlich."
	} else if utf8.RuneCountInString(in.Name) > 80 {
		v["name"] = "Höchstens 80 Zeichen."
	}
	if utf8.RuneCountInString(in.Description) > 300 {
		v["description"] = "Höchstens 300 Zeichen."
	}
	if !validateBaseRole(in.BaseRole) {
		v["baseRole"] = "Erlaubte Basisrollen: admin, accounting, sales, support, readonly."
	}

	seen := map[string]bool{}
	clean := make([]string, 0, len(in.Permissions))
	for _, p := range in.Permissions {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := ValidPermissions[p]; !ok {
			v["permissions"] = fmt.Sprintf("Unbekannte Berechtigung: %s.", p)
			break
		}
		if !seen[p] {
			seen[p] = true
			clean = append(clean, p)
		}
	}
	sort.Strings(clean)
	in.Permissions = clean

	if len(v) > 0 {
		return v
	}
	return nil
}

func scanCustomRole(row pgx.Row) (CustomRole, error) {
	var r CustomRole
	var permsRaw []byte
	if err := row.Scan(&r.ID, &r.Name, &r.Description, &r.BaseRole, &permsRaw, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return CustomRole{}, err
	}
	r.Permissions = []string{}
	if len(permsRaw) > 0 {
		_ = json.Unmarshal(permsRaw, &r.Permissions)
	}
	return r, nil
}

func ListRoles(ctx context.Context, tx pgx.Tx, a database.Actor) ([]CustomRole, error) {
	rows, err := tx.Query(ctx, `
SELECT id, name, description, base_role, permissions, created_at, updated_at
FROM custom_roles
WHERE tenant_id = $1
ORDER BY name ASC, id ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CustomRole{}
	for rows.Next() {
		r, err := scanCustomRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func CreateRole(ctx context.Context, tx pgx.Tx, a database.Actor, in CustomRoleInput) (CustomRole, error) {
	if err := normalizeRoleInput(&in); err != nil {
		return CustomRole{}, err
	}
	permsJSON, _ := json.Marshal(in.Permissions)
	r, err := scanCustomRole(tx.QueryRow(ctx, `
INSERT INTO custom_roles (tenant_id, name, description, base_role, permissions)
VALUES ($1, $2, $3, $4, $5::jsonb)
RETURNING id, name, description, base_role, permissions, created_at, updated_at`,
		a.TenantID, in.Name, in.Description, in.BaseRole, permsJSON))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return CustomRole{}, ErrDuplicate
		}
		return CustomRole{}, err
	}
	if err := database.Audit(ctx, tx, a, "role.created", "custom_role", r.ID); err != nil {
		return CustomRole{}, err
	}
	return r, nil
}

func UpdateRole(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in CustomRoleInput) (CustomRole, error) {
	if err := normalizeRoleInput(&in); err != nil {
		return CustomRole{}, err
	}
	permsJSON, _ := json.Marshal(in.Permissions)
	r, err := scanCustomRole(tx.QueryRow(ctx, `
UPDATE custom_roles
SET name = $3,
    description = $4,
    base_role = $5,
    permissions = $6::jsonb,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, description, base_role, permissions, created_at, updated_at`,
		a.TenantID, id, in.Name, in.Description, in.BaseRole, permsJSON))
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomRole{}, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return CustomRole{}, ErrDuplicate
		}
		return CustomRole{}, err
	}
	if err := database.Audit(ctx, tx, a, "role.updated", "custom_role", r.ID); err != nil {
		return CustomRole{}, err
	}
	return r, nil
}

func DeleteRole(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM custom_roles WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "role.deleted", "custom_role", id)
}

func GetSSOConfig(ctx context.Context, tx pgx.Tx, a database.Actor) (SSOConfig, error) {
	var cfg SSOConfig
	var secretEnc []byte
	var updatedAt time.Time
	err := tx.QueryRow(ctx, `
SELECT protocol, enforced, idp_name, issuer_url, metadata_url, client_id,
       client_secret_enc, allowed_domains, scim_enabled, scim_token_prefix, updated_at
FROM tenant_sso_configs
WHERE tenant_id = $1`, a.TenantID).Scan(
		&cfg.Protocol, &cfg.Enforced, &cfg.IdPName, &cfg.IssuerURL, &cfg.MetadataURL,
		&cfg.ClientID, &secretEnc, &cfg.AllowedDomains, &cfg.SCIMEnabled, &cfg.SCIMTokenPrefix, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SSOConfig{Protocol: "none", AllowedDomains: []string{}}, nil
	}
	if err != nil {
		return SSOConfig{}, err
	}
	cfg.HasClientSecret = len(secretEnc) > 0
	if cfg.AllowedDomains == nil {
		cfg.AllowedDomains = []string{}
	}
	ts := updatedAt.UTC().Format(time.RFC3339)
	cfg.UpdatedAt = &ts
	return cfg, nil
}

func validHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != ""
}

func UpdateSSOConfig(ctx context.Context, tx pgx.Tx, box *secrets.Box, a database.Actor, in SSOConfigInput) (SSOConfig, error) {
	in.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	in.IdPName = strings.TrimSpace(in.IdPName)
	in.IssuerURL = strings.TrimSpace(in.IssuerURL)
	in.MetadataURL = strings.TrimSpace(in.MetadataURL)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.ClientSecret = strings.TrimSpace(in.ClientSecret)
	if in.Protocol == "" {
		in.Protocol = "none"
	}

	v := customers.ValidationError{}
	if in.Protocol != "none" && in.Protocol != "oidc" && in.Protocol != "saml" {
		v["protocol"] = "Erlaubt sind none, oidc oder saml."
	}
	if in.Protocol == "none" && in.Enforced {
		v["enforced"] = "SSO-Pflicht erfordert ein aktives OIDC- oder SAML-Profil."
	}
	if in.Protocol == "oidc" {
		if !validHTTPSURL(in.IssuerURL) {
			v["issuerUrl"] = "Gültige HTTPS-Issuer-URL erforderlich."
		}
		if in.ClientID == "" {
			v["clientId"] = "Client-ID ist für OIDC erforderlich."
		}
	}
	if in.Protocol == "saml" {
		if !validHTTPSURL(in.MetadataURL) {
			v["metadataUrl"] = "Gültige HTTPS-Metadaten-URL erforderlich."
		}
	}

	domains := []string{}
	seenDom := map[string]bool{}
	for _, d := range in.AllowedDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if !domainPattern.MatchString(d) {
			v["allowedDomains"] = fmt.Sprintf("Ungültige Domain: %s.", d)
			break
		}
		if !seenDom[d] {
			seenDom[d] = true
			domains = append(domains, d)
		}
	}
	sort.Strings(domains)
	if len(v) > 0 {
		return SSOConfig{}, v
	}

	var sealed []byte
	if in.ClientSecret != "" {
		if box == nil {
			return SSOConfig{}, errors.New("secret box unavailable")
		}
		sealed = box.Seal(in.ClientSecret, "sso:"+a.TenantID.String())
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO tenant_sso_configs (
  tenant_id, protocol, enforced, idp_name, issuer_url, metadata_url,
  client_id, client_secret_enc, allowed_domains, scim_enabled, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
ON CONFLICT (tenant_id) DO UPDATE SET
  protocol = EXCLUDED.protocol,
  enforced = EXCLUDED.enforced,
  idp_name = EXCLUDED.idp_name,
  issuer_url = EXCLUDED.issuer_url,
  metadata_url = EXCLUDED.metadata_url,
  client_id = EXCLUDED.client_id,
  client_secret_enc = COALESCE(EXCLUDED.client_secret_enc, tenant_sso_configs.client_secret_enc),
  allowed_domains = EXCLUDED.allowed_domains,
  scim_enabled = EXCLUDED.scim_enabled,
  updated_at = now()`,
		a.TenantID, in.Protocol, in.Enforced, in.IdPName, in.IssuerURL, in.MetadataURL,
		in.ClientID, sealed, domains, in.SCIMEnabled); err != nil {
		return SSOConfig{}, err
	}
	if err := database.Audit(ctx, tx, a, "sso.updated", "tenant", a.TenantID); err != nil {
		return SSOConfig{}, err
	}
	return GetSSOConfig(ctx, tx, a)
}

// RotateSCIMToken erzeugt ein neues mandantengebundenes SCIM-Bearer-Token (nur Hash gespeichert).
func RotateSCIMToken(ctx context.Context, tx pgx.Tx, a database.Actor) (SCIMTokenResult, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return SCIMTokenResult{}, err
	}
	token := "mdu_scim_" + base64.RawURLEncoding.EncodeToString(raw)
	prefix := token[:16]
	hash := sha256.Sum256([]byte(token))

	if _, err := tx.Exec(ctx, `
INSERT INTO tenant_sso_configs (tenant_id, scim_enabled, scim_token_hash, scim_token_prefix, updated_at)
VALUES ($1, true, $2, $3, now())
ON CONFLICT (tenant_id) DO UPDATE SET
  scim_enabled = true,
  scim_token_hash = EXCLUDED.scim_token_hash,
  scim_token_prefix = EXCLUDED.scim_token_prefix,
  updated_at = now()`, a.TenantID, hash[:], prefix); err != nil {
		return SCIMTokenResult{}, err
	}
	if err := database.Audit(ctx, tx, a, "scim.token_rotated", "tenant", a.TenantID); err != nil {
		return SCIMTokenResult{}, err
	}
	return SCIMTokenResult{Token: token, Prefix: prefix}, nil
}

func ListGroupMappings(ctx context.Context, tx pgx.Tx, a database.Actor) ([]GroupMapping, error) {
	rows, err := tx.Query(ctx, `
SELECT m.id, m.idp_group, m.target_role, m.custom_role_id, COALESCE(r.name, ''), m.created_at
FROM sso_group_mappings m
LEFT JOIN custom_roles r ON r.tenant_id = m.tenant_id AND r.id = m.custom_role_id
WHERE m.tenant_id = $1
ORDER BY m.idp_group ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupMapping{}
	for rows.Next() {
		var m GroupMapping
		if err := rows.Scan(&m.ID, &m.IdPGroup, &m.TargetRole, &m.CustomRoleID, &m.CustomRoleName, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func CreateGroupMapping(ctx context.Context, tx pgx.Tx, a database.Actor, in GroupMappingInput) (GroupMapping, error) {
	in.IdPGroup = strings.TrimSpace(in.IdPGroup)
	in.TargetRole = strings.ToLower(strings.TrimSpace(in.TargetRole))
	v := customers.ValidationError{}
	if in.IdPGroup == "" {
		v["idpGroup"] = "Gruppenname aus dem IdP ist erforderlich."
	} else if utf8.RuneCountInString(in.IdPGroup) > 120 {
		v["idpGroup"] = "Höchstens 120 Zeichen."
	}
	if !validateBaseRole(in.TargetRole) {
		v["targetRole"] = "Ungültige Zielrolle."
	}
	if len(v) > 0 {
		return GroupMapping{}, v
	}

	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO sso_group_mappings (tenant_id, idp_group, target_role, custom_role_id)
VALUES ($1, $2, $3, $4)
RETURNING id`, a.TenantID, in.IdPGroup, in.TargetRole, in.CustomRoleID).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				return GroupMapping{}, ErrDuplicate
			}
			if pgErr.Code == "23503" {
				return GroupMapping{}, ErrNotFound
			}
		}
		return GroupMapping{}, err
	}
	if err := database.Audit(ctx, tx, a, "sso.group_mapping_created", "sso_group_mapping", id); err != nil {
		return GroupMapping{}, err
	}
	list, err := ListGroupMappings(ctx, tx, a)
	if err != nil {
		return GroupMapping{}, err
	}
	for _, item := range list {
		if item.ID == id {
			return item, nil
		}
	}
	return GroupMapping{}, ErrNotFound
}

func DeleteGroupMapping(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM sso_group_mappings WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "sso.group_mapping_deleted", "sso_group_mapping", id)
}

// ExportAuditLog erzeugt einen revisionssicheren Audit-Log-Export als CSV oder JSON inkl. Hashketten-Nachweis.
func ExportAuditLog(ctx context.Context, tx pgx.Tx, a database.Actor, format, from, to, actionPrefix string) (filename, contentType string, data []byte, err error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "json"
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	actionPrefix = strings.TrimSpace(actionPrefix)

	v := customers.ValidationError{}
	if format != "json" && format != "csv" {
		v["format"] = "Erlaubt sind json oder csv."
	}
	if from != "" {
		if _, err := time.Parse(time.DateOnly, from); err != nil {
			v["from"] = "Ungültiges Startdatum (JJJJ-MM-TT)."
		}
	}
	if to != "" {
		if _, err := time.Parse(time.DateOnly, to); err != nil {
			v["to"] = "Ungültiges Enddatum (JJJJ-MM-TT)."
		}
	}
	if len(v) == 0 && from != "" && to != "" && from > to {
		v["to"] = "Das Enddatum muss am oder nach dem Startdatum liegen."
	}
	if len(v) > 0 {
		return "", "", nil, v
	}

	if err := database.Audit(ctx, tx, a, "audit.exported", "tenant", a.TenantID); err != nil {
		return "", "", nil, err
	}
	chain, err := database.VerifyAuditChain(ctx, tx, a)
	if err != nil {
		return "", "", nil, err
	}

	var slug string
	if err := tx.QueryRow(ctx, `SELECT slug FROM tenants WHERE id = $1`, a.TenantID).Scan(&slug); err != nil {
		return "", "", nil, err
	}

	var fromArg, toArg, actionArg *string
	if from != "" {
		fromArg = &from
	}
	if to != "" {
		toArg = &to
	}
	if actionPrefix != "" {
		p := actionPrefix + "%"
		actionArg = &p
	}

	rows, err := tx.Query(ctx, `
SELECT seq, id, created_at, actor_user_id, action, object_type, object_id, prev_hash, event_hash
FROM audit_events
WHERE tenant_id = $1
  AND ($2::date IS NULL OR (created_at AT TIME ZONE 'Europe/Berlin')::date >= $2::date)
  AND ($3::date IS NULL OR (created_at AT TIME ZONE 'Europe/Berlin')::date <= $3::date)
  AND ($4::text IS NULL OR action LIKE $4::text)
ORDER BY seq ASC`, a.TenantID, fromArg, toArg, actionArg)
	if err != nil {
		return "", "", nil, err
	}
	defer rows.Close()

	events := []AuditEventRow{}
	for rows.Next() {
		var r AuditEventRow
		var prevB, hashB []byte
		if err := rows.Scan(&r.Seq, &r.ID, &r.CreatedAt, &r.ActorUserID, &r.Action, &r.ObjectType, &r.ObjectID, &prevB, &hashB); err != nil {
			return "", "", nil, err
		}
		r.PrevHash = hex.EncodeToString(prevB)
		r.EventHash = hex.EncodeToString(hashB)
		events = append(events, r)
	}
	if err := rows.Err(); err != nil {
		return "", "", nil, err
	}

	now := time.Now().UTC()
	if format == "csv" {
		var buf bytes.Buffer
		// UTF-8 BOM für saubere Umlaute in Excel & Prüfsoftware.
		buf.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(&buf)
		cw.Comma = ';'
		_ = cw.Write([]string{"seq", "created_at_utc", "actor_user_id", "action", "object_type", "object_id", "prev_hash", "event_hash"})
		for _, ev := range events {
			_ = cw.Write([]string{
				strconv.FormatInt(ev.Seq, 10),
				ev.CreatedAt.UTC().Format(time.RFC3339Nano),
				ev.ActorUserID.String(),
				ev.Action,
				ev.ObjectType,
				ev.ObjectID.String(),
				ev.PrevHash,
				ev.EventHash,
			})
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return "", "", nil, err
		}
		return fmt.Sprintf("audit-export-%s-%s.csv", slug, now.Format(time.DateOnly)), "text/csv; charset=utf-8", buf.Bytes(), nil
	}

	payload := map[string]any{
		"schemaVersion": "manduo-audit-export-v1",
		"exportedAt":    now.Format(time.RFC3339),
		"tenantId":      a.TenantID,
		"tenantSlug":    slug,
		"filters": map[string]any{
			"from":   from,
			"to":     to,
			"action": actionPrefix,
		},
		"auditChain": chain,
		"count":      len(events),
		"events":     events,
	}
	rawJSON, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", "", nil, err
	}
	return fmt.Sprintf("audit-export-%s-%s.json", slug, now.Format(time.DateOnly)), "application/json; charset=utf-8", rawJSON, nil
}
