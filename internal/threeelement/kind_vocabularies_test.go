package threeelement

import "testing"

// Two more prose closed sets remained after the Category (#6303) and Severity
// (#6307) work: DiffEntry.Kind ("added | removed | changed") and
// CRUDFactOccurrence.Kind ("function-operation | crud-definition"). A comment
// cannot notice when the emitted set changes, so both are package values now.

// The diff Kind vocabulary is the three documented values, and the set agrees
// with the list.
func TestDiffKindsAreAClosedSet(t *testing.T) {
	if len(diffKindList) != 3 {
		t.Fatalf("diffKindList has %d values, want 3", len(diffKindList))
	}
	for _, kind := range diffKindList {
		if _, ok := diffKinds[kind]; !ok {
			t.Fatalf("the set is out of step with the list at %q", kind)
		}
	}
	if DiffKindAdded != "added" || DiffKindRemoved != "removed" || DiffKindChanged != "changed" {
		t.Fatalf("a constant does not name its documented value")
	}
}

// Every diff Kind is reachable from a model: added, removed and changed all occur
// in one comparison, so a value nothing can produce would show up here.
func TestEveryDiffKindIsReachable(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.DataElements = []DataElement{
		{ID: "kept", Name: "Kept"},
		{ID: "gone", Name: "Gone"},
	}
	after := NewThreeElementModel("m", "Same")
	after.DataElements = []DataElement{
		{ID: "kept", Name: "Renamed"},
		{ID: "new", Name: "New"},
	}

	seen := map[string]bool{}
	diff := DiffModels(before, after)
	for _, entry := range diff.Added {
		seen[entry.Kind] = true
	}
	for _, entry := range diff.Removed {
		seen[entry.Kind] = true
	}
	for _, entry := range diff.Changed {
		seen[entry.Kind] = true
	}
	for _, kind := range diffKindList {
		if !seen[kind] {
			t.Errorf("kind %q was not produced by any change in the probe", kind)
		}
		delete(seen, kind)
	}
	for kind := range seen {
		t.Errorf("the diff produced %q, which is outside the published set", kind)
	}
}

// The CRUD fact Kind vocabulary is the two documented values.
func TestCRUDFactKindsAreAClosedSet(t *testing.T) {
	if len(crudFactKindList) != 2 {
		t.Fatalf("crudFactKindList has %d values, want 2", len(crudFactKindList))
	}
	for _, kind := range crudFactKindList {
		if _, ok := crudFactKinds[kind]; !ok {
			t.Fatalf("the set is out of step with the list at %q", kind)
		}
	}
	if CRUDFactKindFunctionOperation != "function-operation" || CRUDFactKindCRUDDefinition != "crud-definition" {
		t.Fatalf("a constant does not name its documented value")
	}
}

// Both CRUD fact kinds are reachable: one cell backed by a Function.Operations
// entry and one by a CRUDDefinition produce both.
func TestEveryCRUDFactKindIsReachable(t *testing.T) {
	model := NewThreeElementModel("m", "Same")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "C"}}}}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "c1", FunctionID: "submit", DataID: "order", Create: true, Source: "declared"},
	}

	seen := map[string]bool{}
	for _, origin := range GenerateCRUDCellOrigins(model) {
		for _, fact := range origin.Facts {
			if _, ok := crudFactKinds[fact.Kind]; !ok {
				t.Fatalf("fact kind %q is outside the published set", fact.Kind)
			}
			seen[fact.Kind] = true
		}
	}
	for _, kind := range crudFactKindList {
		if !seen[kind] {
			t.Errorf("crud fact kind %q was not produced by any declaration in the probe", kind)
		}
	}
}
