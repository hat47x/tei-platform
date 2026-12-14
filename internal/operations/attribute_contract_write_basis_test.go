package operations

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// TestEveryKindStatesItsWriteBasis fixes the write basis of each operation kind
// (ADR-0051 §2.5, #8534): list and read cannot save; create's inputs are the
// edits it may apply; update writes only its derived scope and never the key;
// save_collection's header inputs are the key and the detail set, so no header
// attribute is stated as writable. The expectations are written from the rule,
// not from the output: each case states the code that must explain the answer.
func TestEveryKindStatesItsWriteBasis(t *testing.T) {
	world := attributeContractWorld()

	t.Run("list and read cannot save", func(t *testing.T) {
		for _, operationID := range []core.CanonicalID{
			"app.list.sales.customer",
			"app.read.sales.customer",
		} {
			contract, err := BuildOperationContract(world, "app", operationID)
			if err != nil {
				t.Fatalf("%s: %v", operationID, err)
			}
			if contract.AttributeContract == nil || len(contract.AttributeContract.Attributes) == 0 {
				t.Fatalf("%s: no facets were derived", operationID)
			}
			for _, facet := range contract.AttributeContract.Attributes {
				if facet.Editable.Editable {
					t.Fatalf("%s/%s is editable; the kind cannot save", operationID, facet.Name)
				}
				if !containsCode(facet.Editable.ReasonCodes, reasonReadOperationWritesNothing) {
					t.Fatalf("%s/%s editability codes=%v, want %q", operationID, facet.Name, facet.Editable.ReasonCodes, reasonReadOperationWritesNothing)
				}
			}
		}
	})

	t.Run("create writes the inputs it takes", func(t *testing.T) {
		contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
		if err != nil {
			t.Fatalf("build the create contract: %v", err)
		}
		inputs := map[core.CanonicalID]bool{}
		for _, input := range contract.Inputs {
			inputs[input.Attribute] = true
		}
		for _, facet := range contract.AttributeContract.Attributes {
			// An immutable attribute is denied whatever the kind; every other
			// facet is an input of this create, so it is an edit it may apply.
			if facet.Attribute == "sales.customer.code" {
				if facet.Editable.Editable || !containsCode(facet.Editable.ReasonCodes, reasonImmutableAttribute) {
					t.Fatalf("immutable facet=%+v", facet.Editable)
				}
				continue
			}
			if !inputs[facet.Attribute] {
				t.Fatalf("%s has a facet but is not an input of the create", facet.Attribute)
			}
			if !facet.Editable.Editable {
				t.Fatalf("%s is not editable although it is an input: %+v", facet.Attribute, facet.Editable)
			}
		}
	})

	t.Run("update writes only its derived scope", func(t *testing.T) {
		contract, err := BuildOperationContract(world, "app", "app.update.sales.customer")
		if err != nil {
			t.Fatalf("build the update contract: %v", err)
		}
		if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
			t.Fatalf("the fixture no longer derives an update scope: %+v", contract.UpdateScope)
		}
		scope := map[core.CanonicalID]bool{}
		for _, attributeID := range contract.UpdateScope.Attributes {
			scope[attributeID] = true
		}
		for _, facet := range contract.AttributeContract.Attributes {
			if facet.Attribute == "sales.customer.customer_id" {
				if facet.Editable.Editable || !containsCode(facet.Editable.ReasonCodes, reasonBusinessKeyNotAnEdit) {
					t.Fatalf("key facet=%+v", facet.Editable)
				}
				continue
			}
			if !scope[facet.Attribute] {
				t.Fatalf("%s has a facet outside the derived scope", facet.Attribute)
			}
			if !facet.Editable.Editable {
				t.Fatalf("%s is inside the scope but not editable: %+v", facet.Attribute, facet.Editable)
			}
		}
	})

	t.Run("save_collection states no header edit", func(t *testing.T) {
		contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", "order_entry.save_collection.sales.order")
		if err != nil {
			t.Fatalf("build the save_collection contract: %v", err)
		}
		if contract.DetailSet == nil {
			t.Fatal("the save_collection contract carries no detail set")
		}
		if contract.AttributeContract == nil || len(contract.AttributeContract.Attributes) == 0 {
			t.Fatal("the save_collection contract carries no header facets")
		}
		for _, facet := range contract.AttributeContract.Attributes {
			if facet.Editable.Editable {
				t.Fatalf("%s is editable; the header's inputs are the key and the detail set", facet.Name)
			}
			if !containsCode(facet.Editable.ReasonCodes, reasonBusinessKeyNotAnEdit) &&
				!containsCode(facet.Editable.ReasonCodes, reasonNoUpdateScope) {
				t.Fatalf("%s editability codes=%v, want a key or scope refusal", facet.Name, facet.Editable.ReasonCodes)
			}
		}
	})
}

// TestAnUnknownOperationKindIsNotReadAsPermission fixes Q1 at the facet: an
// operation kind outside the closed set is refused with
// unsupported-operation-kind, never read as permission to edit.
func TestAnUnknownOperationKindIsNotReadAsPermission(t *testing.T) {
	world := attributeContractWorld()
	data := semantic.Data{}
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID == "sales.customer" {
				data = candidate
			}
		}
	}
	if data.ID == "" {
		t.Fatal("the fixture lost its sales.customer data")
	}
	contract := OperationContract{
		Kind:        "retire",
		BusinessKey: []ContractField{{Attribute: "sales.customer.customer_id"}},
	}
	facets := attributeContractFor(world, contract, data)
	if facets == nil || len(facets.Attributes) == 0 {
		t.Fatal("the unknown-kind contract derived no facets; the refusal must be stated, not absent")
	}
	for _, facet := range facets.Attributes {
		if facet.Editable.Editable {
			t.Fatalf("%s is editable for an unknown kind", facet.Name)
		}
		if !containsCode(facet.Editable.ReasonCodes, reasonUnsupportedOperationKind) {
			t.Fatalf("%s editability codes=%v, want %q", facet.Name, facet.Editable.ReasonCodes, reasonUnsupportedOperationKind)
		}
	}
}

// TestAnUnknownReasonCodeIsDisplayedButNotBranchedOn fixes the N1 reading of the
// closed set: a consumer shows a code it does not know and does not turn it into
// an allow or a denial. The JSON keeps the code verbatim so an older reader
// neither drops it nor reinterprets it.
func TestAnUnknownReasonCodeIsDisplayedButNotBranchedOn(t *testing.T) {
	document := []byte(`{"editable":false,"reasonCodes":["unsupported-operation-kind","future-code"]}`)
	var facet EditableFacet
	if err := json.Unmarshal(document, &facet); err != nil {
		t.Fatalf("decode the facet: %v", err)
	}
	if len(facet.ReasonCodes) != 2 || facet.ReasonCodes[0] != reasonUnsupportedOperationKind || facet.ReasonCodes[1] != "future-code" {
		t.Fatalf("reason codes did not round-trip: %v", facet.ReasonCodes)
	}
	if editabilityCategory("future-code") != "unknown" {
		t.Fatal("an unknown code was branched on instead of displayed")
	}
	// Re-encoding keeps the unknown code: a strict consumer downstream sees what
	// this document said, not a value this reader invented.
	encoded, err := json.Marshal(facet)
	if err != nil {
		t.Fatalf("encode the facet: %v", err)
	}
	var roundTrip map[string]any
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatalf("decode the round trip: %v", err)
	}
	codes, _ := roundTrip["reasonCodes"].([]any)
	if len(codes) != 2 || codes[1] != "future-code" {
		t.Fatalf("the unknown code was lost on re-encoding: %v", roundTrip)
	}
}

func containsCode(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

// TestTheValidateCheckAcceptsEveryKindTheSurfaceDerives fixes that the new
// validate check does not fire on a correct World: every kind the derivation
// emits is in the closed set. The reject side is pinned below on the diagnostic
// the check emits, because the surface itself cannot emit a kind outside the set.
func TestTheValidateCheckAcceptsEveryKindTheSurfaceDerives(t *testing.T) {
	for name, world := range map[string]ir.World{
		"hand-written attribute World": attributeContractWorld(),
		"collection World":             collectionTestWorld(true),
	} {
		if diagnostics := OperationKindDiagnostics(world); len(diagnostics) != 0 {
			t.Fatalf("%s: the validate check reported %+v", name, diagnostics)
		}
	}
}

// TestAnUnregisteredKindIsAnErrorDiagnostic fixes the reject side of the
// validate check: the diagnostic names the operation and the kind, and its code
// is UNKNOWN_OPERATION_KIND so a consumer reads a code, not prose.
func TestAnUnregisteredKindIsAnErrorDiagnostic(t *testing.T) {
	diagnostic := unknownOperationKindDiagnostic("app.merge.sales.customer kind=merge")
	if diagnostic.Code != "UNKNOWN_OPERATION_KIND" {
		t.Fatalf("diagnostic code=%q", diagnostic.Code)
	}
	if diagnostic.Severity != validation.Error {
		t.Fatalf("diagnostic severity=%q; an unregistered kind is refused, not warned about", diagnostic.Severity)
	}
	if !strings.Contains(diagnostic.Message, "app.merge.sales.customer") || !strings.Contains(diagnostic.Message, "merge") {
		t.Fatalf("diagnostic message does not name the operation and kind: %s", diagnostic.Message)
	}
	if !strings.Contains(diagnostic.Message, "list, read, create, update, save_collection, command") {
		t.Fatalf("diagnostic message does not name the closed set: %s", diagnostic.Message)
	}
}

// TestOperationKindsOutsideTheSetNamesTheKind fixes the validate-side check:
// an unregistered kind is reported by operation and kind, not silently sorted in.
func TestOperationKindsOutsideTheSetNamesTheKind(t *testing.T) {
	ops := []Operation{
		{ID: "app.list.sales.customer", Kind: "list"},
		{ID: "app.merge.sales.customer", Kind: "merge"},
		{ID: "app.read.sales.customer", Kind: "read"},
	}
	got := OperationKindsOutsideTheSet(ops)
	want := []string{"app.merge.sales.customer kind=merge"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outside-set kinds=%v, want %v", got, want)
	}
	for _, kind := range OperationKinds {
		if !IsKnownOperationKind(kind) {
			t.Fatalf("OperationKinds lists %q but IsKnownOperationKind rejects it", kind)
		}
	}
	if IsKnownOperationKind("merge") {
		t.Fatal("IsKnownOperationKind accepted a kind outside the set")
	}
}
