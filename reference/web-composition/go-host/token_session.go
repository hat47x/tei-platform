package webcomposition

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidclogin"
)

// TokenSessionVerifier connects an OIDC ID token, taken from one exact request
// header, to the Host's VerifySession boundary.
//
// This is the place where the signature-then-claim order stops being a library
// detail and becomes a property of a real HTTP request: whatever the caller
// sends, the Principal the Host receives exists only if the token's signature
// verified against a configured key AND its claims matched the deployment's
// expectations. There is no path through this function that reads claims
// without first verifying the signature; that is oidclogin's contract, and this
// adapter adds no second route around it.
//
// What this adapter deliberately does NOT do:
//
//   - It does not issue, refresh, revoke or store sessions. There is no session
//     table here. The token is re-verified on every request.
//   - It does not look up or create an application Principal. PrincipalID is
//     resolved by the caller-supplied mapping, because "which application
//     principal is this" is a deployment decision, not a token claim.
//   - It does not decide whether the identity reaches a business subject. That
//     stays with the identity link boundary and the authorizer.
//
// HeaderName is host configuration. A browser cannot change which header the
// Host reads, and a request that carries no token is unauthenticated rather
// than defaulted.
type TokenSessionVerifier struct {
	// HeaderName is the exact request header carrying the compact JWS.
	// It is host configuration, never read from the request.
	HeaderName string
	// Config is the deployment's fixed expectation: provider, issuer, client,
	// clock skew and trusted keys.
	Config oidclogin.Config
	// PrincipalID maps a verified external identity to the application
	// principal this Host uses. A nil mapping refuses every identity: this
	// adapter does not invent a principal.
	PrincipalID func(identity decidedbinding.ExternalIdentity) (string, error)
	// Now is the clock used for claim expiry. It is required.
	Now func() time.Time
}

// VerifySession implements the Host's session boundary.
//
// Returning an error means the request is unauthenticated. The Host maps that
// to 401 and does not run the Action. A deployment defect (missing header
// configuration, missing clock, empty key set) is also returned as an error,
// but it is a different operator problem from a bad token; callers that need to
// distinguish them can inspect the error.
func (v TokenSessionVerifier) VerifySession(request *http.Request) (Principal, error) {
	if request == nil {
		return Principal{}, errors.New("session verification requires a request")
	}
	if strings.TrimSpace(v.HeaderName) == "" {
		return Principal{}, errors.New("session verification requires a configured token header")
	}
	if v.Now == nil {
		return Principal{}, errors.New("session verification requires a clock")
	}
	if v.PrincipalID == nil {
		return Principal{}, errors.New("session verification requires a principal mapping")
	}

	// Read exactly one header. A repeated header is ambiguous: two different
	// tokens in one request means the caller is confused or probing, and
	// silently taking the first would hide that.
	values := request.Header.Values(v.HeaderName)
	if len(values) == 0 {
		return Principal{}, errors.New("no identity token was presented")
	}
	if len(values) > 1 {
		return Principal{}, errors.New("more than one identity token was presented")
	}
	token := strings.TrimSpace(values[0])
	if token == "" {
		return Principal{}, errors.New("the presented identity token is empty")
	}

	verified, err := oidclogin.Verify(token, v.Config, v.Now)
	if err != nil {
		// Reuse oidclogin's classification: a token rejection and a deployment
		// defect must stay distinguishable here too.
		return Principal{}, fmt.Errorf("identity token verification failed: %w", err)
	}

	principalID, err := v.PrincipalID(verified.Identity)
	if err != nil {
		return Principal{}, fmt.Errorf("verified identity has no application principal: %w", err)
	}
	if strings.TrimSpace(principalID) == "" {
		return Principal{}, errors.New("principal mapping returned an empty application principal")
	}

	return Principal{
		ProviderID:  verified.Identity.ProviderID,
		Issuer:      verified.Identity.Issuer,
		Subject:     verified.Identity.Subject,
		PrincipalID: principalID,
	}, nil
}
