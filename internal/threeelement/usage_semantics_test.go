package threeelement

import (
	"reflect"
	"testing"
)

// These expectations are written from the contract, not from the two methods:
// the models are built by hand and the expected lists are named one by one.
// Both findings came from #6113, where one model answered two ways.

// A declared reference is a reference, whichever element kind carries it. Before
// this expectation held, a Data element that only a DataRelation pointed at was
// "unused" in this projection and a dependency in AnalyzeImpact.
func TestUnusedDataCountsEveryDeclaredReferenceKind(t *testing.T) {
	build := func(reference string) ThreeElementModel {
		model := NewThreeElementModel("usage", "Usage")
		model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
		model.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
			Activities: []BusinessActivity{{ID: "act", Name: "Act", FunctionIDs: []string{"submit"}}}}}
		switch reference {
		case "relation":
			model.DataElements = []DataElement{
				{ID: "customer", Name: "Customer"},
				{ID: "order", Name: "Order", Relations: []DataRelation{
					{ID: "r1", TargetID: "customer", Kind: "many-to-one", Directed: true},
				}},
			}
		case "cross-reference":
			model.DataElements = []DataElement{
				{ID: "customer", Name: "Customer"},
				{ID: "order", Name: "Order"},
			}
			model.CrossReferences = []CrossReference{
				{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "order", ToKind: "data", ToID: "customer", Directed: true},
			}
		case "function-operation":
			model.DataElements = []DataElement{
				{ID: "customer", Name: "Customer"},
				{ID: "order", Name: "Order"},
			}
			model.FunctionElements[0].Operations = []FunctionOperation{{DataID: "customer", Operations: "R"}}
		case "crud-definition":
			model.DataElements = []DataElement{
				{ID: "customer", Name: "Customer"},
				{ID: "order", Name: "Order"},
			}
			model.CRUDDefinitions = []CRUDDefinition{
				{ID: "c1", FunctionID: "submit", DataID: "customer", Read: true, Source: "declared"},
			}
		}
		return model
	}

	for _, reference := range []string{"relation", "cross-reference", "function-operation", "crud-definition"} {
		t.Run(reference, func(t *testing.T) {
			model := build(reference)
			if got, want := model.UnusedData(), []string{"order"}; !reflect.DeepEqual(got, want) {
				// "order" is reached by nothing, "customer" by the named
				// reference kind.
				t.Fatalf("%s: unusedData = %v, want %v", reference, got, want)
			}
		})
	}
}

// A cross-reference whose ToID spells a Data element's id but whose ToKind
// names another kind is not a Data reference. Counting by id alone marked the
// Data element used by a reference that pointed at something else.
func TestUnusedDataDoesNotCountAReferenceToAnotherKind(t *testing.T) {
	model := NewThreeElementModel("usage", "Usage")
	model.DataElements = []DataElement{{ID: "shared", Name: "Shared data"}}
	model.FunctionElements = []FunctionElement{{ID: "shared", Name: "Shared function"}}
	model.CrossReferences = []CrossReference{
		{ID: "x1", Kind: "function-to-data", FromKind: "function", FromID: "shared", ToKind: "function", ToID: "shared"},
	}

	if got, want := model.UnusedData(), []string{"shared"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unusedData = %v, want %v (the reference targets a function, not this data)", got, want)
	}
}

// A Data element nothing reaches is still reported: widening the reference kinds
// must not make the list empty.
func TestUnusedDataStillReportsAnElementNothingReaches(t *testing.T) {
	model := NewThreeElementModel("usage", "Usage")
	model.DataElements = []DataElement{
		{ID: "customer", Name: "Customer"},
		{ID: "memo", Name: "Memo"},
	}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "customer", Operations: "R"}}}}
	model.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "act", Name: "Act", FunctionIDs: []string{"submit"}}}}}

	if got, want := model.UnusedData(), []string{"memo"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unusedData = %v, want %v", got, want)
	}
}

// A manual activity is a legitimate element of the business model: the method
// contract keeps a Function-less TaskAction. It must not be reported as a
// missing Function mapping, and an activity that declares neither a Function nor
// manual must still be reported.
func TestMissingBusinessFunctionMappingRespectsManualActivities(t *testing.T) {
	model := NewThreeElementModel("usage", "Usage")
	model.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{
			{ID: "linked", Name: "Linked", FunctionIDs: []string{"submit"}},
			{ID: "phone", Name: "Phone", Manual: true},
			{ID: "unmapped", Name: "Unmapped"},
		}}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}

	if got, want := model.MissingBusinessFunctionMapping(), []string{"unmapped"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("missingBusinessMapping = %v, want %v", got, want)
	}
	if got := ValidateModel(model).MissingBusinessMapping; !reflect.DeepEqual(got, []string{"unmapped"}) {
		t.Fatalf("report carries %v, want [unmapped]", got)
	}
}

// The manual flag is part of the model document, so it travels through the
// admission rules and the fingerprint like any other declared field.
func TestManualActivitySurvivesDecodingAndFingerprinting(t *testing.T) {
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "manual",
  "name": "Manual activity",
  "businessElements": [
    {"id": "desk", "name": "Desk", "activities": [
      {"id": "phone", "name": "Phone", "manual": true}
    ]}
  ]
}`
	model, err := DecodeModel([]byte(document))
	if err != nil {
		t.Fatalf("a model declaring a manual activity was refused: %v", err)
	}
	if model.BusinessElements[0].Activities[0].Manual != true {
		t.Fatalf("the manual flag did not survive decoding: %+v", model.BusinessElements[0].Activities[0])
	}
	// A manual activity and one with the flag absent are different documents.
	withFlag := NewThreeElementModel("m", "M")
	withFlag.BusinessElements = model.BusinessElements
	withoutFlag := NewThreeElementModel("m", "M")
	without := model.BusinessElements[0]
	without.Activities = []BusinessActivity{{ID: "phone", Name: "Phone"}}
	withoutFlag.BusinessElements = []BusinessElement{without}
	if ModelFingerprint(withFlag) == ModelFingerprint(withoutFlag) {
		t.Fatal("the manual flag is not part of the model content")
	}
}

// The report's "unused" is a statement about the model document, so a model that
// declares no relation at all still reports the unlinked Data element. This pins
// that widening the reference kinds did not turn the check off.
func TestUnusedDataStaysAModelLevelStatement(t *testing.T) {
	model := NewThreeElementModel("usage", "Usage")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	report := ValidateModel(model)
	if got, want := report.UnusedData, []string{"order"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unusedData = %v, want %v", got, want)
	}
	if !report.OK {
		t.Fatalf("an unlinked Data element is not a structural error: %+v", report.Diagnostics)
	}
}
