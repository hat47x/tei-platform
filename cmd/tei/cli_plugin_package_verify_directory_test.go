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

// directoryCLIFixture signs one package with a fresh key and writes both the
// package and a trust directory vouching for the signing key.
func directoryCLIFixture(t *testing.T, root string) (packagePath, sidecarPath, directoryPath, hexKey string) {
	t.Helper()
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.plan.cli.dir"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("runtime.plan.cli.dir"),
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
	sig, err := plugin.SignPluginPackage(raw, "publisher.dir", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	hexKey = hex.EncodeToString(pub)
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries: []plugin.TrustDirectoryEntry{{
			Publisher: "publisher.dir",
			PublicKey: hexKey,
			AddedAt:   "2026-12-09T12:00:00Z",
		}},
	}
	directory, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	packagePath = filepath.Join(root, "dir.sb1")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sidecarPath = filepath.Join(root, "dir.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	directoryPath = filepath.Join(root, "trust-directory.json")
	if err := os.WriteFile(directoryPath, directory, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath, sidecarPath, directoryPath, hexKey
}

// The CLI reads the trust directory and binds: a signature whose key the
// directory vouches for reports keyBinding bound, with the directory's entry.
func TestVerifyCLIReportsABoundKeyFromTheDirectory(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, directoryPath, _ := directoryCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-trusted-keys", directoryPath)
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
	binding, ok := signature["keyBinding"].(map[string]any)
	if !ok {
		t.Fatalf("the keyBinding field is missing: %s", raw)
	}
	if binding["status"] != "bound" {
		t.Fatalf("the directory's key must bind: %s", raw)
	}
	if binding["trustedCount"] != float64(1) {
		t.Fatalf("the trusted count must be one: %s", raw)
	}
}

// A malformed trust directory is an input failure naming every refusal the
// reader produced.
func TestVerifyCLIRefusesAMalformedTrustDirectory(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _, key := directoryCLIFixture(t, root)
	bad := filepath.Join(root, "bad-directory.json")
	if err := os.WriteFile(bad, []byte(`{"schemaVersion":"`+plugin.TrustDirectorySchemaVersion+`","formatVersion":1,"entries":[{"publisher":"publisher.dir","publicKey":"zz"},{"publisher":"publisher.dir","publicKey":"zz"}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = key
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-trusted-keys", bad)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("a malformed directory must be an input failure: %s", raw)
	}
	if !containsStr(string(raw), plugin.TrustDirectoryCodeDuplicateEntry) {
		t.Fatalf("the refusal must name the duplication: %s", raw)
	}
}

// The same pair arriving from both supply sources is refused: the caller's
// intent must be readable one way.
func TestVerifyCLIRefusesAPairFromBothSources(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, directoryPath, key := directoryCLIFixture(t, root)
	run := exec.Command(binary, "plugin-package-verify", "-package", packagePath,
		"-signature", sidecarPath, "-trusted-keys", directoryPath,
		"-trusted-key", "publisher.dir="+key)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("the same pair from both sources must be refused: %s", raw)
	}
	if !containsStr(string(raw), "readable one way") {
		t.Fatalf("the refusal must name the one-way readability: %s", raw)
	}
}

func containsStr(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle || len(needle) == 0 || indexOfStr(haystack, needle) >= 0)
}

func indexOfStr(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
