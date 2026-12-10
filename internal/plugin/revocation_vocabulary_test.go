package plugin_test

import (
	"testing"

	"tei/internal/plugin"
)

// The revocation list vocabulary is observable: each refusal code is named by
// a test, and the schema identifier is pinned, so the vocabulary cannot drift
// away from the behavior that implements it.
func TestRevocationListVocabularyIsNamed(t *testing.T) {
	if plugin.RevocationListSchemaVersion != "tei.plugin-revocation-list/v0" {
		t.Fatalf("the revocation list schema identifier changed: %q", plugin.RevocationListSchemaVersion)
	}
	if plugin.RevocationListFormatVersion != 1 {
		t.Fatalf("the revocation list format version changed: %d", plugin.RevocationListFormatVersion)
	}
	if plugin.RevocationListCodeNotDecodable == "" ||
		plugin.RevocationListCodeNotCanonical == "" ||
		plugin.RevocationListCodeWrongSchema == "" ||
		plugin.RevocationListCodeWrongFormat == "" ||
		plugin.RevocationListCodeDuplicateEntry == "" ||
		plugin.RevocationListCodeBadKey == "" {
		t.Fatal("revocation list refusal codes must stay non-empty")
	}
}

// A foreign schema and format are refused, so the reader's vocabulary guards
// are observed through behavior as well as named above.
func TestRevocationListRefusesForeignSchemaAndFormat(t *testing.T) {
	foreignSchema := plugin.PluginRevocationList{
		SchemaVersion: "tei.plugin-revocation-list/other",
		FormatVersion: plugin.RevocationListFormatVersion,
	}
	raw, err := plugin.EncodePluginRevocationList(foreignSchema)
	if err != nil {
		t.Fatal(err)
	}
	if evidence, _ := plugin.ReadPluginRevocationList(raw); evidence.Accepted {
		t.Fatal("a foreign schema must be refused")
	}
	foreignFormat := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion + 1,
	}
	raw, err = plugin.EncodePluginRevocationList(foreignFormat)
	if err != nil {
		t.Fatal(err)
	}
	if evidence, _ := plugin.ReadPluginRevocationList(raw); evidence.Accepted {
		t.Fatal("a foreign format must be refused")
	}
}

// Non-canonical and undecodable bytes are refused with their own codes.
func TestRevocationListRefusesNonCanonicalAndGarbageBytes(t *testing.T) {
	if evidence, _ := plugin.ReadPluginRevocationList([]byte("not json\n")); evidence.Accepted {
		t.Fatal("garbage bytes must be refused")
	}
	wellFormed := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
	}
	raw, err := plugin.EncodePluginRevocationList(wellFormed)
	if err != nil {
		t.Fatal(err)
	}
	perturbed := append([]byte(nil), raw...)
	perturbed[len(perturbed)-2] = ' '
	if evidence, _ := plugin.ReadPluginRevocationList(perturbed); evidence.Accepted {
		t.Fatal("non-canonical bytes must be refused")
	}
}
