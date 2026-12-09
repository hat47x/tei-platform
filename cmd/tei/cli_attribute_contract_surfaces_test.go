package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
)

// TestTheCLIFormAndAPIReadOneAttributeContract fixes the CLI side of the
// consistency: `tei operation-form`, `tei operation-contract` and
// `tei operation-api` are three read projections of one contract, so the facets a
// screen and an integrator receive are the contract's facets, not a second
// derivation. The comparison is run through the shipped command functions and the
// reference Workspace, so a divergence between commands is caught, not only a
// divergence between package-level helpers.
func TestTheCLIFormAndAPIReadOneAttributeContract(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	outDir := t.TempDir()
	contractPath := filepath.Join(outDir, "contract.json")
	formPath := filepath.Join(outDir, "form.json")
	apiPath := filepath.Join(outDir, "api.json")
	const application = "order_entry"
	const operation = "order_entry.update.sales.order"

	if err := runOperationContractCommand(root, application, operation, contractPath); err != nil {
		t.Fatalf("tei operation-contract: %v", err)
	}
	if err := runOperationFormCommand(root, application, operation, "json", formPath); err != nil {
		t.Fatalf("tei operation-form: %v", err)
	}
	if err := runOperationAPICommand(root, application, operation, apiPath); err != nil {
		t.Fatalf("tei operation-api: %v", err)
	}

	var contract operations.OperationContract
	readAttributeContractJSON(t, contractPath, &contract)
	var form operations.OperationForm
	readAttributeContractJSON(t, formPath, &form)
	var api operations.OperationAPI
	readAttributeContractJSON(t, apiPath, &api)

	if contract.AttributeContract == nil {
		t.Fatal("the CLI contract carries no attribute contract")
	}
	facets := map[string]operations.AttributeOperationContract{}
	for _, facet := range contract.AttributeContract.Attributes {
		facets[string(facet.Attribute)] = facet
	}
	// The CLI contract carries the closed reason codes, so a script that reads
	// the CLI output has the same machine-readable "why" as the GUI.
	keyAttribute := "sales.order.order_id"
	keyFacet, ok := facets[keyAttribute]
	if !ok {
		t.Fatalf("the CLI contract has no facet for %s", keyAttribute)
	}
	if keyFacet.InitialValue.ReasonCode != "no-value-clause" {
		t.Fatalf("initial value reasonCode=%q", keyFacet.InitialValue.ReasonCode)
	}
	if keyFacet.Derivation.ReasonCode != "no-derivation-declaration" {
		t.Fatalf("derivation reasonCode=%q", keyFacet.Derivation.ReasonCode)
	}
	if len(keyFacet.Editable.ReasonCodes) != 1 || keyFacet.Editable.ReasonCodes[0] != "business-key-not-an-edit" {
		t.Fatalf("editable reasonCodes=%v", keyFacet.Editable.ReasonCodes)
	}
	if !reflectDeepEqualJSON(t, keyFacet.SelectionRange.ReasonCodes, []string{"no-value-vocabulary", "no-max-length"}) {
		t.Fatalf("selection reasonCodes=%v", keyFacet.SelectionRange.ReasonCodes)
	}
	if keyFacet.Checks.ReasonCode != "no-check-rule" {
		t.Fatalf("checks reasonCode=%q", keyFacet.Checks.ReasonCode)
	}
	if !reflectDeepEqualJSON(t, keyFacet.RelatedUpdates.ReasonCodes, []string{"no-relation-key"}) {
		t.Fatalf("related reasonCodes=%v", keyFacet.RelatedUpdates.ReasonCodes)
	}
	// The API document carries the whole attribute contract verbatim, closed
	// reason codes included: an API consumer reads the same codes as the form.
	if api.XTeiOperation.AttributeContract == nil {
		t.Fatal("the API document carries no attribute contract")
	}
	if !reflectDeepEqualJSON(t, api.XTeiOperation.AttributeContract, contract.AttributeContract) {
		t.Fatal("the API document's attribute contract differs from the CLI contract")
	}

	// The form carries the contract's facet for every field it renders.
	for _, field := range form.Fields {
		if field.AttributeContract == nil {
			continue
		}
		want, ok := facets[string(field.Attribute)]
		if !ok {
			t.Fatalf("form field %s carries a facet the contract does not state", field.Name)
		}
		if !reflectDeepEqualJSON(t, *field.AttributeContract, want) {
			t.Fatalf("form field %s facet differs from the CLI contract", field.Name)
		}
	}
	// The update key is the declared business key; the API states the same
	// editability the contract states, with the contract's reason.
	keyed := map[string]operations.AttributeOperationContract{}
	for _, field := range contract.BusinessKey {
		if facet, ok := facets[string(field.Attribute)]; ok {
			keyed[string(field.Attribute)] = facet
		}
	}
	requestName := operation + "Input"
	schemas := api.Components.Schemas
	request, ok := schemas[requestName].(map[string]any)
	if !ok {
		t.Fatalf("the API document has no request schema %q", requestName)
	}
	properties, ok := request["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the request schema has no properties")
	}
	if len(keyed) == 0 {
		t.Fatal("the contract states no business key facet")
	}
	for _, field := range contract.BusinessKey {
		name := attributeLocalName(field.Attribute)
		facet := keyed[string(field.Attribute)]
		property, ok := properties[name].(map[string]any)
		if !ok {
			t.Fatalf("the request schema has no property %q for the business key", name)
		}
		if facet.Editable.Editable {
			if _, stated := property["x-tei-editable"]; stated {
				t.Fatalf("the API states x-tei-editable for the editable key %s", name)
			}
			continue
		}
		if property["x-tei-editable"] != false {
			t.Fatalf("the API states x-tei-editable=%v for the non-editable key %s", property["x-tei-editable"], name)
		}
		if got, want := property["x-tei-editability-reason"], strings.Join(facet.Editable.Reasons, "; "); got != want {
			t.Fatalf("the API reason for %s=%v, want %q", name, got, want)
		}
		// The form renders the same key as a control the caller must not edit,
		// while the caller still has to state it as the request key.
		formField := formFieldByAttribute(form, string(field.Attribute))
		if formField == nil {
			t.Fatalf("the form does not render the business key %s", name)
		}
		if !formField.ReadOnly {
			t.Fatalf("the form renders the non-editable key %s as editable", name)
		}
	}
}

func readAttributeContractJSON(t *testing.T, path string, into any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(content, into); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

// attributeLocalName is the transport name a form, the CLI and the API body use:
// the last dot-separated segment of the canonical attribute ID.
func attributeLocalName(attribute core.CanonicalID) string {
	raw := string(attribute)
	if index := strings.LastIndex(raw, "."); index >= 0 {
		return raw[index+1:]
	}
	return raw
}

func reflectDeepEqualJSON(t *testing.T, a, b any) bool {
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

func formFieldByAttribute(form operations.OperationForm, attribute string) *operations.FormField {
	for i := range form.Fields {
		if string(form.Fields[i].Attribute) == attribute {
			return &form.Fields[i]
		}
	}
	return nil
}
