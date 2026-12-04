package oidcjws_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"

	"tei/internal/security/identitylink/oidcjws"
)

// builder produces a compact JWS with an explicit alg/kid and an explicit key,
// so a test can build a token that is deliberately wrong in one way.
type builder struct {
	alg  string
	kid  string
	crit []string
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func (b builder) header() []byte {
	header := map[string]any{"alg": b.alg}
	if b.kid != "" {
		header["kid"] = b.kid
	}
	if len(b.crit) > 0 {
		header["crit"] = b.crit
	}
	raw, err := json.Marshal(header)
	if err != nil {
		panic(err)
	}
	return raw
}

func signingInput(b builder, claims []byte) []byte {
	return []byte(b64(b.header()) + "." + b64(claims))
}

// signRSA builds an RS256 compact JWS with the given key.
func (b builder) signRSA256(t *testing.T, key *rsa.PrivateKey, claims []byte) string {
	t.Helper()
	input := signingInput(b, claims)
	sum := sha256.Sum256(input)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return string(input) + "." + b64(sig)
}

var claimsJSON = []byte(`{"iss":"https://idp.example.test/tenant-a","sub":"01H8","aud":"tei-order-entry","exp":1800000000,"iat":1700000000}`)

func TestParseRejectsMalformedTokens(t *testing.T) {
	cases := []string{
		"",
		"onlyonepart",
		"a.b",
		"a.b.c.d",
		"!!!.@@@.###",
		b64([]byte("not json")) + "." + b64(claimsJSON) + "." + b64([]byte("sig")),
	}
	for _, token := range cases {
		if _, err := oidcjws.Parse(token); err == nil {
			t.Fatalf("a malformed token was parsed: %q", token)
		} else if _, ok := oidcjws.IsRejection(err); !ok {
			t.Fatalf("a malformed token must be a rejection, got %v", err)
		}
	}
}

func TestParseReadsHeaderAndClaimsWithoutVerifying(t *testing.T) {
	token := builder{alg: "EdDSA", kid: "key-1"}.header()
	raw := b64(token) + "." + b64(claimsJSON) + "." + b64([]byte("not a real signature"))
	parsed, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatalf("Parse must not verify the signature: %v", err)
	}
	if parsed.Header.Alg != oidcjws.AlgEdDSA || parsed.Header.Kid != "key-1" {
		t.Fatalf("header=%+v", parsed.Header)
	}
	if string(parsed.Claims) != string(claimsJSON) {
		t.Fatalf("claims=%s", parsed.Claims)
	}
}

// EdDSA: a correct signature verifies and a one-bit change does not.
func TestVerifyEdDSA(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "EdDSA", kid: "ed-1"}
	input := signingInput(b, claimsJSON)
	sig := ed25519.Sign(private, input)
	raw := string(input) + "." + b64(sig)

	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	keys := []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}}
	if err := oidcjws.Verify(token, keys); err != nil {
		t.Fatalf("a correctly signed token must verify: %v", err)
	}

	// Tamper with one bit of the signature.
	tampered := append([]byte(nil), sig...)
	tampered[0] ^= 0x01
	badRaw := string(input) + "." + b64(tampered)
	badToken, err := oidcjws.Parse(badRaw)
	if err != nil {
		t.Fatal(err)
	}
	if err := oidcjws.Verify(badToken, keys); err == nil {
		t.Fatal("a tampered signature must not verify")
	}
}

// RS256 and RS512 use different hashes; a token signed under one alg must not
// verify when the key declares the other.
func TestVerifyRSAUsesTheDeclaredHash(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "RS256", kid: "rsa-1"}
	raw := b.signRSA256(t, key, claimsJSON)
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	good := []oidcjws.Key{{Kid: "rsa-1", Alg: oidcjws.AlgRS256, Public: &key.PublicKey}}
	if err := oidcjws.Verify(token, good); err != nil {
		t.Fatalf("a correctly signed RS256 token must verify: %v", err)
	}

	// The same key declared for RS512 must not accept the RS256 token.
	wrongAlg := []oidcjws.Key{{Kid: "rsa-1", Alg: oidcjws.AlgRS512, Public: &key.PublicKey}}
	if err := oidcjws.Verify(token, wrongAlg); err == nil {
		t.Fatal("a key declared for another alg must not verify")
	}
}

// ES256 with P-256 verifies; the same token with a P-384 key is a type mismatch
// rather than an attempt with the wrong curve.
func TestVerifyECDSAEnforcesTheCurve(t *testing.T) {
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "ES256", kid: "ec-1"}
	input := signingInput(b, claimsJSON)
	sum := sha256.Sum256(input)
	sig, err := ecdsa.SignASN1(rand.Reader, p256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	raw := string(input) + "." + b64(sig)
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	good := []oidcjws.Key{{Kid: "ec-1", Alg: oidcjws.AlgES256, Public: &p256.PublicKey}}
	if err := oidcjws.Verify(token, good); err != nil {
		t.Fatalf("a correctly signed ES256 token must verify: %v", err)
	}

	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrongCurve := []oidcjws.Key{{Kid: "ec-1", Alg: oidcjws.AlgES256, Public: &p384.PublicKey}}
	err = oidcjws.Verify(token, wrongCurve)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonKeyTypeMismatch {
		t.Fatalf("a P-384 key declared as ES256 must be a type mismatch, got %v", err)
	}
}

// alg "none" and any alg outside the supported list are refused outright. This
// is the alg-confusion defence: the implementation never falls back to "no
// signature" because the token asked for it.
func TestVerifyRefusesUnsupportedAndNoneAlgorithms(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, alg := range []string{"none", "HS256", "PS256", "RS1", ""} {
		t.Run(alg, func(t *testing.T) {
			b := builder{alg: alg, kid: "ed-1"}
			raw := string(signingInput(b, claimsJSON)) + "." + b64([]byte("sig"))
			token, err := oidcjws.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			keys := []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}}
			err = oidcjws.Verify(token, keys)
			rejection, ok := oidcjws.IsRejection(err)
			if !ok || rejection.Code != oidcjws.ReasonUnsupportedAlg {
				t.Fatalf("alg %q must be refused as unsupported, got %v", alg, err)
			}
		})
	}
}

// A kid the deployment does not know is refused. An empty kid in the token is
// not matched by a key that happens to have an empty kid: key selection is by
// exact kid and only when both are non-empty.
func TestVerifyRefusesUnknownKid(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "EdDSA", kid: "known-key"}
	input := signingInput(b, claimsJSON)
	raw := string(input) + "." + b64(ed25519.Sign(private, input))
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	other := []oidcjws.Key{{Kid: "other-key", Alg: oidcjws.AlgEdDSA, Public: public}}
	err = oidcjws.Verify(token, other)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonKeyNotFound {
		t.Fatalf("an unknown kid must be refused, got %v", err)
	}

	// A key with an empty kid must not be applied to a token naming a kid.
	emptyKid := []oidcjws.Key{{Kid: "", Alg: oidcjws.AlgEdDSA, Public: public}}
	err = oidcjws.Verify(token, emptyKid)
	if rejection, ok := oidcjws.IsRejection(err); !ok || rejection.Code != oidcjws.ReasonKeyNotFound {
		t.Fatalf("an empty-kid key must not verify a kid-bearing token, got %v", err)
	}

	// A key whose kid matches but whose alg differs is a different diagnosis
	// from an unknown kid: the deployment knows the key but configured the
	// wrong algorithm for it.
	wrongAlg := []oidcjws.Key{{Kid: "known-key", Alg: oidcjws.AlgRS256, Public: public}}
	err = oidcjws.Verify(token, wrongAlg)
	if rejection, ok := oidcjws.IsRejection(err); !ok || rejection.Code != oidcjws.ReasonKeyAlgMismatch {
		t.Fatalf("a kid match with a different alg must be reported as an alg mismatch, got %v", err)
	}
}

// crit advertises extensions the verifier must understand. This implementation
// understands none, so any crit is refused rather than silently ignored.
func TestVerifyRefusesAnyCriticalExtension(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "EdDSA", kid: "ed-1", crit: []string{"exp"}}
	input := signingInput(b, claimsJSON)
	raw := string(input) + "." + b64(ed25519.Sign(private, input))
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	keys := []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: public}}
	err = oidcjws.Verify(token, keys)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonCriticalHeader {
		t.Fatalf("a crit header must be refused, got %v", err)
	}
}

// Two keys with the same kid: the correct one verifies even when it is not
// first. Rotation leaves both in the set for a period.
func TestVerifyAcceptsTheMatchingKeyAmongSeveral(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "EdDSA", kid: "rotating-key"}
	input := signingInput(b, claimsJSON)
	raw := string(input) + "." + b64(ed25519.Sign(private, input))
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	keys := []oidcjws.Key{
		{Kid: "rotating-key", Alg: oidcjws.AlgEdDSA, Public: otherPublic},
		{Kid: "rotating-key", Alg: oidcjws.AlgEdDSA, Public: public},
	}
	if err := oidcjws.Verify(token, keys); err != nil {
		t.Fatalf("the matching key must verify even when it is not first: %v", err)
	}
}

// A key whose Go type does not match the declared alg is a configuration defect
// reported as such, not a silent "bad signature".
func TestVerifyReportsKeyTypeMismatch(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "EdDSA", kid: "ed-1"}
	input := signingInput(b, claimsJSON)
	raw := string(input) + "." + b64(ed25519.Sign(private, input))
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := []oidcjws.Key{{Kid: "ed-1", Alg: oidcjws.AlgEdDSA, Public: &rsaKey.PublicKey}}
	err = oidcjws.Verify(token, keys)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonKeyTypeMismatch {
		t.Fatalf("a wrong key type must be reported as such, got %v", err)
	}
}

// A bad RSA signature with the right kid and alg must be refused. Without this,
// the RSA branch could accept anything and the other tests would still pass.
func TestVerifyRejectsABadRSASignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "RS256", kid: "rsa-1"}
	input := signingInput(b, claimsJSON)
	sum := sha256.Sum256(input)
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	// Flip one bit of the signature.
	signature[0] ^= 0x01
	raw := string(input) + "." + b64(signature)

	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	keys := []oidcjws.Key{{Kid: "rsa-1", Alg: oidcjws.AlgRS256, Public: &key.PublicKey}}
	err = oidcjws.Verify(token, keys)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonBadSignature {
		t.Fatalf("a bad RSA signature must be refused, got %v", err)
	}
}

// The same for ECDSA: a well-formed but wrong signature must be refused.
func TestVerifyRejectsABadECDSASignature(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := builder{alg: "ES256", kid: "ec-1"}
	input := signingInput(b, claimsJSON)
	sum := sha256.Sum256(input)
	signature, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	signature[len(signature)-1] ^= 0x01
	raw := string(input) + "." + b64(signature)

	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	keys := []oidcjws.Key{{Kid: "ec-1", Alg: oidcjws.AlgES256, Public: &key.PublicKey}}
	err = oidcjws.Verify(token, keys)
	rejection, ok := oidcjws.IsRejection(err)
	if !ok || rejection.Code != oidcjws.ReasonBadSignature {
		t.Fatalf("a bad ECDSA signature must be refused, got %v", err)
	}
}

// An empty key set is a deployment defect, not a token rejection.
func TestVerifyRequiresAtLeastOneKey(t *testing.T) {
	b := builder{alg: "EdDSA", kid: "ed-1"}
	raw := string(signingInput(b, claimsJSON)) + "." + b64([]byte("sig"))
	token, err := oidcjws.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	err = oidcjws.Verify(token, nil)
	if err == nil {
		t.Fatal("an empty key set was accepted")
	}
	if _, ok := oidcjws.IsRejection(err); ok {
		t.Fatalf("an empty key set is a deployment defect, not a rejection: %v", err)
	}
}
