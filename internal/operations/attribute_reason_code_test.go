package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"testing"

	"tei/internal/core"
)

// reasonCodeSectionPattern reads the closed set from the design document between
// the two HTML comment markers. The document table and AttributeReasonCodes are
// two representations of one vocabulary, and the test keeps them equal: a code
// added to the implementation without the table (or the table without the code)
// fails here.
var reasonCodeSectionPattern = regexp.MustCompile(`(?s)<!-- tei: attribute-reason-codes -->(.+?)<!-- /tei: attribute-reason-codes -->`)
var reasonCodeRowPattern = regexp.MustCompile("\\| `([a-z0-9-]+)` \\|")

func TestTheReasonCodeSetIsClosedAndDocumented(t *testing.T) {
	codes := AttributeReasonCodes()
	if len(codes) == 0 {
		t.Fatal("the reason-code set is empty")
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if seen[code] {
			t.Fatalf("reason code %q is listed twice", code)
		}
		seen[code] = true
	}

	documentPath := filepath.Join("..", "..", "plan", "design", "ATTRIBUTE_OPERATION_CONTRACT_2026-12.md")
	content, err := os.ReadFile(documentPath)
	if err != nil {
		t.Fatalf("read the design document: %v", err)
	}
	match := reasonCodeSectionPattern.FindStringSubmatch(string(content))
	if match == nil {
		t.Fatalf("the design document has no attribute-reason-codes table")
	}
	var documented []string
	for _, row := range reasonCodeRowPattern.FindAllStringSubmatch(match[1], -1) {
		documented = append(documented, row[1])
	}
	if len(documented) == 0 {
		t.Fatal("the design document's reason-code table is empty")
	}
	// The document groups the codes by facet; the implementation lists them in
	// report order. The comparison is over the set, not the order: a code that is
	// documented but not implemented (or the reverse) is the failure.
	sort.Strings(documented)
	implemented := append([]string(nil), codes...)
	sort.Strings(implemented)
	if !reflect.DeepEqual(documented, implemented) {
		t.Fatalf("documented reason codes=%v, implementation=%v", documented, implemented)
	}
}

// TestEveryNotDeclaredFacetNamesTheMissingDeclaration fixes what the code must
// mean: when a facet is not declared, the facet names the missing declaration
// with a code. A declared facet has no gap code, except editability, where the
// facet is declared but the operation states reasons it may not write.
func TestEveryNotDeclaredFacetNamesTheMissingDeclaration(t *testing.T) {
	world := attributeContractWorld()
	for _, operationID := range []core.CanonicalID{
		"app.create.sales.customer",
		"app.update.sales.customer",
	} {
		contract, err := BuildOperationContract(world, "app", operationID)
		if err != nil {
			t.Fatalf("build %s contract: %v", operationID, err)
		}
		assertFacetReasonCodes(t, string(operationID), contract)
	}

	// A read operation writes nothing; its key is not an edit. The facet carries
	// that code so a channel can explain why the value is not writable.
	read, err := BuildOperationContract(world, "app", "app.read.sales.customer")
	if err != nil {
		t.Fatalf("build the read contract: %v", err)
	}
	assertFacetReasonCodes(t, "app.read.sales.customer", read)
	found := false
	for _, facet := range read.AttributeContract.Attributes {
		for _, code := range facet.Editable.ReasonCodes {
			if code == reasonReadOperationWritesNothing {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("the read contract does not state read-operation-writes-nothing for its key")
	}
}

func assertFacetReasonCodes(t *testing.T, label string, contract OperationContract) {
	t.Helper()
	if contract.AttributeContract == nil {
		t.Fatalf("%s: no attribute contract", label)
	}
	closed := map[string]bool{}
	for _, code := range AttributeReasonCodes() {
		closed[code] = true
	}
	check := func(where, code string) {
		if code != "" && !closed[code] {
			t.Fatalf("%s: %s emits reason code %q outside the closed set", label, where, code)
		}
	}
	for _, facet := range contract.AttributeContract.Attributes {
		name := string(facet.Name)
		check(name+".initialValue", facet.InitialValue.ReasonCode)
		check(name+".derivation", facet.Derivation.ReasonCode)
		check(name+".required", facet.Required.ReasonCode)
		check(name+".checks", facet.Checks.ReasonCode)
		for _, code := range facet.Editable.ReasonCodes {
			check(name+".editable", code)
		}
		for _, code := range facet.SelectionRange.ReasonCodes {
			check(name+".selectionRange", code)
		}
		for _, code := range facet.RelatedUpdates.ReasonCodes {
			check(name+".relatedUpdates", code)
		}
		for _, relation := range facet.RelatedUpdates.Relations {
			check(name+".relatedUpdates.relation", relation.OnDeleteReasonCode)
		}

		if facet.InitialValue.State == attributeFacetNotDeclared && facet.InitialValue.ReasonCode == "" {
			t.Fatalf("%s: initialValue is not-declared without a reason code", name)
		}
		if facet.Derivation.State == attributeFacetNotDeclared && facet.Derivation.ReasonCode == "" {
			t.Fatalf("%s: derivation is not-declared without a reason code", name)
		}
		if !facet.Required.Required && facet.Required.ReasonCode == "" {
			t.Fatalf("%s: required=false without a reason code", name)
		}
		if !facet.Editable.Editable {
			if len(facet.Editable.ReasonCodes) == 0 || len(facet.Editable.Reasons) != len(facet.Editable.ReasonCodes) {
				t.Fatalf("%s: editable=false reason codes and reasons are not aligned: %+v", name, facet.Editable)
			}
		}
		if facet.SelectionRange.State == attributeFacetNotDeclared && len(facet.SelectionRange.ReasonCodes) == 0 {
			t.Fatalf("%s: selectionRange is not-declared without reason codes", name)
		}
		if facet.Checks.State == attributeFacetNotDeclared && facet.Checks.ReasonCode == "" {
			t.Fatalf("%s: checks is not-declared without a reason code", name)
		}
		if facet.RelatedUpdates.State == attributeFacetNotDeclared && len(facet.RelatedUpdates.ReasonCodes) == 0 {
			t.Fatalf("%s: relatedUpdates is not-declared without reason codes", name)
		}
		for _, relation := range facet.RelatedUpdates.Relations {
			if relation.OnDeleteState == attributeFacetNotDeclared && relation.OnDeleteReasonCode == "" {
				t.Fatalf("%s: relation %s has no on-delete policy and no reason code", name, relation.Relation)
			}
		}
	}
}

// TestTheSameReasonCodesReachTheContractTheGUITheAPIAndTheDialogue fixes the
// consumer side: a form field, a dialogue slot and the API document carry the
// contract's own facet, not a re-worded reason. Comparing the JSON form means a
// field added to one side only is caught as well as a changed code.
func TestTheSameReasonCodesReachTheContractTheGUITheAPIAndTheDialogue(t *testing.T) {
	world := attributeContractWorld()
	contract, err := BuildOperationContract(world, "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update contract: %v", err)
	}
	form, err := BuildOperationForm(world, "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update form: %v", err)
	}
	api, err := BuildOperationAPI(world, "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update API: %v", err)
	}
	channel, err := BuildDialogueChannel(world, "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	facets := attributeContractFacets(contract)

	// The update key is not editable; the code is the machine-readable reason.
	keyFacet := facets["sales.customer.customer_id"]
	if keyFacet.Editable.Editable || len(keyFacet.Editable.ReasonCodes) != 1 ||
		keyFacet.Editable.ReasonCodes[0] != reasonBusinessKeyNotAnEdit {
		t.Fatalf("key editable facet=%+v", keyFacet.Editable)
	}
	field := formFieldOf(t, form, "customer_id")
	if field.AttributeContract == nil || !reflect.DeepEqual(field.AttributeContract.Editable.ReasonCodes, keyFacet.Editable.ReasonCodes) {
		t.Fatalf("form field reason codes=%+v", field.AttributeContract)
	}
	slot := dialogueSlotOf(t, channel, "customer_id")
	if slot.AttributeContract == nil || !reflect.DeepEqual(slot.AttributeContract.Editable.ReasonCodes, keyFacet.Editable.ReasonCodes) {
		t.Fatalf("dialogue slot reason codes=%+v", slot.AttributeContract)
	}
	apiFacet := apiFacetOf(t, api, "customer_id")
	if !reflect.DeepEqual(apiFacet.Editable.ReasonCodes, keyFacet.Editable.ReasonCodes) {
		t.Fatalf("API facet reason codes=%v, want %v", apiFacet.Editable.ReasonCodes, keyFacet.Editable.ReasonCodes)
	}
	// The API carries the whole contract verbatim, so a consumer never has to
	// reassemble one facet from JSON Schema extensions and the contract document.
	if !sameContractJSON(t, api.XTeiOperation.AttributeContract, contract.AttributeContract) {
		t.Fatal("the API document's attribute contract differs from the operation contract's")
	}
}

func sameContractJSON(t *testing.T, a, b any) bool {
	t.Helper()
	encodedA, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("encode first contract: %v", err)
	}
	encodedB, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("encode second contract: %v", err)
	}
	return string(encodedA) == string(encodedB)
}

// editabilityCategory is an example consumer branch: it switches on the reason
// code alone, so a reworded or translated prose reason does not move the branch.
func editabilityCategory(code string) string {
	switch code {
	case reasonBusinessKeyNotAnEdit:
		return "identifier"
	case reasonImmutableAttribute:
		return "immutable"
	case reasonNoUpdateScope, reasonAttributeNotInUpdateScope:
		return "scope"
	case reasonReadOperationWritesNothing:
		return "read"
	}
	return "unknown"
}

// TestAConsumerBranchesOnTheCodeNotTheProse fixes the purpose of the closed set:
// a consumer chooses what to show or do from the code, not from the sentence.
func TestAConsumerBranchesOnTheCodeNotTheProse(t *testing.T) {
	world := attributeContractWorld()
	cases := []struct {
		operation string
		attribute core.CanonicalID
		want      string
	}{
		{"app.create.sales.customer", "sales.customer.code", "immutable"},
		{"app.update.sales.customer", "sales.customer.customer_id", "identifier"},
		{"app.read.sales.customer", "sales.customer.customer_id", "read"},
	}
	for _, testCase := range cases {
		contract, err := BuildOperationContract(world, "app", core.CanonicalID(testCase.operation))
		if err != nil {
			t.Fatalf("%s: %v", testCase.operation, err)
		}
		facet, ok := attributeContractFacets(contract)[testCase.attribute]
		if !ok {
			t.Fatalf("%s has no facet for %s", testCase.operation, testCase.attribute)
		}
		categories := []string{}
		for _, code := range facet.Editable.ReasonCodes {
			categories = append(categories, editabilityCategory(code))
		}
		if len(categories) != 1 || categories[0] != testCase.want {
			t.Fatalf("%s/%s editability categories=%v, want %q", testCase.operation, testCase.attribute, categories, testCase.want)
		}
	}
}
