package threeelement

import (
	"strings"
	"testing"
)

// #6295: DiffModels compared every element and no header. A model whose name,
// description or effect changed produced an empty diff, so the report said
// "nothing changed" about a document whose header had changed. These
// expectations are written from the header fields, not from the diff output.

// A renamed model is a change.
func TestDiffReportsAModelNameChange(t *testing.T) {
	before := NewThreeElementModel("m", "Original name")
	after := NewThreeElementModel("m", "Renamed")

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 {
		t.Fatalf("name change produced %d changes: %+v", len(diff.Changed), diff.Changed)
	}
	entry := diff.Changed[0]
	if entry.Category != "model" || entry.ID != "name" {
		t.Fatalf("entry = %+v, want category model / id name", entry)
	}
	if !strings.Contains(entry.Detail, "Original name") || !strings.Contains(entry.Detail, "Renamed") {
		t.Fatalf("detail does not name the change: %+v", entry)
	}
}

// A changed model description is a change.
func TestDiffReportsAModelDescriptionChange(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.Description = "first description"
	after := NewThreeElementModel("m", "Same")
	after.Description = "second description"

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || diff.Changed[0].ID != "description" {
		t.Fatalf("description change = %+v", diff.Changed)
	}
}

// A changed effect is a change.
func TestDiffReportsAModelEffectChange(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	after := NewThreeElementModel("m", "Same")
	after.Effect = "write-allowed"

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || diff.Changed[0].ID != "effect" {
		t.Fatalf("effect change = %+v", diff.Changed)
	}
	if !strings.Contains(diff.Changed[0].Detail, "write-allowed") {
		t.Fatalf("detail does not name the new effect: %+v", diff.Changed[0])
	}
}

// A model compared with itself still reports nothing. The header comparison must
// not turn every comparison into a change.
func TestDiffOfTheSameHeaderStaysEmpty(t *testing.T) {
	model := NewThreeElementModel("m", "Same")
	model.Description = "same description"
	diff := DiffModels(model, model)
	if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 0 {
		t.Fatalf("self-comparison reported changes: %+v", diff)
	}
}

// Every header field the comparison covers is a field ModelFingerprint hashes, so
// a diff that reports a header change and a fingerprint that stays the same
// cannot disagree. AuthorityLimits is deliberately out of both: it describes
// authority, not document content.
func TestDiffHeaderSetMatchesTheFingerprintContent(t *testing.T) {
	base := NewThreeElementModel("m", "Same")
	renamed := NewThreeElementModel("m", "Other")
	if ModelFingerprint(base) == ModelFingerprint(renamed) {
		t.Fatalf("a renamed model has the same fingerprint, so the claim does not hold")
	}
	if len(DiffModels(base, renamed).Changed) == 0 {
		t.Fatalf("a renamed model produced an empty diff")
	}

	// AuthorityLimits is outside the fingerprint content, so it stays outside the
	// diff: changing it is a change of stated authority, not of document content.
	limited := NewThreeElementModel("m", "Same")
	limited.AuthorityLimits = []string{"only-this"}
	if ModelFingerprint(base) != ModelFingerprint(limited) {
		t.Fatalf("AuthorityLimits is inside the fingerprint, so this test's premise is wrong")
	}
	if len(DiffModels(base, limited).Changed) != 0 {
		t.Fatalf("a model-level AuthorityLimits change was reported as a content change: %+v", DiffModels(base, limited).Changed)
	}
}

// The element-level comparison is untouched: a data rename still produces its
// own entry, with the element category rather than the model category.
func TestElementChangesKeepTheirOwnCategory(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	after := NewThreeElementModel("m", "Same")
	after.DataElements = []DataElement{{ID: "order", Name: "Purchase"}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || diff.Changed[0].Category != "data" {
		t.Fatalf("element change = %+v", diff.Changed)
	}
}
