package plugin_test

import (
	"testing"

	"tei/internal/plugin"
)

// The trust-directory vocabulary is observable: each refusal code is named by
// a test, and the schema identifier is pinned, so the vocabulary cannot drift
// away from the behavior that implements it.
func TestTrustDirectoryRefusalsCoverTheVocabulary(t *testing.T) {
	if plugin.TrustDirectoryCodeNotDecodable == "" ||
		plugin.TrustDirectoryCodeNotCanonical == "" ||
		plugin.TrustDirectoryCodeWrongSchema == "" ||
		plugin.TrustDirectoryCodeWrongFormat == "" ||
		plugin.TrustDirectoryCodeDuplicateEntry == "" ||
		plugin.TrustDirectoryCodeBadKey == "" {
		t.Fatal("trust directory refusal codes must stay non-empty")
	}
	// The schema identifier is part of the profile's contract.
	if plugin.TrustDirectorySchemaVersion != "tei.plugin-trust-directory/v0" {
		t.Fatalf("the trust directory schema identifier changed: %q", plugin.TrustDirectorySchemaVersion)
	}
	if plugin.TrustDirectoryFormatVersion != 1 {
		t.Fatalf("the trust directory format version changed: %d", plugin.TrustDirectoryFormatVersion)
	}
}
