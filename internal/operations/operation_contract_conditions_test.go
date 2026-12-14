package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// conditionsWorld is contractWorld with one condition changed, so each test
// states which declaration makes the standard contract成立 or refuse. The
// expectations are written from the condition, not from a run of the derivation.
func conditionsWorld(mutate func(*ir.World)) ir.World {
	if mutate == nil {
		return contractWorld()
	}
	world := contractWorld()
	mutate(&world)
	return world
}

// persistenceColumn is one stored column of the fixture's mapping.
func persistenceColumn(attribute, column string) persistence.ColumnMapping {
	return persistence.ColumnMapping{
		Attribute: core.CanonicalID(attribute), Column: column,
		Storage: persistence.StorageVarchar, Nullability: persistence.Optional,
	}
}

// attributeOf returns the attribute of the fixture's Data for tests that change
// one declaration.
func conditionAttributeOf(t *testing.T, world ir.World, attributeID core.CanonicalID) *semantic.Attribute {
	t.Helper()
	for i := range world.Semantics[0].Data[0].Attributes {
		if world.Semantics[0].Data[0].Attributes[i].ID == attributeID {
			return &world.Semantics[0].Data[0].Attributes[i]
		}
	}
	t.Fatalf("attribute %s is missing from the fixture", attributeID)
	return nil
}

func conditionContract(t *testing.T, world ir.World, operationID core.CanonicalID) OperationContract {
	t.Helper()
	contract, err := BuildOperationContract(world, "app", operationID)
	if err != nil {
		t.Fatalf("build %s: %v", operationID, err)
	}
	return contract
}

func conditionRefusal(t *testing.T, world ir.World, operationID core.CanonicalID) string {
	t.Helper()
	_, err := BuildOperationContract(world, "app", operationID)
	if err == nil {
		t.Fatalf("%s produced a contract; the condition should refuse it", operationID)
	}
	return err.Error()
}

func conditionSyntheticRefusal(t *testing.T, world ir.World, operation Operation) string {
	t.Helper()
	_, err := contractForOperation(world, "app", operation)
	if err == nil {
		t.Fatalf("%s produced a contract; the condition should refuse it", operation.ID)
	}
	return err.Error()
}

// TestAReadOnlyAliasContractsTheReadSide fixes the positive direction: a
// read-only alias still derives list and read, and the read contract names every
// identifying input with the type and column the mapping stores.
func TestAReadOnlyAliasContractsTheReadSide(t *testing.T) {
	world := conditionsWorld(func(w *ir.World) {
		w.Applications[0].Databases[0].Access = database.AccessRead
	})
	read := conditionContract(t, world, "app.read.sales.customer")
	if read.Origin != "derived" {
		t.Fatalf("origin=%q, want derived", read.Origin)
	}
	if len(read.Inputs) != 1 || read.Inputs[0].Attribute != "sales.customer.customer_id" {
		t.Fatalf("inputs=%+v, want the identifying key", read.Inputs)
	}
	if len(read.BusinessKey) != 1 || read.BusinessKey[0].Attribute != "sales.customer.customer_id" {
		t.Fatalf("businessKey=%+v", read.BusinessKey)
	}
	field := read.Inputs[0]
	if field.Type != "std.identifier" || field.Column != "customer_id" || field.Storage != "int64" {
		t.Fatalf("key field=%+v, want the declared type and stored column", field)
	}
	list := conditionContract(t, world, "app.list.sales.customer")
	if len(list.Inputs) != 0 || len(list.BusinessKey) != 1 {
		t.Fatalf("list inputs=%+v businessKey=%+v; a list names no key input", list.Inputs, list.BusinessKey)
	}
}

// TestADeclaredOnlyOperationIsRefusedWithItsReason fixes the origin gate: an
// operation the derivation does not carry is refused, and the message names the
// origin and that a declared operation is design intent. The same refusal must
// reach the API and the dialogue; those paths are checked through the response
// they give when the contract is refused.
func TestADeclaredOnlyOperationIsRefusedWithItsReason(t *testing.T) {
	// A write-only alias plus a record declaration: the record has no derived
	// read to replace, so it stays origin=declared.
	world := conditionsWorld(func(w *ir.World) {
		w.Applications[0].Databases[0].Access = database.AccessWrite
		w.Applications[0].Patterns = []application.Pattern{{
			ID: "app.customer_record", Kind: application.PatternRecord, Data: "sales.customer",
		}}
	})
	reason := conditionRefusal(t, world, "app.read.sales.customer")
	for _, want := range []string{"app.read.sales.customer", "declared", "origin", "design intent"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("refusal must name %q: %s", want, reason)
		}
	}

	// The API and the dialogue must not turn that refusal into a partial
	// answer: they fail on the same contract call.
	if _, err := OperationAPIWorkspace("../../reference/workspace", "order_entry", "order_entry.read.customer.customer"); err == nil {
		t.Fatal("the API answered for a declared-only operation")
	}
	if _, err := BuildDialogueChannel(world, "app", "app.read.sales.customer"); err == nil {
		t.Fatal("the dialogue channel answered for a declared-only operation")
	}
}

// TestADeclaredCommandKeepsItsOwnReason fixes that the command refusal survives
// the origin gate and names the missing data effect, not the origin.
func TestADeclaredCommandKeepsItsOwnReason(t *testing.T) {
	reason := conditionSyntheticRefusal(t, conditionsWorld(nil), Operation{
		ID: "app.submit", Kind: "command", Target: "sales.customer.submit", Origin: "declared",
	})
	for _, want := range []string{"declared command", "no data effect"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("command refusal must name %q: %s", want, reason)
		}
	}
}

// TestAKeylessListContractsButAKeylessReadIsRefused fixes the key rule on both
// sides: a list needs no key, while a read has no identifying key to name and is
// refused rather than given invented inputs.
func TestAKeylessListContractsButAKeylessReadIsRefused(t *testing.T) {
	world := conditionsWorld(func(w *ir.World) {
		w.Semantics[0].Data[0].CandidateKeys = nil
		w.Persistence[0].PrimaryKey = nil
	})
	list := conditionContract(t, world, "app.list.sales.customer")
	if len(list.Inputs) != 0 || len(list.BusinessKey) != 0 {
		t.Fatalf("keyless list inputs=%+v businessKey=%+v; no key is invented", list.Inputs, list.BusinessKey)
	}
	reason := conditionSyntheticRefusal(t, world, Operation{
		ID: "app.read.sales.customer", Kind: "read", Target: "sales.customer", Origin: "derived",
	})
	if !strings.Contains(reason, "identifying key") {
		t.Fatalf("keyless read refusal must name the missing key: %s", reason)
	}
}

// TestACompositeKeyRequiresEveryIdentifyingInput fixes the composite-key half: a
// read carries every attribute of the chosen key, and a read that omits one is
// refused. Partial input is not completed by guessing the remaining key.
func TestACompositeKeyRequiresEveryIdentifyingInput(t *testing.T) {
	world := conditionsWorld(func(w *ir.World) {
		w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes,
			semantic.Attribute{ID: "sales.customer.region", Symbol: "region", TypeRef: "std.code"})
		w.Semantics[0].Data[0].CandidateKeys = []semantic.CandidateKey{{
			ID: "sales.customer.identity", Symbol: "identity",
			Attributes: []core.CanonicalID{"sales.customer.customer_id", "sales.customer.region"},
		}}
		w.Persistence[0].Columns = append(w.Persistence[0].Columns,
			persistenceColumn("sales.customer.region", "region"))
	})
	read := conditionContract(t, world, "app.read.sales.customer")
	if len(read.Inputs) != 2 || len(read.BusinessKey) != 2 {
		t.Fatalf("composite read inputs=%+v businessKey=%+v, want both key attributes", read.Inputs, read.BusinessKey)
	}
	reason := conditionSyntheticRefusal(t, world, Operation{
		ID: "app.read.sales.customer", Kind: "read", Target: "sales.customer", Origin: "derived",
		Inputs: []string{"sales.customer.customer_id"},
	})
	if !strings.Contains(reason, "omit the identifying attribute sales.customer.region") {
		t.Fatalf("partial key refusal must name the omitted attribute: %s", reason)
	}
}

// TestUnresolvedOrUnstoredInputsAreRefused fixes the F3 fail-closed rule: an
// input the Data does not declare, or one the mapping does not store, is refused
// with a reason instead of being returned with an empty type or column.
func TestUnresolvedOrUnstoredInputsAreRefused(t *testing.T) {
	world := conditionsWorld(nil)
	reason := conditionSyntheticRefusal(t, world, Operation{
		ID: "app.read.sales.customer", Kind: "read", Target: "sales.customer", Origin: "derived",
		Inputs: []string{"sales.customer.customer_id", "sales.customer.missing"},
	})
	if !strings.Contains(reason, "not declared under data sales.customer") {
		t.Fatalf("unknown input refusal must name the declaration: %s", reason)
	}

	unstored := conditionsWorld(func(w *ir.World) {
		w.Persistence[0].Columns = []persistence.ColumnMapping{w.Persistence[0].Columns[0]}
	})
	reason = conditionSyntheticRefusal(t, unstored, Operation{
		ID: "app.create.sales.customer", Kind: "create", Target: "sales.customer", Origin: "derived",
		Inputs: []string{"sales.customer.customer_id", "sales.customer.name"},
	})
	if !strings.Contains(reason, "not stored by persistence mapping") {
		t.Fatalf("unstored input refusal must name the mapping: %s", reason)
	}
}

// TestDirectionAndReachabilityAreCheckedBeforeColumns fixes the defensive
// conditions: a contract for a write through a read-only alias, a read through a
// write-only alias, or a Data whose mapping is not reachable through the
// application's aliases is refused before any column is named.
func TestDirectionAndReachabilityAreCheckedBeforeColumns(t *testing.T) {
	writeReason := conditionSyntheticRefusal(t, conditionsWorld(func(w *ir.World) {
		w.Applications[0].Databases[0].Access = database.AccessRead
	}), Operation{ID: "app.create.sales.customer", Kind: "create", Target: "sales.customer", Origin: "derived", Inputs: []string{"sales.customer.customer_id"}})
	if !strings.Contains(writeReason, "read-only") {
		t.Fatalf("a write through a read-only alias must be refused: %s", writeReason)
	}

	readReason := conditionSyntheticRefusal(t, conditionsWorld(func(w *ir.World) {
		w.Applications[0].Databases[0].Access = database.AccessWrite
	}), Operation{ID: "app.read.sales.customer", Kind: "read", Target: "sales.customer", Origin: "derived", Inputs: []string{"sales.customer.customer_id"}})
	if !strings.Contains(readReason, "write-only") {
		t.Fatalf("a read through a write-only alias must be refused: %s", readReason)
	}

	// The mapping exists, but the application's alias does not reach it.
	unreachable := conditionsWorld(func(w *ir.World) {
		w.Persistence[0].Database = "other_core"
	})
	reason := conditionSyntheticRefusal(t, unreachable, Operation{
		ID: "app.read.sales.customer", Kind: "read", Target: "sales.customer", Origin: "derived",
		Inputs: []string{"sales.customer.customer_id"},
	})
	if !strings.Contains(reason, "not reachable") &&
		!strings.Contains(reason, "no persistence mapping reachable") {
		t.Fatalf("an unreachable mapping must be named: %s", reason)
	}
}

// TestOverriddenOperationsKeepTheirContract fixes that a declared replacement
// does not remove the derived contract: origin stays overridden, the declaring
// pattern is named, and the inputs and business key are unchanged.
func TestOverriddenOperationsKeepTheirContract(t *testing.T) {
	world := conditionsWorld(func(w *ir.World) {
		w.Applications[0].Patterns = []application.Pattern{{
			ID: "app.customer_record", Kind: application.PatternRecord, Data: "sales.customer",
		}}
	})
	read := conditionContract(t, world, "app.read.sales.customer")
	if read.Origin != "overridden" || read.OverriddenBy != "app.customer_record" {
		t.Fatalf("origin=%q overriddenBy=%q", read.Origin, read.OverriddenBy)
	}
	if len(read.Inputs) != 1 || read.Inputs[0].Attribute != "sales.customer.customer_id" {
		t.Fatalf("a replaced read lost its inputs: %+v", read.Inputs)
	}
}

// TestASaveCollectionsDetailSetIsNotAScalarField fixes the structural half: the
// detail set keeps its relation identity and target Data type, and it is not
// resolved as a scalar attribute with a column.
func TestASaveCollectionsDetailSetIsNotAScalarField(t *testing.T) {
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatalf("save_collection contract: %v", err)
	}
	var detail *ContractField
	for i := range contract.Inputs {
		if contract.Inputs[i].Role == "detail-set" {
			detail = &contract.Inputs[i]
		}
	}
	if detail == nil {
		t.Fatalf("no detail-set input: %+v", contract.Inputs)
	}
	if detail.Type != "sales.order_line" || detail.Column != "" || detail.Storage != "" {
		t.Fatalf("detail-set=%+v, want the relation target as a structural input", detail)
	}
	if contract.DetailSet == nil || contract.DetailSet.Relation == "" {
		t.Fatalf("the save_collection contract lost its detail-set structure: %+v", contract.DetailSet)
	}
}
