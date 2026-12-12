package plugin_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"tei/internal/plugin"
)

// trustEvidence signs the fixture package and returns the verification with the
// signature evidence attached, optionally bound to the signing key and optionally
// refused by a withdrawal of it.
func trustEvidence(t *testing.T, verification plugin.PackageVerification, vouch, revoked bool) plugin.PackageVerification {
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
	sig, err := plugin.SignPluginPackage(raw, "publisher.conform", priv, time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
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
	if vouch {
		trusted := []plugin.TrustedPublisherKey{{Publisher: "publisher.conform", PublicKey: hex.EncodeToString(pub)}}
		binding := plugin.ProjectPublisherKeyBinding(evidence, trusted)
		evidence.KeyBinding = &binding
	}
	if revoked {
		plugin.ApplyRevocation(&evidence, []plugin.RevocationEntry{{PublicKey: hex.EncodeToString(pub)}})
		evidence.RevocationAsked = true
	}
	verification.Signature = &evidence
	return verification
}

// The shared trust projection reports the question and its answer in the words
// every entry uses: an unasked question is not-asked, a verified one names the
// signer, a withdrawn key is refused and records that revocation was asked.
func TestPackageTrustFactsProjectTheQuestionAndAnswer(t *testing.T) {
	if facts := plugin.ProjectPackageTrustFacts(nil); facts.Signature != "not-asked" || facts.Publisher != "" || facts.PublicKeyFingerprint != "" {
		t.Fatalf("an unasked question must be not-asked and name nobody: %+v", facts)
	}
	verification, _ := adoptionFixture(t)
	verification = trustEvidence(t, verification, true, false)
	facts := plugin.ProjectPackageTrustFacts(verification.Signature)
	if facts.Signature != "verified" || facts.Publisher != "publisher.conform" {
		t.Fatalf("a verified signature must be reported: %+v", facts)
	}
	if facts.PublicKeyFingerprint == "" || facts.KeyBinding != "bound" {
		t.Fatalf("the key fingerprint and the binding must be reported: %+v", facts)
	}
	verification = trustEvidence(t, verification, false, true)
	facts = plugin.ProjectPackageTrustFacts(verification.Signature)
	if facts.Signature != "refused" || !facts.RevocationAsked || facts.KeyBinding != "" {
		t.Fatalf("a withdrawn key must be refused, asked, and unbound: %+v", facts)
	}
}

// The conformance report carries the signature stage between the bytes and the
// declaration, and an unasked signature is not-attempted rather than passing.
func TestConformanceSignatureStageWithoutMaterialIsNotAttempted(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	stage, ok := conformanceStage(report, plugin.ConformanceStageSignature)
	if !ok {
		t.Fatal("the signature stage must be present")
	}
	if stage.Verdict != plugin.ConformanceNotAttempted {
		t.Fatalf("an unasked signature must be not-attempted: %+v", stage)
	}
	if len(stage.Codes) != 0 {
		t.Fatalf("an unasked signature reports no codes: %+v", stage)
	}
	if !report.Conformant {
		t.Fatalf("an unasked question must not make the report non-conformant: %+v", report.Stages)
	}
	for _, name := range report.NotChecked {
		if name == plugin.ConformanceStageSignature {
			return
		}
	}
	t.Fatalf("the unasked signature must be named as not checked: %+v", report.NotChecked)
}

// A withdrawn key fails the signature stage, names it as the first failure, and
// reuses the signature vocabulary instead of inventing conformance codes.
func TestConformanceSignatureStageFailsOnARefusedSignature(t *testing.T) {
	verification, source := adoptionFixture(t)
	verification = trustEvidence(t, verification, false, true)
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	stage, ok := conformanceStage(report, plugin.ConformanceStageSignature)
	if !ok {
		t.Fatal("the signature stage must be present")
	}
	if stage.Verdict != plugin.ConformanceFailed {
		t.Fatalf("a refused signature must fail the stage: %+v", stage)
	}
	found := false
	for _, code := range stage.Codes {
		if code == "SIGNATURE_KEY_REVOKED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the stage must reuse the signature refusal code: %+v", stage.Codes)
	}
	if report.FirstFailure != plugin.ConformanceStageSignature {
		t.Fatalf("firstFailure=%q, want the signature stage", report.FirstFailure)
	}
	if report.Conformant {
		t.Fatal("a refused signature must not be conformant")
	}
}

// A verified and bound signature passes the stage and its summary names the
// signer and the binding answer.
func TestConformanceSignatureStagePassesOnAVerifiedBoundSignature(t *testing.T) {
	verification, source := adoptionFixture(t)
	verification = trustEvidence(t, verification, true, false)
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	stage, ok := conformanceStage(report, plugin.ConformanceStageSignature)
	if !ok {
		t.Fatal("the signature stage must be present")
	}
	if stage.Verdict != plugin.ConformancePassed {
		t.Fatalf("a verified signature must pass the stage: %+v", stage)
	}
	if !containsText(stage.Summary, "publisher.conform") || !containsText(stage.Summary, "bound") {
		t.Fatalf("the summary must name the signer and the binding: %q", stage.Summary)
	}
}

// The ceiling is the union of the composed projections and does not move with
// the envelope: the signature projection's ceiling is always present.
func TestConformanceCeilingCarriesTheSignatureQuestions(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	withoutMaterial := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	verification = trustEvidence(t, verification, true, false)
	withMaterial := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	want := map[string]bool{"publisher-signature": false, "publisher-key-binding": false, "revocation": false}
	for _, name := range withoutMaterial.NotEstablished {
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("%s missing from the ceiling: %+v", name, withoutMaterial.NotEstablished)
		}
	}
	if len(withoutMaterial.NotEstablished) != len(withMaterial.NotEstablished) {
		t.Fatalf("the ceiling moved with the material: %d then %d", len(withoutMaterial.NotEstablished), len(withMaterial.NotEstablished))
	}
}

// The switch reports the target's trust facts beside the answer and never lets
// them move switchable.
func TestSwitchReportsTargetTrustWithoutMovingSwitchable(t *testing.T) {
	current, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	plain := plugin.CheckPackageSwitch(current, current, plugin.Catalog{}, env)
	if plain.TargetTrust != nil {
		t.Fatalf("an unasked target must report no trust facts: %+v", plain.TargetTrust)
	}
	refusedTarget := trustEvidence(t, current, false, true)
	asked := plugin.CheckPackageSwitch(current, refusedTarget, plugin.Catalog{}, env)
	if asked.TargetTrust == nil || asked.TargetTrust.Signature != "refused" {
		t.Fatalf("the refused target signature must be reported: %+v", asked.TargetTrust)
	}
	if asked.Switchable != plain.Switchable {
		t.Fatalf("the trust facts must not move switchable: %v then %v", plain.Switchable, asked.Switchable)
	}
}

func containsText(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexText(haystack, needle)
}

func indexText(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
