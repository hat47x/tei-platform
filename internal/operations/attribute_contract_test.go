package operations

import (
	"reflect"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// stringValuePtr and widthPtr are fixtures for the attribute declarations: a nil
// pointer means "no clause", which is a different declaration from an explicit
// empty value or a value.
func stringValuePtr(value string) *string { return &value }

func widthPtr(width int) *int { return &width }

// attributeContractWorld is a hand-written World whose every declaration is
// known, so each derived facet can be compared with the declaration it claims to
// read. It is independent of the reference Workspace: a facet test that only
// re-read the reference data would not say which declaration produced which part.
func attributeContractWorld() ir.World {
	width := 20
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Types: []semantic.Type{
				{ID: "std.identifier", Symbol: "identifier", Kind: semantic.TypePrimitive},
				{ID: "std.text", Symbol: "text", Kind: semantic.TypePrimitive},
				{ID: "std.integer", Symbol: "integer", Kind: semantic.TypePrimitive},
				{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
				{ID: "sales.status", Symbol: "status", Kind: semantic.TypeAlias, Underlying: "std.text", Values: []string{"open", "closed"}},
			},
			Data: []semantic.Data{{
				ID: "sales.customer",
				Attributes: []semantic.Attribute{
					{ID: "sales.customer.customer_id", Symbol: "customerId", TypeRef: "std.identifier", Required: true},
					{ID: "sales.customer.name", Symbol: "name", TypeRef: "std.text", Required: true, Value: stringValuePtr("NEW")},
					{ID: "sales.customer.status", Symbol: "status", TypeRef: "sales.status", Value: stringValuePtr("")},
					{ID: "sales.customer.memo", Symbol: "memo", TypeRef: "std.text", MaxLength: &width},
					{ID: "sales.customer.tier", Symbol: "tier", TypeRef: "std.integer", Value: stringValuePtr("3")},
					{ID: "sales.customer.created_on", Symbol: "createdOn", TypeRef: "std.date"},
					{ID: "sales.customer.updated_on", Symbol: "updatedOn", TypeRef: "std.date"},
					{ID: "sales.customer.code", Symbol: "code", TypeRef: "std.text", Immutable: true},
				},
				Relations: []semantic.Relation{
					{
						ID:          "sales.customer.order_ref",
						Symbol:      "orderRef",
						Target:      "sales.order",
						Cardinality: semantic.CardinalityMany,
						Keys:        []semantic.RelationKey{{SourceAttribute: "sales.customer.customer_id", TargetAttribute: "sales.order.customer_id"}},
						OnDelete:    "restrict",
					},
					{
						ID:          "sales.customer.note_ref",
						Symbol:      "noteRef",
						Target:      "sales.note",
						Cardinality: semantic.CardinalityOne,
						Keys:        []semantic.RelationKey{{SourceAttribute: "sales.customer.name", TargetAttribute: "sales.note.ref"}},
					},
				},
				CandidateKeys: []semantic.CandidateKey{{
					ID:         "sales.customer.identity",
					Symbol:     "identity",
					Attributes: []core.CanonicalID{"sales.customer.customer_id"},
				}},
			}},
			Validations: []semantic.Validation{
				{ID: "sales.customer.name_present", Symbol: "namePresent", Kind: semantic.ValidationPositive, Attribute: "sales.customer.name"},
				{ID: "sales.customer.tier_positive", Symbol: "tierPositive", Kind: semantic.ValidationPositive, Attribute: "sales.customer.tier"},
				{ID: "sales.customer.updated_not_after", Symbol: "updatedNotAfter", Kind: semantic.ValidationNotAfter, Attribute: "sales.customer.updated_on", Compared: "sales.customer.created_on"},
				{ID: "sales.customer.memo_required_if", Symbol: "memoRequiredIf", Kind: semantic.ValidationRequiredIf, Attribute: "sales.customer.memo", Compared: "sales.customer.name"},
			},
			Capabilities: []semantic.Capability{
				{
					ID:     "sales.customer.register",
					Inputs: []semantic.Parameter{{Name: "customer", Type: "sales.customer"}},
					Outcomes: []semantic.Outcome{
						{Name: "created", Payload: "sales.customer"},
						{Name: "duplicate", Payload: "sales.customer"},
					},
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.customer"},
				},
				{
					ID:     "sales.customer.rename",
					Inputs: []semantic.Parameter{{Name: "customer", Type: "sales.customer"}},
					Outcomes: []semantic.Outcome{
						{Name: "saved", Payload: "sales.customer"},
						{Name: "conflict", Payload: "sales.customer"},
					},
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.customer"},
				},
			},
		}},
		Applications: []application.Application{{
			ID:           "app",
			SemanticUses: []core.CanonicalID{"sales"},
			Validations: []core.CanonicalID{
				"sales.customer.name_present",
				"sales.customer.tier_positive",
				"sales.customer.updated_not_after",
				"sales.customer.memo_required_if",
			},
			Databases: []application.DatabaseRequirement{{
				Alias:          "sales",
				TargetDatabase: "sales_core",
				Access:         database.AccessReadWrite,
				RequiredContracts: []database.ContractRequirement{
					{ContractID: "sales_core.customer", CompatibleMajor: 1},
				},
			}},
		}},
		Databases: []database.Database{{
			ID:        "sales_core",
			Kind:      "relational",
			Ownership: database.OwnershipManagedHere,
			Contracts: []database.Contract{{
				ID:      "sales_core.customer",
				Version: database.ContractVersion{Major: 1, Minor: 0},
				Reads:   []core.CanonicalID{"sales.customer"},
				Writes:  []core.CanonicalID{"sales.customer.status", "sales.customer.memo"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "sales_core.customer",
			Database:     "sales_core",
			SemanticData: "sales.customer",
			Table:        "public.customers",
			PrimaryKey:   []core.CanonicalID{"sales.customer.customer_id"},
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.customer.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "sales.customer.name", Column: "name", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "sales.customer.status", Column: "status", Storage: persistence.StorageVarchar},
				{Attribute: "sales.customer.memo", Column: "memo", Storage: persistence.StorageText},
				{Attribute: "sales.customer.tier", Column: "tier", Storage: persistence.StorageInt64},
				{Attribute: "sales.customer.created_on", Column: "created_on", Storage: persistence.StorageDate},
				{Attribute: "sales.customer.updated_on", Column: "updated_on", Storage: persistence.StorageDate},
				{Attribute: "sales.customer.code", Column: "code", Storage: persistence.StorageVarchar},
			},
		}},
	}
}

// facetOf finds one attribute facet by its local name.
func facetOf(t *testing.T, contract OperationContract, name core.LocalName) AttributeOperationContract {
	t.Helper()
	if contract.AttributeContract == nil {
		t.Fatalf("the contract carries no attribute contract")
	}
	for _, facet := range contract.AttributeContract.Attributes {
		if facet.Name == name {
			return facet
		}
	}
	t.Fatalf("attribute contract has no facet named %q: %+v", name, contract.AttributeContract.Attributes)
	return AttributeOperationContract{}
}

// apiFacetOf reads the attribute contract the API document carries verbatim and
// returns one facet by local name, so a test can compare the API consumer with the
// contract without parsing JSON Schema extensions.
func apiFacetOf(t *testing.T, api OperationAPI, name core.LocalName) AttributeOperationContract {
	t.Helper()
	if api.XTeiOperation.AttributeContract == nil {
		t.Fatalf("the API document carries no attribute contract")
	}
	for _, facet := range api.XTeiOperation.AttributeContract.Attributes {
		if facet.Name == name {
			return facet
		}
	}
	t.Fatalf("the API attribute contract has no facet named %q", name)
	return AttributeOperationContract{}
}

// expectedFacet is the hand-written expectation for one attribute. It is written
// from the declarations above, not from the derivation under test.
type expectedFacet struct {
	initialState        string
	initialValue        string
	required            bool
	requiredSources     []string
	editable            bool
	editableReasons     []string
	editableReasonCodes []string
	selectionState      string
	selectionValues     []string
	selectionMaxLength  *int
	checksState         string
	checkRules          []string
	relatedState        string
	relatedRelations    []string
}

func TestTheAttributeContractIsDerivedFromTheDeclarations(t *testing.T) {
	world := attributeContractWorld()
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the create contract: %v", err)
	}
	if contract.AttributeContract == nil {
		t.Fatal("the contract carries no attribute contract")
	}
	if contract.AttributeContract.SchemaVersion != AttributeContractSchemaVersion {
		t.Fatalf("schemaVersion=%q", contract.AttributeContract.SchemaVersion)
	}
	if contract.AttributeContract.Effect != "read-only" {
		t.Fatalf("effect=%q; an attribute contract must not claim execution authority", contract.AttributeContract.Effect)
	}

	width20 := 20
	wants := map[core.LocalName]expectedFacet{
		"customer_id": {
			initialState:    attributeFacetNotDeclared,
			required:        true,
			requiredSources: []string{"attribute", "operation-input", "business-key"},
			editable:        true,
			selectionState:  attributeFacetNotDeclared,
			checksState:     attributeFacetNotDeclared,
			relatedState:    attributeFacetDeclared,
			relatedRelations: []string{
				"sales.customer.order_ref:declared",
			},
		},
		"name": {
			initialState:    attributeFacetDeclared,
			initialValue:    "NEW",
			required:        true,
			requiredSources: []string{"attribute", "operation-input"},
			editable:        true,
			selectionState:  attributeFacetNotDeclared,
			checksState:     attributeFacetDeclared,
			checkRules: []string{
				"sales.customer.memo_required_if:reads",
				"sales.customer.name_present:constrains",
			},
			relatedState: attributeFacetNotDeclared,
			relatedRelations: []string{
				"sales.customer.note_ref:not-declared",
			},
		},
		"status": {
			initialState:    attributeFacetExplicitEmpty,
			required:        true,
			requiredSources: []string{"operation-input"},
			editable:        true,
			selectionState:  attributeFacetDeclared,
			selectionValues: []string{"open", "closed"},
			checksState:     attributeFacetNotDeclared,
			relatedState:    attributeFacetNotDeclared,
		},
		"memo": {
			initialState:       attributeFacetNotDeclared,
			required:           true,
			requiredSources:    []string{"operation-input"},
			editable:           true,
			selectionState:     attributeFacetDeclared,
			selectionMaxLength: &width20,
			checksState:        attributeFacetDeclared,
			checkRules:         []string{"sales.customer.memo_required_if:constrains"},
			relatedState:       attributeFacetNotDeclared,
		},
		"tier": {
			initialState:    attributeFacetDeclared,
			initialValue:    "3",
			required:        true,
			requiredSources: []string{"operation-input"},
			editable:        true,
			selectionState:  attributeFacetNotDeclared,
			checksState:     attributeFacetDeclared,
			checkRules:      []string{"sales.customer.tier_positive:constrains"},
			relatedState:    attributeFacetNotDeclared,
		},
		"created_on": {
			initialState:    attributeFacetNotDeclared,
			required:        true,
			requiredSources: []string{"operation-input"},
			editable:        true,
			selectionState:  attributeFacetNotDeclared,
			checksState:     attributeFacetDeclared,
			checkRules:      []string{"sales.customer.updated_not_after:reads"},
			relatedState:    attributeFacetNotDeclared,
		},
		"updated_on": {
			initialState:    attributeFacetNotDeclared,
			required:        true,
			requiredSources: []string{"operation-input"},
			editable:        true,
			selectionState:  attributeFacetNotDeclared,
			checksState:     attributeFacetDeclared,
			checkRules:      []string{"sales.customer.updated_not_after:constrains"},
			relatedState:    attributeFacetNotDeclared,
		},
		"code": {
			initialState:        attributeFacetNotDeclared,
			required:            true,
			requiredSources:     []string{"operation-input"},
			editable:            false,
			editableReasons:     []string{"the attribute is declared immutable"},
			editableReasonCodes: []string{reasonImmutableAttribute},
			selectionState:      attributeFacetNotDeclared,
			checksState:         attributeFacetNotDeclared,
			relatedState:        attributeFacetNotDeclared,
		},
	}
	for name, want := range wants {
		facet := facetOf(t, contract, name)
		if facet.Attribute != core.CanonicalID("sales.customer."+string(name)) {
			t.Fatalf("facet %s has attribute %s", name, facet.Attribute)
		}
		// Derivation is not declared anywhere in this World.
		if facet.Derivation.State != attributeFacetNotDeclared || facet.Derivation.Reason == "" {
			t.Fatalf("facet %s derivation=%+v; no declaration computes this value", name, facet.Derivation)
		}
		if facet.InitialValue.State != want.initialState || facet.InitialValue.Value != want.initialValue {
			t.Fatalf("facet %s initialValue=%+v, want state %q value %q", name, facet.InitialValue, want.initialState, want.initialValue)
		}
		if facet.Required.Required != want.required || !reflect.DeepEqual(facet.Required.Sources, want.requiredSources) {
			t.Fatalf("facet %s required=%+v, want %v from %v", name, facet.Required, want.required, want.requiredSources)
		}
		if facet.Editable.Editable != want.editable || !reflect.DeepEqual(facet.Editable.Reasons, want.editableReasons) {
			t.Fatalf("facet %s editable=%+v, want %v with %v", name, facet.Editable, want.editable, want.editableReasons)
		}
		if facet.SelectionRange.State != want.selectionState ||
			!reflect.DeepEqual(facet.SelectionRange.Values, want.selectionValues) ||
			!equalIntPtr(facet.SelectionRange.MaxLength, want.selectionMaxLength) {
			t.Fatalf("facet %s selectionRange=%+v", name, facet.SelectionRange)
		}
		if facet.Checks.State != want.checksState {
			t.Fatalf("facet %s checks=%+v, want state %q", name, facet.Checks, want.checksState)
		}
		var gotRules []string
		for _, rule := range facet.Checks.Rules {
			gotRules = append(gotRules, string(rule.ID)+":"+rule.Role)
		}
		if !reflect.DeepEqual(gotRules, want.checkRules) {
			t.Fatalf("facet %s checks=%v, want %v", name, gotRules, want.checkRules)
		}
		if facet.RelatedUpdates.State != want.relatedState {
			t.Fatalf("facet %s relatedUpdates=%+v, want state %q", name, facet.RelatedUpdates, want.relatedState)
		}
		var gotRelations []string
		for _, relation := range facet.RelatedUpdates.Relations {
			gotRelations = append(gotRelations, string(relation.Relation)+":"+relation.OnDeleteState)
		}
		if !reflect.DeepEqual(gotRelations, want.relatedRelations) {
			t.Fatalf("facet %s relatedUpdates=%v, want %v", name, gotRelations, want.relatedRelations)
		}
	}

	// Reason codes are a closed set the consumer branches on. The expected codes
	// follow the state and the declarations, not the wording of the prose reason:
	// a facet with State not-declared must name which declaration is missing, and a
	// declared facet has no gap code.
	for name, want := range wants {
		facet := facetOf(t, contract, name)
		if facet.Derivation.ReasonCode != reasonNoDerivationDeclaration {
			t.Fatalf("facet %s derivation reasonCode=%q", name, facet.Derivation.ReasonCode)
		}
		wantInitialCode := ""
		if want.initialState == attributeFacetNotDeclared {
			wantInitialCode = reasonNoValueClause
		}
		if facet.InitialValue.ReasonCode != wantInitialCode {
			t.Fatalf("facet %s initial value reasonCode=%q, want %q", name, facet.InitialValue.ReasonCode, wantInitialCode)
		}
		wantRequiredCode := ""
		if !want.required {
			wantRequiredCode = reasonNoRequirementDeclaration
		}
		if facet.Required.ReasonCode != wantRequiredCode {
			t.Fatalf("facet %s required reasonCode=%q, want %q", name, facet.Required.ReasonCode, wantRequiredCode)
		}
		if !reflect.DeepEqual(facet.Editable.ReasonCodes, want.editableReasonCodes) {
			t.Fatalf("facet %s editable reasonCodes=%v, want %v", name, facet.Editable.ReasonCodes, want.editableReasonCodes)
		}
		wantSelectionCodes := []string(nil)
		if want.selectionState == attributeFacetNotDeclared {
			wantSelectionCodes = []string{reasonNoValueVocabulary, reasonNoMaxLength}
		}
		if !reflect.DeepEqual(facet.SelectionRange.ReasonCodes, wantSelectionCodes) {
			t.Fatalf("facet %s selection reasonCodes=%v, want %v", name, facet.SelectionRange.ReasonCodes, wantSelectionCodes)
		}
		wantChecksCode := ""
		if want.checksState == attributeFacetNotDeclared {
			wantChecksCode = reasonNoCheckRule
		}
		if facet.Checks.ReasonCode != wantChecksCode {
			t.Fatalf("facet %s checks reasonCode=%q, want %q", name, facet.Checks.ReasonCode, wantChecksCode)
		}
		wantRelatedCodes := []string(nil)
		if want.relatedState != attributeFacetDeclared {
			if len(want.relatedRelations) > 0 {
				wantRelatedCodes = []string{reasonNoOnDeletePolicy}
			} else {
				wantRelatedCodes = []string{reasonNoRelationKey}
			}
		}
		if !reflect.DeepEqual(facet.RelatedUpdates.ReasonCodes, wantRelatedCodes) {
			t.Fatalf("facet %s related reasonCodes=%v, want %v", name, facet.RelatedUpdates.ReasonCodes, wantRelatedCodes)
		}
		for _, relation := range facet.RelatedUpdates.Relations {
			wantPolicyCode := ""
			if relation.OnDeleteState == attributeFacetNotDeclared {
				wantPolicyCode = reasonNoOnDeletePolicy
			}
			if relation.OnDeleteReasonCode != wantPolicyCode {
				t.Fatalf("facet %s relation %s onDeleteReasonCode=%q, want %q", name, relation.Relation, relation.OnDeleteReasonCode, wantPolicyCode)
			}
		}
	}
	// The closed set has one independent expectation: every code the derivation
	// emits is in AttributeReasonCodes, and the list itself is the expected list.
	wantCodes := []string{
		reasonAttributeNotInUpdateScope,
		reasonBusinessKeyNotAnEdit,
		reasonImmutableAttribute,
		reasonNoBoundCapability,
		reasonNoCheckRule,
		reasonNoDerivationDeclaration,
		reasonNoEffectRuleForOperation,
		reasonNoMaxLength,
		reasonNoOnDeletePolicy,
		reasonNoRelationKey,
		reasonNoRequirementDeclaration,
		reasonNoUpdateScope,
		reasonNoValueClause,
		reasonNoValueVocabulary,
		reasonReadOperationWritesNothing,
	}
	if !reflect.DeepEqual(AttributeReasonCodes(), wantCodes) {
		t.Fatalf("closed reason-code set=%v, want %v", AttributeReasonCodes(), wantCodes)
	}
	for _, limit := range contract.AttributeContract.AuthorityLimits {
		if limit == "initial-value-is-an-input-suggestion-not-a-stored-default-or-an-allowed-value" {
			goto limitsFound
		}
	}
	t.Fatal("attribute contract does not state what its initial value facet is not")
limitsFound:
	for _, limit := range contract.AttributeContract.AuthorityLimits {
		if limit == "attribute-contract-is-not-execution-authority" {
			return
		}
	}
	t.Fatal("attribute contract does not state that it is not execution authority")
}

func equalIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// TestTheAttributeContractSchemaVersionLiteralIsFixed stops a silent renumbering
// of a published read model. The coverage check requires a test that names the
// literal, not only the constant: a constant renamed in one place would otherwise
// change the wire schema without a failing test.
func TestTheAttributeContractSchemaVersionLiteralIsFixed(t *testing.T) {
	if AttributeContractSchemaVersion != "tei.operations.attribute-contract/v0" {
		t.Fatalf("attribute contract schema version literal changed: %q", AttributeContractSchemaVersion)
	}
}

// TestTheAttributeContractFollowsTheUpdateScope fixes the update half: what an
// update may write is read from the derived update scope, and the business key is
// carried as not editable with the reason the declaration states.
func TestTheAttributeContractFollowsTheUpdateScope(t *testing.T) {
	contract, err := BuildOperationContract(attributeContractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update contract: %v", err)
	}
	if contract.AttributeContract == nil {
		t.Fatal("the update contract carries no attribute contract")
	}
	facets := attributeContractFacets(contract)
	// The input key is not an edit: the declaration says the row is identified by
	// it, and the update scope does not name it.
	key, ok := facets["sales.customer.customer_id"]
	if !ok {
		t.Fatal("the update attribute contract does not state the business key")
	}
	if key.Editable.Editable {
		t.Fatalf("the business key is stated editable: %+v", key.Editable)
	}
	if !reflect.DeepEqual(key.Editable.Reasons, []string{"the business key identifies the row; an update does not change it"}) {
		t.Fatalf("key editability reasons=%v", key.Editable.Reasons)
	}
	if !reflect.DeepEqual(key.Editable.ReasonCodes, []string{reasonBusinessKeyNotAnEdit}) {
		t.Fatalf("key editability reasonCodes=%v", key.Editable.ReasonCodes)
	}
	// The Database Contract declares writes for status and memo; those are the
	// attributes the contract derives as writable.
	for _, name := range []core.LocalName{"status", "memo"} {
		facet, ok := facets[core.CanonicalID("sales.customer."+string(name))]
		if !ok {
			t.Fatalf("the derived update scope attribute %s has no facet", name)
		}
		if !facet.Editable.Editable || len(facet.Editable.ReasonCodes) != 0 {
			t.Fatalf("scope attribute %s is stated not editable: %+v", name, facet.Editable)
		}
		if facet.Required.Required || facet.Required.ReasonCode != reasonNoRequirementDeclaration {
			t.Fatalf("scope attribute %s required facet=%+v", name, facet.Required)
		}
	}
	// An attribute outside the scope has no facet at all: the contract states what
	// the operation takes or may change, not the whole Data.
	if _, ok := facets["sales.customer.name"]; ok {
		t.Fatal("an attribute the update neither takes nor may change received a facet")
	}
}

// attributeContractMutationWorld is the fixture with one declaration changed, so
// the negative direction of the derivation is measurable: the declaration is the
// only thing the facet reads.
func attributeContractMutationWorld(mutate func(*ir.World)) ir.World {
	world := attributeContractWorld()
	mutate(&world)
	return world
}

func TestAnInitialValueDeclarationMovesTheFacetTheFormAndTheAPI(t *testing.T) {
	contract := mustContract(t, attributeContractWorld(), "app.create.sales.customer")
	withoutValue := attributeContractMutationWorld(func(world *ir.World) {
		world.Semantics[0].Data[0].Attributes[1].Value = nil // name
	})
	mutated := mustContract(t, withoutValue, "app.create.sales.customer")

	before := facetOf(t, contract, "name")
	after := facetOf(t, mutated, "name")
	if before.InitialValue.State != attributeFacetDeclared || before.InitialValue.Value != "NEW" {
		t.Fatalf("before initialValue=%+v", before.InitialValue)
	}
	if after.InitialValue.State != attributeFacetNotDeclared || after.InitialValue.Value != "" {
		t.Fatalf("after initialValue=%+v; removing the clause must move the facet", after.InitialValue)
	}
	formBefore := mustForm(t, attributeContractWorld(), "app.create.sales.customer")
	formAfter := mustForm(t, withoutValue, "app.create.sales.customer")
	if got := formFieldOf(t, formBefore, "name").AttributeContract.InitialValue.Value; got != "NEW" {
		t.Fatalf("form default before=%q", got)
	}
	afterFormFacet := formFieldOf(t, formAfter, "name").AttributeContract.InitialValue
	if afterFormFacet.State != attributeFacetNotDeclared || afterFormFacet.ReasonCode != reasonNoValueClause {
		t.Fatalf("form initial value after=%+v; the screen derived its own value", afterFormFacet)
	}
	apiBefore := mustAPI(t, attributeContractWorld(), "app.create.sales.customer")
	apiAfter := mustAPI(t, withoutValue, "app.create.sales.customer")
	if _, ok := schemaProperties(t, apiBefore, "app.create.sales.customerInput")["name"].(map[string]any)["default"]; !ok {
		t.Fatal("the API states no default before the mutation")
	}
	if _, ok := schemaProperties(t, apiAfter, "app.create.sales.customerInput")["name"].(map[string]any)["default"]; ok {
		t.Fatal("the API kept the default after the clause was removed")
	}
	apiFacet := apiFacetOf(t, apiAfter, "name")
	if apiFacet.InitialValue.State != attributeFacetNotDeclared || apiFacet.InitialValue.ReasonCode != reasonNoValueClause {
		t.Fatalf("API initial value after=%+v", apiFacet.InitialValue)
	}
}

func mustContract(t *testing.T, world ir.World, operationID core.CanonicalID) OperationContract {
	t.Helper()
	contract, err := BuildOperationContract(world, "app", operationID)
	if err != nil {
		t.Fatalf("build contract %s: %v", operationID, err)
	}
	return contract
}

func mustForm(t *testing.T, world ir.World, operationID core.CanonicalID) OperationForm {
	t.Helper()
	form, err := BuildOperationForm(world, "app", operationID)
	if err != nil {
		t.Fatalf("build form %s: %v", operationID, err)
	}
	return form
}

func mustAPI(t *testing.T, world ir.World, operationID core.CanonicalID) OperationAPI {
	t.Helper()
	api, err := BuildOperationAPI(world, "app", operationID)
	if err != nil {
		t.Fatalf("build API %s: %v", operationID, err)
	}
	return api
}

func formFieldOf(t *testing.T, form OperationForm, name core.LocalName) FormField {
	t.Helper()
	for _, field := range form.Fields {
		if field.Name == name {
			return field
		}
	}
	t.Fatalf("form has no field %q", name)
	return FormField{}
}

func dialogueSlotOf(t *testing.T, channel DialogueChannel, name core.LocalName) DialogueSlot {
	t.Helper()
	for _, slot := range channel.Slots {
		if slot.Name == string(name) {
			return slot
		}
	}
	t.Fatalf("channel has no slot %q", name)
	return DialogueSlot{}
}

func TestTheSameAttributeContractReachesTheFormTheAPIAndTheDialogue(t *testing.T) {
	world := attributeContractWorld()
	contract := mustContract(t, world, "app.create.sales.customer")
	form := mustForm(t, world, "app.create.sales.customer")
	api := mustAPI(t, world, "app.create.sales.customer")
	channel, err := BuildDialogueChannel(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	properties := schemaProperties(t, api, "app.create.sales.customerInput")

	for _, field := range form.Fields {
		if field.AttributeContract == nil {
			t.Fatalf("form field %s carries no attribute contract", field.Name)
		}
		facet := facetOf(t, contract, field.Name)
		if !reflect.DeepEqual(*field.AttributeContract, facet) {
			t.Fatalf("form field %s facet differs from the contract facet", field.Name)
		}
		if field.ReadOnly != readOnlyForFacet(facet, contract.Kind) {
			t.Fatalf("form field %s readOnly=%v does not follow editable=%v", field.Name, field.ReadOnly, facet.Editable.Editable)
		}
		slot := dialogueSlotOf(t, channel, field.Name)
		if slot.AttributeContract == nil {
			t.Fatalf("dialogue slot %s carries no attribute contract", field.Name)
		}
		if !reflect.DeepEqual(*slot.AttributeContract, facet) {
			t.Fatalf("dialogue slot %s facet differs from the contract facet", field.Name)
		}
		// The channel asks with the same name, default and selection range.
		if facet.InitialValue.State == attributeFacetDeclared || facet.InitialValue.State == attributeFacetExplicitEmpty {
			if slot.Default != facet.InitialValue.Value || slot.InitialValueState != facet.InitialValue.State {
				t.Fatalf("slot %s default=%q state=%q does not follow the facet", field.Name, slot.Default, slot.InitialValueState)
			}
		}
		if !equalIntPtr(slot.MaxLength, facet.SelectionRange.MaxLength) {
			t.Fatalf("slot %s maxLength=%v does not follow the facet", field.Name, slot.MaxLength)
		}
		// The API states the same facets with the keywords and extensions it owns.
		property, ok := properties[string(field.Name)].(map[string]any)
		if !ok {
			t.Fatalf("the request schema has no property %s", field.Name)
		}
		if property["x-tei-attribute"] != string(facet.Attribute) {
			t.Fatalf("property %s carries x-tei-attribute %v", field.Name, property["x-tei-attribute"])
		}
		if facet.Editable.Editable {
			if _, ok := property["x-tei-editable"]; ok {
				t.Fatalf("property %s states x-tei-editable although the facet is editable", field.Name)
			}
		} else {
			if property["x-tei-editable"] != false {
				t.Fatalf("property %s x-tei-editable=%v, want false", field.Name, property["x-tei-editable"])
			}
			if reason, _ := property["x-tei-editability-reason"].(string); reason == "" && len(facet.Editable.Reasons) > 0 {
				t.Fatalf("property %s states no editability reason", field.Name)
			}
		}
		if len(facet.Checks.Rules) > 0 {
			checks, ok := property["x-tei-checks"].([]string)
			if !ok || len(checks) == 0 {
				t.Fatalf("property %s carries no x-tei-checks for %v", field.Name, facet.Checks.Rules)
			}
		}
	}

	// The declared value vocabulary and the declared width reach the schema.
	if _, ok := properties["status"].(map[string]any)["enum"]; !ok {
		t.Fatal("the API does not state the declared value vocabulary as enum")
	}
	if _, ok := properties["memo"].(map[string]any)["maxLength"]; !ok {
		t.Fatal("the API does not state the declared max-length")
	}
	// An integer's declared initial value is a JSON number, not a string, so a
	// client generator cannot write a schema whose default fails its own type.
	if got := properties["tier"].(map[string]any)["default"]; got != 3 {
		t.Fatalf("the integer initial value reached the API as %#v, want 3", got)
	}
	// An immutable attribute is stated as not editable with its reason.
	if properties["code"].(map[string]any)["x-tei-editable"] != false {
		t.Fatal("the immutable attribute is not stated as not editable")
	}
}

// TestAnUpdateDoesNotProposeAnInitialValue fixes where the facet may be applied:
// an initial value is what a NEW record starts with, so an update must not
// pre-fill an edit with it.
func TestAnUpdateDoesNotProposeAnInitialValue(t *testing.T) {
	world := attributeContractWorld()
	api := mustAPI(t, world, "app.update.sales.customer")
	properties := schemaProperties(t, api, "app.update.sales.customerInput")
	status, ok := properties["status"].(map[string]any)
	if !ok {
		t.Fatalf("the update request schema has no status property: %#v", properties)
	}
	if _, exists := status["default"]; exists {
		t.Fatal("an update request states a default for status")
	}
	if _, exists := status["x-tei-initial-value"]; exists {
		t.Fatal("an update request states an initial value for status")
	}
}

// TestTheRelatedRowPolicyIsReadFromTheRelationDeclaration fixes the seventh
// facet: the on-delete declaration of a relation that uses the attribute as a key
// is carried with the attribute; a relation without one is stated as a gap.
func TestTheRelatedRowPolicyIsReadFromTheRelationDeclaration(t *testing.T) {
	world := attributeContractWorld()
	contract := mustContract(t, world, "app.create.sales.customer")
	facet := facetOf(t, contract, "customer_id")
	if facet.RelatedUpdates.State != attributeFacetDeclared {
		t.Fatalf("relatedUpdates=%+v", facet.RelatedUpdates)
	}
	if len(facet.RelatedUpdates.Relations) != 1 {
		t.Fatalf("relations=%+v", facet.RelatedUpdates.Relations)
	}
	policy := facet.RelatedUpdates.Relations[0]
	if policy.Relation != "sales.customer.order_ref" || policy.Target != "sales.order" ||
		policy.Cardinality != "many" || policy.OnDelete != "restrict" || policy.OnDeleteState != attributeFacetDeclared {
		t.Fatalf("policy=%+v", policy)
	}
	// A relation that declares no on-delete is a stated gap, not an empty policy.
	noPolicy := facetOf(t, contract, "name").RelatedUpdates
	if noPolicy.State != attributeFacetNotDeclared || noPolicy.Reason == "" {
		t.Fatalf("name relatedUpdates=%+v", noPolicy)
	}
	if len(noPolicy.Relations) != 1 || noPolicy.Relations[0].OnDeleteState != attributeFacetNotDeclared {
		t.Fatalf("name relations=%+v", noPolicy.Relations)
	}
}
