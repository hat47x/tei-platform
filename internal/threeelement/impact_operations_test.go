package threeelement

import (
	"strings"
	"testing"
)

// A newcomer changing a Data asks "who writes this" against "who reads it".
// A CRUD edge that only says "links" leaves the operations to be inferred from
// another edge; the impact detail names them, and when the declared operations
// replace the Function's own it says so, because those two intents disagree
// whenever a CRUD definition took precedence (#6113 §35.3).
func TestImpactOfADataNamesTheEffectiveCRUDOperations(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "C"}}}}
	// The definition claims a read the Function's own operations do not state, so
	// the two intents differ and the effective one is the definition's.
	model.CRUDDefinitions = []CRUDDefinition{{
		ID: "crud-submit", FunctionID: "submit", DataID: "order",
		Create: true, Read: true,
	}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	var crudDetail string
	for _, impact := range analysis.Impacts {
		if impact.Impact == ImpactKindCRUD {
			crudDetail = impact.Detail
		}
	}
	if crudDetail == "" {
		t.Fatalf("no CRUD edge was reported: %+v", analysis.Impacts)
	}
	for _, want := range []string{"(create,read)", "the declared operations replace the function's own create"} {
		if !strings.Contains(crudDetail, want) {
			t.Fatalf("CRUD detail lacks %q: %q", want, crudDetail)
		}
	}
	// The Function's own edge keeps its own words and does not claim the
	// definition's operations.
	for _, impact := range analysis.Impacts {
		if impact.Impact != ImpactKindOperation {
			continue
		}
		if strings.Contains(impact.Detail, "read") {
			t.Fatalf("the declared operation edge claims the definition's read: %q", impact.Detail)
		}
		if !strings.Contains(impact.Detail, "create") {
			t.Fatalf("the operation edge does not name its own operation: %q", impact.Detail)
		}
	}
}

// A definition that claims no operation says so instead of rendering an empty
// parenthesis, because "no access" and "access not stated" must not read alike.
func TestImpactOfADataDoesNotClaimReplacementForEqualCRUDOperations(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "list", Name: "List",
		Operations: []FunctionOperation{{DataID: "order", Operations: "R"}}}}
	model.CRUDDefinitions = []CRUDDefinition{{
		ID: "crud-list", FunctionID: "list", DataID: "order", Read: true,
	}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	matches := 0
	for _, impact := range analysis.Impacts {
		if impact.Impact != ImpactKindCRUD || impact.SubjectKind != "function" ||
			impact.SubjectID != "list" || impact.Direction != ImpactDirectionReferencedBy {
			continue
		}
		matches++
		if !strings.Contains(impact.Detail, "(read)") ||
			strings.Contains(impact.Detail, "the declared operations replace the function's own") {
			t.Fatalf("equal CRUD and Function operations must report read without replacement: %q", impact.Detail)
		}
	}
	if matches != 1 {
		t.Fatalf("expected exactly one list CRUD edge, got %d: %+v", matches, analysis.Impacts)
	}
}

func TestImpactOfADataSaysWhenACRUDSpecifiesNoOperation(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CRUDDefinitions = []CRUDDefinition{{
		ID: "crud-submit", FunctionID: "submit", DataID: "order",
	}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	found := false
	for _, impact := range analysis.Impacts {
		if impact.Impact != ImpactKindCRUD {
			continue
		}
		found = true
		if !strings.Contains(impact.Detail, "no operation") {
			t.Fatalf("a CRUD definition with no bits does not say so: %q", impact.Detail)
		}
	}
	if !found {
		t.Fatalf("no CRUD edge was reported: %+v", analysis.Impacts)
	}
}
