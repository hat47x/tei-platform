package threeelement

import "testing"

// #6219 (found by the field audit after #6217): DataAttribute.Type, Nullable and
// Key are declarations the model document can state, and nothing in the package
// read them. A model with a key attribute and no declared type came back ok=true
// with no finding, so the reader had to guess the shape. These expectations are
// written from the declarations, not from the diagnostic codes.

// A key that is also nullable is a contradictory declaration: a key must carry a
// value in every row.
func TestValidateReportsAKeyThatIsAlsoNullable(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true, Nullable: true},
		}}}

	diagnostics := model.Validate()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != "NULLABLE_KEY_ATTRIBUTE" {
			continue
		}
		found = true
		if diagnostic.Severity != "warning" {
			t.Fatalf("severity = %q, want warning", diagnostic.Severity)
		}
	}
	if !found {
		t.Fatalf("a nullable key was accepted silently: %+v", diagnostics)
	}
}

// A key that carries a type is the ordinary case and produces no finding.
func TestValidateAcceptsAKeyWithAType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
		}}}
	for _, diagnostic := range model.Validate() {
		if diagnostic.Code == "NULLABLE_KEY_ATTRIBUTE" {
			t.Fatalf("an ordinary key was reported: %+v", diagnostic)
		}
	}
}

// An attribute with no declared type is reported: the type is what a reader
// needs to read a value, and an absent type is not "any type".
func TestValidateReportsAnAttributeWithoutAType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID"},
		}, Relations: nil}}
	diagnostics := model.Validate()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "EMPTY_ATTRIBUTE_TYPE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("an attribute without a type was accepted silently: %+v", diagnostics)
	}
}

// A whitespace-only type is the same declaration as an absent one.
func TestValidateTreatsAWhitespaceTypeAsAbsent(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "   "},
		}}}
	codes := map[string]bool{}
	for _, diagnostic := range model.Validate() {
		codes[diagnostic.Code] = true
	}
	if !codes["EMPTY_ATTRIBUTE_TYPE"] {
		t.Fatalf("a whitespace type was treated as declared: %+v", model.Validate())
	}
}

// The two findings do not change `ok`: they are declarations to review, not a
// broken structure.
func TestAttributeDeclarationFindingsLeaveOKTrue(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Key: true, Nullable: true},
		}}}
	report := ValidateModel(model)
	if !report.OK {
		t.Fatalf("attribute declaration findings made ok=false: %+v", report.Diagnostics)
	}
	if report.WarningCount == 0 {
		t.Fatalf("no warning counted: %+v", report)
	}
}

// Nothing is emitted for a model whose attributes are fully declared, so the new
// checks do not turn ordinary models into warning noise.
func TestFullyDeclaredAttributesProduceNoNewFinding(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number", Nullable: true},
		}}}
	codes := map[string]bool{}
	for _, diagnostic := range model.Validate() {
		codes[diagnostic.Code] = true
	}
	if codes["EMPTY_ATTRIBUTE_TYPE"] || codes["NULLABLE_KEY_ATTRIBUTE"] {
		t.Fatalf("a fully declared model produced a finding: %+v", model.Validate())
	}
}
