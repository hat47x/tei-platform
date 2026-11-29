package threeelement

import "testing"

// A relation kind outside the closed vocabulary is reported, because the type
// comment states a set and GenerateCRUDGaps/UnusedData read the value as a
// meaning. The expectations are written from the vocabulary, not from the map.
func TestValidateReportsARelationKindOutsideTheVocabulary(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "r1", TargetID: "customer", Kind: "many-to-one", Directed: true},
		}},
		{ID: "customer", Name: "Customer"},
	}
	model.DataElements[0].Relations = append(model.DataElements[0].Relations, DataRelation{
		ID: "r2", TargetID: "customer", Kind: "not-a-multiplicity", Directed: true,
	})

	codes := map[string]bool{}
	for _, d := range model.Validate() {
		codes[d.Code] = true
	}
	if !codes["UNKNOWN_RELATION_KIND"] {
		t.Fatalf("an out-of-vocabulary relation kind was not reported: %+v", model.Validate())
	}
}

func TestValidateReportsACrossReferenceKindOutsideTheVocabulary(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order"},
		{ID: "x2", Kind: "guessed-kind", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order"},
	}

	codes := map[string]bool{}
	for _, d := range model.Validate() {
		codes[d.Code] = true
	}
	if !codes["UNKNOWN_CROSS_REF_KIND"] {
		t.Fatalf("an out-of-vocabulary cross-reference kind was not reported: %+v", model.Validate())
	}
}

// The shipped fixture writes many-to-one and one-to-many spellings of the same
// edge; both are admitted, and neither produces the new diagnostic.
func TestValidateAdmitsEveryDeclaredRelationKind(t *testing.T) {
	for _, kind := range dataRelationKindList {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{
			{ID: "order", Name: "Order", Relations: []DataRelation{{ID: "r1", TargetID: "customer", Kind: kind}}},
			{ID: "customer", Name: "Customer"},
		}
		for _, d := range model.Validate() {
			if d.Code == "UNKNOWN_RELATION_KIND" {
				t.Fatalf("declared kind %q was reported as unknown: %+v", kind, d)
			}
		}
	}
}
