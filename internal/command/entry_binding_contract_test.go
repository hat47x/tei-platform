package command

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/applicationview"
	"tei/internal/core"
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
// not the permanent key. The precondition is stated through the existing input
// map's reserved names (expectedVersion, expected:<attribute>); a normal
// capability input is declared as before. These tests pin the typed boundary
// from that input map, through the command plan, to the saveunit.EntityChange
// the operation contract builds. They use no database.
//
// The reference Workspace declares no update operation for order_line, so the
// test adds update_line and cancel_line plus one record pattern to a temporary
// copy. That declaration is test-local, not existing product evidence.
func TestTheLineEntryKeepsThePermanentKeyAndNotTheDisplayedLineNumber(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)

	// Permanent key 3 is the row whose displayed line_number is 2 and whose
	// unit_price is 0. Only unit_price is changed, to 25.
	values := map[string]string{
		"order_line_id":                        "3",
		"unit_price":                           "25",
		"expected:sales.order_line.unit_price": "0",
	}
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, values)
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	if !plan.Ready {
		t.Fatalf("plan is not ready: missing=%v invalid=%v", plan.Missing, plan.Invalid)
	}
	writeInputs, expectedState, expectedVersion, err := extractCheckInputs(plan, values)
	if err != nil {
		t.Fatalf("extract the reserved check inputs: %v", err)
	}
	if expectedVersion != nil {
		t.Fatalf("ExpectedVersion=%q, want nil for a non-versioned fixture", *expectedVersion)
	}
	if expectedState["sales.order_line.unit_price"] == nil || *expectedState["sales.order_line.unit_price"] != "0" {
		t.Fatalf("expected state=%v, want sales.order_line.unit_price=0", expectedState)
	}
	if _, leaked := writeInputs["expected:sales.order_line.unit_price"]; leaked {
		t.Fatalf("the reserved check input remained in the write input map: %v", writeInputs)
	}
	change := changeForRequest(t, world, plan, capability, expectedState, expectedVersion)
	if saveunit.KeyText(change.Key) != "order_line_id=3" {
		t.Fatalf("change key=%q, want the permanent key order_line_id=3", change.Key)
	}
	if field, ok := change.Fields["sales.order_line.unit_price"]; !ok || field.Value == nil || *field.Value != "25" {
		t.Fatalf("unit_price field=%+v, want only 25", field)
	}
	if len(change.Fields) != 1 {
		t.Fatalf("fields=%v, want only sales.order_line.unit_price", change.Fields)
	}
	if expected := change.ExpectedState["sales.order_line.unit_price"]; expected != "0" {
		t.Fatalf("expected state=%v, want the read value 0 for sales.order_line.unit_price", change.ExpectedState)
	}
	if len(change.ExpectedState) != 1 {
		t.Fatalf("expected state=%v, want only sales.order_line.unit_price", change.ExpectedState)
	}

	// Counterexample: line_number 2 is the displayed number of row 3, but it
	// is also the permanent key of a different row (order_line_id=2, unit_price
	// 250). If a caller substitutes the displayed number for the key, the entry
	// cannot tell and the change addresses that other row.
	swappedValues := map[string]string{
		"order_line_id":                        "2",
		"unit_price":                           "25",
		"expected:sales.order_line.unit_price": "250",
	}
	swappedPlan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, swappedValues)
	if err != nil {
		t.Fatalf("build the swapped-value command plan: %v", err)
	}
	_, swappedState, swappedVersion, err := extractCheckInputs(swappedPlan, swappedValues)
	if err != nil {
		t.Fatalf("extract the swapped check inputs: %v", err)
	}
	swappedChange := changeForRequest(t, world, swappedPlan, capability, swappedState, swappedVersion)
	if saveunit.KeyText(swappedChange.Key) != "order_line_id=2" {
		t.Fatalf("swapped change key=%q, want it to address the other row order_line_id=2", swappedChange.Key)
	}
	if swappedChange.Key == change.Key {
		t.Fatal("swapping the displayed line number for the permanent key must change the addressed row")
	}
}

// TestTheLineEntryCarriesOnlyReservedCheckInputs checks that the precondition
// namespace is separate from write inputs. A request identifier, an HTTP
// expression tag or an ordinary input named version is not a business version.
func TestTheLineEntryCarriesOnlyReservedCheckInputs(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)
	values := map[string]string{
		"order_line_id":                        "3",
		"unit_price":                           "25",
		"expected:sales.order_line.unit_price": "0",
		"version":                              "7",
		"If-Match":                             "\"http-expression-version\"",
		"request_id":                           "resend-identifier-1",
		"displayed_line_number":                "2",
	}
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, values)
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	writeInputs, expectedState, expectedVersion, err := extractCheckInputs(plan, values)
	if err != nil {
		t.Fatalf("extract check inputs: %v", err)
	}
	if expectedVersion != nil {
		t.Fatalf("ExpectedVersion=%q, want nil: only expectedVersion is the business version", *expectedVersion)
	}
	if len(expectedState) != 1 || expectedState["sales.order_line.unit_price"] == nil || *expectedState["sales.order_line.unit_price"] != "0" {
		t.Fatalf("expectedState=%v, want only sales.order_line.unit_price=0", expectedState)
	}
	for _, name := range []string{"expected:sales.order_line.unit_price", "version", "If-Match", "request_id", "displayed_line_number"} {
		if _, ok := writeInputs[name]; ok && strings.HasPrefix(name, "expected:") {
			t.Fatalf("reserved check name %s stayed in the write input map", name)
		}
	}
	change := changeForRequest(t, world, plan, capability, expectedState, expectedVersion)
	if len(change.ExpectedState) != 1 {
		t.Fatalf("ExpectedState=%v, want only the reserved expected-state input", change.ExpectedState)
	}
	if len(change.Fields) != 1 || change.Fields["sales.order_line.unit_price"].Value == nil || *change.Fields["sales.order_line.unit_price"].Value != "25" {
		t.Fatalf("fields=%v, want only the new unit_price", change.Fields)
	}
}

// The check input may name the attribute by its complete canonical ID or by a
// unique local name. The entry passes the name unchanged; the operation
// contract resolves it, and the value still reaches the expected state.
func TestTheReservedExpectedNameMayUseTheLocalAttributeName(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)
	values := map[string]string{
		"order_line_id":       "3",
		"unit_price":          "25",
		"expected:unit_price": "0",
	}
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, values)
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	_, state, version, err := extractCheckInputs(plan, values)
	if err != nil {
		t.Fatalf("extract check inputs: %v", err)
	}
	if state["unit_price"] == nil || *state["unit_price"] != "0" {
		t.Fatalf("expected state=%v, want the local name unit_price=0 passed unchanged", state)
	}
	if version != nil {
		t.Fatalf("ExpectedVersion=%q, want nil", *version)
	}
	change := changeForRequest(t, world, plan, capability, state, version)
	if got := change.ExpectedState["sales.order_line.unit_price"]; got != "0" {
		t.Fatalf("ExpectedState=%v, want the resolved sales.order_line.unit_price=0", change.ExpectedState)
	}
	if saveunit.KeyText(change.Key) != "order_line_id=3" {
		t.Fatalf("change key=%q, want order_line_id=3", change.Key)
	}
}

// The business version has its own reserved input name and its own Request
// field. It is not mixed into ExpectedState; the operation contract compares
// it through ExpectedVersion.
func TestTheReservedVersionInputGoesToTheVersionCarrier(t *testing.T) {
	plan := applicationview.CommandPlan{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Effect:      &applicationview.CommandEffect{Kind: "update", Data: "sales.order_line"},
	}
	writeInputs, state, version, err := extractCheckInputs(plan, map[string]string{
		"expectedVersion":                      "7",
		"expected:sales.order_line.unit_price": "0",
		"order_line_id":                        "3",
		"unit_price":                           "25",
	})
	if err != nil {
		t.Fatalf("extract check inputs: %v", err)
	}
	if version == nil || *version != "7" {
		t.Fatalf("ExpectedVersion=%v, want 7", version)
	}
	if state == nil || state["sales.order_line.unit_price"] == nil || *state["sales.order_line.unit_price"] != "0" {
		t.Fatalf("ExpectedState=%v, want sales.order_line.unit_price=0", state)
	}
	if _, wrong := state["revision"]; wrong {
		t.Fatalf("the version was also kept in ExpectedState: %v", state)
	}
	if len(writeInputs) != 2 || writeInputs["order_line_id"] != "3" || writeInputs["unit_price"] != "25" {
		t.Fatalf("write inputs=%v, want only the capability inputs", writeInputs)
	}
}

// A capability input that uses a reserved check name is ambiguous. It is
// refused instead of letting one meaning overwrite the other.
func TestACapabilityInputNameCollidingWithACheckInputIsRefused(t *testing.T) {
	plan := applicationview.CommandPlan{
		Inputs: []applicationview.CommandPlanInput{{Name: ExpectedVersionInput}},
	}
	_, _, _, err := extractCheckInputs(plan, map[string]string{ExpectedVersionInput: "7"})
	if err == nil || !strings.Contains(err.Error(), "name collision is refused") {
		t.Fatalf("error=%v, want the reserved-name collision refused", err)
	}
}

// Both spellings of the version input name state the same precondition. Even
// the same value stated twice is refused instead of letting map order decide.
func TestBothVersionInputSpellingsTogetherAreRefused(t *testing.T) {
	_, _, _, err := extractCheckInputs(applicationview.CommandPlan{}, map[string]string{
		ExpectedVersionInput: "7",
		ExpectedVersionAlias: "7",
	})
	if err == nil || !strings.Contains(err.Error(), "stated more than once") {
		t.Fatalf("error=%v, want the duplicate version statement refused", err)
	}
}

// Invoker removes the reserved check names from the write input map and passes
// their values, unchanged, through the operation contract fields. Pattern and
// capability (the explicit operation IDs) and ordinary inputs stay unchanged.
func TestTheInvokerCarriesReservedCheckInputsIntoTheRequest(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	executor := &capturingExecutor{delegate: ReferenceExecutor{World: world}}
	invoker := Invoker{World: world, Executor: executor, Authorizer: ReferenceAuthorizer{}}
	_, err := invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":                        "3",
			"unit_price":                           "25",
			"expected:sales.order_line.unit_price": "0",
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
		t.Fatalf("ExpectedState=%v, want only the reserved expected-state input", got.ExpectedState)
	}
	if _, leaked := got.Inputs["expected:sales.order_line.unit_price"]; leaked {
		t.Fatalf("the check input stayed in the executor's write input map: %v", got.Inputs)
	}
	if got.Inputs["order_line_id"] != "3" || got.Inputs["unit_price"] != "25" {
		t.Fatalf("write inputs=%v, want the ordinary capability inputs", got.Inputs)
	}

	// Stating the same value through both sources is not an overwrite: the
	// equality is verified and the operation proceeds.
	_, err = invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":                        "3",
			"unit_price":                           "25",
			"expected:sales.order_line.unit_price": "0",
		},
		ExpectedState: map[string]*string{"sales.order_line.unit_price": ptr("0")},
	})
	if err != nil {
		t.Fatalf("equal values from both sources were refused: %v", err)
	}

	// A different value from the second source is a mismatch, not a silent
	// choice between them.
	_, err = invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":                        "3",
			"unit_price":                           "25",
			"expected:sales.order_line.unit_price": "0",
		},
		ExpectedState: map[string]*string{"sales.order_line.unit_price": ptr("1")},
	})
	if err == nil || !strings.Contains(err.Error(), "mismatch is refused") {
		t.Fatalf("error=%v, want the mismatched expected state refused", err)
	}

	// An explicit empty map is still an explicit typed source. It must not be
	// silently filled from the reserved input names either.
	_, err = invoker.Invoke(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id":                        "3",
			"unit_price":                           "25",
			"expected:sales.order_line.unit_price": "0",
		},
		ExpectedState: map[string]*string{},
	})
	if err == nil || !strings.Contains(err.Error(), "explicit empty map") {
		t.Fatalf("error=%v, want the explicit empty map refused", err)
	}
}

// An HTTP entry can decode the operation contract's JSON fields directly into
// Request. The key and values stay in Inputs, while the preconditions use the
// typed fields; no reserved flat input name is required for this path.
func TestTheHTTPRequestJSONCarriesTheTypedPreconditionFields(t *testing.T) {
	raw := `{
		"application":"order_entry",
		"pattern":"order_entry.line_update",
		"capability":"sales.update_line",
		"inputs":{"order_line_id":"3","unit_price":"25"},
		"expectedState":{"sales.order_line.unit_price":"0"},
		"expectedVersion":"7"
	}`
	var request Request
	if err := json.Unmarshal([]byte(raw), &request); err != nil {
		t.Fatalf("decode the HTTP request body: %v", err)
	}
	if request.Pattern != lineUpdatePattern || request.Capability != lineUpdateCapability {
		t.Fatalf("request pattern=%s capability=%s, want the explicit operation IDs unchanged", request.Pattern, request.Capability)
	}
	if request.Inputs["order_line_id"] != "3" || request.Inputs["unit_price"] != "25" {
		t.Fatalf("inputs=%v, want the key and the changed value", request.Inputs)
	}
	if request.ExpectedState == nil || request.ExpectedState["sales.order_line.unit_price"] == nil || *request.ExpectedState["sales.order_line.unit_price"] != "0" {
		t.Fatalf("ExpectedState=%v, want sales.order_line.unit_price=0", request.ExpectedState)
	}
	if request.ExpectedVersion == nil || *request.ExpectedVersion != "7" {
		t.Fatalf("ExpectedVersion=%v, want 7", request.ExpectedVersion)
	}
}

// An HTTP-style ETag or a resend identifier is not the business version. When
// the mapping declares a version column, an update that states neither the
// version input nor Request.ExpectedVersion is refused before the store.
func TestHTTPLikeTagsAndRequestIDsDoNotSatisfyTheBusinessVersion(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "sales.order_line" {
			world.Persistence[i].VersionAttribute = "sales.order_line.line_number"
		}
	}
	capability := capabilityFor(t, world, lineUpdateCapability)
	values := map[string]string{
		"order_line_id": "3",
		"unit_price":    "25",
		"etag":          "\"http-expression-version\"",
		"request_id":    "resend-identifier-1",
	}
	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, values)
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	_, state, version, err := extractCheckInputs(plan, values)
	if err != nil {
		t.Fatalf("extract check inputs: %v", err)
	}
	if version != nil || len(state) != 0 {
		t.Fatalf("version=%v expectedState=%v, want neither from tags or request identifiers", version, state)
	}
	attributeValues, err := postgresAttributeValues(world, plan, capability.Effect.Data)
	if err != nil {
		t.Fatalf("resolve write inputs: %v", err)
	}
	change, err := postgresEntityChange(world, capability.Effect, attributeValues)
	if err != nil {
		t.Fatalf("build the change: %v", err)
	}
	err = applyPostgresExpectations(world, capability.Effect, change, Request{
		Application:     plan.Application,
		Pattern:         plan.Pattern,
		Capability:      plan.Capability,
		ExpectedState:   state,
		ExpectedVersion: version,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "must state the version") {
		t.Fatalf("error=%v, want the missing business version refused", err)
	}
}

// The versioned store fixture must use the existing input contract, not the
// removed `expect` declaration. Loading it without PostgreSQL keeps that
// grammar regression visible even when the real-database suite is skipped.
func TestTheVersionedFixtureLoadsWithTheExistingInputContract(t *testing.T) {
	world := loadVersionedStoreWorld(t)
	if len(world.Persistence) == 0 || len(world.Applications) == 0 {
		t.Fatalf("the versioned fixture did not load its declarations: persistence=%d applications=%d", len(world.Persistence), len(world.Applications))
	}
}

func ptr(value string) *string { return &value }

type capturingExecutor struct {
	delegate Executor
	requests []Request
}

func (e *capturingExecutor) Execute(ctx context.Context, request Request) (Result, error) {
	e.requests = append(e.requests, request)
	return e.delegate.Execute(ctx, request)
}

// The in-memory reference store has no expected-state guard. It must refuse a
// request that states an expectation rather than applying the write while
// silently dropping the expectation.
func TestTheReferenceStoreRefusesAStatedExpectationInsteadOfDroppingIt(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	world = ir.World{Persistence: world.Persistence, Semantics: world.Semantics, Applications: world.Applications}
	executor := ReferenceDataExecutor{World: world, Store: NewMemoryStore()}
	_, err := executor.Execute(context.Background(), Request{
		Application: lineUpdateApplication,
		Pattern:     lineUpdatePattern,
		Capability:  lineUpdateCapability,
		Inputs: map[string]string{
			"order_line_id": "3",
			"unit_price":    "25",
		},
		ExpectedState: map[string]*string{"sales.order_line.unit_price": ptr("0")},
	})
	if err == nil || !strings.Contains(err.Error(), "does not compare expected state") {
		t.Fatalf("error=%v, want the reference store to refuse a stated expectation", err)
	}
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
	withUpdateValues, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineCancelCapability, map[string]string{
		"order_line_id": "3",
		"unit_price":    "25",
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
		if input.Name == "unit_price" {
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

func changeForRequest(t *testing.T, world ir.World, plan applicationview.CommandPlan, capability *semantic.Capability, expectedState map[string]*string, expectedVersion *string) *saveunit.EntityChange {
	t.Helper()
	if capability.Effect == nil {
		t.Fatalf("capability %s declares no effect", capability.ID)
	}
	values, err := postgresAttributeValues(world, plan, capability.Effect.Data)
	if err != nil {
		t.Fatalf("resolve plan inputs to attributes: %v", err)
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
