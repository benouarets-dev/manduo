package identity

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
)

const (
	gatewayHeader = "X-Opngw-Identity"
	keyLifetime   = 5 * time.Minute
	headerSkew    = 5
)

// Opngw prüft den vom Gateway signierten Identitätsnachweis pro Anfrage.
type Opngw struct {
	jwksURL, pool, issuer string
	client                http.Client
	portalIDTokens        *oidc.IDTokenVerifier
	mu                    sync.Mutex
	keys                  map[string]ed25519.PublicKey
	expires               time.Time
	lastUnknownRefresh    time.Time
}

func NewOpngw(jwksURL, pool, issuer, caFile string) (*Opngw, error) {
	o := &Opngw{
		jwksURL: jwksURL, pool: pool, issuer: issuer,
		client: http.Client{
			Timeout:       3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	if caFile != "" {
		roots, err := x509.SystemCertPool()
		if err != nil {
			return nil, err
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid MANDUO_OPNGW_CA_FILE")
		}
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		o.client.Transport = base
	}
	return o, nil
}

func (o *Opngw) Authenticate(r *http.Request) (Principal, error) {
	values := r.Header.Values(gatewayHeader)
	if len(values) != 1 || len(values[0]) > 16<<10 {
		return Principal{}, ErrUnauthenticated
	}
	parts := strings.Split(values[0], ".")
	if len(parts) != 3 {
		return Principal{}, ErrUnauthenticated
	}
	var header struct {
		Algorithm string          `json:"alg"`
		Type      string          `json:"typ"`
		KeyID     string          `json:"kid"`
		Critical  json.RawMessage `json:"crit"`
	}
	if !decodePart(parts[0], &header) || header.Algorithm != "EdDSA" ||
		header.Type != "opngw-identity+jwt" || header.KeyID == "" || header.Critical != nil {
		return Principal{}, ErrUnauthenticated
	}
	var claims struct {
		Issuer       string     `json:"iss"`
		Audience     string     `json:"aud"`
		Subject      string     `json:"sub"`
		Directory    string     `json:"issuer"`
		Organization *uuid.UUID `json:"organization"`
		Method       string     `json:"auth_method"`
		Scopes       []string   `json:"scopes"`
		IssuedAt     int64      `json:"iat"`
		Expiration   int64      `json:"exp"`
	}
	now := time.Now()
	if !decodePart(parts[1], &claims) || claims.Issuer != "opngw" || claims.Audience != o.pool ||
		claims.Method != "oauth" || claims.Directory != o.issuer || strings.TrimSpace(claims.Subject) == "" ||
		!slices.Contains(claims.Scopes, "manduo:api") || claims.IssuedAt <= 0 ||
		claims.IssuedAt > now.Unix()+headerSkew || claims.Expiration <= now.Unix()-headerSkew ||
		claims.Expiration <= claims.IssuedAt || claims.Expiration-claims.IssuedAt > 60 {
		return Principal{}, ErrUnauthenticated
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != ed25519.SignatureSize {
		return Principal{}, ErrUnauthenticated
	}
	key := o.key(r.Context(), now, header.KeyID)
	if key == nil || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), signature) {
		return Principal{}, ErrUnauthenticated
	}
	p := Principal{Issuer: claims.Directory, Subject: claims.Subject}
	if claims.Organization != nil {
		if *claims.Organization == uuid.Nil {
			return Principal{}, ErrUnauthenticated
		}
		p.Organization = *claims.Organization
	}
	return p, nil
}

func decodePart(part string, value any) bool {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	return err == nil && json.Unmarshal(raw, value) == nil
}

func (o *Opngw) key(ctx context.Context, now time.Time, id string) ed25519.PublicKey {
	o.mu.Lock()
	defer o.mu.Unlock()
	if now.Before(o.expires) {
		if key := o.keys[id]; key != nil {
			return key
		}
		if now.Sub(o.lastUnknownRefresh) < time.Second {
			return nil
		}
		o.lastUnknownRefresh = now
	}
	keys := o.loadKeys(ctx)
	if keys == nil {
		return nil
	}
	o.keys, o.expires = keys, now.Add(keyLifetime)
	return keys[id]
}

func (o *Opngw) loadKeys(ctx context.Context) map[string]ed25519.PublicKey {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.jwksURL, nil)
	if err != nil {
		return nil
	}
	res, err := o.client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	const limit = 128 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var set struct {
		Keys []struct {
			ID        string `json:"kid"`
			Type      string `json:"kty"`
			Curve     string `json:"crv"`
			X         string `json:"x"`
			Algorithm string `json:"alg"`
			Use       string `json:"use"`
		} `json:"keys"`
	}
	if res.StatusCode != http.StatusOK || err != nil || len(raw) > limit || json.Unmarshal(raw, &set) != nil {
		return nil
	}
	keys := make(map[string]ed25519.PublicKey)
	for _, k := range set.Keys {
		if k.ID == "" || k.Type != "OKP" || k.Curve != "Ed25519" ||
			(k.Algorithm != "" && k.Algorithm != "EdDSA") || (k.Use != "" && k.Use != "sig") {
			continue
		}
		key, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(key) != ed25519.PublicKeySize || keys[k.ID] != nil {
			return nil
		}
		keys[k.ID] = key
	}
	return keys
}
