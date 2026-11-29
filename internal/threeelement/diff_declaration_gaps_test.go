package threeelement

import (
	"strings"
	"testing"
)

// #6173 was fixed for Data elements first: equalData compares the contents of
// attributes and relations, and dataChangeSummary names the changed part. The
// same two gaps remained in the other element kinds, and these expectations
// cover them. Each pair differs in exactly one declaration.

// A Function's Operations carry the CRUD intent for each Data target; a change
// from R to D is a change, and Before/After must name it.
func TestDiffNamesAFunctionOperationChange(t *testing.T) {
	before := NewThreeElementModel("f", "F")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "D"}}}}

	after := NewThreeElementModel("f", "F")
	after.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	after.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "R"}}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 {
		t.Fatalf("operation change produced %d changes: %+v", len(diff.Changed), diff.Changed)
	}
	entry := diff.Changed[0]
	if !strings.HasPrefix(entry.Before, "operations=") || !strings.HasPrefix(entry.After, "operations=") {
		t.Fatalf("Before/After do not name the operations: %+v", entry)
	}
	if entry.Before == entry.After {
		t.Fatalf("Before and After are identical, so the change is not visible: %+v", entry)
	}
	if !strings.Contains(entry.Before, `"D"`) || !strings.Contains(entry.After, `"R"`) {
		t.Fatalf("Before/After do not show the flag change: %+v", entry)
	}
}

// A Function's AuthorityLimits are a declaration too.
func TestDiffNamesAFunctionAuthorityLimitChange(t *testing.T) {
	before := NewThreeElementModel("f", "F")
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		AuthorityLimits: []string{"review-required"}}}
	after := NewThreeElementModel("f", "F")
	after.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		AuthorityLimits: []string{"review-required", "owner-approval"}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || !strings.HasPrefix(diff.Changed[0].Before, "authorityLimits=") {
		t.Fatalf("authority limit change = %+v", diff.Changed)
	}
}

// A Business element's Activities name the functions they use and whether a
// step is manual; a content change is a change.
func TestDiffNamesAnActivityManualChange(t *testing.T) {
	before := NewThreeElementModel("b", "B")
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	before.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "phone", Name: "Phone"}}}}

	after := NewThreeElementModel("b", "B")
	after.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	after.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "phone", Name: "Phone", Manual: true}}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || !strings.HasPrefix(diff.Changed[0].Before, "activities=") {
		t.Fatalf("activity manual change = %+v", diff.Changed)
	}
	if diff.Changed[0].Before == diff.Changed[0].After {
		t.Fatalf("Before and After are identical: %+v", diff.Changed[0])
	}
}

// An activity's function list is a declaration: adding a function to an
// activity is a change, not only a count.
func TestDiffNamesAnActivityFunctionListChange(t *testing.T) {
	before := NewThreeElementModel("b", "B")
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}, {ID: "notify", Name: "Notify"}}
	before.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "accept", Name: "Accept", FunctionIDs: []string{"submit"}}}}}

	after := NewThreeElementModel("b", "B")
	after.FunctionElements = before.FunctionElements
	after.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "accept", Name: "Accept", FunctionIDs: []string{"submit", "notify"}}}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 {
		t.Fatalf("activity function list change = %+v", diff.Changed)
	}
	if !strings.Contains(diff.Changed[0].After, "notify") {
		t.Fatalf("After does not name the added function: %+v", diff.Changed[0])
	}
}

// A CrossReference's Role is part of its declaration.
func TestDiffNamesACrossReferenceRoleChange(t *testing.T) {
	before := NewThreeElementModel("x", "X")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	before.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "primary"},
	}

	after := NewThreeElementModel("x", "X")
	after.DataElements = before.DataElements
	after.FunctionElements = before.FunctionElements
	after.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "secondary"},
	}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || diff.Changed[0].Category != "cross-reference" {
		t.Fatalf("cross-reference role change = %+v", diff.Changed)
	}
}

// The positive case stays: a model compared with itself reports no change, so
// the widening did not turn every comparison into a change.
func TestDiffOfIdenticalModelsWithDeclarationsStaysEmpty(t *testing.T) {
	model := NewThreeElementModel("full", "Full")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}}}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations:      []FunctionOperation{{DataID: "order", Operations: "C"}},
		AuthorityLimits: []string{"review-required"}}}
	model.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk", Role: "organization",
		Activities: []BusinessActivity{{ID: "accept", Name: "Accept", FunctionIDs: []string{"submit"}}}}}
	model.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "function-to-data", FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order", Role: "primary"},
	}
	model.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "submit", DataID: "order", Create: true}}

	diff := DiffModels(model, model)
	if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 0 {
		t.Fatalf("self-comparison reported changes: %+v", diff)
	}
}
