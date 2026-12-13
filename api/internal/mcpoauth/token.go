package mcpoauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

const accessLifetime = 10 * time.Minute
const refreshLifetime = 30 * 24 * time.Hour

type credential struct {
	ID       uuid.UUID
	Version  int64
	Expires  int64
	Resource string
}

type Grant struct {
	Tenant    uuid.UUID
	User      uuid.UUID
	Principal identity.Principal
	Scopes    []string
}

type record struct {
	Grant
	ClientHash  string
	Redirect    string
	Challenge   string
	Resource    string
	Version     int64
	CodeExpires time.Time
	Expires     time.Time
	Revoked     bool
}

type Connection struct {
	ID        uuid.UUID `json:"id"`
	Provider  string    `json:"provider"`
	Scopes    []string  `json:"scopes"`
	CreatedAt time.Time `json:"createdAt"`
}

func Allow(role identity.Role, scope string) bool {
	switch scope {
	case Read, Offline:
		return role != ""
	case Write:
		return role.CanTrack()
	case Billing:
		return role.CanSeeInvoices()
	default:
		return false
	}
}

func (p *Provider) Approve(ctx context.Context, tx pgx.Tx, actor database.Actor, principal identity.Principal, flow Flow) (string, error) {
	if actor.IsSandbox() || principal.Sandbox {
		return "", ErrScope
	}
	for _, scope := range flow.Scopes {
		if !Allow(actor.Role, scope) {
			return "", ErrScope
		}
	}
	now := time.Now()
	if flow.Expires <= now.Unix() {
		return "", ErrInvalid
	}
	codeExpires := now.Add(90 * time.Second)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.mcp_oauth_cleanup','on',true)`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mcp_oauth_grants WHERE id IN (SELECT id FROM mcp_oauth_grants WHERE expires_at<now() LIMIT 50)`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.mcp_oauth_cleanup','',true)`); err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO mcp_oauth_grants
		(id,tenant_id,user_id,principal,client_hash,provider,redirect_uri,challenge,resource,scopes,code_expires_at,expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (id) DO NOTHING`,
		flow.ID, actor.TenantID, actor.UserID, principal, flow.ClientHash, flow.Provider, flow.Redirect, flow.Challenge,
		flow.Resource, flow.Scopes, codeExpires, now.Add(refreshLifetime))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrInvalid
	}
	if err := database.Audit(ctx, tx, actor, "mcp_oauth.approved", "mcp_oauth_grant", flow.ID); err != nil {
		return "", err
	}
	return p.seal(codePrefix, credential{ID: flow.ID, Resource: flow.Resource, Expires: codeExpires.Unix()}), nil
}

func (p *Provider) List(ctx context.Context, tx pgx.Tx, actor database.Actor) ([]Connection, error) {
	rows, err := tx.Query(ctx, `SELECT id,provider,scopes,created_at FROM mcp_oauth_grants
		WHERE tenant_id=$1 AND user_id=$2 AND revoked_at IS NULL AND expires_at>now() AND version>0
		ORDER BY created_at DESC LIMIT 100`, actor.TenantID, actor.UserID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Connection])
	if items == nil {
		items = []Connection{}
	}
	return items, err
}

func (p *Provider) Disconnect(ctx context.Context, tx pgx.Tx, actor database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE mcp_oauth_grants SET revoked_at=now()
		WHERE id=$1 AND tenant_id=$2 AND user_id=$3 AND revoked_at IS NULL`, id, actor.TenantID, actor.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalid
	}
	return database.Audit(ctx, tx, actor, "mcp_oauth.revoked", "mcp_oauth_grant", id)
}

func (p *Provider) withRecord(ctx context.Context, id uuid.UUID, lock bool, fn func(pgx.Tx, record) error) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.mcp_oauth_grant',$1,true)`, id.String()); err != nil {
			return err
		}
		query := `SELECT tenant_id,user_id,principal,scopes,client_hash,redirect_uri,challenge,resource,version,
			code_expires_at,expires_at,revoked_at IS NOT NULL FROM mcp_oauth_grants WHERE id=$1`
		if lock {
			query += " FOR UPDATE"
		}
		var g record
		err := tx.QueryRow(ctx, query, id).Scan(&g.Tenant, &g.User, &g.Principal, &g.Scopes, &g.ClientHash, &g.Redirect,
			&g.Challenge, &g.Resource, &g.Version, &g.CodeExpires, &g.Expires, &g.Revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		return fn(tx, g)
	})
}

func (p *Provider) parse(prefix, raw string) (credential, error) {
	var token credential
	if !p.open(prefix, raw, &token) || token.Resource != p.Resource() || token.ID == uuid.Nil ||
		token.Expires <= time.Now().Unix() {
		return credential{}, ErrInvalid
	}
	return token, nil
}

// Authenticate verifies the grant and the access-token generation. The middleware
// checks current Manduo membership and role separately for every MCP invocation.
func (p *Provider) Authenticate(ctx context.Context, raw string) (Grant, error) {
	token, err := p.parse(accessPrefix, raw)
	if err != nil {
		return Grant{}, err
	}
	var grant Grant
	err = p.withRecord(ctx, token.ID, false, func(_ pgx.Tx, g record) error {
		if g.Revoked || g.Resource != token.Resource || g.Version != token.Version ||
			g.Version == 0 || !time.Now().Before(g.Expires) {
			return ErrInvalid
		}
		grant = g.Grant
		return nil
	})
	return grant, err
}

func (p *Provider) tokenClient(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if r.ParseForm() != nil || !unique(r.PostForm, "client_id", "client_secret", "grant_type", "code", "redirect_uri", "code_verifier", "resource", "refresh_token", "scope", "token") {
		oauthError(w, 400, "invalid_request")
		return "", false
	}
	id, secret := r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	method := "none"
	if basicID, basicSecret, ok := r.BasicAuth(); ok {
		if id != "" || secret != "" {
			oauthError(w, 400, "invalid_request")
			return "", false
		}
		id, secret, method = basicID, basicSecret, "client_secret_basic"
	} else if r.Header.Get("Authorization") != "" {
		oauthError(w, 401, "invalid_client")
		return "", false
	} else if r.PostForm.Has("client_secret") {
		method = "client_secret_post"
	}
	var client registration
	if !p.open(clientPrefix, id, &client) || client.Auth != method ||
		(method != "none" && subtle.ConstantTimeCompare([]byte(client.SecretHash), []byte(digest(secret))) != 1) {
		if method == "client_secret_basic" {
			w.Header().Set("WWW-Authenticate", `Basic realm="Manduo MCP"`)
		}
		oauthError(w, 401, "invalid_client")
		return "", false
	}
	return digest(id), true
}

type tokenResponse struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token,omitempty"`
	Type    string `json:"token_type"`
	Expires int    `json:"expires_in"`
	Scope   string `json:"scope"`
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	clientHash, ok := p.tokenClient(w, r)
	if !ok {
		return
	}
	q := r.PostForm
	if q.Has("resource") && q.Get("resource") != p.Resource() {
		oauthError(w, 400, "invalid_target")
		return
	}
	var prefix, raw string
	switch q.Get("grant_type") {
	case "authorization_code":
		prefix, raw = codePrefix, q.Get("code")
	case "refresh_token":
		prefix, raw = refreshPrefix, q.Get("refresh_token")
	default:
		oauthError(w, 400, "unsupported_grant_type")
		return
	}
	token, err := p.parse(prefix, raw)
	if err != nil {
		oauthError(w, 400, "invalid_grant")
		return
	}
	var out tokenResponse
	replay := false
	err = p.withRecord(r.Context(), token.ID, true, func(tx pgx.Tx, g record) error {
		now := time.Now()
		if g.ClientHash != clientHash || g.Resource != token.Resource || g.Revoked || !now.Before(g.Expires) {
			return ErrInvalid
		}
		if prefix == codePrefix {
			verifier := q.Get("code_verifier")
			if g.Version != 0 || !now.Before(g.CodeExpires) || q.Get("redirect_uri") != g.Redirect ||
				!verifierSyntax.MatchString(verifier) ||
				subtle.ConstantTimeCompare([]byte(g.Challenge), []byte(digest(verifier))) != 1 {
				return ErrInvalid
			}
		} else if token.Version != g.Version {
			// A genuine old refresh token means its chain may be compromised.
			if token.Version >= g.Version {
				return ErrInvalid
			}
			replay = true
			_, err := tx.Exec(r.Context(), `UPDATE mcp_oauth_grants SET revoked_at=now() WHERE id=$1`, token.ID)
			return err
		}

		approved := g.Scopes
		if prefix == refreshPrefix && q.Has("scope") {
			narrowed, err := scopes(q.Get("scope"))
			if err != nil {
				return err
			}
			for _, scope := range narrowed {
				if !slices.Contains(approved, scope) {
					return ErrScope
				}
			}
			approved = narrowed
		}
		actor, err := database.EnterMember(r.Context(), tx, g.Principal, g.Tenant)
		if errors.Is(err, database.ErrNoAccess) || errors.Is(err, database.ErrUnknownUser) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		if actor.UserID != g.User || actor.IsSandbox() {
			return ErrInvalid
		}
		for _, scope := range approved {
			if !Allow(actor.Role, scope) {
				return ErrScope
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE mcp_oauth_grants SET version=version+1,scopes=$2 WHERE id=$1`, token.ID, approved); err != nil {
			return err
		}
		accessExpiry := now.Add(accessLifetime)
		if g.Expires.Before(accessExpiry) {
			accessExpiry = g.Expires
		}
		base := credential{ID: token.ID, Version: g.Version + 1, Resource: g.Resource, Expires: accessExpiry.Unix()}
		out = tokenResponse{Access: p.seal(accessPrefix, base), Type: "Bearer", Expires: int(accessExpiry.Unix() - now.Unix()), Scope: joinScopes(approved)}
		base.Expires = g.Expires.Unix()
		out.Refresh = p.seal(refreshPrefix, base)
		return nil
	})
	switch {
	case replay && err == nil, errors.Is(err, ErrInvalid):
		oauthError(w, 400, "invalid_grant")
	case errors.Is(err, ErrScope):
		oauthError(w, 400, "invalid_scope")
	case err != nil:
		slog.ErrorContext(r.Context(), "MCP token exchange failed", "error", err)
		oauthError(w, 500, "server_error")
	default:
		respond(w, 200, out)
	}
}

func (p *Provider) revoke(w http.ResponseWriter, r *http.Request) {
	clientHash, ok := p.tokenClient(w, r)
	if !ok {
		return
	}
	raw := r.PostForm.Get("token")
	token, err := p.parse(refreshPrefix, raw)
	if err != nil {
		token, err = p.parse(accessPrefix, raw)
	}
	if err == nil {
		err = p.withRecord(r.Context(), token.ID, true, func(tx pgx.Tx, g record) error {
			if g.ClientHash != clientHash || g.Revoked {
				return nil
			}
			_, err := tx.Exec(r.Context(), `UPDATE mcp_oauth_grants SET revoked_at=now() WHERE id=$1`, token.ID)
			return err
		})
		if err != nil && !errors.Is(err, ErrInvalid) {
			slog.ErrorContext(r.Context(), "MCP token revocation failed", "error", err)
			oauthError(w, 500, "server_error")
			return
		}
	}
	privateHeaders(w)
	w.WriteHeader(200)
}
