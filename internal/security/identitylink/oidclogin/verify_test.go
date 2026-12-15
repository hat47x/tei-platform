package oidclogin_test

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
)

var (
	issuer   = "https://idp.example.test/tenant-a"
	clientID = "tei-order-entry"
	now      = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	provider = "corp-idp"
)

func clock() func() time.Time { return func() time.Time { return now } }

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

// sign builds a compact JWS with the given header and claims bytes, signed by
// the given Ed25519 key.
func signEd25519(t *testing.T, alg, kid string, claims []byte, key ed25519.PrivateKey) string {
	t.Helper()
	header, err := json.Marshal(map[string]any{"alg": alg, "kid": kid})
	if err != nil {
		t.Fatal(err)
	}
	input := []byte(b64(header) + "." + b64(claims))
	return string(input) + "." + b64(ed25519.Sign(key, input))
}

func claimsJSON(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	claims := map[string]any{
		"iss": issuer,
		"sub": "01H8-EXTERNAL-SUBJECT",
		"aud": clientID,
		"exp": now.Add(time.Hour).Unix(),
		"iat": now.Add(-time.Minute).Unix(),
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

func edConfig(public ed25519.PublicKey) oidclogin.Config {
	return oidclogin.Config{
		ProviderID:     provider,
		ExpectedIssuer: issuer,
		ClientID:       clientID,
		ClockSkew:      30 * time.Second,
		Keys:           []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}},
	}
}

// The happy path: a correctly signed and correctly scoped token yields the
// identity the link boundary expects, with no normalisation.
func TestVerifyAcceptsASignedScopedToken(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token := signEd25519(t, "EdDSA", "ed-1", claimsJSON(t, nil), private)

	verified, err := oidclogin.Verify(token, edConfig(public), clock())
	if err != nil {
		t.Fatalf("a correctly signed token must verify: %v", err)
	}
	if verified.Identity != (decidedbinding.ExternalIdentity{
		ProviderID: provider,
		Issuer:     issuer,
		Subject:    "01H8-EXTERNAL-SUBJECT",
	}) {
		t.Fatalf("identity=%+v", verified.Identity)
	}
	if verified.ExpiresAt.UTC() != now.Add(time.Hour) {
		t.Fatalf("expiry=%v", verified.ExpiresAt)
	}
	if len(verified.Audience) != 1 || verified.Audience[0] != clientID {
		t.Fatalf("audience=%v", verified.Audience)
	}
}

// The whole point of the entry point: a token whose claims are perfect but
// whose signature is wrong must be refused. If the order were reversed or the
// signature check skipped, this token would be accepted.
func TestVerifyRefusesAGoodClaimWithABadSignature(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// Sign with a different key than the one the deployment trusts.
	_, attacker, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token := signEd25519(t, "EdDSA", "ed-1", claimsJSON(t, nil), attacker)

	_, err = oidclogin.Verify(token, edConfig(public), clock())
	if err == nil {
		t.Fatal("a token signed by an untrusted key must not verify")
	}
	if !oidclogin.IsRejection(err) {
		t.Fatalf("a bad signature is an authentication failure, not a deployment defect: %v", err)
	}
	if code := oidclogin.RejectionCode(err); code != oidcjws.ReasonBadSignature {
		t.Fatalf("code=%q want=%q", code, oidcjws.ReasonBadSignature)
	}
}

// A correctly signed token whose claims are outside the deployment's
// expectations is refused by the claim stage, with the claim code.
func TestVerifyRefusesASignedTokenWithWrongClaims(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{name: "別issuer", mutate: func(c map[string]any) { c["iss"] = "https://idp.example.test/tenant-b" }},
		{name: "別audience", mutate: func(c map[string]any) { c["aud"] = "another-client" }},
		{name: "期限切れ", mutate: func(c map[string]any) { c["exp"] = now.Add(-time.Hour).Unix() }},
		{name: "subjectが空", mutate: func(c map[string]any) { c["sub"] = "" }},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			token := signEd25519(t, "EdDSA", "ed-1", claimsJSON(t, tt.mutate), private)
			_, err := oidclogin.Verify(token, edConfig(public), clock())
			if err == nil {
				t.Fatal("a signed token with unexpected claims must not verify")
			}
			if !oidclogin.IsRejection(err) {
				t.Fatalf("a claim mismatch is an authentication failure: %v", err)
			}
			if code := oidclogin.RejectionCode(err); code == "" {
				t.Fatalf("a rejection must name a code: %v", err)
			}
			if tt.want != "" && oidclogin.RejectionCode(err) != tt.want {
				t.Fatalf("code=%q want=%q", oidclogin.RejectionCode(err), tt.want)
			}
		})
	}
}

// A token the deployment cannot even parse, or one that uses an alg the
// implementation refuses, is an authentication failure from the JWS stage.
func TestVerifyRefusesMalformedAndUnsupportedTokens(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		token string
		want  string
	}{
		{name: "部分が足りない", token: "a.b", want: oidcjws.ReasonMalformed},
		{name: "alg none", token: "eyJhbGciOiJub25lIiwia2lkIjoiZWQtMSJ9." + b64(claimsJSON(t, nil)) + ".", want: oidcjws.ReasonUnsupportedAlg},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := oidclogin.Verify(tt.token, edConfig(public), clock())
			if err == nil {
				t.Fatal("a malformed token must not verify")
			}
			if !oidclogin.IsRejection(err) {
				t.Fatalf("expected an authentication failure: %v", err)
			}
			if code := oidclogin.RejectionCode(err); code != tt.want {
				t.Fatalf("code=%q want=%q", code, tt.want)
			}
		})
	}
}

// A deployment defect is not an authentication failure. The caller must be able
// to tell them apart, because the response and the on-call action differ.
func TestVerifySeparatesDeploymentDefects(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token := signEd25519(t, "EdDSA", "ed-1", claimsJSON(t, nil), private)

	badConfigs := []struct {
		name   string
		config oidclogin.Config
		clock  func() time.Time
	}{
		{name: "鍵集合が空", config: oidclogin.Config{ProviderID: provider, ExpectedIssuer: issuer, ClientID: clientID}, clock: clock()},
		{name: "providerが空", config: func() oidclogin.Config { c := edConfig(public); c.ProviderID = ""; return c }(), clock: clock()},
		{name: "期待発行者が空", config: func() oidclogin.Config { c := edConfig(public); c.ExpectedIssuer = ""; return c }(), clock: clock()},
		{name: "clientが空", config: func() oidclogin.Config { c := edConfig(public); c.ClientID = ""; return c }(), clock: clock()},
		{name: "時計が無い", config: edConfig(public), clock: nil},
	}
	for _, tt := range badConfigs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := oidclogin.Verify(token, tt.config, tt.clock)
			if err == nil {
				t.Fatal("a deployment defect was accepted")
			}
			if oidclogin.IsRejection(err) {
				t.Fatalf("a deployment defect must not be reported as an authentication failure: %v", err)
			}
			if oidclogin.RejectionCode(err) != "" {
				t.Fatalf("a deployment defect must not carry a rejection code")
			}
		})
	}
}

// The claims stage runs on the payload bytes the signature covered, so a
// payload swapped after signing is refused even when both halves are valid JWS.
func TestVerifyRefusesAPayloadSwap(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	goodToken := signEd25519(t, "EdDSA", "ed-1", claimsJSON(t, nil), private)
	// Assemble a token with the attacker's claims and the original signature.
	parts := splitToken(t, goodToken)
	forged := parts[0] + "." + b64(claimsJSON(t, func(c map[string]any) {
		c["sub"] = "attacker-subject"
	})) + "." + parts[2]

	if _, err := oidclogin.Verify(forged, edConfig(public), clock()); err == nil {
		t.Fatal("a payload swapped after signing must not verify")
	}
}

// RS256 through the composed entry point, so the RSA path is exercised end to
// end and not only inside oidcjws.
func TestVerifyAcceptsAnRS256Token(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	header, err := json.Marshal(map[string]any{"alg": "RS256", "kid": "rsa-1"})
	if err != nil {
		t.Fatal(err)
	}
	input := []byte(b64(header) + "." + b64(claimsJSON(t, nil)))
	sum := sha256.Sum256(input)
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	token := string(input) + "." + b64(signature)

	config := edConfig(nil)
	config.Keys = []oidcjws.Key{{Kid: "rsa-1", Alg: oidcjws.AlgRS256, Public: &key.PublicKey}}
	verified, err := oidclogin.Verify(token, config, clock())
	if err != nil {
		t.Fatalf("a correctly signed RS256 token must verify: %v", err)
	}
	if verified.Identity.Subject != "01H8-EXTERNAL-SUBJECT" {
		t.Fatalf("subject=%q", verified.Identity.Subject)
	}
}

// Describe separates the three cases for an operator, and never carries the
// token's secret material.
func TestDescribeSeparatesRejectionsFromDefects(t *testing.T) {
	if got := oidclogin.Describe(nil); got != "verified" {
		t.Fatalf("nil: %q", got)
	}
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, err = oidclogin.Verify("a.b", edConfig(public), clock())
	if err == nil {
		t.Fatal("expected a rejection")
	}
	if got := oidclogin.Describe(err); !strings.Contains(got, "token rejected") {
		t.Fatalf("a rejection must be described as such: %q", got)
	}
	_, err = oidclogin.Verify("", oidclogin.Config{ProviderID: provider}, clock())
	if err == nil {
		t.Fatal("expected a deployment defect")
	}
	if got := oidclogin.Describe(err); !strings.Contains(got, "deployment defect") {
		t.Fatalf("a defect must be described as such: %q", got)
	}
}

func splitToken(t *testing.T, token string) [3]string {
	t.Helper()
	var out [3]string
	start := 0
	index := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			out[index] = token[start:i]
			index++
			start = i + 1
		}
	}
	out[index] = token[start:]
	if index != 2 {
		t.Fatalf("token does not have three parts: %q", token)
	}
	return out
}
