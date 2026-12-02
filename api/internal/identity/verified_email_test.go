package identity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"
)

func TestVerifiedPortalEmailBindsIdentity(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth2/jwks" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "test", Algorithm: "ES256", Use: "sig"},
		}})
	}))
	defer server.Close()
	gateway := &Opngw{issuer: server.URL, client: *server.Client()}
	gateway.ConfigurePortalEmail("manduo")
	org := uuid.New()
	caller := Principal{Issuer: server.URL, Subject: "employee", Organization: org}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, subject, audience string
		organization            uuid.UUID
		verified, expired       bool
		want                    string
	}{
		{"matching", "employee", "manduo", org, true, false, "otto@example.com"},
		{"different subject", "other", "manduo", org, true, false, ""},
		{"different audience", "employee", "other", org, true, false, ""},
		{"different organization", "employee", "manduo", uuid.New(), true, false, ""},
		{"unverified", "employee", "manduo", org, false, false, ""},
		{"expired", "employee", "manduo", org, true, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expires := time.Now().Add(time.Minute)
			if tc.expired {
				expires = time.Now().Add(-time.Minute)
			}
			proof, err := jwt.Signed(signer).Claims(jwt.Claims{
				Issuer: server.URL, Subject: tc.subject, Audience: jwt.Audience{tc.audience}, Expiry: jwt.NewNumericDate(expires),
			}).Claims(map[string]any{"email": "otto@example.com", "email_verified": tc.verified, "organization": tc.organization}).Serialize()
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/v1/portal/stalwart", nil)
			req.Header.Set(portalIDTokenHeader, proof)
			if got := gateway.VerifiedEmail(req, caller); got != tc.want {
				t.Fatalf("verified email: %q, want %q", got, tc.want)
			}
		})
	}
}
