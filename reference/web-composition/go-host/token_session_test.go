package webcomposition

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
)

var (
	tokenIssuer   = "https://idp.example.test/tenant-a"
	tokenClientID = "tei-order-entry"
	tokenProvider = "corp-idp"
	tokenNow      = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	tokenHeader   = "X-TEI-Identity-Token"
)

func tokenB64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func tokenClaims(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	claims := map[string]any{
		"iss": tokenIssuer,
		"sub": "01H8-EXTERNAL-SUBJECT",
		"aud": tokenClientID,
		"exp": tokenNow.Add(time.Hour).Unix(),
		"iat": tokenNow.Add(-time.Minute).Unix(),
	}
	if mutate != nil {
		mutate(claims)
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// signToken builds a compact JWS with the given claims signed by key.
func signToken(t *testing.T, claims []byte, key ed25519.PrivateKey) string {
	t.Helper()
	header, err := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "ed-1"})
	if err != nil {
		t.Fatal(err)
	}
	input := []byte(tokenB64(header) + "." + tokenB64(claims))
	return string(input) + "." + tokenB64(ed25519.Sign(key, input))
}

func tokenVerifier(public ed25519.PublicKey) TokenSessionVerifier {
	return TokenSessionVerifier{
		HeaderName: tokenHeader,
		Config: oidclogin.Config{
			ProviderID:     tokenProvider,
			ExpectedIssuer: tokenIssuer,
			ClientID:       tokenClientID,
			ClockSkew:      30 * time.Second,
			Keys:           []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity decidedbinding.ExternalIdentity) (string, error) {
			if identity.Subject != "01H8-EXTERNAL-SUBJECT" {
				return "", errNoPrincipal
			}
			return "principal-employee-7", nil
		},
		Now: func() time.Time { return tokenNow },
	}
}

var errNoPrincipal = &principalMappingError{}

type principalMappingError struct{}

func (*principalMappingError) Error() string { return "no application principal" }

func requestWithToken(token string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/scenario/submit", nil)
	if token != "" {
		request.Header.Set(tokenHeader, token)
	}
	return request
}

// The happy path: a correctly signed, correctly scoped token becomes a
// Principal with both the external identity and the application principal.
func TestTokenSessionVerifierAcceptsAScopedToken(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	principal, err := verifier.VerifySession(requestWithToken(signToken(t, tokenClaims(t, nil), private)))
	if err != nil {
		t.Fatalf("a correctly signed token must verify: %v", err)
	}
	if principal.ProviderID != tokenProvider || principal.Issuer != tokenIssuer {
		t.Fatalf("principal=%+v", principal)
	}
	if principal.Subject != "01H8-EXTERNAL-SUBJECT" || principal.PrincipalID != "principal-employee-7" {
		t.Fatalf("principal=%+v", principal)
	}
}

// A token with perfect claims signed by the wrong key is refused. This is the
// property the adapter exists for: the request path cannot reach the Action on
// claims alone.
func TestTokenSessionVerifierRefusesWronglySignedTokens(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, attacker, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	if _, err := verifier.VerifySession(requestWithToken(signToken(t, tokenClaims(t, nil), attacker))); err == nil {
		t.Fatal("a token signed by an untrusted key must not authenticate")
	}
}

// A correctly signed token whose claims fall outside the deployment's
// expectations is refused too.
func TestTokenSessionVerifierRefusesUnexpectedClaims(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{name: "別issuer", mutate: func(c map[string]any) { c["iss"] = "https://idp.example.test/tenant-b" }},
		{name: "別audience", mutate: func(c map[string]any) { c["aud"] = "another-client" }},
		{name: "期限切れ", mutate: func(c map[string]any) { c["exp"] = tokenNow.Add(-time.Hour).Unix() }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			token := signToken(t, tokenClaims(t, tt.mutate), private)
			if _, err := verifier.VerifySession(requestWithToken(token)); err == nil {
				t.Fatal("a token with unexpected claims must not authenticate")
			}
		})
	}
}

// Header handling fails closed: absent, empty, repeated and whitespace-only
// tokens are all unauthenticated. A repeated header is refused rather than
// silently taking the first, because two tokens in one request means the caller
// is confused or probing.
func TestTokenSessionVerifierFailsClosedOnHeaderShapes(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)
	good := signToken(t, tokenClaims(t, nil), private)

	cases := []struct {
		name    string
		request *http.Request
	}{
		{name: "ヘッダーが無い", request: requestWithToken("")},
		{name: "ヘッダーが空", request: func() *http.Request { r := requestWithToken(""); r.Header.Set(tokenHeader, ""); return r }()},
		{name: "空白だけ", request: requestWithToken("   ")},
		{name: "同じヘッダーが二つ", request: func() *http.Request {
			r := requestWithToken(good)
			r.Header.Add(tokenHeader, good)
			return r
		}()},
		{name: "別の値のヘッダーが二つ", request: func() *http.Request {
			r := requestWithToken(good)
			r.Header.Add(tokenHeader, good+"x")
			return r
		}()},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			principal, err := verifier.VerifySession(tt.request)
			if err == nil {
				t.Fatalf("a missing or ambiguous token must not authenticate: %+v", principal)
			}
			if principal != (Principal{}) {
				t.Fatalf("a refused request returned a principal: %+v", principal)
			}
		})
	}
}

// A verified identity with no application principal mapping is refused. The
// adapter does not invent a principal from a claim.
func TestTokenSessionVerifierRefusesUnmappedIdentity(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)
	verifier.PrincipalID = func(decidedbinding.ExternalIdentity) (string, error) {
		return "", errNoPrincipal
	}
	if _, err := verifier.VerifySession(requestWithToken(signToken(t, tokenClaims(t, nil), private))); err == nil {
		t.Fatal("an unmapped identity must not authenticate")
	}

	// A mapping that returns "" is also refused rather than producing an empty
	// PrincipalID that later checks would have to catch.
	emptyMapping := tokenVerifier(public)
	emptyMapping.PrincipalID = func(decidedbinding.ExternalIdentity) (string, error) { return "", nil }
	if _, err := emptyMapping.VerifySession(requestWithToken(signToken(t, tokenClaims(t, nil), private))); err == nil {
		t.Fatal("an empty mapped principal must not authenticate")
	}
}

// Deployment defects are refused at configuration, not silently defaulted.
func TestTokenSessionVerifierRequiresConfiguration(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	good := tokenVerifier(public)

	cases := []struct {
		name     string
		verifier TokenSessionVerifier
		request  *http.Request
	}{
		{name: "headerが空", verifier: func() TokenSessionVerifier { v := good; v.HeaderName = ""; return v }(), request: requestWithToken("x")},
		{name: "時計が無い", verifier: func() TokenSessionVerifier { v := good; v.Now = nil; return v }(), request: requestWithToken("x")},
		{name: "principal対応が無い", verifier: func() TokenSessionVerifier { v := good; v.PrincipalID = nil; return v }(), request: requestWithToken("x")},
		{name: "requestが無い", verifier: good, request: nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.verifier.VerifySession(tt.request); err == nil {
				t.Fatal("an incomplete verifier was accepted")
			}
		})
	}
}

// The adapter plugs into the real Host: a request with a good token reaches the
// Action and gets the Principal; a request with a bad token is refused with 401
// and the Action never runs. This is the end-to-end property, not a unit claim.
func TestTokenSessionVerifierDrivesTheRealHost(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	var (
		invoked   int
		authorize int
		audits    []AuditRecord
	)
	host, err := NewHost(Policy{
		Path:     "/scenario/submit",
		Method:   http.MethodPost,
		ActionID: "order_entry.submit_order",
		Providers: map[string]string{
			tokenProvider: tokenIssuer,
		},
	}, Dependencies{
		VerifySession: verifier.VerifySession,
		VerifyCSRF:    func(*http.Request, Principal) bool { return true },
		Authorize: func(_ context.Context, principal Principal, action string) (bool, error) {
			authorize++
			if principal.PrincipalID != "principal-employee-7" {
				t.Fatalf("authorize saw principal %q", principal.PrincipalID)
			}
			return action == "order_entry.submit_order", nil
		},
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			invoked++
			w.WriteHeader(http.StatusAccepted)
		}),
		Audit: func(record AuditRecord) { audits = append(audits, record) },
	})
	if err != nil {
		t.Fatal(err)
	}

	// A good token reaches the Action.
	good := httptest.NewRequest(http.MethodPost, "/scenario/submit", nil)
	good.Header.Set(tokenHeader, signToken(t, tokenClaims(t, nil), private))
	goodRecorder := httptest.NewRecorder()
	host.ServeHTTP(goodRecorder, good)
	if goodRecorder.Code != http.StatusAccepted {
		t.Fatalf("a good token must reach the action: status=%d", goodRecorder.Code)
	}
	if invoked != 1 || authorize != 1 {
		t.Fatalf("invoked=%d authorize=%d", invoked, authorize)
	}

	// A badly signed token is refused before authorize/invoke.
	_, attacker, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewRequest(http.MethodPost, "/scenario/submit", nil)
	bad.Header.Set(tokenHeader, signToken(t, tokenClaims(t, nil), attacker))
	badRecorder := httptest.NewRecorder()
	host.ServeHTTP(badRecorder, bad)
	if badRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("a bad token must be 401: status=%d", badRecorder.Code)
	}
	if invoked != 1 {
		t.Fatalf("the action ran for a bad token: invoked=%d", invoked)
	}
	if authorize != 1 {
		t.Fatalf("authorization ran for an unauthenticated request: authorize=%d", authorize)
	}

	// The audit saw both attempts and classified them differently.
	if len(audits) != 2 {
		t.Fatalf("audits=%d want 2", len(audits))
	}
	if audits[0].Stage != "completed" || audits[1].Stage != "rejected" {
		t.Fatalf("stages=%q/%q want completed/rejected", audits[0].Stage, audits[1].Stage)
	}
}

// A token for another issuer configured on the same Host is refused by the
// Host's provider/issuer check even if a key were shared: the adapter does not
// replace that check.
func TestTokenSessionVerifierDoesNotBypassTheHostIssuerCheck(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	// The Host only accepts "corp-idp" -> tokenIssuer, but the adapter is told
	// to report a different provider for the same verified token.
	adapter := verifier
	adapter.PrincipalID = func(decidedbinding.ExternalIdentity) (string, error) {
		return "principal-employee-7", nil
	}

	host, err := NewHost(Policy{
		Path:     "/scenario/submit",
		Method:   http.MethodPost,
		ActionID: "order_entry.submit_order",
		Providers: map[string]string{
			"some-other-provider": tokenIssuer,
		},
	}, Dependencies{
		VerifySession: adapter.VerifySession,
		VerifyCSRF:    func(*http.Request, Principal) bool { return true },
		Authorize:     func(context.Context, Principal, string) (bool, error) { return true, nil },
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Fatal("the action must not run when the provider is not allowed on this route")
		}),
		Audit: func(AuditRecord) {},
	})
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/scenario/submit", nil)
	request.Header.Set(tokenHeader, signToken(t, tokenClaims(t, nil), private))
	recorder := httptest.NewRecorder()
	host.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("the host must refuse a provider it does not allow: status=%d", recorder.Code)
	}
}

// The token is re-verified on every request; there is no session cache here.
// An expired token stops authenticating without any state to invalidate.
func TestTokenSessionVerifierHasNoSessionCache(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var current = tokenNow
	verifier := tokenVerifier(public)
	verifier.Now = func() time.Time { return current }

	token := signToken(t, tokenClaims(t, nil), private)
	if _, err := verifier.VerifySession(requestWithToken(token)); err != nil {
		t.Fatalf("the token must authenticate before expiry: %v", err)
	}

	current = tokenNow.Add(2 * time.Hour)
	if _, err := verifier.VerifySession(requestWithToken(token)); err == nil {
		t.Fatal("the same token must stop authenticating after expiry")
	}
}

// The error text must not echo the token back.
func TestTokenSessionVerifierDoesNotLeakTheToken(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := tokenVerifier(public)

	// A well-formed but wrongly signed token.
	_, attacker, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token := signToken(t, tokenClaims(t, nil), attacker)
	_, err = verifier.VerifySession(requestWithToken(token))
	if err == nil {
		t.Fatal("expected a refusal")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("the error echoed the bearer token: %v", err)
	}
	// A prefix of the token would already be damaging.
	if len(token) > 24 && strings.Contains(err.Error(), token[:24]) {
		t.Fatalf("the error echoed part of the bearer token: %v", err)
	}
}
