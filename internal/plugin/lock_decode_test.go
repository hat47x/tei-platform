package plugin_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"tei/internal/plugin"
)

// canonicalLockJSON is written by hand in the canonical form LockSHA256
// documents: Lock fields in declaration order, no whitespace. Its SHA-256 is
// the Expected for every spelling of the same lock below.
const canonicalLockJSON = `{"formatVersion":4,"environments":[{"environment":"development","plugins":[{"id":"tei.a","version":"1.0.0","fingerprint":"aa"},{"id":"tei.b","version":"2.0.0","fingerprint":"bb","artifactDigest":"sha256:cc"}]},{"environment":"empty","plugins":[]}],"generators":[{"id":"sample.generator","version":"1.0.0","sourceDigest":"sha256:0000000000000000000000000000000000000000000000000000000000000001"}],"generationInputs":[{"kind":"target-contract","id":"sample","version":"1","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000002"}]}`

func expectedCanonicalDigest() string {
	sum := sha256.Sum256([]byte(canonicalLockJSON))
	return hex.EncodeToString(sum[:])
}

// Reordered keys at every level, extra whitespace, an absent empty plugin
// list, and the plugin-lock envelope all describe the lock above.
const reorderedLockJSON = `{
  "generationInputs": [{"digest": "sha256:0000000000000000000000000000000000000000000000000000000000000002", "version": "1", "id": "sample", "kind": "target-contract"}],
  "environments": [
    {"plugins": [
      {"fingerprint": "aa", "version": "1.0.0", "id": "tei.a"},
      {"artifactDigest": "sha256:cc", "fingerprint": "bb", "id": "tei.b", "version": "2.0.0"}
    ], "environment": "development"},
    {"environment": "empty"}
  ],
  "generators": [{"sourceDigest": "sha256:0000000000000000000000000000000000000000000000000000000000000001", "version": "1.0.0", "id": "sample.generator"}],
  "formatVersion": 4
}
`

func TestLockSHA256IgnoresKeyOrderWhitespaceAndEnvelope(t *testing.T) {
	want := expectedCanonicalDigest()
	for _, tc := range []struct{ name, raw string }{
		{"canonical bare", canonicalLockJSON},
		{"reordered bare", reorderedLockJSON},
		{"canonical envelope", `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"result":` + canonicalLockJSON + `}`},
		{"reordered envelope with mode and workspace", `{"result":` + reorderedLockJSON + `,"workspace":{"id":"w"},"mode":"environment","ok":true,"schemaVersion":"tei.cli.plugin-lock/v0"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lock, err := plugin.DecodeLock([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			got, err := plugin.LockSHA256(lock)
			if err != nil || got != want {
				t.Fatalf("digest=%s, %v want %s", got, err, want)
			}
		})
	}
}

func TestLockSHA256SeesPinnedChanges(t *testing.T) {
	want := expectedCanonicalDigest()
	for _, tc := range []struct{ name, from, to string }{
		{"fingerprint", `"fingerprint":"aa"`, `"fingerprint":"ab"`},
		{"generator digest", `0000000000000000000000000000000000000000000000000000000000000001`, `0000000000000000000000000000000000000000000000000000000000000003`},
		// Plugin order is part of what ResolveEnvironmentWithLock compares.
		{"plugin order", `{"id":"tei.a","version":"1.0.0","fingerprint":"aa"},{"id":"tei.b","version":"2.0.0","fingerprint":"bb","artifactDigest":"sha256:cc"}`, `{"id":"tei.b","version":"2.0.0","fingerprint":"bb","artifactDigest":"sha256:cc"},{"id":"tei.a","version":"1.0.0","fingerprint":"aa"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(canonicalLockJSON, tc.from, tc.to, 1)
			if changed == canonicalLockJSON {
				t.Fatal("test edit did not apply")
			}
			lock, err := plugin.DecodeLock([]byte(changed))
			if err != nil {
				t.Fatal(err)
			}
			got, err := plugin.LockSHA256(lock)
			if err != nil || got == want {
				t.Fatalf("changed lock kept digest %s (%v)", got, err)
			}
		})
	}
}

func TestDecodeLockRefusesUnknownTopLevelField(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"future field", `{"formatVersion":2,"environments":[],"future":{"flag":true}}`, `unknown top-level field "future"`},
		// A misspelt pin list must not leave a format 4 lock without its pins.
		{"misspelt generators", `{"formatVersion":4,"environments":[],"generator":[]}`, `unknown top-level field "generator"`},
		{"inside envelope", `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"result":{"formatVersion":3,"environments":[],"extra":1}}`, `unknown top-level field "extra"`},
		{"two spellings", `{"formatVersion":2,"environments":[],"Environments":[]}`, `twice`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := plugin.DecodeLock([]byte(tc.raw))
			if err == nil || !plugin.IsInvalidLock(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an invalid lock naming %q", err, tc.want)
			}
		})
	}
	// An unsupported format keeps the format message rather than a field one.
	lock, err := plugin.DecodeLock([]byte(`{"notALock":true}`))
	if err != nil {
		t.Fatalf("unsupported format is reported by validation, not decoding: %v", err)
	}
	if _, err := plugin.LockSHA256(lock); !plugin.IsInvalidLock(err) || !strings.Contains(err.Error(), "unsupported plugin lock format 0") {
		t.Fatalf("got %v", err)
	}
}

func TestDecodeLockRefusesUnsuccessfulEnvelope(t *testing.T) {
	for _, raw := range []string{
		`{"schemaVersion":"tei.cli.plugin-lock/v0","ok":false,"result":` + canonicalLockJSON + `}`,
		`{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"error":{"code":"X"},"result":` + canonicalLockJSON + `}`,
		`{"schemaVersion":"tei.cli.other/v0","ok":true,"result":` + canonicalLockJSON + `}`,
		`{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"result":null}`,
	} {
		if _, err := plugin.DecodeLock([]byte(raw)); err == nil {
			t.Fatalf("unsuccessful envelope was accepted: %s", raw)
		}
	}
}
