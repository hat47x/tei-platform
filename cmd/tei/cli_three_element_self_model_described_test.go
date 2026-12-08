package main

import (
	"testing"
)

// The self-model claims to describe the shapes the CLI returns. A field the Go type
// has, and the response can emit, that the fixture never describes is invisible to a
// consumer reading only the model. #6689 broadened the omitempty check but it only
// inspects fields the fixture ALREADY describes (`if !described { continue }`), so an
// entirely undescribed field slipped through.
//
// Measured before the fix: a model with contradictory CRUD definitions produced
// `contradictoryCrudDefinitions` and `opposingCrudPairs` in the validate result, and
// the fixture described neither. `CandidateSet.notes` was the same case.
//
// This expectation requires every JSON field of a registered type to be described by
// the element that names that type. Two exemptions are deliberate and named here:
//
//   - `selfModelOmittedConstituents`: a ThreeElementModel field is a constituent type
//     described by its OWN element (dataElements is described by
//     dataElementDeclaration), so threeElementModel does not repeat every array.
//   - `selfModelWrapperFields`: the CLI adds fields the Go type does not have, which
//     the other direction of this check already covers.

// selfModelOmittedConstituents names ThreeElementModel fields whose shape is
// described by a separate element.
var selfModelOmittedConstituents = map[string]string{
	"ThreeElementModel.dataElements":     "dataElementDeclaration describes the element shape",
	"ThreeElementModel.functionElements": "functionElementDeclaration describes the element shape",
	"ThreeElementModel.businessElements": "businessElementDeclaration describes the element shape",
	"ThreeElementModel.crossReferences":  "crossReferenceDeclaration describes the element shape",
	"ThreeElementModel.crudDefinitions":  "crudDefinitionDeclaration describes the element shape",
	"ThreeElementModel.diagnostics":      "diagnosticDeclaration describes the element shape",
}

// Every JSON field of a registered type is described by the element naming it,
// unless the exemption above explains why not.
func TestSelfModelDescribesEveryJSONFieldOfItsTypes(t *testing.T) {
	model := loadSelfModel(t)

	for _, data := range model.DataElements {
		typeName := describedType(data.Description)
		if typeName == "" {
			continue
		}
		value, ok := selfModelTypes[typeName]
		if !ok {
			continue // another test reports an unknown type
		}

		described := map[string]bool{}
		for _, attr := range data.Attributes {
			described[attr.ID] = true
		}

		fields := jsonFieldNames(t, value)
		for _, field := range fields {
			if described[field] {
				continue
			}
			if reason, ok := selfModelOmittedConstituents[typeName+"."+field]; ok {
				_ = reason
				continue
			}
			t.Errorf("%s describes %s but does not describe its field %q; a consumer reading only the model cannot know the field exists (measured: validate emits it when non-empty)",
				data.ID, typeName, field)
		}
	}
}
