package studiohost

import (
	"encoding/json"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// TestTheStudioFormCarriesTheOperationAttributeContract fixes the GUI-side
// consistency: the Studio host answers a form by deriving it from the same World
// the CLI does, so the attribute facets a screen receives are the contract's
// facets. A screen that re-derived an initial value, a selection range or an
// editability rule from the flat field flags would be a second meaning.
func TestTheStudioFormCarriesTheOperationAttributeContract(t *testing.T) {
	root := referenceWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference Workspace: %v", err)
	}
	contract, err := operations.BuildOperationContract(loaded.World, "order_entry", "order_entry.create.sales.order")
	if err != nil {
		t.Fatalf("derive the operation contract: %v", err)
	}
	if contract.AttributeContract == nil {
		t.Fatal("the operation contract carries no attribute contract")
	}
	facets := map[core.CanonicalID]operations.AttributeOperationContract{}
	for _, facet := range contract.AttributeContract.Attributes {
		facets[facet.Attribute] = facet
	}

	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewOperationForm("workspace-1", "order_entry", "order_entry.create.sales.order")
	if !response.OK || response.Value == nil {
		t.Fatalf("form=%+v failure=%+v", response, response.Failure)
	}
	form := response.Value
	if len(form.Fields) == 0 {
		t.Fatal("the Studio form asks for nothing")
	}
	for _, field := range form.Fields {
		if field.AttributeContract == nil {
			t.Fatalf("Studio field %s carries no attribute contract; the screen would have to derive it", field.Name)
		}
		// The screen gets exactly the contract's facet, byte for byte: the JSON
		// comparison also catches a field added to one side only.
		if !sameJSON(t, field.AttributeContract, facets[field.Attribute]) {
			t.Fatalf("Studio field %s carries a facet that differs from the contract", field.Name)
		}
	}
	// The GUI receives the same authority limit as the CLI contract: it is not
	// execution authority.
	assertAuthorityLimit(t, contract.AttributeContract.AuthorityLimits, "attribute-contract-is-not-execution-authority")
}

// sameJSON compares two contract values by their JSON form, so a field added to
// one side only is caught as well as a changed value.
func sameJSON(t *testing.T, a, b any) bool {
	t.Helper()
	encodedA, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("encode first value: %v", err)
	}
	encodedB, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("encode second value: %v", err)
	}
	return string(encodedA) == string(encodedB)
}
