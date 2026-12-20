package command

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// The public fixture testdata/destination-order-change/seed.sql stores the
// order-line rows described by #9138:
//
//	order_line_id=2, order_id=1001, line_number=2, unit_price=250
//	order_line_id=3, order_id=1001, line_number=2, unit_price=0
//
// The screen displays line_number 2 for both rows, so the displayed number is
// not the permanent key. These tests pin the typed boundary from the declared
// CommandInputBinding, through applicationview.BuildCommandPlan, to the
// saveunit.EntityChange that PostgresDataExecutor would hand to the store.
// They use no database: the change is the exact value the executor builds, and
// the fixture values come from the public seed rather than from the executor.
//
// The reference Workspace declares no update operation for order_line, so the
// test adds update_line and cancel_line plus one record pattern to a temporary
// copy. That declaration is test-local, not an existing product operation and
// not evidence that the generated application has an approve or cancel entry.
func TestTheLineEntryKeepsThePermanentKeyAndNotTheDisplayedLineNumber(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)

	// Permanent key 3 is the row whose displayed line_number is 2 and whose
	// unit_price is 0. Only unit_price is changed, to 25.
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id":       "3",
		"unit_price":          "25",
		"expected_unit_price": "0",
	})
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	if !plan.Ready {
		t.Fatalf("plan is not ready: missing=%v invalid=%v", plan.Missing, plan.Invalid)
	}
	change := changeForPlan(t, world, plan, capability)

	if change.Key != "order_line_id=3" {
		t.Fatalf("change key=%q, want the permanent key order_line_id=3", change.Key)
	}
	field, ok := change.Fields["sales.order_line.unit_price"]
	if !ok || field.Value == nil || *field.Value != "25" {
		t.Fatalf("unit_price field=%+v, want only 25", field)
	}
	if len(change.Fields) != 1 {
		t.Fatalf("fields=%v, want only sales.order_line.unit_price", change.Fields)
	}
	if expected := change.ExpectedState["sales.order_line.unit_price"]; expected != "0" {
		t.Fatalf("expected state=%v, want the read value 0 for sales.order_line.unit_price", change.ExpectedState)
	}
	if len(change.ExpectedState) != 1 {
		t.Fatalf("expected state=%v, want only the declared sales.order_line.unit_price", change.ExpectedState)
	}

	// Counterexample: line_number 2 is the displayed number of row 3, but it
	// is also the permanent key of a different row (order_line_id=2, unit_price
	// 250). If a caller substitutes the displayed number for the key, the entry
	// cannot tell and the change addresses that other row.
	swapped, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id":       "2",
		"unit_price":          "25",
		"expected_unit_price": "250",
	})
	if err != nil {
		t.Fatalf("build the swapped-value command plan: %v", err)
	}
	swappedChange := changeForPlan(t, world, swapped, capability)
	if swappedChange.Key != "order_line_id=2" {
		t.Fatalf("swapped change key=%q, want it to address the other row order_line_id=2", swappedChange.Key)
	}
	if swappedChange.Key == change.Key {
		t.Fatal("swapping the displayed line number for the permanent key must change the addressed row")
	}
}

// TestTheLineEntryCarriesOnlyTheDeclaredExpectedStateAndDropsAnOpaqueVersion
// pins the typed carrier added for #9138: a command declaration can state the
// value it read before the change with `expect <name> <attribute>`. That value
// reaches EntityChange.ExpectedState and is not written as a field. An input
// that is not declared, such as an HTTP expression tag or request identifier
// passed under a different name, is not a business version and is dropped by
// the typed plan.
func TestTheLineEntryCarriesOnlyTheDeclaredExpectedStateAndDropsAnOpaqueVersion(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)

	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id":         "3",
		"unit_price":            "25",
		"expected_unit_price":   "0",
		"version":               "7",
		"If-Match":              "\"http-expression-version\"",
		"request_id":            "resend-identifier-1",
		"displayed_line_number": "2",
	})
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	if !plan.Ready {
		t.Fatalf("plan is not ready: missing=%v invalid=%v", plan.Missing, plan.Invalid)
	}
	expectedCount := 0
	for _, input := range plan.Inputs {
		switch input.Name {
		case "version", "If-Match", "request_id", "displayed_line_number":
			t.Fatalf("input %s reached the typed plan; only a declared expectation may", input.Name)
		case "expected_unit_price":
			if !input.Expected {
				t.Fatal("expected_unit_price reached the plan without the expected marker")
			}
			expectedCount++
		}
	}
	if expectedCount != 1 {
		t.Fatalf("typed expected inputs=%d, want exactly the declared expected_unit_price", expectedCount)
	}
	change := changeForPlan(t, world, plan, capability)
	if got := change.ExpectedState["sales.order_line.unit_price"]; got != "0" {
		t.Fatalf("ExpectedState=%v, want sales.order_line.unit_price=0", change.ExpectedState)
	}
	if len(change.ExpectedState) != 1 {
		t.Fatalf("ExpectedState=%v, want only the declared expectation; HTTP tags and request identifiers are not business versions", change.ExpectedState)
	}
	if _, written := change.Fields["sales.order_line.unit_price"]; !written {
		t.Fatalf("fields=%v, want the new unit_price as the only change", change.Fields)
	}
	if len(change.Fields) != 1 {
		t.Fatalf("fields=%v, want the new unit_price and no expectation written as a field", change.Fields)
	}
	if change.Key != "order_line_id=3" {
		t.Fatalf("change key=%q, want order_line_id=3", change.Key)
	}
	if _, leaked := change.Fields["sales.order_line.line_number"]; leaked {
		t.Fatal("the displayed line number was written as a field")
	}
}

// TestTheLineEntryRefusesAMissingDeclaredExpectationBeforeExecution proves the
// requirement the missing-precondition case needs: the typed plan is not ready
// without the declared expected state, and the Command Invoker refuses before
// an executor can run.
func TestTheLineEntryRefusesAMissingDeclaredExpectationBeforeExecution(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id": "3",
		"unit_price":    "25",
	})
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	if plan.Ready {
		t.Fatal("the plan is ready without the declared expected state")
	}
	if len(plan.Missing) != 1 || plan.Missing[0] != "expected_unit_price" {
		t.Fatalf("missing=%v, want only expected_unit_price", plan.Missing)
	}

	executor := &unexpectedExecutor{t: t}
	invoker := Invoker{
		World:      world,
		Executor:   executor,
		Authorizer: ReferenceAuthorizer{},
	}
	_, err = invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id": "3",
			"unit_price":    "25",
		},
	})
	var execution *ExecutionError
	if !errors.As(err, &execution) || execution.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("error=%v, want INVALID_COMMAND_INPUT before execution", err)
	}
	if executor.called {
		t.Fatal("the executor ran although the declared expected state was missing")
	}
}

// Invoker translates a declared expected-state input into Request.ExpectedState
// before the executor runs. The value is unchanged and the ordinary input map
// is still present; the executor sees the precondition through the contract
// field, not as a column to assign.
func TestTheInvokerCarriesDeclaredExpectedStateIntoTheRequest(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	executor := &capturingExecutor{delegate: ReferenceExecutor{World: world}}
	invoker := Invoker{World: world, Executor: executor, Authorizer: ReferenceAuthorizer{}}
	_, err := invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":       "3",
			"unit_price":          "25",
			"expected_unit_price": "0",
		},
	})
	if err != nil {
		t.Fatalf("invoke the update: %v", err)
	}
	if len(executor.requests) != 1 {
		t.Fatalf("executor received %d requests, want one", len(executor.requests))
	}
	got := executor.requests[0]
	if got.Pattern != lineUpdatePattern || got.Capability != lineUpdateCapability {
		t.Fatalf("request pattern=%s capability=%s, want the explicit operation IDs unchanged", got.Pattern, got.Capability)
	}
	if got.ExpectedVersion != nil {
		t.Fatalf("ExpectedVersion=%q, want nil: the fixture has no version column", *got.ExpectedVersion)
	}
	if got.ExpectedState == nil || got.ExpectedState["sales.order_line.unit_price"] == nil || *got.ExpectedState["sales.order_line.unit_price"] != "0" {
		t.Fatalf("ExpectedState=%v, want sales.order_line.unit_price=0", got.ExpectedState)
	}
	if len(got.ExpectedState) != 1 {
		t.Fatalf("ExpectedState=%v, want only the declared expected state", got.ExpectedState)
	}
}

type capturingExecutor struct {
	delegate Executor
	requests []Request
}

func (e *capturingExecutor) Execute(ctx context.Context, request Request) (Result, error) {
	e.requests = append(e.requests, request)
	return e.delegate.Execute(ctx, request)
}

// The operation contract separates the business version from ordinary expected
// state. A declared expectation on the persistence mapping's version attribute
// becomes Request.ExpectedVersion; other declared attributes stay in state.
func TestPlanExpectedInputsSendsTheVersionToItsOwnCarrier(t *testing.T) {
	world := ir.World{Persistence: []persistence.Mapping{{
		SemanticData:     "sales.order_line",
		VersionAttribute: "sales.order_line.revision",
	}}}
	plan := applicationview.CommandPlan{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Effect:      &applicationview.CommandEffect{Kind: "update", Data: "sales.order_line"},
		Inputs: []applicationview.CommandPlanInput{
			{Name: "expected_unit_price", Attribute: "sales.order_line.unit_price", Value: "0", Provided: true, Expected: true},
			{Name: "version", Attribute: "sales.order_line.revision", Value: "7", Provided: true, Expected: true},
		},
	}
	state, version, err := planExpectedInputs(world, plan)
	if err != nil {
		t.Fatalf("translate expected inputs: %v", err)
	}
	if version == nil || *version != "7" {
		t.Fatalf("ExpectedVersion=%v, want 7", version)
	}
	if state == nil || state["sales.order_line.unit_price"] == nil || *state["sales.order_line.unit_price"] != "0" {
		t.Fatalf("ExpectedState=%v, want sales.order_line.unit_price=0", state)
	}
	if _, wrong := state["sales.order_line.revision"]; wrong {
		t.Fatalf("the version was also kept in ExpectedState: %v", state)
	}
}

type unexpectedExecutor struct {
	t      *testing.T
	called bool
}

// The in-memory reference store has no expected-state guard. It must refuse a
// request that states an expectation rather than applying the write while
// silently dropping the expectation.
func TestTheReferenceStoreRefusesAStatedExpectationInsteadOfDroppingIt(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	executor := ReferenceDataExecutor{World: world, Store: NewMemoryStore()}
	_, err := executor.Execute(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":       "3",
			"unit_price":          "25",
			"expected_unit_price": "0",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "does not compare expected state") {
		t.Fatalf("error=%v, want the reference store to refuse a stated expectation", err)
	}
}

func (e *unexpectedExecutor) Execute(context.Context, Request) (Result, error) {
	e.called = true
	e.t.Error("executor was called for an input plan that is not ready")
	return Result{}, nil
}

// TestTheLineEntryKeepsTheExplicitOperationAndDoesNotFallBack checks that the
// requested capability selects its own declared command, and that an
// undeclared capability is refused instead of being rewritten to another
// operation. The fixture's two test-local effect-bearing operations stand in
// for the explicit approve/cancel pair; they are not product declarations.
func TestTheLineEntryKeepsTheExplicitOperationAndDoesNotFallBack(t *testing.T) {
	world := loadLineUpdateContractWorld(t)

	cancelPlan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineCancelCapability, map[string]string{
		"order_line_id": "3",
		"reason":        "customer-request",
	})
	if err != nil {
		t.Fatalf("build the cancel-line command plan: %v", err)
	}
	if cancelPlan.Capability != lineCancelCapability {
		t.Fatalf("plan capability=%s, want the explicitly requested %s", cancelPlan.Capability, lineCancelCapability)
	}
	if cancelPlan.Pattern != lineUpdatePattern {
		t.Fatalf("plan pattern=%s, want the explicit operation pattern %s unchanged", cancelPlan.Pattern, lineUpdatePattern)
	}
	if !cancelPlan.Ready {
		t.Fatalf("cancel plan is not ready: missing=%v invalid=%v", cancelPlan.Missing, cancelPlan.Invalid)
	}

	// Values shaped for update_line must not select or complete cancel_line.
	// The undeclared unit_price is ignored by the typed plan and the declared
	// reason is reported missing; the other operation is not substituted.
	withUpdateValues, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineCancelCapability, map[string]string{
		"order_line_id":       "3",
		"unit_price":          "25",
		"expected_unit_price": "0",
	})
	if err != nil {
		t.Fatalf("build cancel plan with update-shaped values: %v", err)
	}
	if withUpdateValues.Capability != lineCancelCapability {
		t.Fatalf("plan capability=%s, want %s", withUpdateValues.Capability, lineCancelCapability)
	}
	if withUpdateValues.Ready {
		t.Fatal("update-shaped values must not make the cancel operation ready")
	}
	if len(withUpdateValues.Missing) != 1 || withUpdateValues.Missing[0] != "reason" {
		t.Fatalf("missing=%v, want only reason", withUpdateValues.Missing)
	}
	for _, input := range withUpdateValues.Inputs {
		if input.Name == "unit_price" || input.Name == "expected_unit_price" || input.Expected {
			t.Fatalf("input %+v belongs to update_line, not cancel_line, and must not appear in the cancel plan", input)
		}
	}

	// An operation nobody declared is a refusal, not a fallback to a declared one.
	if _, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, core.CanonicalID("sales.approve_line"), map[string]string{
		"order_line_id": "3",
	}); err == nil {
		t.Fatal("an undeclared operation was accepted; want refusal instead of rewriting it to another operation")
	}
}

const (
	lineUpdateApplication core.CanonicalID = "order_entry"
	lineUpdatePattern     core.CanonicalID = "order_entry.line_update"
	lineUpdateCapability  core.CanonicalID = "sales.update_line"
	lineCancelCapability  core.CanonicalID = "sales.cancel_line"
)

func capabilityFor(t *testing.T, world ir.World, id core.CanonicalID) *semantic.Capability {
	t.Helper()
	for _, namespace := range world.Semantics {
		for i := range namespace.Capabilities {
			if namespace.Capabilities[i].ID == id {
				return &namespace.Capabilities[i]
			}
		}
	}
	t.Fatalf("capability %s is not declared", id)
	return nil
}

func changeForPlan(t *testing.T, world ir.World, plan applicationview.CommandPlan, capability *semantic.Capability) *saveunit.EntityChange {
	t.Helper()
	if capability.Effect == nil {
		t.Fatalf("capability %s declares no effect", capability.ID)
	}
	values, err := postgresAttributeValues(world, plan, capability.Effect.Data)
	if err != nil {
		t.Fatalf("resolve plan inputs to attributes: %v", err)
	}
	expectedState, expectedVersion, err := planExpectedInputs(world, plan)
	if err != nil {
		t.Fatalf("translate expected-state inputs to the operation contract: %v", err)
	}
	change, err := postgresEntityChange(world, capability.Effect, values)
	if err != nil {
		t.Fatalf("build the entity change: %v", err)
	}
	if err := applyPostgresExpectations(world, capability.Effect, change, Request{
		Application:     plan.Application,
		Pattern:         plan.Pattern,
		Capability:      plan.Capability,
		ExpectedState:   expectedState,
		ExpectedVersion: expectedVersion,
	}, nil); err != nil {
		t.Fatalf("apply the operation's expectations to the change: %v", err)
	}
	return change
}

func loadLineUpdateContractWorld(t *testing.T) ir.World {
	t.Helper()
	root := copyReferenceWorkspace(t)
	files := map[string]string{
		"semantic/sales/line-actions.tei": `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    outcome updated sales.order_line
    effect update sales.order_line
}

capability cancel_line {
    input order_line_id sales.order_line_id
    input reason std.code
    outcome cancelled sales.order_line
    effect update sales.order_line
}
`,
		"applications/order-entry/patterns/line-update.tei": `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.unit_price
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            expect expected_unit_price sales.order_line.unit_price
        }
        command sales.cancel_line {
            input order_line_id sales.order_line.order_line_id
            input reason sales.order_line.item_code
        }
    }
}
`,
	}
	for path, content := range files {
		writeContractFile(t, root, path, content)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the contract fixture workspace: %v", err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("the contract fixture workspace is invalid: %+v", diagnostics)
	}
	return loaded.World
}

func copyReferenceWorkspace(t *testing.T) string {
	t.Helper()
	source := filepath.Join("..", "..", "reference", "workspace")
	root := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
	if err != nil {
		t.Fatalf("copy the reference workspace: %v", err)
	}
	return root
}

func writeContractFile(t *testing.T, root, path, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("create %s: %v", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", target, err)
	}
}
