// Package mcpoauth authorizes Manduo MCP connections via an existing staff login.
package mcpoauth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

const (
	Read          = "manduo:read"
	Write         = "manduo:write"
	Billing       = "manduo:billing:read"
	Offline       = "offline_access"
	ProtectedPath = "/.well-known/oauth-protected-resource"
	MetadataPath  = "/.well-known/oauth-authorization-server"
	accessPrefix  = "mduoa_"
	refreshPrefix = "mduor_"
	codePrefix    = "mduoc_"
	clientPrefix  = "mduocl_"
)

var (
	ErrInvalid     = errors.New("invalid OAuth credential")
	ErrScope       = errors.New("invalid OAuth scope")
	scopeList      = []string{Read, Write, Billing, Offline}
	callbackID     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)
	verifierSyntax = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

type Config struct {
	Origin        string
	ConsentOrigin string
	Development   bool
}

type Provider struct {
	issuer  string
	consent string
	dev     bool
	box     *secrets.Box
	pool    *pgxpool.Pool
}

func (c Config) Validate() error {
	if c.Origin == "" && c.ConsentOrigin == "" {
		return nil
	}
	for name, raw := range map[string]string{"MANDUO_MCP_ORIGIN": c.Origin, "MANDUO_MCP_CONSENT_ORIGIN": c.ConsentOrigin} {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
			u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && !(c.Development && loopback(u))) {
			return fmt.Errorf("%s must be an HTTPS origin (HTTP loopback in development)", name)
		}
	}
	return nil
}

func New(c Config, box *secrets.Box, pool *pgxpool.Pool) *Provider {
	if c.Origin == "" {
		return nil
	}
	return &Provider{issuer: c.Origin, consent: c.ConsentOrigin + "/mcp-consent", dev: c.Development, box: box, pool: pool}
}

func (p *Provider) Resource() string { return p.issuer + "/mcp" }

func (p *Provider) Challenge(scope, errCode string) string {
	challenge := fmt.Sprintf(`Bearer realm="Manduo MCP", resource_metadata="%s", scope="%s"`, p.issuer+ProtectedPath+"/mcp", scope)
	if errCode != "" {
		challenge += fmt.Sprintf(`, error="%s", error_description="Connect your Manduo account to grant the required access"`, errCode)
	}
	return challenge
}

func (p *Provider) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+MetadataPath, p.metadata)
	mux.HandleFunc("GET "+ProtectedPath, p.protected)
	mux.HandleFunc("GET "+ProtectedPath+"/mcp", p.protected)
	mux.HandleFunc("POST /oauth/mcp/register", p.register)
	mux.HandleFunc("GET /oauth/mcp/authorize", p.authorize)
	mux.HandleFunc("POST /oauth/mcp/token", p.token)
	mux.HandleFunc("POST /oauth/mcp/revoke", p.revoke)
}

func (p *Provider) metadata(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]any{
		"issuer": p.issuer, "authorization_endpoint": p.issuer + "/oauth/mcp/authorize",
		"token_endpoint": p.issuer + "/oauth/mcp/token", "registration_endpoint": p.issuer + "/oauth/mcp/register",
		"revocation_endpoint": p.issuer + "/oauth/mcp/revoke", "authorization_response_iss_parameter_supported": true,
		"code_challenge_methods_supported": []string{"S256"}, "scopes_supported": scopeList,
		"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":      []string{"none", "client_secret_basic", "client_secret_post"},
		"revocation_endpoint_auth_methods_supported": []string{"none", "client_secret_basic", "client_secret_post"},
	})
}

func (p *Provider) protected(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]any{
		"resource": p.Resource(), "resource_name": "Manduo",
		"authorization_servers": []string{p.issuer}, "bearer_methods_supported": []string{"header"},
		// Read is the starting grant. Tool descriptors advertise higher scopes when needed.
		"scopes_supported": []string{Read},
	})
}

type registration struct {
	Redirects  []string `json:"redirect_uris"`
	Auth       string   `json:"token_endpoint_auth_method"`
	Grants     []string `json:"grant_types,omitempty"`
	Responses  []string `json:"response_types,omitempty"`
	Scope      string   `json:"scope,omitempty"`
	SecretHash string   `json:"secret_hash,omitempty"`
}

func loopback(u *url.URL) bool {
	return u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

func providerFor(uri string, dev bool) string {
	u, err := url.Parse(uri)
	if err != nil || len(uri) > 512 || u.User != nil || u.Fragment != "" || u.RawFragment != "" ||
		u.RawQuery != "" || u.ForceQuery || u.RawPath != "" || strings.Contains(uri, "#") {
		return ""
	}
	if dev && loopback(u) {
		return "Lokaler MCP-Client"
	}
	if u.Scheme != "https" || u.Port() != "" {
		return ""
	}
	switch u.Host {
	case "chatgpt.com":
		id, hasID := strings.CutPrefix(u.Path, "/connector/oauth/")
		if u.Path == "/connector_platform_oauth_redirect" || (hasID && callbackID.MatchString(id)) {
			return "ChatGPT"
		}
	case "claude.ai":
		if u.Path == "/api/mcp/auth_callback" {
			return "Claude"
		}
	}
	return ""
}

func (p *Provider) register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var client registration
	if err := json.NewDecoder(r.Body).Decode(&client); err != nil {
		oauthError(w, 400, "invalid_client_metadata")
		return
	}
	if len(client.Redirects) == 0 || len(client.Redirects) > 4 {
		oauthError(w, 400, "invalid_redirect_uri")
		return
	}
	provider := providerFor(client.Redirects[0], p.dev)
	for _, uri := range client.Redirects {
		if provider == "" || providerFor(uri, p.dev) != provider {
			oauthError(w, 400, "invalid_redirect_uri")
			return
		}
	}
	var secret string
	if client.Auth == "" {
		client.Auth = "client_secret_basic"
	}
	switch client.Auth {
	case "none":
		client.SecretHash = ""
	case "client_secret_basic", "client_secret_post":
		secret = uuid.NewString() + uuid.NewString()
		client.SecretHash = digest(secret)
	default:
		oauthError(w, 400, "invalid_client_metadata")
		return
	}
	for _, grant := range client.Grants {
		if grant != "authorization_code" && grant != "refresh_token" {
			oauthError(w, 400, "invalid_client_metadata")
			return
		}
	}
	for _, response := range client.Responses {
		if response != "code" {
			oauthError(w, 400, "invalid_client_metadata")
			return
		}
	}
	if _, err := scopes(client.Scope); err != nil {
		oauthError(w, 400, "invalid_scope")
		return
	}
	issued := map[string]any{"client_id": p.seal(clientPrefix, client), "client_name": provider, "client_id_issued_at": time.Now().Unix(),
		"redirect_uris": client.Redirects, "token_endpoint_auth_method": client.Auth,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}}
	if secret != "" {
		issued["client_secret"] = secret
		issued["client_secret_expires_at"] = 0
	}
	respond(w, 201, issued)
}

type Flow struct {
	ID         uuid.UUID
	ClientHash string
	Provider   string
	Redirect   string
	Challenge  string
	State      string
	Resource   string
	Scopes     []string
	Expires    int64
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	privateHeaders(w)
	q := r.URL.Query()
	if !unique(q, "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "resource", "scope", "response_type") {
		oauthError(w, 400, "invalid_request")
		return
	}
	var client registration
	clientID, redirect := q.Get("client_id"), q.Get("redirect_uri")
	if !p.open(clientPrefix, clientID, &client) || !slices.Contains(client.Redirects, redirect) {
		oauthError(w, 400, "invalid_request")
		return
	}
	flow := Flow{ID: uuid.New(), ClientHash: digest(clientID), Provider: providerFor(redirect, p.dev), Redirect: redirect,
		Challenge: q.Get("code_challenge"), State: q.Get("state"), Resource: p.Resource(), Expires: time.Now().Add(15 * time.Minute).Unix()}
	if flow.Provider == "" || len(flow.State) > 256 {
		oauthError(w, 400, "invalid_request")
		return
	}
	if q.Get("response_type") != "code" {
		http.Redirect(w, r, p.Redirect(flow, "", "unsupported_response_type"), http.StatusSeeOther)
		return
	}
	challenge, err := base64.RawURLEncoding.Strict().DecodeString(flow.Challenge)
	if q.Get("code_challenge_method") != "S256" || err != nil || len(challenge) != sha256.Size {
		http.Redirect(w, r, p.Redirect(flow, "", "invalid_request"), http.StatusSeeOther)
		return
	}
	if q.Has("resource") && q.Get("resource") != flow.Resource {
		http.Redirect(w, r, p.Redirect(flow, "", "invalid_target"), http.StatusSeeOther)
		return
	}
	rawScope := q.Get("scope")
	if rawScope == "" {
		rawScope = client.Scope
	}
	flow.Scopes, err = scopes(rawScope)
	if err != nil {
		http.Redirect(w, r, p.Redirect(flow, "", "invalid_scope"), http.StatusSeeOther)
		return
	}
	dst := p.consent + "?request=" + url.QueryEscape(p.seal("flow_", flow))
	http.Redirect(w, r, dst, http.StatusSeeOther)
}

func (p *Provider) Flow(raw string) (Flow, error) {
	var flow Flow
	if !p.open("flow_", raw, &flow) || flow.Resource != p.Resource() || flow.Expires <= time.Now().Unix() ||
		providerFor(flow.Redirect, p.dev) != flow.Provider {
		return Flow{}, ErrInvalid
	}
	return flow, nil
}

func (p *Provider) Redirect(flow Flow, code, errorCode string) string {
	q := url.Values{"iss": {p.issuer}}
	if flow.State != "" {
		q.Set("state", flow.State)
	}
	if errorCode != "" {
		q.Set("error", errorCode)
	} else {
		q.Set("code", code)
	}
	return flow.Redirect + "?" + q.Encode()
}

func scopes(raw string) ([]string, error) {
	out := []string{Read}
	for _, scope := range strings.Fields(raw) {
		if !slices.Contains(scopeList, scope) {
			return nil, ErrScope
		}
		if !slices.Contains(out, scope) {
			out = append(out, scope)
		}
	}
	return out, nil
}

func unique(q url.Values, names ...string) bool {
	for _, name := range names {
		if len(q[name]) > 1 {
			return false
		}
	}
	return true
}

func digest(value string) string {
	hash := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

func (p *Provider) seal(prefix string, value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	} // Only fixed, JSON-compatible internal structs.
	return prefix + base64.RawURLEncoding.EncodeToString(p.box.Seal(string(data), "mcp-oauth:"+prefix+":"+p.issuer))
}

func (p *Provider) open(prefix, raw string, out any) bool {
	encoded, ok := strings.CutPrefix(raw, prefix)
	if !ok || len(encoded) > 6000 {
		return false
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	plain, err := p.box.Open(data, "mcp-oauth:"+prefix+":"+p.issuer)
	return err == nil && json.Unmarshal([]byte(plain), out) == nil
}

func privateHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func respond(w http.ResponseWriter, status int, data any) {
	privateHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func oauthError(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}

func joinScopes(values []string) string { return strings.Join(values, " ") }
