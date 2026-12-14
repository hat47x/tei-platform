package externalcall

import "testing"

// TestSchemaVersionLiterals pins the strings other tools match on. A test that
// only compared SchemaVersion with itself would pass after an accidental rename,
// so each literal is written here.
func TestSchemaVersionLiterals(t *testing.T) {
	if SchemaVersion != "tei.external-call/v0" {
		t.Fatalf("SchemaVersion = %q", SchemaVersion)
	}
	if BindingSchemaVersion != "tei.external-binding/v0" {
		t.Fatalf("BindingSchemaVersion = %q", BindingSchemaVersion)
	}
	if JournalSchemaVersion != "tei.external-call-journal/v0" {
		t.Fatalf("JournalSchemaVersion = %q", JournalSchemaVersion)
	}
}

func TestConformanceStatusVocabularyIsClosed(t *testing.T) {
	if Conforms != "conforms" || Nonconforming != "nonconforming" || NotChecked != "not-checked" {
		t.Fatalf("conformance vocabulary changed: %q %q %q", Conforms, Nonconforming, NotChecked)
	}
}
