package plugin_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"tei/internal/plugin"
)

// directoryFixture materializes one package, signs it, and returns a directory
// supply that vouches for the signing key.
func directoryFixture(t *testing.T) (plugin.SignatureEvidence, []plugin.TrustedPublisherKey, plugin.TrustedPublisherKey) {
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
	sig, err := plugin.SignPluginPackage(raw, "publisher.example", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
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
	entry := plugin.TrustedPublisherKey{
		Publisher: "publisher.example",
		PublicKey: hexKeyOf(pub),
	}
	return evidence, []plugin.TrustedPublisherKey{entry}, entry
}

func hexKeyOf(key ed25519.PublicKey) string {
	return hex.EncodeToString(key)
}

// A directory written canonically reads back deterministically: the same bytes
// always produce the same accepted supply.
func TestTrustDirectoryReadsDeterministically(t *testing.T) {
	_, _, entry := directoryFixture(t)
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries:       []plugin.TrustDirectoryEntry{{Publisher: entry.Publisher, PublicKey: entry.PublicKey, AddedAt: "2026-12-09T12:00:00Z"}},
	}
	raw, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, supplyA := plugin.ReadPluginTrustDirectory(raw)
	second, supplyB := plugin.ReadPluginTrustDirectory(raw)
	if !first.Accepted || !second.Accepted {
		t.Fatalf("the directory must be accepted: %+v %+v", first, second)
	}
	if first.EntryCount != 1 || len(supplyA) != 1 {
		t.Fatalf("one entry expected: %+v", supplyA)
	}
	if supplyA[0] != supplyB[0] {
		t.Fatalf("the same bytes must produce the same supply: %+v %+v", supplyA, supplyB)
	}
}

// A duplicated pair is refused: a ledger readable two ways makes the binding
// answer unverifiable.
func TestTrustDirectoryRefusesADuplicatedEntry(t *testing.T) {
	_, _, entry := directoryFixture(t)
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries: []plugin.TrustDirectoryEntry{
			{Publisher: entry.Publisher, PublicKey: entry.PublicKey},
			{Publisher: entry.Publisher, PublicKey: entry.PublicKey},
		},
	}
	raw, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	evidence, supply := plugin.ReadPluginTrustDirectory(raw)
	if evidence.Accepted {
		t.Fatal("a duplicated entry must be refused")
	}
	if len(supply) != 0 {
		t.Fatalf("a refused directory supplies nothing: %+v", supply)
	}
}

// A malformed key is refused rather than vouched for.
func TestTrustDirectoryRefusesAMalformedKey(t *testing.T) {
	_, _, entry := directoryFixture(t)
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries: []plugin.TrustDirectoryEntry{
			{Publisher: entry.Publisher, PublicKey: "zz-not-hex"},
		},
	}
	raw, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	evidence, _ := plugin.ReadPluginTrustDirectory(raw)
	if evidence.Accepted {
		t.Fatal("a malformed key must be refused")
	}
}

// A foreign schema or format is refused.
func TestTrustDirectoryRefusesForeignSchemaAndFormat(t *testing.T) {
	_, _, entry := directoryFixture(t)
	wrongSchema := plugin.PluginTrustDirectory{
		SchemaVersion: "tei.plugin-trust-directory/other",
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries:       []plugin.TrustDirectoryEntry{{Publisher: entry.Publisher, PublicKey: entry.PublicKey}},
	}
	raw, err := plugin.EncodePluginTrustDirectory(wrongSchema)
	if err != nil {
		t.Fatal(err)
	}
	if evidence, _ := plugin.ReadPluginTrustDirectory(raw); evidence.Accepted {
		t.Fatal("a foreign schema must be refused")
	}
	wrongFormat := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion + 1,
		Entries:       []plugin.TrustDirectoryEntry{{Publisher: entry.Publisher, PublicKey: entry.PublicKey}},
	}
	raw, err = plugin.EncodePluginTrustDirectory(wrongFormat)
	if err != nil {
		t.Fatal(err)
	}
	if evidence, _ := plugin.ReadPluginTrustDirectory(raw); evidence.Accepted {
		t.Fatal("a foreign format must be refused")
	}
}

// Undecodable directory bytes are refused with the document code.
func TestTrustDirectoryRefusesGarbageBytes(t *testing.T) {
	evidence, _ := plugin.ReadPluginTrustDirectory([]byte("not json\n"))
	if evidence.Accepted {
		t.Fatal("garbage bytes must be refused")
	}
}

// The directory supply binds: a signature whose key the directory vouches for
// is bound, with the directory's entry named.
func TestTrustDirectorySupplyBindsTheSignature(t *testing.T) {
	evidence, supply, entry := directoryFixture(t)
	report := plugin.ProjectPublisherKeyBinding(evidence, supply)
	if report.Status != plugin.KeyBindingBound {
		t.Fatalf("the directory supply must bind: %+v", report)
	}
	if report.BoundTo == nil || report.BoundTo.PublicKey != entry.PublicKey {
		t.Fatalf("the bound entry must be named: %+v", report)
	}
	if report.TrustedCount != 1 {
		t.Fatalf("the trusted count must be reported: %+v", report)
	}
}
