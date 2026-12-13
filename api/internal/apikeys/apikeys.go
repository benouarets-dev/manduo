// Package apikeys verwaltet mandantengebundene API-Schlüssel mit Scopes.
package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

const KeyPrefix = "mdu_"
const ScopeBillingRead = "billing:read"
const ScopeMCP = "mcp"

var ValidScopes = []string{"read", "write", "admin", ScopeBillingRead, ScopeMCP}

var ErrInvalidKey = errors.New("invalid api key")

type Input struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

type Key struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scopes     []string   `json:"scopes"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

type Created struct {
	Key    Key    `json:"key"`
	Secret string `json:"secret"`
}

type ListResult struct {
	Items []Key `json:"items"`
}

func List(ctx context.Context, tx pgx.Tx, a database.Actor) (ListResult, error) {
	rows, err := tx.Query(ctx, `
SELECT k.id, k.name, k.prefix, k.scopes, u.display_name, k.created_at, k.last_used_at, k.revoked_at
FROM api_keys k
JOIN users u ON u.id = k.created_by
WHERE k.tenant_id = $1
ORDER BY k.created_at DESC, k.id DESC`, a.TenantID)
	if err != nil {
		return ListResult{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (k Key, err error) {
		err = row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedBy, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
		return k, err
	})
	if err != nil {
		return ListResult{}, err
	}
	if items == nil {
		items = []Key{}
	}
	return ListResult{Items: items}, nil
}

func Create(ctx context.Context, tx pgx.Tx, a database.Actor, in Input) (Created, error) {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		v["name"] = "Pflichtfeld."
	} else if utf8.RuneCountInString(in.Name) > 100 || strings.ContainsRune(in.Name, 0) {
		v["name"] = "Der Name ist zu lang oder ungültig."
	}
	cleanScopes := make([]string, 0, len(in.Scopes))
	for _, s := range in.Scopes {
		s = strings.TrimSpace(s)
		if !slices.Contains(ValidScopes, s) {
			v["scopes"] = "Ungültige Berechtigung."
			break
		}
		if !slices.Contains(cleanScopes, s) {
			cleanScopes = append(cleanScopes, s)
		}
	}
	if len(cleanScopes) == 0 && v["scopes"] == "" {
		v["scopes"] = "Mindestens eine Berechtigung wählen."
	}
	if slices.Contains(cleanScopes, ScopeMCP) && !slices.Contains(cleanScopes, "read") &&
		!slices.Contains(cleanScopes, "write") && !slices.Contains(cleanScopes, "admin") {
		v["scopes"] = "Für MCP zusätzlich Lesen, Schreiben oder Verwalten wählen."
	}
	if len(v) > 0 {
		return Created{}, v
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return Created{}, err
	}
	secret := KeyPrefix + hex.EncodeToString(raw)
	prefix := secret[:12]
	sum := sha256.Sum256([]byte(secret))

	var k Key
	err := tx.QueryRow(ctx, `
INSERT INTO api_keys (tenant_id, name, prefix, key_hash, scopes, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, name, prefix, scopes, created_at, last_used_at, revoked_at`,
		a.TenantID, in.Name, prefix, sum[:], cleanScopes, a.UserID).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	if err != nil {
		return Created{}, err
	}
	_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&k.CreatedBy)
	if err := database.Audit(ctx, tx, a, "api_key.created", "api_key", k.ID); err != nil {
		return Created{}, err
	}
	return Created{Key: k, Secret: secret}, nil
}

func Revoke(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Key, error) {
	var k Key
	err := tx.QueryRow(ctx, `
UPDATE api_keys
SET revoked_at = coalesce(revoked_at, now())
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, prefix, scopes, created_at, last_used_at, revoked_at`,
		a.TenantID, id).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Key{}, customers.ErrNotFound
	}
	if err != nil {
		return Key{}, err
	}
	if err := database.Audit(ctx, tx, a, "api_key.revoked", "api_key", k.ID); err != nil {
		return Key{}, err
	}
	return k, nil
}

func roleForScopes(scopes []string) identity.Role {
	if slices.Contains(scopes, "admin") {
		return identity.Admin
	}
	if slices.Contains(scopes, "write") {
		return identity.Sales
	}
	return identity.ReadOnly
}

// capRole begrenzt die Rolle aus den Scopes auf die aktuelle Rolle der anlegenden Person.
func capRole(scoped, member identity.Role) identity.Role {
	switch scoped {
	case identity.Admin:
		if member.CanManage() {
			return identity.Admin
		}
		return capRole(identity.Sales, member)
	case identity.Sales:
		if member.CanWriteSales() {
			return identity.Sales
		}
	}
	return identity.ReadOnly
}

// WithAPIKey prüft einen Bearer-API-Key, setzt den Mandantenkontext und führt fn aus.
func WithAPIKey(ctx context.Context, pool *pgxpool.Pool, rawKey string, expectedTenant uuid.UUID, fn func(pgx.Tx, database.Actor) error) error {
	return WithScopedAPIKey(ctx, pool, rawKey, expectedTenant, "", fn)
}

// WithScopedAPIKey also requires a channel-specific scope before authorizing the request.
func WithScopedAPIKey(ctx context.Context, pool *pgxpool.Pool, rawKey string, expectedTenant uuid.UUID, scope string, fn func(pgx.Tx, database.Actor) error) error {
	if !strings.HasPrefix(rawKey, KeyPrefix) || len(rawKey) < 20 {
		return ErrInvalidKey
	}
	sum := sha256.Sum256([]byte(rawKey))
	hashHex := hex.EncodeToString(sum[:])

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.api_key_hash', $1, true)`, hashHex); err != nil {
			return err
		}
		var (
			id        uuid.UUID
			tenantID  uuid.UUID
			createdBy uuid.UUID
			scopes    []string
			revokedAt *time.Time
		)
		err := tx.QueryRow(ctx, `
SELECT id, tenant_id, created_by, scopes, revoked_at
FROM api_keys
WHERE key_hash = decode($1, 'hex')`, hashHex).
			Scan(&id, &tenantID, &createdBy, &scopes, &revokedAt)
		if errors.Is(err, pgx.ErrNoRows) || revokedAt != nil {
			return ErrInvalidKey
		}
		if err != nil {
			return err
		}
		if (expectedTenant != uuid.Nil && expectedTenant != tenantID) || (scope != "" && !slices.Contains(scopes, scope)) {
			return database.ErrNoAccess
		}
		if _, err := tx.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1 AND key_hash = decode($2, 'hex')`, id, hashHex); err != nil {
			return err
		}
		// Ein Key kann nie mehr als die Person, die ihn angelegt hat – und erlischt, wenn sie den
		// Mandanten verlässt. So bleibt nach dem Ausscheiden keine Hintertür.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, createdBy.String()); err != nil {
			return err
		}
		var member identity.Role
		err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenantID, createdBy).Scan(&member)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidKey
		}
		if err != nil {
			return err
		}
		actor := database.Actor{
			UserID:      createdBy,
			TenantID:    tenantID,
			Role:        capRole(roleForScopes(scopes), member),
			BillingRead: slices.Contains(scopes, ScopeBillingRead) && member.CanSeeInvoices(),
		}
		if err := database.Enter(ctx, tx, actor); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, createdBy.String()); err != nil {
			return err
		}
		return fn(tx, actor)
	})
}
