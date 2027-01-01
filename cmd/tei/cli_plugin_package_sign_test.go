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

// signCLIFixture materializes one canonical SB-1 package and writes a signing
// key file. It returns the package, the key file, and the public key, so a test
// can tell which key a sidecar names.
func signCLIFixture(t *testing.T, dir string) (pkgPath, keyPath, publicKey string) {
	t.Helper()
	example := filepath.Join("..", "..", "examples", "first-plugin")
	pkgPath = filepath.Join(dir, "package.sb1")
	run := exec.Command(sharedCLIBinary(t), "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", pkgPath)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("materialize: %v: %s", err, out)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyPath = filepath.Join(dir, "signing-key.txt")
	if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return pkgPath, keyPath, hex.EncodeToString(pub)
}

func runSignCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(sharedCLIBinary(t), args...)
	raw, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !asExitCode(err, &exit) {
			t.Fatalf("run %v: %v: %s", args, err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

func asExitCode(err error, target **exec.ExitError) bool {
	exit, ok := err.(*exec.ExitError)
	if ok {
		*target = exit
	}
	return ok
}

// The author signs with their own key, and the sidecar the command wrote is
// exactly what the consumer's -signature reads: one loop, one vocabulary.
func TestSignCLIProducesASidecarTheVerifierReads(t *testing.T) {
	dir := t.TempDir()
	pkgPath, keyPath, _ := signCLIFixture(t, dir)
	sidecarPath := filepath.Join(dir, "package.sig.json")

	raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", keyPath, "-out", sidecarPath,
		"-signed-at", "2026-12-13T00:00:00Z")
	if code != 0 {
		t.Fatalf("sign: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	// The command advertises a schemaVersion, so a test asserts the one it emits.
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("the response is not one envelope: %v: %s", err, raw)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-package-sign/v0" {
		t.Fatalf("the response advertises %q, want tei.cli.plugin-package-sign/v0", envelope.SchemaVersion)
	}
	if result["publisher"] != "publisher.author" {
		t.Fatalf("the publisher must be reported: %s", raw)
	}
	if result["written"] != true {
		t.Fatalf("the sidecar must be reported as written: %s", raw)
	}
	if result["signedAt"] != "2026-12-13T00:00:00Z" {
		t.Fatalf("the supplied -signed-at must be recorded: %s", raw)
	}
	if result["publicKeyFingerprint"] == "" {
		t.Fatalf("the public key fingerprint must be reported: %s", raw)
	}
	// The private key never appears in the response.
	keyBytes, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	privateHex := strings.TrimSpace(string(keyBytes))
	if strings.Contains(raw, privateHex) {
		t.Fatalf("the response carries the private key: %s", raw)
	}

	// The consumer reads the same file with the same CLI.
	verifyRaw, verifyCode := runSignCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath)
	if verifyCode != 0 {
		t.Fatalf("verify: code=%d %s", verifyCode, verifyRaw)
	}
	verified := decodeVerifyEnvelope(t, verifyRaw)
	signature, ok := verified["signature"].(map[string]any)
	if !ok {
		t.Fatalf("the signature field is missing: %s", verifyRaw)
	}
	if signature["status"] != "verified" {
		t.Fatalf("the author's sidecar must verify: %s", verifyRaw)
	}
	if signature["publisher"] != "publisher.author" {
		t.Fatalf("the verified publisher must be the author's: %s", verifyRaw)
	}
}

// With the author's key in the consumer's trust set, the same sidecar binds: the
// author's claim becomes a fact the consumer vouches for, in the consumer's own
// supply.
func TestSignCLISidecarBindsAgainstTheConsumerTrustDirectory(t *testing.T) {
	dir := t.TempDir()
	pkgPath, keyPath, publicKey := signCLIFixture(t, dir)
	sidecarPath := filepath.Join(dir, "package.sig.json")
	if raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", keyPath, "-out", sidecarPath); code != 0 {
		t.Fatalf("sign: code=%d %s", code, raw)
	}
	directoryPath := filepath.Join(dir, "trust-directory.json")
	directory := `{"schemaVersion":"tei.plugin-trust-directory/v0","formatVersion":1,"entries":[{"publisher":"publisher.author","publicKey":"` + publicKey + `","addedAt":"2026-12-13T00:00:00Z"}]}` + "\n"
	if err := os.WriteFile(directoryPath, []byte(directory), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, code := runSignCLI(t, "plugin-package-verify",
		"-package", pkgPath, "-signature", sidecarPath, "-trusted-keys", directoryPath)
	if code != 0 {
		t.Fatalf("verify with the directory: code=%d %s", code, raw)
	}
	verified := decodeVerifyEnvelope(t, raw)
	signature := verified["signature"].(map[string]any)
	binding, ok := signature["keyBinding"].(map[string]any)
	if !ok {
		t.Fatalf("the keyBinding field is missing: %s", raw)
	}
	if binding["status"] != "bound" {
		t.Fatalf("the author's key must bind in the consumer's supply: %s", raw)
	}
}

// Signing refuses bytes the verifier refuses: a sidecar for a package nothing
// accepts would mislead the consumer.
func TestSignCLIRefusesANonCanonicalPackage(t *testing.T) {
	dir := t.TempDir()
	_, keyPath, _ := signCLIFixture(t, dir)
	broken := filepath.Join(dir, "broken.sb1")
	if err := os.WriteFile(broken, []byte("not a package"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "broken.sig.json")
	raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", broken, "-publisher", "publisher.author",
		"-key", keyPath, "-out", outPath)
	if code != 2 {
		t.Fatalf("a non-canonical package must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "INVALID_ARGUMENT") {
		t.Fatalf("the refusal must be an input problem: %s", raw)
	}
	// Nothing was written: there is no sidecar for a package that was refused.
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("a refused package must not produce a sidecar: %v", err)
	}
}

// A key of the wrong length is refused rather than coerced: a mis-read key would
// sign with a key the author does not hold.
func TestSignCLIRefusesAKeyOfTheWrongLength(t *testing.T) {
	dir := t.TempDir()
	pkgPath, _, _ := signCLIFixture(t, dir)
	shortKey := filepath.Join(dir, "short-key.txt")
	if err := os.WriteFile(shortKey, []byte("00\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", shortKey, "-out", filepath.Join(dir, "x.sig.json"))
	if code != 2 {
		t.Fatalf("a wrong-length key must be refused: code=%d %s", code, raw)
	}
	if !strings.Contains(raw, "32-byte seed") {
		t.Fatalf("the refusal must name what was expected: %s", raw)
	}
}

// An existing sidecar is not replaced: a consumer may already hold a copy, and
// silently swapping it would change what that copy refers to.
func TestSignCLIRefusesToReplaceAnExistingSidecar(t *testing.T) {
	dir := t.TempDir()
	pkgPath, keyPath, _ := signCLIFixture(t, dir)
	sidecarPath := filepath.Join(dir, "package.sig.json")
	if raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", keyPath, "-out", sidecarPath); code != 0 {
		t.Fatalf("first sign: code=%d %s", code, raw)
	}
	before, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.other",
		"-key", keyPath, "-out", sidecarPath)
	if code != 2 {
		t.Fatalf("a second sign must be refused: code=%d %s", code, raw)
	}
	after, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("the existing sidecar was replaced: %s", raw)
	}
}

// Both accepted key encodings sign the same way: the 32-byte seed and the
// 64-byte private key are the same key.
func TestSignCLIAcceptsBothKeyEncodings(t *testing.T) {
	dir := t.TempDir()
	pkgPath, seedKey, publicKey := signCLIFixture(t, dir)
	seedBytes, err := os.ReadFile(seedKey)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(seedBytes)))
	if err != nil {
		t.Fatal(err)
	}
	fullKey := filepath.Join(dir, "full-key.txt")
	private := ed25519.NewKeyFromSeed(seed)
	if err := os.WriteFile(fullKey, []byte(hex.EncodeToString(private)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sidecarPath := filepath.Join(dir, "full.sig.json")
	raw, code := runSignCLI(t, "plugin-package-sign",
		"-package", pkgPath, "-publisher", "publisher.author",
		"-key", fullKey, "-out", sidecarPath)
	if code != 0 {
		t.Fatalf("a 64-byte key must sign: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	// The same key produces the same public key fingerprint, so both encodings
	// name one key rather than two.
	if result["publicKeyFingerprint"] == "" {
		t.Fatalf("the fingerprint must be reported: %s", raw)
	}
	sidecarBytes, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	var sidecar struct {
		PublicKey string `json:"publicKey"`
	}
	if err := json.Unmarshal(sidecarBytes, &sidecar); err != nil {
		t.Fatal(err)
	}
	if sidecar.PublicKey != publicKey {
		t.Fatalf("the 64-byte key must be the same key as the seed: %s vs %s", sidecar.PublicKey, publicKey)
	}
}

// Sidecar authoring must not silently select a later scalar value. Omission of
// signed-at still records now; explicitly supplying an empty timestamp does not.
func TestSignCLIRefusesAmbiguousAuthoringArguments(t *testing.T) {
	dir := t.TempDir()
	pkg, key, _ := signCLIFixture(t, dir)
	other := t.TempDir()
	otherPkg, otherKey, _ := signCLIFixture(t, other)
	out := filepath.Join(dir, "refused.sig.json")
	otherOut := filepath.Join(other, "refused.sig.json")
	const timestamp = "2026-12-13T00:00:00Z"
	base := []string{"plugin-package-sign", "-package", pkg, "-publisher", "publisher.author",
		"-key", key, "-out", out, "-signed-at", timestamp}
	for _, tc := range []struct{ name, same, different string }{
		{"package", pkg, otherPkg},
		{"publisher", "publisher.author", "publisher.other"},
		{"key", key, otherKey},
		{"out", out, otherOut},
		{"signed-at", timestamp, "2026-12-14T00:00:00Z"},
	} {
		for _, variant := range []struct{ label, value string }{{"same", tc.same}, {"different", tc.different}} {
			t.Run(tc.name+"/"+variant.label, func(t *testing.T) {
				args := append(append([]string(nil), base...), "-"+tc.name+"="+variant.value)
				raw, code := runSignCLI(t, args...)
				if code != 2 || !strings.Contains(raw, "INVALID_ARGUMENT") || !strings.Contains(raw, "-"+tc.name+" was given more than once") {
					t.Fatalf("ambiguous input must be refused before signing: code=%d %s", code, raw)
				}
				for _, path := range []string{out, otherOut} {
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Fatalf("refused input produced a sidecar: %v", err)
					}
				}
			})
		}
	}
	t.Run("explicitly empty signed-at", func(t *testing.T) {
		args := append(append([]string(nil), base[:len(base)-2]...), "-signed-at=")
		raw, code := runSignCLI(t, args...)
		if code != 2 || !strings.Contains(raw, "INVALID_ARGUMENT") || !strings.Contains(raw, "-signed-at must not be an empty string") {
			t.Fatalf("an empty timestamp is not omission: code=%d %s", code, raw)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("refused timestamp produced a sidecar: %v", err)
		}
	})
}
