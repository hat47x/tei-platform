package threeelement

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// This file pins the three-way merge against expected values written here by
// hand, not read back from the merge. Each fixture states base, ours and theirs
// as separate declarations so the expected resolution can be read against them;
// a table generated from the implementation would agree with any rule it
// implemented, including a wrong one.

// mergeFixture builds a model with the given elements. The header is fixed so a
// test that does not care about the header does not have to restate it.
func mergeFixture(lists ...func(*ThreeElementModel)) ThreeElementModel {
	model := NewThreeElementModel("merge-probe", "Merge probe")
	for _, apply := range lists {
		apply(&model)
	}
	return model
}

func withData(items ...DataElement) func(*ThreeElementModel) {
	return func(m *ThreeElementModel) { m.DataElements = items }
}

func withFunctions(items ...FunctionElement) func(*ThreeElementModel) {
	return func(m *ThreeElementModel) { m.FunctionElements = items }
}

func withBusiness(items ...BusinessElement) func(*ThreeElementModel) {
	return func(m *ThreeElementModel) { m.BusinessElements = items }
}

func withCrossRefs(items ...CrossReference) func(*ThreeElementModel) {
	return func(m *ThreeElementModel) { m.CrossReferences = items }
}

func withCRUD(items ...CRUDDefinition) func(*ThreeElementModel) {
	return func(m *ThreeElementModel) { m.CRUDDefinitions = items }
}

// dataElement is the smallest data element that names an identity.
func dataElement(id, name string) DataElement {
	return DataElement{ID: id, Name: name}
}

// mergeResolutionFor returns the resolution recorded for one identity.
func mergeResolutionFor(t *testing.T, result MergeResult, category, id string) MergeResolution {
	t.Helper()
	for _, resolution := range result.Resolutions {
		if resolution.Category == category && resolution.ID == id {
			return resolution
		}
	}
	t.Fatalf("no resolution for %s/%s; recorded: %+v", category, id, result.Resolutions)
	return MergeResolution{}
}

// mergeConflictFor returns the conflict recorded for one identity.
func mergeConflictFor(t *testing.T, result MergeResult, category, id string) MergeConflict {
	t.Helper()
	for _, conflict := range result.Conflicts {
		if conflict.Category == category && conflict.ID == id {
			return conflict
		}
	}
	t.Fatalf("no conflict for %s/%s; recorded: %+v", category, id, result.Conflicts)
	return MergeConflict{}
}

// dataIDs returns the sorted ids of the merged model's data elements.
func dataIDs(model ThreeElementModel) []string {
	ids := make([]string, 0, len(model.DataElements))
	for _, item := range model.DataElements {
		ids = append(ids, item.ID)
	}
	sort.Strings(ids)
	return ids
}

// The three vocabularies are closed sets a consumer can branch on, and the
// result only uses values from them.
func TestMergeVocabulariesAreClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		set   map[string]struct{}
	}{
		{"MergeConflictAddAdd", MergeConflictAddAdd, mergeConflictKinds},
		{"MergeConflictModifyModify", MergeConflictModifyModify, mergeConflictKinds},
		{"MergeConflictDeleteModify", MergeConflictDeleteModify, mergeConflictKinds},
		{"MergeConflictDuplicateIdentity", MergeConflictDuplicateIdentity, mergeConflictKinds},
		{"MergeConflictHeader", MergeConflictHeader, mergeConflictKinds},
		{"MergeResolutionUnchanged", MergeResolutionUnchanged, mergeResolutionStatuses},
		{"MergeResolutionOursOnly", MergeResolutionOursOnly, mergeResolutionStatuses},
		{"MergeResolutionTheirsOnly", MergeResolutionTheirsOnly, mergeResolutionStatuses},
		{"MergeResolutionBothIdentical", MergeResolutionBothIdentical, mergeResolutionStatuses},
		{"MergeResolutionConflict", MergeResolutionConflict, mergeResolutionStatuses},
		{"MergeStatusClean", MergeStatusClean, mergeStatuses},
		{"MergeStatusConflicted", MergeStatusConflicted, mergeStatuses},
	} {
		if tc.value == "" {
			t.Fatalf("%s is empty", tc.name)
		}
		if _, ok := tc.set[tc.value]; !ok {
			t.Fatalf("%s (%q) is not in its published set", tc.name, tc.value)
		}
	}

	if got := len(MergeConflictKinds()); got != 5 {
		t.Fatalf("MergeConflictKinds() has %d values, want 5: %v", got, MergeConflictKinds())
	}
	if got := len(MergeResolutionStatuses()); got != 5 {
		t.Fatalf("MergeResolutionStatuses() has %d values, want 5: %v", got, MergeResolutionStatuses())
	}
	if got := len(MergeStatuses()); got != 2 {
		t.Fatalf("MergeStatuses() has %d values, want 2: %v", got, MergeStatuses())
	}

	// The accessors return copies: a caller must not be able to mutate the
	// package's vocabulary.
	kinds := MergeConflictKinds()
	kinds[0] = "mutated"
	if MergeConflictKinds()[0] == "mutated" {
		t.Fatal("MergeConflictKinds returned the package slice")
	}
}

// Only one side changed an identity: that side is applied and the status says
// which side it was.
func TestMergeAppliesTheSideThatChanged(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	ours := mergeFixture(withData(dataElement("order", "Order (ours)")))
	theirs := mergeFixture(withData(dataElement("order", "Order")))

	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want %q; conflicts: %+v", result.Status, MergeStatusClean, result.Conflicts)
	}
	if got := dataIDs(result.Merged); len(got) != 1 || got[0] != "order" {
		t.Fatalf("merged data ids = %v, want [order]", got)
	}
	if got := result.Merged.DataElements[0].Name; got != "Order (ours)" {
		t.Fatalf("merged name = %q, want the ours value", got)
	}
	resolution := mergeResolutionFor(t, result, DiffCategoryData, "order")
	if resolution.Status != MergeResolutionOursOnly || resolution.Side != "ours" {
		t.Fatalf("resolution = %+v, want ours-only/ours", resolution)
	}

	// The mirror case: the other side is the one that changed.
	mirror := MergeModels(base, theirs, ours)
	resolution = mergeResolutionFor(t, mirror, DiffCategoryData, "order")
	if resolution.Status != MergeResolutionTheirsOnly || resolution.Side != "theirs" {
		t.Fatalf("mirror resolution = %+v, want theirs-only/theirs", resolution)
	}
	if got := mirror.Merged.DataElements[0].Name; got != "Order (ours)" {
		t.Fatalf("mirror merged name = %q, want the changed side's value", got)
	}
}

// Cross-reference metadata edits on both sides are independently authored
// proposals. Cross-reference roles are independently declared values, so the
// same identity modified differently must remain explicitly conflicted.
func TestMergeCrossReferenceRoleConflictIsNotAutoResolved(t *testing.T) {
	base := mergeFixture(withFunctions(FunctionElement{ID: "submit", Name: "Submit"}), withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "reads"}))
	ours := mergeFixture(withFunctions(FunctionElement{ID: "submit", Name: "Submit"}), withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "writes"}))
	theirs := mergeFixture(withFunctions(FunctionElement{ID: "submit", Name: "Submit"}), withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "references"}))
	result := MergeModels(base, ours, theirs)
	conflict := mergeConflictFor(t, result, DiffCategoryCrossReference, "xref")
	if result.Status != MergeStatusConflicted || conflict.Kind != MergeConflictModifyModify {
		t.Fatalf("result=%+v conflict=%+v, want explicit role conflict", result, conflict)
	}
	if !strings.Contains(conflict.Base, `"role":"re...`) || !strings.Contains(conflict.Ours, `"role":"wr...`) || !strings.Contains(conflict.Theirs, `"role":"re...`) {
		t.Fatalf("bounded conflict summaries do not identify role values: %+v", conflict)
	}
	if len(result.Merged.CrossReferences) != 0 {
		t.Fatalf("merged cross references=%+v, want no guessed relation", result.Merged.CrossReferences)
	}
	if got := mergeResolutionFor(t, result, DiffCategoryCrossReference, "xref").Status; got != MergeResolutionConflict {
		t.Fatalf("resolution=%q, want conflict", got)
	}
}

// Both sides made the same change: it is applied once and is not a conflict.
func TestMergeAcceptsIdenticalChangesOnBothSides(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	changed := mergeFixture(withData(dataElement("order", "Order (renamed)")))
	result := MergeModels(base, changed, changed)

	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean; conflicts: %+v", result.Status, result.Conflicts)
	}
	resolution := mergeResolutionFor(t, result, DiffCategoryData, "order")
	if resolution.Status != MergeResolutionBothIdentical {
		t.Fatalf("resolution = %+v, want both-identical", resolution)
	}
	if got := dataIDs(result.Merged); len(got) != 1 {
		t.Fatalf("merged data ids = %v, want exactly one entry (the change applied once)", got)
	}
	if got := result.Merged.DataElements[0].Name; got != "Order (renamed)" {
		t.Fatalf("merged name = %q, want the identical change", got)
	}
}

// An application-pattern cross-reference and CRUD row are separate categories.
// A change to one of each can merge cleanly, but must not silently reconcile
// their declared operation sets; that semantic comparison belongs to Validate.
// The fixture is read-only linkage and deliberately does not claim that a
// direct merge checks contradictory CRUD semantics.
func TestMergeCrossReferenceAndCRUDChangesRemainSeparate(t *testing.T) {
	base := mergeFixture(
		withFunctions(FunctionElement{ID: "submit", Name: "Submit"}),
		withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "reads"}),
		withCRUD(CRUDDefinition{ID: "crud", FunctionID: "submit", DataID: "order", Read: true, Source: CRUDSourceDeclared}),
	)
	ours := mergeFixture(
		withFunctions(FunctionElement{ID: "submit", Name: "Submit"}),
		withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "reads"}),
		withCRUD(CRUDDefinition{ID: "crud", FunctionID: "submit", DataID: "order", Read: true, Update: true, Source: CRUDSourceDeclared}),
	)
	theirs := mergeFixture(
		withFunctions(FunctionElement{ID: "submit", Name: "Submit"}),
		withData(dataElement("order", "Order")),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "reads"}),
		withCRUD(CRUDDefinition{ID: "crud", FunctionID: "submit", DataID: "order", Read: true, Source: CRUDSourceDeclared}),
	)
	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusClean {
		t.Fatalf("model merge should carry nonconflicting category edits: %+v", result)
	}
	if result.Merged.CRUDDefinitions[0].Update != true || len(result.Merged.CrossReferences) != 1 || result.Merged.CrossReferences[0].Role != "reads" {
		t.Fatalf("merged result=%+v", result.Merged)
	}
	// The merged CRUD row differs while the cross-reference is unchanged.
	// MergeModels resolves identities per category and makes no claim that the
	// edge's role validates, explains or derives the CRUD flags.
	if got := mergeResolutionFor(t, result, DiffCategoryCRUD, "crud").Status; got != MergeResolutionOursOnly {
		t.Fatalf("CRUD resolution=%q", got)
	}
	if got := mergeResolutionFor(t, result, DiffCategoryCrossReference, "xref").Status; got != MergeResolutionUnchanged {
		t.Fatalf("cross-reference resolution=%q", got)
	}
}

// An identity neither side changed stays as the base had it.
func TestMergeKeepsUntouchedIdentities(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order"), dataElement("customer", "Customer")))
	ours := mergeFixture(withData(dataElement("order", "Order (ours)"), dataElement("customer", "Customer")))
	theirs := mergeFixture(withData(dataElement("order", "Order"), dataElement("customer", "Customer")))

	result := MergeModels(base, ours, theirs)
	resolution := mergeResolutionFor(t, result, DiffCategoryData, "customer")
	if resolution.Status != MergeResolutionUnchanged {
		t.Fatalf("resolution = %+v, want unchanged", resolution)
	}
	if got := dataIDs(result.Merged); len(got) != 2 {
		t.Fatalf("merged data ids = %v, want both identities", got)
	}
}

// Both sides changed the same identity differently: that is a conflict, nothing
// is applied for it, and the merged model does not carry either value.
func TestMergeReportsModifyModifyWithoutChoosing(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	ours := mergeFixture(withData(dataElement("order", "Order (ours)")))
	theirs := mergeFixture(withData(dataElement("order", "Order (theirs)")))

	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusConflicted {
		t.Fatalf("status = %q, want %q", result.Status, MergeStatusConflicted)
	}
	conflict := mergeConflictFor(t, result, DiffCategoryData, "order")
	if conflict.Kind != MergeConflictModifyModify {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, MergeConflictModifyModify)
	}
	if !strings.Contains(conflict.Ours, "Order (ours)") || !strings.Contains(conflict.Theirs, "Order (theirs)") {
		t.Fatalf("the conflict does not name both proposals: %+v", conflict)
	}
	resolution := mergeResolutionFor(t, result, DiffCategoryData, "order")
	if resolution.Status != MergeResolutionConflict {
		t.Fatalf("resolution = %+v, want conflict", resolution)
	}
	// The conflicted identity is absent: a partial proposal is visible as a
	// missing identity, not as a silently chosen value.
	if got := dataIDs(result.Merged); len(got) != 0 {
		t.Fatalf("merged data ids = %v, want none: a conflicted identity must not be silently applied", got)
	}
	if result.Merged.ModelFingerprint == "" {
		t.Fatal("the merged model has no fingerprint")
	}
}

// Both sides added the same identity with different content.
func TestMergeReportsAddAdd(t *testing.T) {
	base := mergeFixture()
	ours := mergeFixture(withData(dataElement("invoice", "Invoice (ours)")))
	theirs := mergeFixture(withData(dataElement("invoice", "Invoice (theirs)")))

	result := MergeModels(base, ours, theirs)
	conflict := mergeConflictFor(t, result, DiffCategoryData, "invoice")
	if conflict.Kind != MergeConflictAddAdd {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, MergeConflictAddAdd)
	}
	if result.Status != MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted", result.Status)
	}
	if got := dataIDs(result.Merged); len(got) != 0 {
		t.Fatalf("merged data ids = %v, want none", got)
	}
}

// Delete/modify must be detected for relation identities as well as Data. A
// CrossReference role can affect downstream interpretation, so the same
// declared edge identity must not survive merely because another kind's test
// already covers the generic merge path.
func TestMergeCrossReferenceRoleDeleteModifyIsNotAutoResolved(t *testing.T) {
	base := mergeFixture(withCrossRefs(CrossReference{
		ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit",
		ToKind: "data", ToID: "order", Role: "reads",
	}))
	deleted := mergeFixture()
	modified := mergeFixture(withCrossRefs(CrossReference{
		ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit",
		ToKind: "data", ToID: "order", Role: "writes",
	}))
	result := MergeModels(base, deleted, modified)
	conflict := mergeConflictFor(t, result, DiffCategoryCrossReference, "xref")
	if result.Status != MergeStatusConflicted || conflict.Kind != MergeConflictDeleteModify {
		t.Fatalf("result=%+v conflict=%+v, want delete-modify", result, conflict)
	}
	if len(result.Merged.CrossReferences) != 0 {
		t.Fatalf("merged cross references=%+v, want no guessed keep/delete", result.Merged.CrossReferences)
	}
	if got := mergeResolutionFor(t, result, DiffCategoryCrossReference, "xref").Status; got != MergeResolutionConflict {
		t.Fatalf("resolution=%q, want conflict", got)
	}
}

// One side deleted an identity and the other changed it: neither deletion nor
// change wins.
func TestMergeReportsDeleteModify(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	ours := mergeFixture()
	theirs := mergeFixture(withData(dataElement("order", "Order (renamed)")))

	result := MergeModels(base, ours, theirs)
	conflict := mergeConflictFor(t, result, DiffCategoryData, "order")
	if conflict.Kind != MergeConflictDeleteModify {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, MergeConflictDeleteModify)
	}
	if got := dataIDs(result.Merged); len(got) != 0 {
		t.Fatalf("merged data ids = %v, want none: the merge must neither keep nor delete silently", got)
	}
	if !strings.Contains(conflict.Detail, "neither keeps nor deletes") {
		t.Fatalf("the conflict does not state what it did not decide: %+v", conflict)
	}
}

// A deletion that only one side made is applied: the merged model does not
// carry the identity.
func TestMergeAppliesASingleDeletion(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order"), dataElement("customer", "Customer")))
	ours := mergeFixture(withData(dataElement("order", "Order")))
	theirs := mergeFixture(withData(dataElement("order", "Order"), dataElement("customer", "Customer")))

	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean; conflicts: %+v", result.Status, result.Conflicts)
	}
	resolution := mergeResolutionFor(t, result, DiffCategoryData, "customer")
	if resolution.Status != MergeResolutionOursOnly || resolution.Side != "ours" {
		t.Fatalf("resolution = %+v, want ours-only/ours (ours deleted it)", resolution)
	}
	if got := dataIDs(result.Merged); len(got) != 1 || got[0] != "order" {
		t.Fatalf("merged data ids = %v, want [order]", got)
	}
}

// An identity a side declares twice cannot be attributed to one declaration, so
// it is reported as ambiguous and left out instead of being merged by guess.
func TestMergeRefusesDuplicateIdentities(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	ours := mergeFixture(withData(dataElement("order", "Order (first)"), dataElement("order", "Order (second)")))
	theirs := mergeFixture(withData(dataElement("order", "Order (renamed)")))

	result := MergeModels(base, ours, theirs)
	conflict := mergeConflictFor(t, result, DiffCategoryData, "order")
	if conflict.Kind != MergeConflictDuplicateIdentity {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, MergeConflictDuplicateIdentity)
	}

	// The ambiguity is named with the side that declares the duplicate.
	found := false
	for _, entry := range result.AmbiguousIdentities {
		if entry.Side == "ours" && entry.Category == DiffCategoryData && entry.ID == "order" && entry.Count == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("the duplicate declaration is not named: %+v", result.AmbiguousIdentities)
	}
	if got := dataIDs(result.Merged); len(got) != 0 {
		t.Fatalf("merged data ids = %v, want none", got)
	}
}

// The merge covers every element category, not only data. Each category carries
// one identity that only ours changed, so a category the code forgot would be
// missing from the merged model.
func TestMergeCoversEveryCategory(t *testing.T) {
	base := mergeFixture(
		withData(dataElement("order", "Order")),
		withFunctions(FunctionElement{ID: "submit", Name: "Submit"}),
		withBusiness(BusinessElement{ID: "desk", Name: "Desk"}),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order"}),
		withCRUD(CRUDDefinition{ID: "crud", FunctionID: "submit", DataID: "order", Read: true}),
	)
	ours := mergeFixture(
		withData(dataElement("order", "Order (ours)")),
		withFunctions(FunctionElement{ID: "submit", Name: "Submit (ours)"}),
		withBusiness(BusinessElement{ID: "desk", Name: "Desk (ours)"}),
		withCrossRefs(CrossReference{ID: "xref", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "ours"}),
		withCRUD(CRUDDefinition{ID: "crud", FunctionID: "submit", DataID: "order", Read: true, Source: "declared"}),
	)
	theirs := base

	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean; conflicts: %+v", result.Status, result.Conflicts)
	}
	for _, category := range []string{DiffCategoryData, DiffCategoryFunction, DiffCategoryBusiness, DiffCategoryCrossReference, DiffCategoryCRUD} {
		resolution := mergeResolutionFor(t, result, category, map[string]string{
			DiffCategoryData:           "order",
			DiffCategoryFunction:       "submit",
			DiffCategoryBusiness:       "desk",
			DiffCategoryCrossReference: "xref",
			DiffCategoryCRUD:           "crud",
		}[category])
		if resolution.Status != MergeResolutionOursOnly {
			t.Errorf("%s: resolution = %+v, want ours-only", category, resolution)
		}
	}
	if len(result.Merged.DataElements) != 1 || len(result.Merged.FunctionElements) != 1 ||
		len(result.Merged.BusinessElements) != 1 || len(result.Merged.CrossReferences) != 1 ||
		len(result.Merged.CRUDDefinitions) != 1 {
		t.Fatalf("the merged model does not carry every category: %+v", result.Merged)
	}
	if got := result.Merged.CRUDDefinitions[0].Source; got != "declared" {
		t.Fatalf("merged CRUD source = %q, want the changed side", got)
	}
	if got := result.Merged.CrossReferences[0].Role; got != "ours" {
		t.Fatalf("merged cross-reference role = %q, want the changed side", got)
	}
}

// The model header is merged with the same rules as an element, under the
// `model` category the diff already uses.
func TestMergeHandlesTheModelHeader(t *testing.T) {
	base := mergeFixture()
	ours := base
	ours.Name = "Ours name"
	theirs := base
	theirs.Description = "Theirs description"

	result := MergeModels(base, ours, theirs)
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean; conflicts: %+v", result.Status, result.Conflicts)
	}
	if result.Merged.Name != "Ours name" {
		t.Fatalf("merged name = %q, want the ours name", result.Merged.Name)
	}
	if result.Merged.Description != "Theirs description" {
		t.Fatalf("merged description = %q, want the theirs description", result.Merged.Description)
	}
	if got := mergeResolutionFor(t, result, DiffCategoryModel, "name").Status; got != MergeResolutionOursOnly {
		t.Fatalf("name resolution = %q, want ours-only", got)
	}

	// Both sides renaming differently is a header conflict.
	ours.Name = "Ours name"
	theirs.Name = "Theirs name"
	conflicted := MergeModels(base, ours, theirs)
	conflict := mergeConflictFor(t, conflicted, DiffCategoryModel, "name")
	if conflict.Kind != MergeConflictHeader {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, MergeConflictHeader)
	}
	if conflicted.Status != MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted", conflicted.Status)
	}
}

// Two runs over the same three documents produce the same result bytes. A merge
// whose order depended on map iteration would sometimes produce a different
// merged model for the same inputs, which no reviewer could reproduce.
func TestMergeIsDeterministic(t *testing.T) {
	base := mergeFixture(
		withData(dataElement("b", "B"), dataElement("a", "A"), dataElement("c", "C")),
		withFunctions(FunctionElement{ID: "g", Name: "G"}, FunctionElement{ID: "f", Name: "F"}),
	)
	ours := mergeFixture(
		withData(dataElement("a", "A (ours)"), dataElement("b", "B"), dataElement("c", "C")),
		withFunctions(FunctionElement{ID: "f", Name: "F (ours)"}, FunctionElement{ID: "g", Name: "G"}),
	)
	theirs := mergeFixture(
		withData(dataElement("a", "A (theirs)"), dataElement("b", "B"), dataElement("c", "C (theirs)")),
		withFunctions(FunctionElement{ID: "f", Name: "F"}, FunctionElement{ID: "g", Name: "G"}),
	)

	first, err := json.Marshal(MergeModels(base, ours, theirs))
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}
	for i := 0; i < 5; i++ {
		again, err := json.Marshal(MergeModels(base, ours, theirs))
		if err != nil {
			t.Fatalf("marshal again: %v", err)
		}
		if string(again) != string(first) {
			t.Fatalf("run %d differs from the first run", i+2)
		}
	}
}

// The result states what it does not establish, so a consumer cannot read a
// clean merge as Owner acceptance or as a source write.
func TestMergeStatesItsAuthorityLimits(t *testing.T) {
	result := MergeModels(mergeFixture(), mergeFixture(), mergeFixture())
	// The response version is part of the contract a consumer branches on, so it
	// is pinned here rather than only in the CLI envelope.
	if result.SchemaVersion != "tei.three-element.merge/v0" {
		t.Fatalf("schemaVersion = %q, want tei.three-element.merge/v0", result.SchemaVersion)
	}
	limits := strings.Join(MergeAuthorityLimits(), "\n")
	for _, need := range []string{
		"merge-produces-a-proposal-not-a-source-write",
		"merge-does-not-accept-owner-meaning",
		"conflicted-identities-are-omitted-not-resolved",
	} {
		if !strings.Contains(limits, need) {
			t.Errorf("MergeAuthorityLimits does not state %q", need)
		}
	}
	if strings.Join(result.AuthorityLimits, "\n") != limits {
		t.Fatalf("the result does not carry the published limits: %v", result.AuthorityLimits)
	}
}

// An input that does not pass Validate is named, and the merge still runs: a
// reviewer may need to see how a broken document would combine. This is the
// same distinction DiffModels makes with inputProblems.
func TestMergeNamesInvalidInputsWithoutStopping(t *testing.T) {
	base := mergeFixture(withData(dataElement("order", "Order")))
	// An empty id is an EMPTY_DATA_ID error, which Validate reports; the merge
	// still compares, and the side is named.
	broken := mergeFixture(withData(DataElement{ID: "", Name: "Order"}))
	theirs := mergeFixture(withData(dataElement("order", "Order")))

	result := MergeModels(base, broken, theirs)
	if len(result.InputProblems) == 0 {
		t.Fatalf("an invalid side was not named: %+v", result.Merged)
	}
	found := false
	for _, problem := range result.InputProblems {
		if problem.Side == "ours" {
			found = true
			if len(problem.Codes) == 0 {
				t.Fatalf("the ours input problem names no failing code: %+v", problem)
			}
		}
	}
	if !found {
		t.Fatalf("the invalid side is not named among %+v", result.InputProblems)
	}
}
