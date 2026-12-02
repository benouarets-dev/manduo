package identity

import (
	"context"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
)

const portalIDTokenHeader = "X-Manduo-Portal-Id-Token"

// ConfigurePortalEmail checks mail identity against Manduo's OIDC client, separately
// from the gateway assertion. The gateway continues to strip the API access token.
func (o *Opngw) ConfigurePortalEmail(clientID string) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return
	}
	ctx := oidc.ClientContext(context.Background(), &o.client)
	keys := oidc.NewRemoteKeySet(ctx, strings.TrimRight(o.issuer, "/")+"/oauth2/jwks")
	o.portalIDTokens = oidc.NewVerifier(o.issuer, keys, &oidc.Config{
		ClientID:             clientID,
		SupportedSigningAlgs: []string{oidc.ES256},
	})
}

func (o *Opngw) VerifiedEmail(r *http.Request, principal Principal) string {
	values := r.Header.Values(portalIDTokenHeader)
	if o.portalIDTokens == nil || principal.Issuer != o.issuer || len(values) != 1 || len(values[0]) > 16<<10 {
		return ""
	}
	token, err := o.portalIDTokens.Verify(r.Context(), values[0])
	if err != nil || token.Subject != principal.Subject || len(token.Audience) != 1 {
		return ""
	}
	var claims struct {
		Email        string    `json:"email"`
		Verified     bool      `json:"email_verified"`
		Organization uuid.UUID `json:"organization"`
	}
	if token.Claims(&claims) != nil || !claims.Verified || claims.Organization != principal.Organization {
		return ""
	}
	return strings.TrimSpace(claims.Email)
}
