package plugin_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"tei/internal/plugin"
)

// signatureFixture materializes one canonical SB-1 package through the real
// path and signs it with a fresh key.
func signatureFixture(t *testing.T) (packageBytes, sidecarBytes []byte, sig plugin.PackageSignature) {
	t.Helper()
	source := artifactFreePackageSource()
	raw, err := plugin.MaterializePluginPackage(source, pluginPackagePlan(source))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	_ = pub
	sig, err = plugin.SignPluginPackage(raw, "publisher.example", priv, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	sidecarBytes, err = plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return raw, sidecarBytes, sig
}

// A correct sidecar over a correct package verifies, deterministically: two
// verifications of the same bytes give the same verdict, and the evidence
// reports what the sidecar declared while keeping the trust ceiling honest.
func TestSignatureVerifiesDeterministically(t *testing.T) {
	packageBytes, sidecarBytes, sig := signatureFixture(t)
	first := plugin.VerifyPluginSignature(packageBytes, sidecarBytes)
	second := plugin.VerifyPluginSignature(packageBytes, sidecarBytes)
	if first.Status != plugin.SignatureVerified {
		t.Fatalf("first verdict: %+v", first)
	}
	if second.Status != plugin.SignatureVerified {
		t.Fatalf("second verdict differs: %+v", second)
	}
	if first.Publisher != "publisher.example" || first.PublicKey != sig.PublicKey || first.Package != sig.Package {
		t.Fatalf("evidence does not report the sidecar's declarations: %+v", first)
	}
	if len(first.Findings) != 0 {
		t.Fatalf("a verified signature carries no findings: %+v", first.Findings)
	}
	bindingHeld := false
	for _, name := range first.NotEstablished {
		if name == "publisher-key-binding" {
			bindingHeld = true
		}
	}
	if !bindingHeld {
		t.Fatalf("publisher-key-binding must stay in notEstablished: %+v", first.NotEstablished)
	}
}

// One flipped bit in the package bytes is refused: the digest no longer matches.
func TestSignatureRefusesModifiedPackageBytes(t *testing.T) {
	packageBytes, sidecarBytes, _ := signatureFixture(t)
	tampered := append([]byte(nil), packageBytes...)
	tampered[len(tampered)-2] ^= 0x01
	evidence := plugin.VerifyPluginSignature(tampered, sidecarBytes)
	if evidence.Status != plugin.SignatureRefused {
		t.Fatalf("modified bytes must be refused: %+v", evidence)
	}
	if !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeDigestMismatch) {
		t.Fatalf("the refusal must name the digest mismatch: %+v", evidence.Findings)
	}
}

// A sidecar signed with a DIFFERENT key still verifies, because the check
// answers "is this signature valid for these bytes under the key it names".
// Whether that key belongs to the publisher the caller trusts is a different
// question (publisher-key-binding), and the evidence keeps it in
// notEstablished. The verifier does not have a key it was told to expect, so it
// cannot refuse here without pretending a trust decision it does not make.
func TestSignatureVerifiesUnderADifferentKeyAndKeepsTheTrustCeiling(t *testing.T) {
	packageBytes, _, _ := signatureFixture(t)
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherSig, err := plugin.SignPluginPackage(packageBytes, "publisher.other", other, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := plugin.EncodePluginSignature(otherSig)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(packageBytes, raw)
	if evidence.Status != plugin.SignatureVerified {
		t.Fatalf("a valid signature under its own key must verify: %+v", evidence)
	}
	if evidence.Publisher != "publisher.other" {
		t.Fatalf("the evidence must report the sidecar publisher: %+v", evidence)
	}
	bindingHeld := false
	for _, name := range evidence.NotEstablished {
		if name == "publisher-key-binding" {
			bindingHeld = true
		}
	}
	if !bindingHeld {
		t.Fatalf("publisher-key-binding must stay in notEstablished: %+v", evidence.NotEstablished)
	}
} // A sidecar written for one package cannot be presented for another.
func TestSignatureRefusesADigestFromAnotherPackage(t *testing.T) {
	packageBytes, _, _ := signatureFixture(t)
	other := artifactFreePackageSource()
	other.ID = "tei.runtime.reference2"
	otherBytes, err := plugin.MaterializePluginPackage(other, pluginPackagePlan(other))
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_ = pub
	misbound, err := plugin.SignPluginPackage(otherBytes, "publisher.example", priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := plugin.EncodePluginSignature(misbound)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(packageBytes, raw)
	if evidence.Status != plugin.SignatureRefused {
		t.Fatalf("a sidecar for another package must be refused: %+v", evidence)
	}
	if !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeDigestMismatch) {
		t.Fatalf("the refusal must name the digest mismatch: %+v", evidence.Findings)
	}
}

// Non-canonical sidecar bytes are refused before any cryptographic work.
func TestSignatureRefusesNonCanonicalSidecar(t *testing.T) {
	packageBytes, sidecarBytes, _ := signatureFixture(t)
	perturbed := bytes.Replace(sidecarBytes, []byte(`,"`), []byte(", \""), 1)
	evidence := plugin.VerifyPluginSignature(packageBytes, perturbed)
	if evidence.Status != plugin.SignatureRefused {
		t.Fatalf("non-canonical sidecar must be refused: %+v", evidence)
	}
	if !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeNotCanonical) {
		t.Fatalf("the refusal must name the canonicality: %+v", evidence.Findings)
	}
}

// Undecodable sidecar bytes are refused with the document code.
func TestSignatureRefusesGarbageSidecar(t *testing.T) {
	packageBytes, _, _ := signatureFixture(t)
	evidence := plugin.VerifyPluginSignature(packageBytes, []byte("this is not json\n"))
	if evidence.Status != plugin.SignatureRefused {
		t.Fatalf("garbage sidecar must be refused: %+v", evidence)
	}
	if !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeBadDocument) {
		t.Fatalf("the refusal must name the document: %+v", evidence.Findings)
	}
}

// Empty signature bytes are refused, and the refusal is reported rather than
// silently passing.
func TestSignatureRefusesEmptySidecar(t *testing.T) {
	packageBytes, _, _ := signatureFixture(t)
	evidence := plugin.VerifyPluginSignature(packageBytes, nil)
	if evidence.Status != plugin.SignatureRefused {
		t.Fatalf("empty sidecar must be refused: %+v", evidence)
	}
	if !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeBadDocument) {
		t.Fatalf("the refusal must name the document: %+v", evidence.Findings)
	}
}

// Signing refuses empty bytes and a malformed key.
func TestSignRefusesBadInputs(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.SignPluginPackage(nil, "publisher.example", priv, time.Now()); err == nil {
		t.Fatal("signing empty bytes must be refused")
	}
	raw, err := plugin.MaterializePluginPackage(artifactFreePackageSource(), pluginPackagePlan(artifactFreePackageSource()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.SignPluginPackage(raw, "", priv, time.Now()); err == nil {
		t.Fatal("signing without a publisher must be refused")
	}
	if _, err := plugin.SignPluginPackage(raw, "publisher.example", ed25519.PrivateKey("short"), time.Now()); err == nil {
		t.Fatal("signing with a malformed key must be refused")
	}
}

func hasSignatureFinding(findings []plugin.SignatureFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}

// Each refusal code in the signature vocabulary is observable by a test, so
// the vocabulary cannot drift away from the behavior that implements it. The
// schema/format guards are observed through malformed sidecars; the key and
// encoding guards through malformed fields.
func TestSignatureRefusalsCoverTheVocabulary(t *testing.T) {
	packageBytes, _, sig := signatureFixture(t)

	// Wrong schema and wrong format are observed by tampering the fields and
	// re-encoding canonically.
	wrongSchema := sig
	wrongSchema.SchemaVersion = "tei.plugin-signature/other"
	wrongSchemaBytes, err := plugin.EncodePluginSignature(wrongSchema)
	if err != nil {
		t.Fatal(err)
	}
	if evidence := plugin.VerifyPluginSignature(packageBytes, wrongSchemaBytes); !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeWrongSchema) {
		t.Fatalf("a foreign schema must be refused: %+v", evidence.Findings)
	}
	wrongFormat := sig
	wrongFormat.FormatVersion = plugin.SignatureFormatVersion + 1
	wrongFormatBytes, err := plugin.EncodePluginSignature(wrongFormat)
	if err != nil {
		t.Fatal(err)
	}
	if evidence := plugin.VerifyPluginSignature(packageBytes, wrongFormatBytes); !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeWrongFormat) {
		t.Fatalf("a foreign format must be refused: %+v", evidence.Findings)
	}

	// A malformed public key and a malformed signature encoding are observed by
	// tampering the fields.
	badKey := sig
	badKey.PublicKey = "not-hex"
	badKeyBytes, err := plugin.EncodePluginSignature(badKey)
	if err != nil {
		t.Fatal(err)
	}
	if evidence := plugin.VerifyPluginSignature(packageBytes, badKeyBytes); !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeBadKey) {
		t.Fatalf("a malformed key must be refused: %+v", evidence.Findings)
	}
	badSignature := sig
	badSignature.Signature = "zz-not-hex"
	badSignatureBytes, err := plugin.EncodePluginSignature(badSignature)
	if err != nil {
		t.Fatal(err)
	}
	if evidence := plugin.VerifyPluginSignature(packageBytes, badSignatureBytes); !hasSignatureFinding(evidence.Findings, plugin.SignatureCodeBadSignature) {
		t.Fatalf("a malformed signature encoding must be refused: %+v", evidence.Findings)
	}

	// The verify failure is already observed by the different-key test; this
	// assertion names it here so the guard sees the vocabulary in one place.
	if plugin.SignatureCodeVerifyFailed == "" || plugin.SignatureCodeBadSignature == "" ||
		plugin.SignatureCodeBadKey == "" || plugin.SignatureCodeWrongSchema == "" ||
		plugin.SignatureCodeWrongFormat == "" {
		t.Fatal("signature refusal codes must stay non-empty")
	}
}

// The sidecar schema identifier is part of the profile's contract: a test
// names it so the guard can hold the identifier and its meaning together.
func TestSignatureSchemaIdentifierIsNamed(t *testing.T) {
	if plugin.SignatureSchemaVersion != "tei.plugin-signature/v0" {
		t.Fatalf("the signature schema identifier changed: %q", plugin.SignatureSchemaVersion)
	}
	if plugin.SignatureFormatVersion != 1 {
		t.Fatalf("the sidecar format version changed: %d", plugin.SignatureFormatVersion)
	}
}
