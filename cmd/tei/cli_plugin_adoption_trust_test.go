package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/plugin"
)

// signedIncoming signs package bytes for adoption, conformance, and switch CLI
// tests; the signature observations remain owned by those package commands.
func signedIncoming(t *testing.T, root, packagePath string) (sidecarPath, key string) {
	t.Helper()
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.plan.cli", priv, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	sidecarPath = filepath.Join(root, "incoming.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	return sidecarPath, hex.EncodeToString(pub)
}

func writeRevocations(t *testing.T, path string, keys ...string) string {
	t.Helper()
	list := plugin.PluginRevocationList{SchemaVersion: plugin.RevocationListSchemaVersion, FormatVersion: plugin.RevocationListFormatVersion}
	for _, key := range keys {
		list.Entries = append(list.Entries, plugin.RevocationEntry{PublicKey: key, RevokedAt: "2026-12-11T00:00:00Z"})
	}
	raw, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeTrustDirectory(t *testing.T, path string, keys ...string) string {
	t.Helper()
	dir := plugin.PluginTrustDirectory{SchemaVersion: plugin.TrustDirectorySchemaVersion, FormatVersion: plugin.TrustDirectoryFormatVersion}
	for _, key := range keys {
		dir.Entries = append(dir.Entries, plugin.TrustDirectoryEntry{Publisher: "publisher.plan.cli", PublicKey: key, AddedAt: "2026-12-11T00:00:00Z"})
	}
	raw, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runPluginCLI(t *testing.T, binary, repo string, args ...string) (string, int) {
	t.Helper()
	run := exec.Command(binary, args...)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	code := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run: %v: %s", err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

// Adoption, not PluginPlan, owns the package/trust decision. Supplying trust
// material adds verification evidence without changing the adoption blockers.
func TestAdoptionCLICarriesTheTrustAnswerWithoutChangingTheDecision(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	listPath := writeRevocations(t, filepath.Join(root, "revocations.json"), key)
	base, code := runPluginCLI(t, binary, repo, "plugin-package-adoption", "-workspace", root, "-environment", "development", "-package", packagePath)
	if code != 0 {
		t.Fatalf("adoption: code=%d %s", code, base)
	}
	withTrust, code := runPluginCLI(t, binary, repo, "plugin-package-adoption", "-workspace", root, "-environment", "development", "-package", packagePath, "-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("adoption with trust material: code=%d %s", code, withTrust)
	}
	var reports [2]struct {
		Result struct {
			Verification struct {
				Signature map[string]any `json:"signature"`
			} `json:"verification"`
			Adoption struct {
				Blockers []any `json:"blockers"`
			} `json:"adoption"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(base), &reports[0]); err != nil {
		t.Fatalf("base envelope: %v: %s", err, base)
	}
	if err := json.Unmarshal([]byte(withTrust), &reports[1]); err != nil {
		t.Fatalf("trust envelope: %v: %s", err, withTrust)
	}
	if reports[0].Result.Verification.Signature != nil {
		t.Fatalf("no trust input must not answer signature: %s", base)
	}
	if reports[1].Result.Verification.Signature["status"] != "refused" {
		t.Fatalf("revoked signature must be reported in verification: %s", withTrust)
	}
	if len(reports[0].Result.Adoption.Blockers) != len(reports[1].Result.Adoption.Blockers) {
		t.Fatalf("adoption answer changed with trust inputs: %d vs %d", len(reports[0].Result.Adoption.Blockers), len(reports[1].Result.Adoption.Blockers))
	}
}
