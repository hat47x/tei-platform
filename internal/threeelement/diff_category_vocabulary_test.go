package threeelement

import "testing"

// #6298 added a "model" category to DiffEntry but left the prose comment listing
// only the five element kinds. A comment cannot notice that it no longer
// describes what the code emits, so the vocabulary is now a package value and
// these expectations pin it.

// Every category the diff emits is a member of the published set.
func TestDiffCategoriesAreAClosedSet(t *testing.T) {
	if len(diffCategoryList) != 6 {
		t.Fatalf("diffCategoryList has %d values, want 6", len(diffCategoryList))
	}
	for _, category := range diffCategoryList {
		if _, ok := diffCategories[category]; !ok {
			t.Fatalf("the set is out of step with the list at %q", category)
		}
	}
	// The constants and the list must name the same strings, so a rename cannot
	// pass by updating only one of them.
	want := map[string]string{
		DiffCategoryData:           "data",
		DiffCategoryFunction:       "function",
		DiffCategoryBusiness:       "business",
		DiffCategoryCrossReference: "cross-reference",
		DiffCategoryCRUD:           "crud",
		DiffCategoryModel:          "model",
	}
	if len(want) != len(diffCategoryList) {
		t.Fatalf("the constants and the list disagree on size")
	}
	got := map[string]bool{}
	for _, category := range diffCategoryList {
		got[category] = true
	}
	for constant, literal := range want {
		if constant != literal {
			t.Fatalf("constant %q does not read %q", constant, literal)
		}
		if !got[literal] {
			t.Fatalf("the list is missing %q", literal)
		}
	}
}

// Every category the diff can emit is reachable from a model, so the closed set
// does not contain a value nothing can produce. This is the same reasoning as the
// diagnostic-code reachability table: a value a caller branches on must be
// producible.
func TestEveryDiffCategoryIsReachable(t *testing.T) {
	base := NewThreeElementModel("m", "Same")
	base.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
	base.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
	base.BusinessElements = []BusinessElement{{ID: "b1", Name: "B1"}}
	base.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d1"},
	}
	base.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "f1", DataID: "d1", Read: true}}

	after := base
	after.Name = "Renamed"
	after.DataElements = []DataElement{{ID: "d1", Name: "Renamed data"}}
	after.FunctionElements = []FunctionElement{{ID: "f1", Name: "Renamed function"}}
	after.BusinessElements = []BusinessElement{{ID: "b1", Name: "Renamed business"}}
	after.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d1", Directed: true},
	}
	after.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "f1", DataID: "d1", Update: true}}

	seen := map[string]bool{}
	for _, entry := range DiffModels(base, after).Changed {
		seen[entry.Category] = true
	}
	for _, category := range diffCategoryList {
		if !seen[category] {
			t.Errorf("category %q was not produced by any change in the probe", category)
		}
		delete(seen, category)
	}
	for category := range seen {
		t.Errorf("the diff produced %q, which is outside the published set", category)
	}
}

// A duplicate identity is reported with a category from the same set, so the two
// lists stay in step.
func TestAmbiguousIdentityCategoriesComeFromTheSameSet(t *testing.T) {
	model := NewThreeElementModel("m", "Same")
	model.DataElements = []DataElement{{ID: "d1", Name: "A"}, {ID: "d1", Name: "B"}}

	// Both sides declare the duplicate, so the diff reports one entry per side.
	diff := DiffModels(model, model)
	if len(diff.AmbiguousIdentities) == 0 {
		t.Fatalf("the duplicate identity was not reported")
	}
	for _, identity := range diff.AmbiguousIdentities {
		if _, ok := diffCategories[identity.Category]; !ok {
			t.Fatalf("ambiguous identity category %q is outside the published set", identity.Category)
		}
	}
}
