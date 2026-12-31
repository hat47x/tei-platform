package plugin_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"tei/internal/plugin"
)

// bindingFixture signs one package and returns the evidence plus the trusted
// key set the caller would hold.
func bindingFixture(t *testing.T) (plugin.SignatureEvidence, ed25519.PublicKey) {
	t.Helper()
	source := artifactFreePackageSource()
	raw, err := plugin.MaterializePluginPackage(source, pluginPackagePlan(source))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.example", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(raw, sidecar)
	if evidence.Status != plugin.SignatureVerified {
		t.Fatalf("fixture signature must verify: %+v", evidence)
	}
	return evidence, pub
}

// A key the caller vouched for binds, and the report names the entry it bound
// to. The ceiling stays honest: a binding against the caller's own supply is
// not a fact about the world.
func TestKeyBindingBindsAVouchedKey(t *testing.T) {
	evidence, pub := bindingFixture(t)
	trusted := []plugin.TrustedPublisherKey{{
		Publisher: "publisher.example",
		PublicKey: hexKey(t, pub),
	}}
	report := plugin.ProjectPublisherKeyBinding(evidence, trusted)
	if report.Status != plugin.KeyBindingBound {
		t.Fatalf("a vouched key must bind: %+v", report)
	}
	if report.BoundTo == nil || report.BoundTo.Publisher != "publisher.example" {
		t.Fatalf("the bound entry must be named: %+v", report)
	}
	if report.TrustedCount != 1 {
		t.Fatalf("the trusted count must be reported: %+v", report)
	}
	bindingHeld := false
	for _, name := range report.NotEstablished {
		if name == "trust-directory" || name == "install-or-enable" {
			bindingHeld = true
		}
	}
	if !bindingHeld {
		t.Fatalf("trust-directory and install-or-enable must stay in notEstablished: %+v", report.NotEstablished)
	}
}

// A key the caller never vouched for is unbound, not an error: the projection
// answers a question about the caller's own trust set.
func TestKeyBindingReportsUnboundForAnUnknownKey(t *testing.T) {
	evidence, _ := bindingFixture(t)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trusted := []plugin.TrustedPublisherKey{{
		Publisher: "publisher.other",
		PublicKey: hexKey(t, otherPub),
	}}
	report := plugin.ProjectPublisherKeyBinding(evidence, trusted)
	if report.Status != plugin.KeyBindingUnbound {
		t.Fatalf("an unknown key must be unbound: %+v", report)
	}
	if report.BoundTo != nil {
		t.Fatalf("an unbound report names no entry: %+v", report)
	}
}

// An empty trust set is not-applicable, never a binding: the projection does
// not pretend to trust anything when the caller trusted nothing.
func TestKeyBindingIsNotApplicableWithoutTrustedKeys(t *testing.T) {
	evidence, _ := bindingFixture(t)
	report := plugin.ProjectPublisherKeyBinding(evidence, nil)
	if report.Status != plugin.KeyBindingNotApplicable {
		t.Fatalf("an empty trust set must be not-applicable: %+v", report)
	}
}

// Evidence without a key (a signature that was never checked) is
// not-applicable too: there is nothing to bind.
func TestKeyBindingIsNotApplicableWithoutAKey(t *testing.T) {
	trusted := []plugin.TrustedPublisherKey{{
		Publisher: "publisher.example",
		PublicKey: "aa",
	}}
	report := plugin.ProjectPublisherKeyBinding(plugin.SignatureEvidence{}, trusted)
	if report.Status != plugin.KeyBindingNotApplicable {
		t.Fatalf("keyless evidence must be not-applicable: %+v", report)
	}
}

// The parsing refuses a malformed entry rather than vouching for an unusable
// key: a trust set with an unusable key would make the binding answer
// unverifiable.
func TestParseTrustedPublisherKeyRefusesMalformedEntries(t *testing.T) {
	if _, err := plugin.ParseTrustedPublisherKey("no-separator"); err == nil {
		t.Fatal("an entry without = must be refused")
	}
	if _, err := plugin.ParseTrustedPublisherKey("=deadbeef"); err == nil {
		t.Fatal("an empty publisher must be refused")
	}
	if _, err := plugin.ParseTrustedPublisherKey("publisher.example="); err == nil {
		t.Fatal("an empty key must be refused")
	}
	if _, err := plugin.ParseTrustedPublisherKey("publisher.example=zz-not-hex"); err == nil {
		t.Fatal("a non-hex key must be refused")
	}
	if _, err := plugin.ParseTrustedPublisherKey("publisher.example=aabb"); err == nil {
		t.Fatal("a short key must be refused")
	}
	parsed, err := plugin.ParseTrustedPublisherKey("publisher.example=" + hexKey(t, mustKey(t)))
	if err != nil {
		t.Fatalf("a well-formed entry must parse: %v", err)
	}
	if parsed.Publisher != "publisher.example" {
		t.Fatalf("the publisher must be parsed: %+v", parsed)
	}
}

func mustKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func hexKey(t *testing.T, key ed25519.PublicKey) string {
	t.Helper()
	return hex.EncodeToString(key)
}

// The key binding schema identifier is part of the profile's contract: a test
// names it so the guard can hold the identifier and its meaning together.
func TestKeyBindingSchemaIdentifierIsNamed(t *testing.T) {
	if plugin.KeyBindingSchemaVersion != "tei.plugin-key-binding/v0" {
		t.Fatalf("the key binding schema identifier changed: %q", plugin.KeyBindingSchemaVersion)
	}
}

// The signature does not cover the publisher name, so a key the caller trusts
// for one publisher does not bind a sidecar that names another (#7155).
func TestKeyBindingRequiresThePublisherTheKeyIsTrustedFor(t *testing.T) {
	evidence, pub := bindingFixture(t)
	other := []plugin.TrustedPublisherKey{{Publisher: "publisher.other", PublicKey: hexKey(t, pub)}}
	report := plugin.ProjectPublisherKeyBinding(evidence, other)
	if report.Status != plugin.KeyBindingUnbound || report.BoundTo != nil {
		t.Fatalf("a key trusted for another publisher must not bind: %+v", report)
	}
	both := append(other, plugin.TrustedPublisherKey{Publisher: "publisher.example", PublicKey: hexKey(t, pub)})
	report = plugin.ProjectPublisherKeyBinding(evidence, both)
	if report.Status != plugin.KeyBindingBound || report.BoundTo.Publisher != "publisher.example" {
		t.Fatalf("the entry for the sidecar's own publisher must bind: %+v", report)
	}
}

// An unnamed publisher is not a publisher: two empty names do not bind (#7155).
func TestKeyBindingDoesNotBindAnUnnamedPublisher(t *testing.T) {
	evidence, pub := bindingFixture(t)
	evidence.Publisher = ""
	report := plugin.ProjectPublisherKeyBinding(evidence, []plugin.TrustedPublisherKey{{PublicKey: hexKey(t, pub)}})
	if report.Status != plugin.KeyBindingUnbound || report.BoundTo != nil {
		t.Fatalf("an unnamed publisher must not bind: %+v", report)
	}
}
