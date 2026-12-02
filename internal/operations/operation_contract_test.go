package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// contractWorld is a small World with one Data, one candidate key, one stored
// mapping and one declared rule, so a contract can be asserted element by
// element. It deliberately differs from surfaceTestWorld: the candidate key
// differs from the physical primary key, which is the case a caller must not
// have to infer.
func contractWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "sales.customer",
				Attributes: []semantic.Attribute{
					{ID: "sales.customer.customer_id", Symbol: "customerId", TypeRef: "std.identifier", Required: true},
					{ID: "sales.customer.name", Symbol: "name", TypeRef: "std.text", Required: true},
				},
				CandidateKeys: []semantic.CandidateKey{{
					ID:         "sales.customer.identity",
					Symbol:     "identity",
					Attributes: []core.CanonicalID{"sales.customer.customer_id"},
				}},
			}},
			Validations: []semantic.Validation{{
				ID:        "sales.customer.name_present",
				Symbol:    "namePresent",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.customer.name",
			}},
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
			Validations:  []core.CanonicalID{"sales.customer.name_present"},
			Databases: []application.DatabaseRequirement{{
				Alias:          "sales",
				TargetDatabase: "sales_core",
				Access:         database.AccessReadWrite,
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
			},
		}},
	}
}

// writeContractWorld is contractWorld plus a Database Contract that declares a
// writable attribute. The update scope must come from that declaration, not from
// the contract's guesses: the Database Contract is the existing place where a
// write's attribute set is declared.
func writeContractWorld() ir.World {
	w := contractWorld()
	w.Databases = []database.Database{{
		ID:        "sales_core",
		Kind:      "relational",
		Ownership: database.OwnershipManagedHere,
		Contracts: []database.Contract{{
			ID:      "sales_core.customer",
			Version: database.ContractVersion{Major: 1, Minor: 0},
			Reads:   []core.CanonicalID{"sales.customer"},
			Writes:  []core.CanonicalID{"sales.customer.name"},
		}},
	}}
	w.Applications[0].Databases[0].RequiredContracts = []database.ContractRequirement{
		{ContractID: "sales_core.customer", CompatibleMajor: 1},
	}
	return w
}

// TestOperationContractDerivesUpdateScopeFromTheDeclaredWriteContract fixes U1:
// the writable attribute set is read from the Database Contract's `write`
// declaration, and only attributes the persistence mapping stores are offered.
func TestOperationContractDerivesUpdateScopeFromTheDeclaredWriteContract(t *testing.T) {
	contract, err := BuildOperationContract(writeContractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update contract: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("update scope was not derived from the write contract: %+v", contract.UpdateScope)
	}
	if len(contract.UpdateScope.Attributes) != 1 ||
		contract.UpdateScope.Attributes[0] != "sales.customer.name" {
		t.Fatalf("update scope attributes=%+v", contract.UpdateScope.Attributes)
	}
	// Inputs stay the business key: what identifies a row is not what may change.
	if len(contract.Inputs) != 1 || contract.Inputs[0].Attribute != "sales.customer.customer_id" {
		t.Fatalf("update inputs=%+v", contract.Inputs)
	}
}

// TestOperationFormEditFieldsFollowTheDerivedUpdateScope fixes the form side of
// U1: when the scope is derived the writable attributes become editable fields
// and the key stays read-only.
func TestOperationFormEditFieldsFollowTheDerivedUpdateScope(t *testing.T) {
	form, err := BuildOperationForm(writeContractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update form: %v", err)
	}
	if form.UpdateScope == nil || !form.UpdateScope.Derived {
		t.Fatalf("form update scope=%+v", form.UpdateScope)
	}
	editable := 0
	for _, field := range form.Fields {
		switch field.Name {
		case "name":
			if field.Type != "std.text" {
				t.Fatalf("name type=%q, want std.text", field.Type)
			}
			if field.ReadOnly {
				t.Fatalf("derived writable attribute %s is read-only in the form", field.Name)
			}
			editable++
		case "customer_id":
			if !field.ReadOnly {
				t.Fatalf("business key %s is editable although the scope does not include it", field.Name)
			}
		}
	}
	if editable != 1 {
		t.Fatalf("editable fields=%d, want 1 (only the derived writable attribute)", editable)
	}
}

// TestOperationContractBindsTypedIOKeyRulesScopeAndOutcomes fixes the contract
// that a screen generator, a CLI consumer or an adapter reads instead of
// re-deriving meaning. Each assertion names one of the six elements the
// operation contract promises.
func TestOperationContractBindsTypedIOKeyRulesScopeAndOutcomes(t *testing.T) {
	// The schema identifier is stated by this test on purpose: a new response
	// shape must be named by something that reads it (repository-plan-check).
	if OperationContractSchemaVersion != "tei.operations.operation-contract/v0" {
		t.Fatalf("schemaVersion literal changed: %q", OperationContractSchemaVersion)
	}
	contract, err := BuildOperationContract(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the create contract: %v", err)
	}
	if contract.SchemaVersion != OperationContractSchemaVersion {
		t.Fatalf("schemaVersion=%q", contract.SchemaVersion)
	}
	if contract.Effect != "read-only" {
		t.Fatalf("effect=%q, a contract must not claim execution authority", contract.Effect)
	}

	// 1. Typed inputs: every create input carries a type and a stored column.
	if len(contract.Inputs) != 2 {
		t.Fatalf("create inputs=%+v", contract.Inputs)
	}
	for _, input := range contract.Inputs {
		if input.Type == "" || input.Storage == "" || input.Column == "" {
			t.Fatalf("input is not typed and stored: %+v", input)
		}
	}

	// 2. Business key: the candidate key is what a caller is told to supply.
	if len(contract.BusinessKey) != 1 || contract.BusinessKey[0].Attribute != "sales.customer.customer_id" {
		t.Fatalf("businessKey=%+v", contract.BusinessKey)
	}

	// 3. Rules: the declared validation is named with its kind.
	if len(contract.Rules) != 1 ||
		contract.Rules[0].ID != "sales.customer.name_present" ||
		contract.Rules[0].Kind != "positive" {
		t.Fatalf("rules=%+v", contract.Rules)
	}

	// 4. Update scope: a create has none, and the field must be absent rather
	// than claiming a scope.
	if contract.UpdateScope != nil {
		t.Fatalf("create declares an update scope: %+v", contract.UpdateScope)
	}

	// 5. Concurrency: a create has no expected-state method.
	if contract.Concurrency != "" {
		t.Fatalf("create concurrency=%q", contract.Concurrency)
	}

	// 6. Confirmed outcomes: the bound capability's vocabulary, not an invented one.
	if contract.Binding != "sales.customer.register" {
		t.Fatalf("create binding=%q", contract.Binding)
	}
	names := map[core.LocalName]bool{}
	for _, outcome := range contract.Outcomes {
		names[outcome.Name] = true
	}
	if !names["created"] || !names["duplicate"] || len(names) != 2 {
		t.Fatalf("create outcomes=%+v", contract.Outcomes)
	}

	// The contract must say what it is not.
	for _, limit := range contract.AuthorityLimits {
		if limit == contractAuthorityLimit {
			return
		}
	}
	t.Fatalf("contract does not state that it is not execution authority: %v", contract.AuthorityLimits)
}

// TestOperationContractUpdateStatesNoScopeAndTheExpectedState fixes the honest
// shape of an update contract: the expected-state method is named, and the
// writable-attribute scope is explicitly underived instead of guessed.
func TestOperationContractUpdateStatesNoScopeAndTheExpectedState(t *testing.T) {
	contract, err := BuildOperationContract(contractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update contract: %v", err)
	}
	if contract.Concurrency != "expected-state" {
		t.Fatalf("update concurrency=%q", contract.Concurrency)
	}
	if contract.UpdateScope == nil {
		t.Fatal("update contract omits updateScope; an absent field reads like 'everything may change'")
	}
	if contract.UpdateScope.Derived {
		t.Fatalf("update contract claims a derived scope: %+v", contract.UpdateScope)
	}
	if contract.UpdateScope.Reason == "" {
		t.Fatalf("underived update scope has no reason")
	}
}

// TestOperationContractUnknownOperationIsAnError fixes fail-closed behaviour: an
// operation the surface does not derive must not be handed an empty contract.
func TestOperationContractUnknownOperationIsAnError(t *testing.T) {
	if _, err := BuildOperationContract(contractWorld(), "app", "app.save.sales.customer"); err == nil {
		t.Fatal("an underived operation received a contract")
	}
	if _, err := BuildOperationContract(contractWorld(), "app", "app.create.sales.order"); err == nil {
		t.Fatal("an unknown operation received a contract")
	}
}

func TestOperationContractDoesNotFallBackToAnotherApplication(t *testing.T) {
	world := contractWorld()
	// This operation exists, but only in "app". A caller that selected a
	// different application must not receive "app"'s contract.
	if _, err := BuildOperationContract(world, "other_app", "app.create.sales.customer"); err == nil {
		t.Fatal("operation contract crossed the selected application boundary")
	}
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil || contract.Operation != "app.create.sales.customer" {
		t.Fatalf("the selected application's own operation was rejected: %+v, %v", contract, err)
	}
}
