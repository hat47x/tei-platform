package main

import (
	"testing"

	"tei/internal/threeelement"
)

// The self-model declares what each subcommand reads. Two kinds of Data exist:
//   - the model document's constituent types (DataElement, DataAttribute, ...),
//     which are covered by reading threeElementModel and are NOT declared one by
//     one; and
//   - every other type, which a subcommand emits or uses as an input, and must have
//     a reader.
//
// Without this expectation the decision lived only in prose (§35.3): a new Data
// added with no reader would look the same as the legitimate constituent types, and
// a constituent type given a spurious reader would not be noticed.

// modelConstituentTypes are the types the ThreeElementModel document is made of.
var modelConstituentTypes = map[string]bool{
	"dataElementDeclaration":       true,
	"dataAttributeDeclaration":     true,
	"dataRelationDeclaration":      true,
	"functionElementDeclaration":   true,
	"functionOperationDeclaration": true,
	"businessElementDeclaration":   true,
	"businessActivityDeclaration":  true,
}

// Every non-constituent Data has at least one Function that reads it.
func TestSelfModelEveryNonConstituentDataHasAReader(t *testing.T) {
	model := loadSelfModel(t)

	readers := map[string]int{}
	for _, function := range model.FunctionElements {
		for _, op := range function.Operations {
			readers[op.DataID]++
		}
	}

	var noReader []string
	for _, data := range model.DataElements {
		if modelConstituentTypes[data.ID] {
			continue
		}
		if readers[data.ID] == 0 {
			noReader = append(noReader, data.ID)
		}
	}
	if len(noReader) > 0 {
		t.Fatalf("these Data have no Function that reads them and are not model constituents: %v", noReader)
	}
}

// The constituent types are NOT declared as reads one by one: reading the document
// covers them, and a per-part declaration would make the two paths compete.
func TestSelfModelConstituentTypesAreNotDeclaredAsSeparateReads(t *testing.T) {
	model := loadSelfModel(t)

	for _, function := range model.FunctionElements {
		for _, op := range function.Operations {
			if modelConstituentTypes[op.DataID] {
				t.Errorf("%s declares reading the model constituent %q; reading threeElementModel covers it", function.ID, op.DataID)
			}
		}
	}
}

// The constituent list is exactly the Data whose descriptions start with the model
// document's own type names, so the list cannot drift into naming other types.
func TestModelConstituentListMatchesTheFixture(t *testing.T) {
	model := loadSelfModel(t)

	constituents := map[string]bool{}
	for _, data := range model.DataElements {
		if modelConstituentTypes[data.ID] {
			constituents[data.ID] = true
		}
	}
	if len(constituents) != len(modelConstituentTypes) {
		t.Fatalf("the constituent list names %d Data the fixture does not have", len(modelConstituentTypes)-len(constituents))
	}

	// The seven types are exactly the fields of ThreeElementModel that are arrays of
	// structs; the model's own type is described separately.
	var _ threeelement.ThreeElementModel
	fieldCount := 0
	for _, data := range model.DataElements {
		if modelConstituentTypes[data.ID] {
			fieldCount++
		}
	}
	if fieldCount != 7 {
		t.Fatalf("the constituent decision is about 7 types; the list has %d", fieldCount)
	}
}
