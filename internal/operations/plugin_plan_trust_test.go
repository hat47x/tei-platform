package operations

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"tei/internal/plugin"
)

// signIncoming signs the fixture package with a fresh key and returns the
// verification with the signature evidence attached, so a plan can be asked
// about the same bytes the signature was checked against.
func signIncoming(t *testing.T, raw []byte, verification plugin.PackageVerification, revoked bool) plugin.PackageVerification {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.plan", priv, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(raw, sidecar)
	if evidence.Status != plugin.SignatureVerified {
		t.Fatalf("the fixture signature must verify: %+v", evidence)
	}
	if revoked {
		plugin.ApplyRevocation(&evidence, []plugin.RevocationEntry{{PublicKey: hex.EncodeToString(pub)}})
		evidence.RevocationAsked = true
	}
	verification.Signature = &evidence
	return verification
}

// A signature that was asked about and refused stops the plan: the bytes are
// canonical, so the refusal cannot be folded into a byte-level refusal.
func TestInstallPlanRefusesARefusedSignature(t *testing.T) {
	input, verification, raw := installFixture(t)
	verification = signIncoming(t, raw, verification, true)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	found := false
	for _, reason := range plan.Reasons {
		if reason.Code == PlanReasonIncomingSignatureRefused {
			found = true
		}
	}
	if !found {
		t.Fatalf("a refused signature must stop the plan: %+v", plan.Reasons)
	}
	for _, id := range plan.Additional {
		if id == string(verification.Plugin.ID) {
			t.Fatalf("a refused signature must not contribute to the join: %+v", plan.Additional)
		}
	}
}

// An install plan whose incoming package was never asked about a signature
// records the question as not-asked and is otherwise unchanged.
func TestInstallPlanRecordsAnUnaskedSignature(t *testing.T) {
	input, verification, _ := installFixture(t)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	if plan.Snapshot.Incoming == nil {
		t.Fatal("the snapshot must record the incoming package")
	}
	if plan.Snapshot.Incoming.Trust.Signature != "not-asked" {
		t.Fatalf("an unasked signature must be recorded as not-asked: %q", plan.Snapshot.Incoming.Trust.Signature)
	}
	if plan.Snapshot.Incoming.Trust.Publisher != "" {
		t.Fatalf("an unasked plan must not name a signer: %q", plan.Snapshot.Incoming.Trust.Publisher)
	}
	if plan.Snapshot.Incoming.Trust.KeyBinding != "" {
		t.Fatalf("an unasked binding must stay absent: %q", plan.Snapshot.Incoming.Trust.KeyBinding)
	}
}

// A verified signature and a bound key are recorded in the snapshot together
// with what the plan was made from, so an applier can recheck both.
func TestInstallPlanRecordsTheTrustFacts(t *testing.T) {
	input, verification, raw := installFixture(t)
	verification = signWithTrust(t, raw, verification, true)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	incoming := plan.Snapshot.Incoming
	if incoming == nil {
		t.Fatal("the snapshot must record the incoming package")
	}
	if incoming.DefinitionFingerprint != verification.DefinitionFingerprint {
		t.Fatalf("the declared definition fingerprint must be recorded: %q", incoming.DefinitionFingerprint)
	}
	if incoming.ArtifactDigest != verification.BytesDigest {
		t.Fatalf("the byte digest must be recorded: %q", incoming.ArtifactDigest)
	}
	if incoming.Trust.Signature != "verified" {
		t.Fatalf("a verified signature must be recorded: %q", incoming.Trust.Signature)
	}
	if incoming.Trust.Publisher != "publisher.plan" {
		t.Fatalf("the signer must be recorded: %q", incoming.Trust.Publisher)
	}
	if incoming.Trust.PublicKeyFingerprint == "" {
		t.Fatal("the key fingerprint must be recorded")
	}
	if incoming.Trust.KeyBinding != "bound" {
		t.Fatalf("a bound key must be recorded: %q", incoming.Trust.KeyBinding)
	}
}

// A signature checked without any trusted keys answers no binding, so the
// snapshot must not carry one: a binding nobody asked about is not reported.
func TestInstallPlanOmitsAnUnaskedBinding(t *testing.T) {
	input, verification, raw := installFixture(t)
	verification = signWithTrust(t, raw, verification, false)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	if plan.Snapshot.Incoming.Trust.KeyBinding != "" {
		t.Fatalf("the plan must not answer an unasked binding: %q", plan.Snapshot.Incoming.Trust.KeyBinding)
	}
}

func signWithTrust(t *testing.T, raw []byte, verification plugin.PackageVerification, vouch bool) plugin.PackageVerification {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.plan", priv, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(raw, sidecar)
	if evidence.Status != plugin.SignatureVerified {
		t.Fatalf("the fixture signature must verify: %+v", evidence)
	}
	if vouch {
		// The trusted set is the signing key itself: the caller vouches for it.
		trusted := []plugin.TrustedPublisherKey{{Publisher: "publisher.plan", PublicKey: hex.EncodeToString(pub)}}
		binding := plugin.ProjectPublisherKeyBinding(evidence, trusted)
		evidence.KeyBinding = &binding
	}
	verification.Signature = &evidence
	return verification
}
