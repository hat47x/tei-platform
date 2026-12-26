//go:build !tei_order_only && !tei_repair_only

package main

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"
	"time"

	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
)

func TestDeclaredSessionConfigVerifiesRS256IDToken(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	cfg := declaredUpdateStartupConfig{}
	cfg.Session.Algorithm = "RS256"
	cfg.Session.PublicKey = encode(der)
	cfg.Session.KeyID = "fixture"
	cfg.Session.ProviderID = "test"
	cfg.Session.Issuer = "https://login.example/realms/example"
	cfg.Session.ClientID = "web"
	verification, err := declaredSessionConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	header := encode([]byte(`{"alg":"RS256","kid":"fixture","typ":"JWT"}`))
	claims := encode([]byte(`{"iss":"https://login.example/realms/example","aud":"web","sub":"user","iat":1700000000,"exp":1700000300,"azp":"web"}`))
	data := header + "." + claims
	digest := sha256.Sum256([]byte(data))
	signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Unix(1700000100, 0) }
	token := data + "." + encode(signature)
	verified, err := oidclogin.Verify(token, verification, now)
	if err != nil || verified.Identity.Subject != "user" || verified.Identity.ProviderID != "test" {
		t.Fatalf("verified=%+v err=%v", verified, err)
	}
	verification.ClientID = "another-client"
	if _, err := oidclogin.Verify(token, verification, now); err == nil {
		t.Fatal("accepted a different audience")
	}
	cfg.Session.Algorithm = ""
	if _, err := declaredSessionConfig(cfg); err == nil {
		t.Fatal("inferred algorithm from the public key")
	}
	cfg.Session.Algorithm = "RS256"
	cfg.Session.PublicKey = encode(x509.MarshalPKCS1PublicKey(&private.PublicKey))
	if _, err := declaredSessionConfig(cfg); err == nil {
		t.Fatal("accepted a non-PKIX encoding")
	}
}

func TestDeclaredSessionConfigKeepsEdDSAAsDefault(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg := declaredUpdateStartupConfig{}
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(public)
	for _, algorithm := range []string{"", "EdDSA", "RS256", "unknown"} {
		cfg.Session.Algorithm = algorithm
		config, err := declaredSessionConfig(cfg)
		if algorithm == "" || algorithm == "EdDSA" {
			if err != nil || len(config.Keys) != 1 || config.Keys[0].Alg != oidcjws.AlgEdDSA {
				t.Errorf("%q: %v", algorithm, err)
			}
		} else if err == nil {
			t.Errorf("accepted algorithm %q with raw Ed25519 key", algorithm)
		}
	}
}
