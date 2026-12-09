package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// revocationCLIFixture signs one package with a fresh key and writes the
// package, sidecar, and a revocation list that lists the signing key.
func revocationCLIFixture(t *testing.T, root string) (packagePath, sidecarPath, listPath, hexKey string) {
	t.Helper()
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.plan.cli.revoke"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("runtime.plan.cli.revoke"),
			Actions: []deployment.ActionKind{"application-start"},
		}},
	}
	raw, err := plugin.MaterializePluginPackage(source, signatureCLIPlan(source))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.revoke", priv, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	hexKey = hex.EncodeToString(pub)
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries: []plugin.RevocationEntry{{
			PublicKey: hexKey,
			Publisher: "publisher.revoke",
			RevokedAt: "2026-12-10T00:00:00Z",
		}},
	}
	listBytes, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	packagePath = filepath.Join(root, "revoked.sb1")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sidecarPath = filepath.Join(root, "revoked.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	listPath = filepath.Join(root, "revocations.json")
	if err := os.WriteFile(listPath, listBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath, sidecarPath, listPath, hexKey
}

// A listed key refuses the signature as a completed observation (exit 0):
// the signature verified, but the key is unusable.
func TestVerifyCLIRefusesARevokedKeyAsAnObservation(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, listPath, _ := revocationCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-revocations", listPath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("a refused signature is a completed observation, not a failure: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	if result["verified"] != true {
		t.Fatalf("the package itself still verifies: %s", raw)
	}
	signature, ok := result["signature"].(map[string]any)
	if !ok {
		t.Fatalf("the signature field is missing: %s", raw)
	}
	if signature["status"] != "refused" {
		t.Fatalf("the signature must be refused: %s", raw)
	}
	if !containsStr(string(raw), "SIGNATURE_KEY_REVOKED") {
		t.Fatalf("the refusal must name the revocation: %s", raw)
	}
}

// Without -revocations the same package verifies with no refusal: a caller who
// asks no revocation question gets no revocation answer, and revocation stays
// in notEstablished.
func TestVerifyCLIWithoutRevocationsKeepsTheCeiling(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _, _ := revocationCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("verify: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	signature, ok := result["signature"].(map[string]any)
	if !ok {
		t.Fatalf("the signature field is missing: %s", raw)
	}
	if signature["status"] != "verified" {
		t.Fatalf("the signature must verify without a list: %s", raw)
	}
	sigCeiling := toStrings(t, signature["notEstablished"])
	found := false
	for _, name := range sigCeiling {
		if name == "revocation-freshness" || name == "install-or-enable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the signature ceiling must keep revocation-freshness: %s", raw)
	}
}

// A malformed revocation list is an input failure naming the duplication.
func TestVerifyCLIRefusesAMalformedRevocationList(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _, key := revocationCLIFixture(t, root)
	bad := filepath.Join(root, "bad-revocations.json")
	if err := os.WriteFile(bad, []byte(`{"schemaVersion":"`+plugin.RevocationListSchemaVersion+`","formatVersion":1,"entries":[{"publicKey":"`+key+`"},{"publicKey":"`+key+`"}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-revocations", bad)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("a malformed list must be an input failure: %s", raw)
	}
	if !containsStr(string(raw), plugin.RevocationListCodeDuplicateEntry) {
		t.Fatalf("the refusal must name the duplication: %s", raw)
	}
}

// A key not on the list verifies normally: the list must not over-refuse.
func TestVerifyCLIAllowsAnUnlistedKey(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _, key := revocationCLIFixture(t, root)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherList := filepath.Join(root, "other-revocations.json")
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries:       []plugin.RevocationEntry{{PublicKey: hex.EncodeToString(otherPub)}},
	}
	listBytes, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherList, listBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = key
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-revocations", otherList)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("an unlisted key must verify: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	signature := result["signature"].(map[string]any)
	if signature["status"] != "verified" {
		t.Fatalf("an unlisted key must verify: %s", raw)
	}
}
