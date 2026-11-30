package threeelement

import (
	"os"
	"testing"
)

// #6113 TE-MS-01 kept three vocabularies open: an attribute's Type, a business
// element's Role, and a CRUD definition's Source. Each is a declaration a reader
// uses, and each accepted any string while the derived tables carried it
// through. These expectations are written from the vocabularies, not from the
// diagnostic codes.

// A type outside the vocabulary is reported, while the vocabulary members are
// accepted.
func TestValidateReportsAnAttributeTypeOutsideTheVocabulary(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
			{ID: "note", Name: "Note", Type: "not-a-declared-type"},
		}}}
	codes := map[string]bool{}
	for _, diagnostic := range model.Validate() {
		codes[diagnostic.Code] = true
	}
	if !codes["UNKNOWN_ATTRIBUTE_TYPE"] {
		t.Fatalf("a type outside the vocabulary was accepted silently: %+v", model.Validate())
	}
	if codes["EMPTY_ATTRIBUTE_TYPE"] {
		t.Fatalf("a stated type was treated as absent")
	}
}

// Every member of the published type vocabulary is accepted, so the set the
// package exports is the set Validate honours.
func TestEveryPublishedAttributeTypeIsAccepted(t *testing.T) {
	for _, declaredType := range dataAttributeTypeList {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{ID: "order", Name: "Order",
			Attributes: []DataAttribute{{ID: "a", Name: "A", Type: declaredType}}}}
		for _, diagnostic := range model.Validate() {
			if diagnostic.Code == "UNKNOWN_ATTRIBUTE_TYPE" {
				t.Fatalf("published type %q was rejected", declaredType)
			}
		}
	}
}

// A role outside the vocabulary is reported; the three published roles are not.
func TestValidateReportsABusinessRoleOutsideTheVocabulary(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.BusinessElements = []BusinessElement{
		{ID: "desk", Name: "Desk", Role: "not-a-declared-role"},
		{ID: "clerk", Name: "Clerk", Role: "role"},
	}
	codes := map[string]bool{}
	for _, diagnostic := range model.Validate() {
		codes[diagnostic.Code] = true
	}
	if !codes["UNKNOWN_BUSINESS_ROLE"] {
		t.Fatalf("a role outside the vocabulary was accepted silently: %+v", model.Validate())
	}
}

// An absent role means the declaration is absent, which is not a claim outside
// the vocabulary.
func TestValidateDoesNotReportAnAbsentBusinessRole(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk"}}
	for _, diagnostic := range model.Validate() {
		if diagnostic.Code == "UNKNOWN_BUSINESS_ROLE" {
			t.Fatalf("an absent role was reported as unknown: %+v", diagnostic)
		}
	}
}

// A CRUD source outside the vocabulary is reported, and an absent source stays
// the historical default.
func TestValidateReportsACRUDSourceOutsideTheVocabulary(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "stated", FunctionID: "submit", DataID: "order", Create: true, Source: "not-a-declared-source"},
		{ID: "inferred", FunctionID: "submit", DataID: "order", Read: true, Source: "inferred"},
		{ID: "absent", FunctionID: "submit", DataID: "order", Update: true},
	}
	codes := map[string]bool{}
	for _, diagnostic := range model.Validate() {
		codes[diagnostic.Code] = true
	}
	if !codes["UNKNOWN_CRUD_SOURCE"] {
		t.Fatalf("a source outside the vocabulary was accepted silently: %+v", model.Validate())
	}
}

// Every published source is accepted.
func TestEveryPublishedCRUDSourceIsAccepted(t *testing.T) {
	for _, source := range crudDefinitionSourceList {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
		model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
		model.CRUDDefinitions = []CRUDDefinition{
			{ID: "c", FunctionID: "submit", DataID: "order", Read: true, Source: source},
		}
		for _, diagnostic := range model.Validate() {
			if diagnostic.Code == "UNKNOWN_CRUD_SOURCE" {
				t.Fatalf("published source %q was rejected", source)
			}
		}
	}
}

// The vocabularies are published as package values, so a caller can learn the
// accepted set without parsing a diagnostic message.
func TestRemainingVocabulariesArePublishedValues(t *testing.T) {
	if len(dataAttributeTypeList) == 0 || len(businessElementRoleList) == 0 || len(crudDefinitionSourceList) == 0 {
		t.Fatalf("a vocabulary is empty")
	}
	for _, value := range crudDefinitionSourceList {
		if _, ok := crudDefinitionSources[value]; !ok {
			t.Fatalf("source set is out of step with the list at %q", value)
		}
	}
	for _, value := range businessElementRoleList {
		if _, ok := businessElementRoles[value]; !ok {
			t.Fatalf("role set is out of step with the list at %q", value)
		}
	}
	for _, value := range dataAttributeTypeList {
		if _, ok := dataAttributeTypes[value]; !ok {
			t.Fatalf("type set is out of step with the list at %q", value)
		}
	}
}

// The shipped fixtures stay clean: the vocabulary does not turn the order-system
// or the self-description models into warnings.
func TestShippedModelsStayInsideTheNewVocabularies(t *testing.T) {
	for _, path := range []string{
		"../../testdata/three-element/order-system/model.json",
		"../../testdata/three-element/tei-self-model/model.json",
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		model, err := DecodeModel(raw)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, diagnostic := range model.Validate() {
			switch diagnostic.Code {
			case "UNKNOWN_ATTRIBUTE_TYPE", "UNKNOWN_BUSINESS_ROLE", "UNKNOWN_CRUD_SOURCE":
				t.Fatalf("%s is outside the published vocabulary: %+v", path, diagnostic)
			}
		}
	}
}

// The CRUD source values are constants so the writer and the vocabulary cannot
// drift: GenerateCRUDTable writes CRUDSourceDerived for a pair it derived, and a
// CRUDDefinition states its own source from the same set (#6309).
func TestCRUDSourceConstantsNameThePublishedValues(t *testing.T) {
	if CRUDSourceDeclared != "declared" || CRUDSourceDerived != "derived" || CRUDSourceInferred != "inferred" {
		t.Fatalf("a CRUD source constant does not name its documented value")
	}
	for _, constant := range []string{CRUDSourceDeclared, CRUDSourceDerived, CRUDSourceInferred} {
		if _, ok := crudDefinitionSources[constant]; !ok {
			t.Fatalf("the set is out of step with the constants at %q", constant)
		}
	}
	if len(crudDefinitionSourceList) != 3 {
		t.Fatalf("crudDefinitionSourceList has %d values, want 3", len(crudDefinitionSourceList))
	}
}

// The derived rows GenerateCRUDTable writes use the published constant, so the
// emitted string and the vocabulary are the same value.
func TestDerivedCRUDRowsUseThePublishedConstant(t *testing.T) {
	model := NewThreeElementModel("m", "Same")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "C"}}}}

	table := GenerateCRUDTable(model)
	if len(table) == 0 {
		t.Fatalf("no rows were derived")
	}
	for _, row := range table {
		if row.Source != CRUDSourceDerived {
			t.Fatalf("derived row source = %q, want %q", row.Source, CRUDSourceDerived)
		}
	}
}
