package threeelement

import (
	"encoding/json"
	"testing"
)

// gapFixture is a model where one function-to-data reference exists and the CRUD
// cell covering it can be varied, so each expectation below is written from the
// declarations rather than from the projection's output.
func gapFixture() ThreeElementModel {
	model := NewThreeElementModel("gap-fixture", "CRUD gap fixture")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order"},
		{ID: "customer", Name: "Customer"},
	}
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Name: "Submit"},
		{ID: "browse", Name: "Browse"},
	}
	model.CrossReferences = []CrossReference{
		{ID: "submit-order", Kind: "function-to-data",
			FromID: "submit", FromKind: "function", ToID: "order", ToKind: "data"},
		{ID: "browse-customer", Kind: "function-to-data",
			FromID: "browse", FromKind: "function", ToID: "customer", ToKind: "data"},
	}
	return model
}

// A declared function-to-data reference with no CRUD cell at all is a gap whose
// Missing value is the whole cell, not one operation. "Nothing is declared" and
// "one operation is missing" are different findings and a caller acts on them
// differently.
func TestCRUDGapsReportAMissingCell(t *testing.T) {
	gaps := GenerateCRUDGaps(gapFixture())
	if len(gaps) != 2 {
		t.Fatalf("gaps=%+v, want one per uncovered reference", gaps)
	}
	for _, gap := range gaps {
		if gap.Missing != "CRUD" {
			t.Fatalf("a cell with no definition must report Missing=CRUD: %+v", gap)
		}
		if gap.Message == "" {
			t.Fatalf("a gap must explain which reference implies it: %+v", gap)
		}
	}
	// Sorted by function then data, so the order does not depend on declaration
	// order in the model.
	if gaps[0].FunctionID != "browse" || gaps[1].FunctionID != "submit" {
		t.Fatalf("gaps are not in a deterministic order: %+v", gaps)
	}
}

// A CRUD definition that exists but declares no read cannot cover a
// function-to-data reference. This is the case the implementation used to compute
// and then discard (`_ = missing`), so a cell with read:false was reported as
// covered.
func TestCRUDGapsReportACellThatDeclaresNoRead(t *testing.T) {
	model := gapFixture()
	// Cover both references, but leave the submit cell without a read.
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "crud-submit-order", FunctionID: "submit", DataID: "order",
			Read: false, Source: "declared"},
		{ID: "crud-browse-customer", FunctionID: "browse", DataID: "customer",
			Read: true, Source: "declared"},
	}
	gaps := GenerateCRUDGaps(model)
	if len(gaps) != 1 {
		t.Fatalf("gaps=%+v, want only the cell that declares no read", gaps)
	}
	gap := gaps[0]
	if gap.FunctionID != "submit" || gap.DataID != "order" {
		t.Fatalf("the wrong cell was reported: %+v", gap)
	}
	if gap.Missing != "R" {
		t.Fatalf("a cell that declares no read must report Missing=R, not %q", gap.Missing)
	}
	// The message names the definition, so a reader can find the cell to fix
	// rather than only the reference that exposed it.
	if gap.Message == "" {
		t.Fatalf("the gap does not name the offending CRUD: %+v", gap)
	}
}

// A cell that declares a read satisfies the reference. This is the positive
// control: without it, a projection that reported every covered cell as a gap
// would still pass the two tests above.
func TestCRUDGapsReportNothingWhenEveryReferenceIsCovered(t *testing.T) {
	model := gapFixture()
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "crud-submit-order", FunctionID: "submit", DataID: "order",
			Read: true, Source: "declared"},
		{ID: "crud-browse-customer", FunctionID: "browse", DataID: "customer",
			Read: true, Source: "declared"},
	}
	gaps := GenerateCRUDGaps(model)
	if len(gaps) != 0 {
		t.Fatalf("covered references were reported as gaps: %+v", gaps)
	}
	// The projection promises a non-nil slice: an absent array would encode
	// "the comparison did not run" while an empty one says it ran and found no
	// declared gap. Marshalling a nil slice emits literal null, which a consumer
	// branching on the type's own comment would read as unknown (#7003).
	if gaps == nil {
		t.Fatal("the comparison ran but returned a nil slice; it marshals to null")
	}
	encoded, err := json.Marshal(gaps)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("the empty result marshals to %s, want []", encoded)
	}
}

// Only function-to-data references are compared. A business-to-function or
// function-to-function reference has no CRUD cell to be missing from, so
// counting it would invent a gap for every such declaration.
func TestCRUDGapsIgnoreReferencesThatAreNotFunctionToData(t *testing.T) {
	model := gapFixture()
	model.CrossReferences = append(model.CrossReferences,
		CrossReference{ID: "activity-submit", Kind: "business-to-function",
			FromID: "act", FromKind: "business", ToID: "submit", ToKind: "function"},
		CrossReference{ID: "submit-invokes", Kind: "function-to-function",
			FromID: "submit", FromKind: "function", ToID: "browse", ToKind: "function"},
	)
	// Cover every function-to-data reference so the only possible reports would
	// come from the two non-CRUD references.
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "crud-submit-order", FunctionID: "submit", DataID: "order", Read: true, Source: "declared"},
		{ID: "crud-browse-customer", FunctionID: "browse", DataID: "customer", Read: true, Source: "declared"},
	}
	if gaps := GenerateCRUDGaps(model); len(gaps) != 0 {
		t.Fatalf("a non-CRUD reference was compared against CRUD cells: %+v", gaps)
	}
}

// The projection's closed vocabularies are values a consumer can list, so the
// non-claims cannot drift into prose only.
func TestCRUDGapProjectionVocabulariesAreClosed(t *testing.T) {
	notCovered := CRUDGapProjectionNotCovered()
	wantNotCovered := []string{
		"create-update-delete-not-declared-by-the-reference",
		"whether-the-crud-is-implemented",
		"whether-the-function-is-actually-invoked",
	}
	if len(notCovered) != len(wantNotCovered) {
		t.Fatalf("notCovered=%v want %v", notCovered, wantNotCovered)
	}
	for i := range wantNotCovered {
		if notCovered[i] != wantNotCovered[i] {
			t.Fatalf("notCovered[%d]=%q want %q", i, notCovered[i], wantNotCovered[i])
		}
	}
	limits := CRUDGapProjectionAuthorityLimits()
	wantLimits := []string{
		"gaps-are-derived-from-declared-cross-references-only",
		"a-covered-cell-is-not-proof-of-implementation",
		"this-projection-does-not-assert-owner-acceptance",
	}
	if len(limits) != len(wantLimits) {
		t.Fatalf("authorityLimits=%v want %v", limits, wantLimits)
	}
	for i := range wantLimits {
		if limits[i] != wantLimits[i] {
			t.Fatalf("authorityLimits[%d]=%q want %q", i, limits[i], wantLimits[i])
		}
	}
}
