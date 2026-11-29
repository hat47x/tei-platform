package threeelement

import (
	"strings"
	"testing"
)

// These expectations are written from the declarations, not from equalData: the
// models below are built by hand, each pair differs in exactly one place, and the
// expected Changed entry names the field that differs.
//
// #6173 recorded the opposite behaviour: equalData compared only the counts of
// attributes and relations while claiming the JSON summary would surface content
// changes, so an edit to an attribute or a relation produced an empty diff.

// changedData returns the single data Changed entry for one pair of models, or
// fails when the diff is not exactly one data change.
func changedData(t *testing.T, before, after ThreeElementModel) DiffEntry {
	t.Helper()
	diff := DiffModels(before, after)
	if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 1 {
		t.Fatalf("diff = added %d removed %d changed %v; want exactly one change",
			len(diff.Added), len(diff.Removed), diff.Changed)
	}
	entry := diff.Changed[0]
	if entry.Category != "data" || entry.Kind != "changed" {
		t.Fatalf("entry = %+v; want a changed data entry", entry)
	}
	return entry
}

// baseData builds a model with one Data element and one relation.
func baseData() ThreeElementModel {
	model := NewThreeElementModel("diff", "Diff")
	model.DataElements = []DataElement{
		{
			ID: "order", Name: "Order",
			Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
			Relations: []DataRelation{
				{ID: "r1", TargetID: "customer", Kind: "many-to-one", Directed: true},
			},
		},
		{ID: "customer", Name: "Customer"},
	}
	return model
}

// An attribute's nullability is a declaration: changing it is a change.
func TestDiffNamesAnAttributeNullabilityChange(t *testing.T) {
	before := baseData()
	after := baseData()
	after.DataElements[0].Attributes[0].Nullable = true

	entry := changedData(t, before, after)
	if !strings.Contains(entry.Detail, "attributes[0]") || !strings.Contains(entry.Detail, "nullable") {
		t.Fatalf("detail does not name the attribute field: %q", entry.Detail)
	}
}

// An attribute id is a declaration: changing it is a change, and it used to be
// invisible.
func TestDiffNamesAnAttributeIDChange(t *testing.T) {
	before := baseData()
	after := baseData()
	after.DataElements[0].Attributes[0].ID = "order_id"

	entry := changedData(t, before, after)
	if !strings.Contains(entry.Detail, `id "orderId" -> "order_id"`) {
		t.Fatalf("detail does not name the attribute id change: %q", entry.Detail)
	}
}

// A relation's kind decides how the relation is read, so changing it is a
// change.
func TestDiffNamesARelationKindChange(t *testing.T) {
	before := baseData()
	after := baseData()
	after.DataElements[0].Relations[0].Kind = "one-to-many"

	entry := changedData(t, before, after)
	if !strings.Contains(entry.Detail, `kind "many-to-one" -> "one-to-many"`) {
		t.Fatalf("detail does not name the relation kind change: %q", entry.Detail)
	}
}

// A relation's target is a declaration too: moving the edge to another Data
// element is a change. The new target element is added as well, so the whole
// diff carries one change and one addition; the point is the change entry.
func TestDiffNamesARelationTargetChange(t *testing.T) {
	before := baseData()
	after := baseData()
	after.DataElements = append(after.DataElements, DataElement{ID: "invoice", Name: "Invoice"})
	after.DataElements[0].Relations[0].TargetID = "invoice"

	diff := DiffModels(before, after)
	var changes []DiffEntry
	for _, entry := range diff.Changed {
		if entry.Category == "data" {
			changes = append(changes, entry)
		}
	}
	if len(changes) != 1 {
		t.Fatalf("data changes = %+v; want exactly one", changes)
	}
	if !strings.Contains(changes[0].Detail, `targetId "customer" -> "invoice"`) {
		t.Fatalf("detail does not name the relation target change: %q", changes[0].Detail)
	}
	if len(diff.Added) != 1 || diff.Added[0].ID != "invoice" {
		t.Fatalf("the new target element is not reported as added: %+v", diff.Added)
	}
}

// Adding an attribute is a count change; it must still be reported, so the fix
// did not trade one missing case for another.
func TestDiffStillReportsAnAddedAttribute(t *testing.T) {
	before := baseData()
	after := baseData()
	after.DataElements[0].Attributes = append(after.DataElements[0].Attributes,
		DataAttribute{ID: "amount", Name: "Amount", Type: "number"})

	entry := changedData(t, before, after)
	if !strings.Contains(entry.Detail, "attributes 1 -> 2") {
		t.Fatalf("detail does not name the attribute count change: %q", entry.Detail)
	}
}

// A function's operation flags are a declaration: D -> R is a change.
func TestDiffNamesAFunctionOperationChange(t *testing.T) {
	before := NewThreeElementModel("f", "F")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "D"}}}}

	after := before
	after.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "R"}}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || !strings.Contains(diff.Changed[0].Detail, `operations[0] D -> R`) {
		t.Fatalf("function operation change = %+v", diff.Changed)
	}
}

// A business activity's manual flag and function list are declarations.
func TestDiffNamesAnActivityManualChange(t *testing.T) {
	before := NewThreeElementModel("b", "B")
	before.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	before.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "phone", Name: "Phone"}}}}

	after := before
	after.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "phone", Name: "Phone", Manual: true}}}}

	diff := DiffModels(before, after)
	if len(diff.Changed) != 1 || !strings.Contains(diff.Changed[0].Detail, "manual false -> true") {
		t.Fatalf("activity manual change = %+v", diff.Changed)
	}
}

// The positive case: a model compared with itself is unchanged. The fix must not
// turn every comparison into a change.
func TestDiffOfIdenticalModelsStaysEmpty(t *testing.T) {
	model := baseData()
	diff := DiffModels(model, model)
	if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 0 {
		t.Fatalf("self-comparison reported changes: %+v", diff)
	}
}

// Reordering the same declarations is a different document: the model's arrays
// are declaration order, so a positional comparison may not treat a swap as
// equality.
func TestDiffReportsAReorderedAttributeList(t *testing.T) {
	before := baseData()
	before.DataElements[0].Attributes = append(before.DataElements[0].Attributes,
		DataAttribute{ID: "amount", Name: "Amount", Type: "number"})
	after := baseData()
	after.DataElements[0].Attributes = []DataAttribute{
		{ID: "amount", Name: "Amount", Type: "number"},
		{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
	}

	entry := changedData(t, before, after)
	if !strings.Contains(entry.Detail, "attributes[0]") {
		t.Fatalf("reordering was not reported as a change: %q", entry.Detail)
	}
}
