package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// signatureCLIPlan mirrors the internal package plan helper: the fields
// MaterializePluginPackage requires for a package-profile build plan.
func signatureCLIPlan(source plugin.Definition) plugin.BuildPlan {
	return plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: source.ID, Version: source.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/tei-runtime-sig/1.0.0/plugin.tei",
			Digest:  "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.seed"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		},
		Recipe: plugin.BuildRecipe{
			Kind:       "tei-plugin-package",
			Entrypoint: "plugins/tei-runtime-sig/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
}

// signatureCLIFixture materializes one canonical SB-1 package through the real
// path, signs it, and writes both to the temporary root.
func signatureCLIFixture(t *testing.T, root string) (packagePath, sidecarPath string) {
	t.Helper()
	source := plugin.Definition{
		ID:      "tei.runtime.sig.cli",
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      "runtime.sig.cli",
			Actions: []deployment.ActionKind{"application-start"},
		}},
	}
	raw, err := plugin.MaterializePluginPackage(source, signatureCLIPlan(source))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.cli", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	packagePath = filepath.Join(root, "example.sb1")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sidecarPath = filepath.Join(root, "example.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath, sidecarPath
}

func decodeVerifyEnvelope(t *testing.T, raw string) map[string]any {
	t.Helper()
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("envelope: %v: %s", err, raw)
	}
	var result map[string]any
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		t.Fatalf("result: %v: %s", err, envelope.Result)
	}
	return result
}

// The CLI with -signature reports the signature evidence beside the byte-level
// verification, and both pass for an honestly signed package.
func TestVerifyCLIReportsTheSignatureEvidence(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath := signatureCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath, "-signature", sidecarPath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("verify: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	if result["verified"] != true {
		t.Fatalf("the package must verify: %s", raw)
	}
	signature, ok := result["signature"].(map[string]any)
	if !ok {
		t.Fatalf("the signature field is missing: %s", raw)
	}
	if signature["status"] != "verified" {
		t.Fatalf("the signature must be verified: %s", raw)
	}
	if signature["publisher"] != "publisher.cli" {
		t.Fatalf("the publisher must be reported: %s", raw)
	}
	// The trust ceiling stays honest even with a verified signature: the
	// signature evidence keeps publisher-key-binding in its own notEstablished,
	// while the package observation keeps publisher-signature in its ceiling.
	sigCeiling := toStrings(t, signature["notEstablished"])
	bindingHeld := false
	for _, name := range sigCeiling {
		if name == "publisher-key-binding" {
			bindingHeld = true
		}
	}
	if !bindingHeld {
		t.Fatalf("publisher-key-binding must stay in the signature notEstablished: %s", raw)
	}
	// The vocabulary decision (§9): a projection's ceiling is FIXED for the
	// projection. Even though the signature question was asked and answered
	// here, the package observation's notEstablished keeps publisher-signature
	// — it names what the byte-level check itself does not establish, and a
	// ceiling that changed with the envelope's composition would stop being
	// something a reader can learn from the projection alone.
	packageCeiling := toStrings(t, result["notEstablished"])
	sigHeld := false
	for _, name := range packageCeiling {
		if name == "publisher-signature" {
			sigHeld = true
		}
	}
	if !sigHeld {
		t.Fatalf("publisher-signature must stay in the package ceiling even after the signature was checked: %s", raw)
	}
}

// Without -signature the same package verifies with no signature field at all:
// the absence is an honest observation, and publisher-signature stays in
// notEstablished.
func TestVerifyCLIWithoutSignatureKeepsTheCeiling(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, _ := signatureCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("verify: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	if result["verified"] != true {
		t.Fatalf("the package must verify: %s", raw)
	}
	if _, present := result["signature"]; present {
		t.Fatalf("no signature field without -signature: %s", raw)
	}
	notEstablished := toStrings(t, result["notEstablished"])
	for _, name := range notEstablished {
		if name == "publisher-signature" {
			return
		}
	}
	t.Fatalf("publisher-signature must stay in notEstablished: %s", raw)
}

// A sidecar for another package is a refused signature, reported as a
// completed observation with exit 0, not as a process failure.
func TestVerifyCLIReportsARefusedSignatureAsAnObservation(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, _ := signatureCLIFixture(t, root)
	otherSource := plugin.Definition{
		ID:      "tei.runtime.sig.cli2",
		Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	otherBytes, err := plugin.MaterializePluginPackage(otherSource, signatureCLIPlan(otherSource))
	if err != nil {
		t.Fatal(err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	misbound, err := plugin.SignPluginPackage(otherBytes, "publisher.cli", priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(misbound)
	if err != nil {
		t.Fatal(err)
	}
	sidecarPath := filepath.Join(root, "misbound.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath, "-signature", sidecarPath)
	run.Dir = repo
	raw, exitErr := run.CombinedOutput()
	if exitErr != nil {
		t.Fatalf("a refused signature is a completed observation, not a failure: %v: %s", exitErr, raw)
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
	findings := toStrings(t, signature["findings"])
	found := false
	for _, finding := range findings {
		if finding == plugin.SignatureCodeDigestMismatch {
			found = true
		}
	}
	if !found {
		t.Fatalf("the refusal must name the digest mismatch: %s", raw)
	}
}

func toStrings(t *testing.T, raw any) []string {
	t.Helper()
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, entry := range list {
		if s, ok := entry.(string); ok {
			out = append(out, s)
		}
		if m, ok := entry.(map[string]any); ok {
			if code, ok := m["code"].(string); ok {
				out = append(out, code)
			}
		}
	}
	return out
}

// buildSignatureProbe builds the tei binary once and returns the repo root and
// a fresh workspace root for fixtures.
func buildSignatureProbe(t *testing.T) (binary, repo, root string) {
	t.Helper()
	repo, _ = filepath.Abs("../..")
	binary = filepath.Join(t.TempDir(), "tei-sig-probe.exe")
	build := exec.Command("go", "build", "-o", binary, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	root = t.TempDir()
	return binary, repo, root
}
