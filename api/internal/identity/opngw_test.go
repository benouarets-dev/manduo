package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestOpngw(t *testing.T) {
	encode := base64.RawURLEncoding.EncodeToString
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]ed25519.PublicKey{"1": public}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		rows := []map[string]string{}
		for id, key := range keys {
			rows = append(rows, map[string]string{"kid": id, "kty": "OKP", "crv": "Ed25519", "x": encode(key)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": rows})
	}))
	defer jwks.Close()
	const issuer = "https://id.manduo.example"
	auth, err := NewOpngw(jwks.URL, "manduo-api", issuer, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	signed := func(kid, typ string, change map[string]any, key ed25519.PrivateKey) string {
		h, _ := json.Marshal(map[string]string{"alg": "EdDSA", "kid": kid, "typ": typ})
		claims := map[string]any{"iss": "opngw", "aud": "manduo-api", "sub": "test",
			"tenant": "unrelated", "issuer": issuer, "auth_method": "oauth",
			"scopes": []string{"manduo:api"}, "iat": now, "exp": now + 60}
		for name, value := range change {
			claims[name] = value
		}
		p, _ := json.Marshal(claims)
		input := encode(h) + "." + encode(p)
		return input + "." + encode(ed25519.Sign(key, []byte(input)))
	}
	authenticate := func(value string) (Principal, error) {
		r := httptest.NewRequest("GET", "/v1/me", nil)
		r.Header.Set("X-Dev-Subject", "benouarets-admin")
		if value != "" {
			r.Header.Set(gatewayHeader, value)
		}
		return auth.Authenticate(r)
	}
	const typ = "opngw-identity+jwt"
	want := Principal{Issuer: issuer, Subject: "test"}
	if got, err := authenticate(signed("1", typ, nil, private)); err != nil || got != want {
		t.Fatalf("valid identity: %v %v", got, err)
	}
	organization := uuid.New()
	withOrg := want
	withOrg.Organization = organization
	if got, err := authenticate(signed("1", typ, map[string]any{"organization": organization}, private)); err != nil || got != withOrg {
		t.Fatalf("valid organization: %v %v", got, err)
	}

	rotated, rotatedPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys["2"] = rotated
	if got, err := authenticate(signed("2", typ, nil, rotatedPrivate)); err != nil || got != want {
		t.Fatalf("rotated identity: %v %v", got, err)
	}
	for name, value := range map[string]string{
		"missing": "", "malformed": "abc",
		"type":             signed("1", "JWT", nil, private),
		"signature":        signed("1", typ, nil, rotatedPrivate),
		"key":              signed("3", typ, nil, private),
		"gateway":          signed("1", typ, map[string]any{"iss": "other"}, private),
		"pool":             signed("1", typ, map[string]any{"aud": "other"}, private),
		"directory":        signed("1", typ, map[string]any{"issuer": "other"}, private),
		"bad organization": signed("1", typ, map[string]any{"organization": "unknown"}, private),
		"nil organization": signed("1", typ, map[string]any{"organization": uuid.Nil}, private),
		"method":           signed("1", typ, map[string]any{"auth_method": "api_key"}, private),
		"scope":            signed("1", typ, map[string]any{"scopes": []string{"openid"}}, private),
		"future":           signed("1", typ, map[string]any{"iat": now + 30}, private),
		"expired":          signed("1", typ, map[string]any{"iat": now - 120, "exp": now - 60}, private),
		"long-lived":       signed("1", typ, map[string]any{"exp": now + 61}, private),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := authenticate(value); got != (Principal{}) || err != ErrUnauthenticated {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}
