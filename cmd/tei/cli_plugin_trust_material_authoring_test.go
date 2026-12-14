package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// trustMaterialKey returns a fresh ed25519 public key as hex, so a test can name a
// key without writing a key file.
func trustMaterialKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(pub)
}

func runTrustMaterialCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(sharedCLIBinary(t), args...)
	raw, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !asExitCodeForTrustMaterial(err, &exit) {
			t.Fatalf("run %v: %v: %s", args, err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

func asExitCodeForTrustMaterial(err error, target **exec.ExitError) bool {
	exit, ok := err.(*exec.ExitError)
	if ok {
		*target = exit
	}
	return ok
}

// The command writes a canonical trust directory from the caller's claims: the
// consumer hands its own supply to -trusted-keys without writing the canonical
// serialization by hand.
func TestTrustDirectoryCLIWritesACanonicalDocument(t *testing.T) {
	dir := t.TempDir()
	key := trustMaterialKey(t)
	outPath := filepath.Join(dir, "trust-directory.json")
	raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.consumer="+key, "-out", outPath,
		"-added-at", "2026-12-14T00:00:00Z")
	if code != 0 {
		t.Fatalf("write: code=%d %s", code, raw)
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
		Result        struct {
			EntryCount int      `json:"entryCount"`
			Added      []string `json:"added"`
			Written    bool     `json:"written"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("envelope: %v: %s", err, raw)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-trust-directory/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.plugin-trust-directory/v0", envelope.SchemaVersion)
	}
	if !envelope.Result.Written || envelope.Result.EntryCount != 1 {
		t.Fatalf("report: %+v", envelope.Result)
	}

	// The document the command wrote is read by the product's own reader: a
	// consumer hands this file to -trusted-keys. Two answers are checked, so the
	// file is not merely readable but answered.
	pkgPath, signerKeyPath, signerPublicKey := signCLIFixture(t, dir)
	sidecarPath := filepath.Join(dir, "package.sig.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", signerKeyPath, "-out", sidecarPath); code != 0 {
		t.Fatalf("sign the fixture: code=%d %s", code, raw)
	}

	// A directory holding a different key answers unbound — the document is
	// readable and the binding is answered, not refused.
	verifyRaw, verifyCode := runTrustMaterialCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath, "-trusted-keys", outPath)
	if verifyCode != 0 {
		t.Fatalf("verify with a non-matching directory: code=%d %s", verifyCode, verifyRaw)
	}
	binding := decodeVerifyEnvelope(t, verifyRaw)["signature"].(map[string]any)["keyBinding"].(map[string]any)
	if binding["status"] != "unbound" {
		t.Fatalf("a directory holding another key must answer unbound: %s", verifyRaw)
	}

	// A directory holding the signer's own key answers bound.
	matching := filepath.Join(dir, "matching-directory.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.author="+signerPublicKey, "-out", matching); code != 0 {
		t.Fatalf("write the matching directory: code=%d %s", code, raw)
	}
	boundRaw, boundCode := runTrustMaterialCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath, "-trusted-keys", matching)
	if boundCode != 0 {
		t.Fatalf("verify with the matching directory: code=%d %s", boundCode, boundRaw)
	}
	bound := decodeVerifyEnvelope(t, boundRaw)["signature"].(map[string]any)["keyBinding"].(map[string]any)
	if bound["status"] != "bound" {
		t.Fatalf("the command's own directory must bind the signer: %s", boundRaw)
	}
}

// A pair already in the directory is refused: adding it again would make the
// caller's intent readable two ways.
func TestTrustDirectoryCLIRefusesAnExistingPair(t *testing.T) {
	dir := t.TempDir()
	key := trustMaterialKey(t)
	first := filepath.Join(dir, "first.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.consumer="+key, "-out", first); code != 0 {
		t.Fatalf("first write: code=%d %s", code, raw)
	}
	second := filepath.Join(dir, "second.json")
	raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-from", first, "-entry", "publisher.consumer="+key, "-out", second)
	if code != 2 {
		t.Fatalf("an existing pair must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "already in the trust directory") {
		t.Fatalf("the refusal must name the pair: %s", raw)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatalf("a refused run must not write: %v", err)
	}
}

// A hand-written, pretty-printed directory is refused by the product's reader —
// that refusal is why this command exists — and the command's own output is
// accepted instead.
func TestTrustDirectoryCLIReplacesTheHandWrittenTrap(t *testing.T) {
	dir := t.TempDir()
	key := trustMaterialKey(t)
	pretty := filepath.Join(dir, "pretty.json")
	handWritten := "{\n  \"schemaVersion\": \"tei.plugin-trust-directory/v0\",\n  \"formatVersion\": 1,\n  \"entries\": [\n    {\"publisher\": \"publisher.consumer\", \"publicKey\": \"" + key + "\", \"addedAt\": \"2026-12-14T00:00:00Z\"}\n  ]\n}\n"
	if err := os.WriteFile(pretty, []byte(handWritten), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, code := runTrustMaterialCLI(t, "plugin-trust-directory", "-from", pretty,
		"-out", filepath.Join(dir, "carried.json"))
	if code != 2 {
		t.Fatalf("a non-canonical directory must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "TRUST_DIRECTORY_NOT_CANONICAL") {
		t.Fatalf("the refusal must name the canonicality: %s", raw)
	}
	// The same claim, produced by the command, is accepted and can be carried
	// forward.
	outPath := filepath.Join(dir, "canonical.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.consumer="+key, "-out", outPath,
		"-added-at", "2026-12-14T00:00:00Z"); code != 0 {
		t.Fatalf("canonical write: code=%d %s", code, raw)
	}
	if raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-from", outPath, "-entry", "publisher.other="+trustMaterialKey(t),
		"-out", filepath.Join(dir, "grown.json")); code != 0 {
		t.Fatalf("carrying the canonical directory forward: code=%d %s", code, raw)
	}
}

// The revocation list command writes a canonical list, accepts both key
// spellings, and refuses a duplicated key.
func TestRevocationListCLIWritesACanonicalDocument(t *testing.T) {
	dir := t.TempDir()
	first := trustMaterialKey(t)
	second := trustMaterialKey(t)
	outPath := filepath.Join(dir, "revocations.json")
	raw, code := runTrustMaterialCLI(t, "plugin-revocation-list",
		"-revoked-key", first,
		"-revoked-key", "publisher.consumer="+second,
		"-out", outPath, "-revoked-at", "2026-12-14T00:00:00Z")
	if code != 0 {
		t.Fatalf("write: code=%d %s", code, raw)
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
		Result        struct {
			EntryCount int      `json:"entryCount"`
			Added      []string `json:"added"`
			Written    bool     `json:"written"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("envelope: %v: %s", err, raw)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-revocation-list/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.plugin-revocation-list/v0", envelope.SchemaVersion)
	}
	if !envelope.Result.Written || envelope.Result.EntryCount != 2 || len(envelope.Result.Added) != 2 {
		t.Fatalf("report: %+v", envelope.Result)
	}

	// A key already on the list is refused.
	raw, code = runTrustMaterialCLI(t, "plugin-revocation-list",
		"-from", outPath, "-revoked-key", first, "-out", filepath.Join(dir, "again.json"))
	if code != 2 {
		t.Fatalf("a duplicated key must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "already in the revocation list") {
		t.Fatalf("the refusal must name the key: %s", raw)
	}

	// A malformed key is refused with what was expected.
	raw, code = runTrustMaterialCLI(t, "plugin-revocation-list",
		"-revoked-key", "zz", "-out", filepath.Join(dir, "bad.json"))
	if code != 2 {
		t.Fatalf("a malformed key must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "32-byte hex encoded ed25519 public key") {
		t.Fatalf("the refusal must name what was expected: %s", raw)
	}
}

// The written list is consumed by the signature check: a listed key refuses the
// signature, which is the whole reason a consumer builds one.
func TestRevocationListCLIDocumentRefusesAListedSignature(t *testing.T) {
	dir := t.TempDir()
	pkgPath, keyPath, publicKey := signCLIFixture(t, dir)
	sidecarPath := filepath.Join(dir, "package.sig.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", keyPath, "-out", sidecarPath); code != 0 {
		t.Fatalf("sign the fixture: code=%d %s", code, raw)
	}
	// Before: the signature verifies without a list.
	before, code := runTrustMaterialCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath)
	if code != 0 {
		t.Fatalf("verify without a list: code=%d %s", code, before)
	}
	if decodeVerifyEnvelope(t, before)["signature"].(map[string]any)["status"] != "verified" {
		t.Fatalf("the fixture must verify: %s", before)
	}
	// The consumer withdraws the signer's key with the command, and the same
	// signature is refused.
	listPath := filepath.Join(dir, "revocations.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-revocation-list",
		"-revoked-key", publicKey, "-out", listPath); code != 0 {
		t.Fatalf("write the list: code=%d %s", code, raw)
	}
	after, code := runTrustMaterialCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("a refusal is a completed observation: code=%d %s", code, after)
	}
	if decodeVerifyEnvelope(t, after)["signature"].(map[string]any)["status"] != "refused" {
		t.Fatalf("the written list must refuse the listed key: %s", after)
	}
}

// An existing file is not replaced: a consumer may already hand the previous
// document to another command.
func TestTrustMaterialCLIRefusesToReplaceAnExistingDocument(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "trust-directory.json")
	if raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.consumer="+trustMaterialKey(t), "-out", outPath); code != 0 {
		t.Fatalf("first write: code=%d %s", code, raw)
	}
	raw, code := runTrustMaterialCLI(t, "plugin-trust-directory",
		"-entry", "publisher.other="+trustMaterialKey(t), "-out", outPath)
	if code != 2 {
		t.Fatalf("a second write must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "refusing to write") {
		t.Fatalf("the refusal must name the existing file: %s", raw)
	}
}
