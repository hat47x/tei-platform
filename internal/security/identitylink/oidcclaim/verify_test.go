package oidcclaim_test

import (
	"encoding/json"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/identitylink/oidcclaim"
)

var (
	// These are independent expectations written out from the OIDC rules, not
	// derived from the implementation.
	issuer   = "https://idp.example.test/tenant-a"
	clientID = "tei-order-entry"
	now      = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
)

func config() oidcclaim.Config {
	return oidcclaim.Config{ExpectedIssuer: issuer, ClientID: clientID, ClockSkew: 30 * time.Second}
}

func clock() func() time.Time { return func() time.Time { return now } }

// A correctly scoped token verifies and yields exactly the claim values, with
// no normalisation of the issuer or subject.
func TestVerifyAcceptsAScopedToken(t *testing.T) {
	claims := oidcclaim.Claims{
		Iss: issuer,
		Sub: "01H8-EXTERNAL-SUBJECT",
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}
	verified, err := oidcclaim.Verify(claims, config(), clock())
	if err != nil {
		t.Fatalf("a scoped token must verify: %v", err)
	}
	if verified.Issuer != issuer || verified.Subject != "01H8-EXTERNAL-SUBJECT" {
		t.Fatalf("verified=%+v", verified)
	}
	if verified.ExpiresAt.UTC() != now.Add(time.Hour) {
		t.Fatalf("expiry=%v", verified.ExpiresAt)
	}

	identity := verified.Identity("corp-idp")
	if identity.ProviderID != "corp-idp" || identity.Issuer != issuer || identity.Subject != "01H8-EXTERNAL-SUBJECT" {
		t.Fatalf("identity=%+v", identity)
	}
}

// Issuer mismatch, including the near misses a normalising implementation would
// wrongly accept, is a rejection that leaves the identity unresolvable.
func TestVerifyRejectsIssuerMismatchesAndDoesNotNormalise(t *testing.T) {
	base := oidcclaim.Claims{
		Iss: issuer,
		Sub: "subject-1",
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}

	cases := []struct {
		name   string
		issuer string
		want   string
	}{
		{name: "末尾にスラッシュ", issuer: issuer + "/", want: oidcclaim.ReasonIssuerMismatch},
		{name: "大文字化", issuer: "HTTPS://IDP.EXAMPLE.TEST/TENANT-A", want: oidcclaim.ReasonIssuerMismatch},
		{name: "別テナント", issuer: "https://idp.example.test/tenant-b", want: oidcclaim.ReasonIssuerMismatch},
		{name: "既定ポート付き", issuer: "https://idp.example.test:443/tenant-a", want: oidcclaim.ReasonIssuerMismatch},
		{name: "発行者が空", issuer: "", want: oidcclaim.ReasonIssuerMissing},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			claims := base
			claims.Iss = tt.issuer
			_, err := oidcclaim.Verify(claims, config(), clock())
			rejection, ok := oidcclaim.IsRejection(err)
			if !ok {
				t.Fatalf("a mismatched issuer must be a rejection, got err=%v", err)
			}
			if rejection.Code != tt.want {
				t.Fatalf("code=%q want=%q", rejection.Code, tt.want)
			}
		})
	}
}

// The audience must name this client. A token minted for another client is not
// accepted even when the issuer and subject are right.
func TestVerifyRequiresThisClientInTheAudience(t *testing.T) {
	base := oidcclaim.Claims{
		Iss: issuer,
		Sub: "subject-1",
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}

	cases := []struct {
		name string
		aud  oidcclaim.Audience
		azp  string
		want string
	}{
		{name: "audが空", aud: nil, want: oidcclaim.ReasonAudienceMissing},
		{name: "別client向け", aud: oidcclaim.Audience{"another-client"}, want: oidcclaim.ReasonClientNotAudience},
		{name: "複数audにclientあり・azpなし", aud: oidcclaim.Audience{clientID, "another-client"}, want: oidcclaim.ReasonAzpRequired},
		{name: "複数audにclientあり・azpが別client", aud: oidcclaim.Audience{clientID, "another-client"}, azp: "another-client", want: oidcclaim.ReasonAzpMismatch},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			claims := base
			claims.Aud = tt.aud
			claims.Azp = tt.azp
			_, err := oidcclaim.Verify(claims, config(), clock())
			rejection, ok := oidcclaim.IsRejection(err)
			if !ok {
				t.Fatalf("expected a rejection, got err=%v", err)
			}
			if rejection.Code != tt.want {
				t.Fatalf("code=%q want=%q", rejection.Code, tt.want)
			}
		})
	}

	// A single audience with a matching azp is fine; a single audience does not
	// require azp at all.
	for _, tt := range []struct {
		name string
		azp  string
	}{
		{name: "単一aud・azp省略"},
		{name: "単一aud・azp一致", azp: clientID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := base
			claims.Aud = oidcclaim.Audience{clientID}
			claims.Azp = tt.azp
			if _, err := oidcclaim.Verify(claims, config(), clock()); err != nil {
				t.Fatalf("expected acceptance: %v", err)
			}
		})
	}
}

// Expiry is a half-open boundary with the configured skew. A token with no exp
// is not treated as eternal.
func TestVerifyAppliesExpiryWithTheConfiguredSkew(t *testing.T) {
	base := oidcclaim.Claims{
		Iss: issuer,
		Sub: "subject-1",
		Aud: oidcclaim.Audience{clientID},
		Iat: now.Add(-time.Minute).Unix(),
	}

	cases := []struct {
		name string
		exp  int64
		want string
		ok   bool
	}{
		{name: "期限内", exp: now.Add(time.Minute).Unix(), ok: true},
		// exp == now は、30秒のskewの内側なのでまだ受理する。境界は
		// 「skewを足した時刻より後」だけを期限切れとする。
		{name: "期限ちょうどはskew内", exp: now.Unix(), ok: true},
		// 30秒のskewの内側なので、期限を1秒過ぎていても受理する。
		{name: "skewの内側", exp: now.Add(-time.Second).Unix(), ok: true},
		{name: "skewの境界ちょうど", exp: now.Add(-30 * time.Second).Unix(), want: oidcclaim.ReasonExpired},
		// skewの外側。
		{name: "skewの外側", exp: now.Add(-time.Minute).Unix(), want: oidcclaim.ReasonExpired},
		{name: "expが無い", exp: 0, want: oidcclaim.ReasonExpiryMissing},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			claims := base
			claims.Exp = tt.exp
			_, err := oidcclaim.Verify(claims, config(), clock())
			if tt.ok {
				if err != nil {
					t.Fatalf("expected acceptance: %v", err)
				}
				return
			}
			rejection, ok := oidcclaim.IsRejection(err)
			if !ok {
				t.Fatalf("expected a rejection, got err=%v", err)
			}
			if rejection.Code != tt.want {
				t.Fatalf("code=%q want=%q", rejection.Code, tt.want)
			}
		})
	}
}

// iat and nbf are checked too: a token issued in the future or one that is not
// yet valid is rejected rather than accepted as fresh.
func TestVerifyChecksIssuedAtAndNotBefore(t *testing.T) {
	base := oidcclaim.Claims{
		Iss: issuer,
		Sub: "subject-1",
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
	}

	cases := []struct {
		name string
		iat  int64
		nbf  int64
		want string
		ok   bool
	}{
		{name: "通常", iat: now.Add(-time.Minute).Unix(), ok: true},
		{name: "iatが無い", iat: 0, want: oidcclaim.ReasonIssuedAtMissing},
		{name: "iatが未来", iat: now.Add(time.Hour).Unix(), want: oidcclaim.ReasonIssuedInFuture},
		{name: "iatがskew内の未来", iat: now.Add(10 * time.Second).Unix(), ok: true},
		{name: "nbfが未来", iat: now.Add(-time.Minute).Unix(), nbf: now.Add(time.Hour).Unix(), want: oidcclaim.ReasonNotYetValid},
		{name: "nbfがskew内の未来", iat: now.Add(-time.Minute).Unix(), nbf: now.Add(10 * time.Second).Unix(), ok: true},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			claims := base
			claims.Iat = tt.iat
			claims.Nbf = tt.nbf
			_, err := oidcclaim.Verify(claims, config(), clock())
			if tt.ok {
				if err != nil {
					t.Fatalf("expected acceptance: %v", err)
				}
				return
			}
			rejection, ok := oidcclaim.IsRejection(err)
			if !ok {
				t.Fatalf("expected a rejection, got err=%v", err)
			}
			if rejection.Code != tt.want {
				t.Fatalf("code=%q want=%q", rejection.Code, tt.want)
			}
		})
	}
}

// The subject is required. An empty subject must not become a link for the
// empty identity.
func TestVerifyRequiresASubject(t *testing.T) {
	claims := oidcclaim.Claims{
		Iss: issuer,
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}
	_, err := oidcclaim.Verify(claims, config(), clock())
	rejection, ok := oidcclaim.IsRejection(err)
	if !ok || rejection.Code != oidcclaim.ReasonSubjectMissing {
		t.Fatalf("err=%v", err)
	}
}

// A deployment that cannot decide is not the same as a bad token. A missing
// expected issuer, client, clock or a negative skew is an execution error, and
// callers must not report it as a rejection.
func TestVerifySeparatesDeploymentDefectsFromRejections(t *testing.T) {
	claims := oidcclaim.Claims{
		Iss: issuer,
		Sub: "subject-1",
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}

	badConfigs := []struct {
		name   string
		config oidcclaim.Config
		clock  func() time.Time
	}{
		{name: "期待発行者が空", config: oidcclaim.Config{ClientID: clientID}, clock: clock()},
		{name: "clientが空", config: oidcclaim.Config{ExpectedIssuer: issuer}, clock: clock()},
		{name: "時計が無い", config: config(), clock: nil},
		{name: "負のskew", config: oidcclaim.Config{ExpectedIssuer: issuer, ClientID: clientID, ClockSkew: -time.Second}, clock: clock()},
	}
	for _, tt := range badConfigs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := oidcclaim.Verify(claims, tt.config, tt.clock)
			if err == nil {
				t.Fatal("a deployment defect was accepted")
			}
			if _, isRejection := oidcclaim.IsRejection(err); isRejection {
				t.Fatalf("a deployment defect was reported as a token rejection: %v", err)
			}
		})
	}
}

// aud may be a string or an array of strings; any other shape is refused rather
// than silently decoded to an empty audience.
func TestAudienceDecodesTheSpecifiedShapes(t *testing.T) {
	var single oidcclaim.Claims
	if err := json.Unmarshal([]byte(`{"aud":"tei-order-entry"}`), &single); err != nil {
		t.Fatalf("a string audience must decode: %v", err)
	}
	if len(single.Aud) != 1 || single.Aud[0] != "tei-order-entry" {
		t.Fatalf("aud=%v", single.Aud)
	}

	var many oidcclaim.Claims
	if err := json.Unmarshal([]byte(`{"aud":["tei-order-entry","another"]}`), &many); err != nil {
		t.Fatalf("an array audience must decode: %v", err)
	}
	if len(many.Aud) != 2 || many.Aud[0] != "tei-order-entry" {
		t.Fatalf("aud=%v", many.Aud)
	}

	var nonString oidcclaim.Claims
	if err := json.Unmarshal([]byte(`{"aud":[1,2]}`), &nonString); err == nil {
		t.Fatal("a numeric audience was accepted")
	}

	var object oidcclaim.Claims
	if err := json.Unmarshal([]byte(`{"aud":{"a":"b"}}`), &object); err == nil {
		t.Fatal("an object audience was accepted")
	}
}

// The verified claim flows into the Identity Link boundary unchanged, and the
// link's own rules still apply. This pins the join between the two packages
// rather than restating either one.
func TestVerifiedClaimFeedsTheIdentityLinkBoundary(t *testing.T) {
	claims := oidcclaim.Claims{
		Iss: issuer,
		Sub: "01H8-EXTERNAL-SUBJECT",
		Aud: oidcclaim.Audience{clientID},
		Exp: now.Add(time.Hour).Unix(),
		Iat: now.Add(-time.Minute).Unix(),
	}
	verified, err := oidcclaim.Verify(claims, config(), clock())
	if err != nil {
		t.Fatal(err)
	}
	identity := verified.Identity("corp-idp")
	if identity != (decidedbinding.ExternalIdentity{
		ProviderID: "corp-idp",
		Issuer:     issuer,
		Subject:    "01H8-EXTERNAL-SUBJECT",
	}) {
		t.Fatalf("identity=%+v", identity)
	}
}
