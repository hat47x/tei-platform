package plugin_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"tei/internal/plugin"
)

// revocationFixture signs one package and returns the evidence plus the hex
// key, so a test can build a list that does or does not list the key.
func revocationFixture(t *testing.T) (plugin.SignatureEvidence, string) {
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
	sig, err := plugin.SignPluginPackage(raw, "publisher.revoke", priv, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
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
	return evidence, hexEncodeKey(pub)
}

func hexEncodeKey(key ed25519.PublicKey) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(key)*2)
	for _, b := range key {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}

// A key on the revocation list is refused, even though the signature itself
// verified: revocation wins over validity.
func TestRevocationRefusesAListedKey(t *testing.T) {
	evidence, key := revocationFixture(t)
	withdrawn := []plugin.RevocationEntry{{PublicKey: key, Publisher: "publisher.revoke", RevokedAt: "2026-12-10T00:00:00Z"}}
	refused := evidence
	if plugin.ApplyRevocation(&refused, withdrawn) != true {
		t.Fatalf("a listed key must be refused: %+v", refused)
	}
	if refused.Status != plugin.SignatureRefused {
		t.Fatalf("the status must be refused: %+v", refused)
	}
	found := false
	for _, finding := range refused.Findings {
		if finding.Code == "SIGNATURE_KEY_REVOKED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the refusal must name the revocation: %+v", refused.Findings)
	}
}

// A key not on the list is untouched: the list must not over-refuse.
func TestRevocationLeavesAnUnlistedKeyAlone(t *testing.T) {
	evidence, _ := revocationFixture(t)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	withdrawn := []plugin.RevocationEntry{{PublicKey: hexEncodeKey(otherPub)}}
	untouched := evidence
	if plugin.ApplyRevocation(&untouched, withdrawn) != false {
		t.Fatalf("an unlisted key must not be refused: %+v", untouched)
	}
	if untouched.Status != plugin.SignatureVerified {
		t.Fatalf("the verified status must survive: %+v", untouched)
	}
	if len(untouched.Findings) != len(evidence.Findings) {
		t.Fatalf("no finding must be added: %+v", untouched.Findings)
	}
}

// The revocation list read is deterministic and refuses a duplicated key.
func TestRevocationListReadIsDeterministicAndRefusesDuplicates(t *testing.T) {
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries: []plugin.RevocationEntry{
			{PublicKey: strings.Repeat("aa", 32)},
			{PublicKey: strings.Repeat("aa", 32)},
		},
	}
	raw, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	evidence, _ := plugin.ReadPluginRevocationList(raw)
	if evidence.Accepted {
		t.Fatal("a duplicated key must be refused")
	}
	// A well-formed list reads back the same supply on every read.
	ok := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries:       []plugin.RevocationEntry{{PublicKey: strings.Repeat("bb", 32), Publisher: "publisher.revoke"}},
	}
	raw, err = plugin.EncodePluginRevocationList(ok)
	if err != nil {
		t.Fatal(err)
	}
	first, supplyA := plugin.ReadPluginRevocationList(raw)
	second, supplyB := plugin.ReadPluginRevocationList(raw)
	if !first.Accepted || !second.Accepted {
		t.Fatalf("a well-formed list must be accepted: %+v %+v", first, second)
	}
	if supplyA[0] != supplyB[0] {
		t.Fatalf("the same bytes must produce the same withdrawal set: %+v %+v", supplyA, supplyB)
	}
}

// The same key bytes are one key however the hex is spelled (#7155): an
// uppercase list still withdraws it, an uppercase trusted entry still binds it,
// and two spellings are a repeated entry. A key that names no bytes is refused.
func TestPublicKeyIdentityIgnoresHexCase(t *testing.T) {
	evidence, key := revocationFixture(t)
	upper := strings.ToUpper(key)

	refused := evidence
	if !plugin.ApplyRevocation(&refused, []plugin.RevocationEntry{{PublicKey: upper}}) {
		t.Fatalf("an uppercase list entry must withdraw the key: %+v", refused)
	}
	binding := plugin.ProjectPublisherKeyBinding(evidence, []plugin.TrustedPublisherKey{{Publisher: "publisher.revoke", PublicKey: upper}})
	if binding.Status != plugin.KeyBindingBound {
		t.Fatalf("an uppercase trusted entry must bind the key: %+v", binding)
	}

	read := func(keys ...string) plugin.RevocationListEvidence {
		t.Helper()
		list := plugin.PluginRevocationList{
			SchemaVersion: plugin.RevocationListSchemaVersion,
			FormatVersion: plugin.RevocationListFormatVersion,
		}
		for _, k := range keys {
			list.Entries = append(list.Entries, plugin.RevocationEntry{PublicKey: k})
		}
		encoded, err := plugin.EncodePluginRevocationList(list)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := plugin.ReadPluginRevocationList(encoded)
		return got
	}
	for _, tc := range []struct {
		name, code string
		keys       []string
	}{
		{"two spellings", plugin.RevocationListCodeDuplicateEntry, []string{key, upper}},
		{"not a key", plugin.RevocationListCodeBadKey, []string{"zz"}},
		{"short key", plugin.RevocationListCodeBadKey, []string{key[:62]}},
	} {
		got := read(tc.keys...)
		if got.Accepted || len(got.Findings) == 0 || got.Findings[0].Code != tc.code {
			t.Fatalf("%s: want %s, got %+v", tc.name, tc.code, got)
		}
	}
}
