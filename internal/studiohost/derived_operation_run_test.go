package studiohost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"tei/internal/semantic"
	"tei/internal/workspace"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
)

// These tests fix what the Studio's derived-write entrance answers, using
// expectations written from the reference fixture's declarations rather than
// read back from the entrance itself.
//
// The fixture `reference/standard-crud/workspace` declares:
//
//	capability sales.order.register { outcome created; outcome duplicate; effect create }
//	capability sales.order.cancel   { outcome cancelled; outcome conflict; effect update }
//	realize sales.order.register with custom go
//	realize sales.order.cancel   with custom go
//
// and after selecting the single-writer fixture the derivation names those capabilities as the bindings of
// ledger.create.sales.order and ledger.update.sales.order.

// standardCRDWorkspace locates the bound fixture.
func standardCRDWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../reference/standard-crud/workspace")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "applications", "ledger", "application.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	const archive = "    database archive {\n        target sales_archive\n        access write\n    }\n"
	if strings.Count(text, archive) != 1 {
		t.Fatal("expected one archive requirement")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, archive, "", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

// recordingExecution is a stand-in for the host's execution service. It records
// exactly what it was asked to run, so the test can assert the entrance resolved
// the identity the surface named rather than one it invented.
type recordingExecution struct {
	application core.CanonicalID
	capability  core.CanonicalID
	inputs      map[string]any
	result      capabilityinvoke.BusinessResult
	err         error
	// ran reports whether Invoke was reached at all. A refusal that happens
	// before the service must leave this false.
	ran bool
}

func (r *recordingExecution) Invoke(_ context.Context, applicationID, capabilityID core.CanonicalID, inputs map[string]any) (capabilityinvoke.BusinessResult, error) {
	r.ran = true
	r.application = applicationID
	r.capability = capabilityID
	r.inputs = inputs
	return r.result, r.err
}

// hostWithExecution builds a host over the fixture and installs the service.
func hostWithExecution(t *testing.T, service ExecutionService) *ReadOnly {
	t.Helper()
	host, err := NewReadOnly([]string{standardCRDWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = service
	return host
}

// TestTheEntranceRefusesWhenNoExecutionServiceIsComposed fixes the honest
// default: a Studio host that composes no writer says so, and does not reach a
// service it does not have.
func TestTheEntranceRefusesWhenNoExecutionServiceIsComposed(t *testing.T) {
	host, err := NewReadOnly([]string{standardCRDWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Value != nil || r.Failure == nil {
		t.Fatalf("a host without a writer answered a derived write: %+v", r)
	}
	if r.Failure.Code != "EXECUTION_UNSERVICEABLE" {
		t.Fatalf("code=%s (%s)", r.Failure.Code, r.Failure.Message)
	}
	if r.Failure.Kind != "business_rejection" || r.Failure.Retryable != "not_retryable" {
		t.Fatalf("classification kind=%q retryable=%q", r.Failure.Kind, r.Failure.Retryable)
	}
}

// TestTheEntranceRunsTheBindingTheSurfaceNamed fixes the identity the entrance
// executes. The expected capability is the one the derivation names for
// ledger.create.sales.order, which the fixture binds to sales.order.register.
func TestTheEntranceRunsTheBindingTheSurfaceNamed(t *testing.T) {
	service := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.register",
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "created",
		Payload:    map[string]any{"order_id": "1"},
	}}
	host := hostWithValidationExecution(t, service)

	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{
			"sales.order.order_id": "1",
			"sales.order.status":   "open",
		})
	if !r.OK || r.Value == nil || r.Failure != nil {
		t.Fatalf("the derived create did not run: %+v failure=%+v", r, r.Failure)
	}
	if !service.ran {
		t.Fatal("the entrance refused before reaching the execution service")
	}
	// The identity the service saw is the one the screen showed.
	if service.application != "ledger" || service.capability != "sales.order.register" {
		t.Fatalf("service saw app=%q capability=%q, want ledger/sales.order.register",
			service.application, service.capability)
	}
	// The answer echoes the same identity, so a caller can attribute it.
	if r.Value.Operation != "ledger.create.sales.order" || r.Value.Binding != "sales.order.register" {
		t.Fatalf("value=%+v", r.Value)
	}
	// The outcome is the contract's word.
	if r.Value.Outcome != "created" {
		t.Fatalf("outcome=%q, want created", r.Value.Outcome)
	}
	// The inputs reached the service as values, not lost in a widening.
	if service.inputs["sales.order.order_id"] != "1" {
		t.Fatalf("inputs=%+v", service.inputs)
	}
}

// TestTheEntranceRunsTheUpdateBinding fixes the second operation, so the
// entrance is not accidentally wired to one kind.
func TestTheEntranceRunsTheUpdateBinding(t *testing.T) {
	service := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.cancel",
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "cancelled",
	}}
	host := hostWithExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if !r.OK || r.Value == nil {
		t.Fatalf("the derived update did not run: %+v", r)
	}
	if service.capability != "sales.order.cancel" {
		t.Fatalf("capability=%q, want sales.order.cancel", service.capability)
	}
	if r.Value.Outcome != "cancelled" {
		t.Fatalf("outcome=%q, want cancelled", r.Value.Outcome)
	}
}

// TestTheEntranceRefusesARead fixes that a projection is not a write: running a
// list/read through this entrance would give a projection write authority.
func TestTheEntranceRefusesARead(t *testing.T) {
	service := &recordingExecution{}
	host := hostWithExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.read.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Failure == nil || r.Failure.Code != "OPERATION_NOT_WRITE" {
		t.Fatalf("a read was accepted by the write entrance: %+v", r)
	}
	if service.ran {
		t.Fatal("a refused read still reached the execution service")
	}
}

// TestTheEntranceRefusesAnOperationTheSurfaceNeverShowed fixes that a caller
// cannot reach a capability the derivation did not expose.
func TestTheEntranceRefusesAnOperationTheSurfaceNeverShowed(t *testing.T) {
	service := &recordingExecution{}
	host := hostWithExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.unknown",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Failure == nil || r.Failure.Code != "OPERATION_NOT_DERIVED" {
		t.Fatalf("an underived operation was accepted: %+v", r)
	}
	if service.ran {
		t.Fatal("an underived operation still reached the execution service")
	}
}

// TestTheEntranceReportsAnUnboundWriteAsUnbound fixes the message the Studio
// shows for a write with no executor: it is a refusal that names the state, not
// an execution failure that would suggest the write was tried.
func TestTheEntranceRefusesAnUnboundWrite(t *testing.T) {
	// The reference workspace declares no write capability, so its derived
	// writes carry no binding.
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = &recordingExecution{}
	r := host.ExecuteDerivedOperation("workspace-1", "order_entry", "order_entry.create.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Failure == nil || r.Failure.Code != "OPERATION_UNBOUND" {
		t.Fatalf("an unbound write was answered: %+v", r)
	}
}

// TestTheEntranceRequiresBothIdentifiers fixes the fail-closed argument check.
func TestTheEntranceRequiresBothIdentifiers(t *testing.T) {
	service := &recordingExecution{}
	host := hostWithExecution(t, service)
	for _, tc := range []struct{ app, operation string }{
		{"", "ledger.create.sales.order"},
		{"ledger", ""},
		{"  ", "ledger.create.sales.order"},
		{"ledger", "  "},
	} {
		r := host.ExecuteDerivedOperation("workspace-1", tc.app, tc.operation, nil)
		if r.OK || r.Failure == nil || r.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("app=%q operation=%q: %+v", tc.app, tc.operation, r)
		}
	}
}

// TestTheEntranceKeepsTheWorkspaceAllowlist fixes that a write entrance does not
// widen the roots the host accepted at startup.
func TestTheEntranceKeepsTheWorkspaceAllowlist(t *testing.T) {
	service := &recordingExecution{}
	host := hostWithExecution(t, service)
	for _, id := range []string{"workspace-2", "", "../workspace"} {
		r := host.ExecuteDerivedOperation(id, "ledger", "ledger.create.sales.order", nil)
		if r.OK || r.Failure == nil || r.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("workspace %q was accepted: %+v", id, r)
		}
		if service.ran {
			t.Fatal("a disallowed workspace still reached the execution service")
		}
	}
}

// TestTheEntranceDoesNotClaimAnEffectItCannotKnow fixes the failure shape: an
// execution error is a technical failure whose effect is unknown, not a
// business rejection and not a claim that nothing ran.
func TestTheEntranceDoesNotClaimAnEffectItCannotKnow(t *testing.T) {
	service := &recordingExecution{err: errors.New("connection lost mid-statement")}
	host := hostWithValidationExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
	if r.OK || r.Failure == nil {
		t.Fatalf("an execution error was reported as success: %+v", r)
	}
	if r.Failure.Kind != "technical_failure" {
		t.Fatalf("kind=%q, want technical_failure", r.Failure.Kind)
	}
	if !r.Failure.EffectUnknown {
		t.Fatal("an execution error must report that its effect is unknown")
	}
}

// TestAPerRootExecutionTakesPrecedenceOverTheHostOne fixes the resolution order:
// a Host that composes one service per workspace must not have a shared writer
// reach a workspace it did not intend to serve. The host-level service is present
// and working; the per-root service must win.
func TestAPerRootExecutionTakesPrecedenceOverTheHostOne(t *testing.T) {
	hostService := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.register", Mode: capabilityinvoke.ResultOutcome, Outcome: "created",
	}}
	rootService := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.register", Mode: capabilityinvoke.ResultOutcome, Outcome: "created",
	}}
	host, err := NewReadOnlyWithFactoryAndObserver([]string{validationWorkspace(t)},
		func(string) (RootServices, error) {
			return RootServices{Execution: rootService}, nil
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = hostService

	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
	if !r.OK {
		t.Fatalf("the derived create did not run: %+v", r)
	}
	if !rootService.ran {
		t.Fatal("the per-root service must be used when it is composed")
	}
	if hostService.ran {
		t.Fatal("the host-level service must not be used when a per-root service exists")
	}
}

// TestAReadOnlyRootRefusesItsOwnWrites fixes the other direction: a workspace
// whose root services compose no Execution must refuse a write even when the
// host has a writer for a different workspace. This is what makes "read-only for
// this workspace" expressible.
func TestAReadOnlyRootRefusesItsOwnWrites(t *testing.T) {
	host, err := NewReadOnlyWithFactoryAndObserver([]string{standardCRDWorkspace(t)},
		func(string) (RootServices, error) {
			// This root deliberately composes no execution service.
			return RootServices{}, nil
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Failure == nil || r.Failure.Code != "EXECUTION_UNSERVICEABLE" {
		t.Fatalf("a root composing no writer answered a write: %+v", r)
	}
}

// TestACompositionFailureIsATechnicalFailure fixes that a factory error is not a
// business refusal: the Host said it serves the root and then could not, so the
// effect is unknown rather than "the write was refused".
func TestACompositionFailureIsATechnicalFailure(t *testing.T) {
	host, err := NewReadOnlyWithFactoryAndObserver([]string{standardCRDWorkspace(t)},
		func(string) (RootServices, error) {
			return RootServices{}, errors.New("write database unreachable at composition")
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order", nil)
	if r.OK || r.Failure == nil {
		t.Fatalf("a composition failure was answered as success: %+v", r)
	}
	if r.Failure.Kind != "technical_failure" {
		t.Fatalf("kind=%q, want technical_failure", r.Failure.Kind)
	}
}

// TestTheAllowlistIsCheckedBeforeTheService fixes the order: a workspace the host
// never accepted is refused as such, so a caller cannot probe the write path to
// learn which workspaces exist.
func TestTheAllowlistIsCheckedBeforeTheService(t *testing.T) {
	service := &recordingExecution{}
	host := hostWithExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-2", "ledger", "ledger.create.sales.order", nil)
	if r.OK || r.Failure == nil || r.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
		t.Fatalf("an unallowlisted workspace was answered: %+v", r)
	}
	if service.ran {
		t.Fatal("an unallowlisted workspace reached the execution service")
	}
}

// TestTheEntranceRunsOnlyOperationsTheSurfaceDerived fixes the origin gate of
// the derived-write entrance: a declared or overridden operation is authored
// intent, and this entrance does not take it without going through the route
// that declared it. The expected codes are written from that rule, not from the
// function's current branches.
func TestTheEntranceRunsOnlyOperationsTheSurfaceDerived(t *testing.T) {
	cases := []struct {
		name      string
		operation operations.Operation
		wantCode  string
	}{
		{"declared", operations.Operation{Origin: "declared", Kind: "create", Binding: "sales.order.register"}, "OPERATION_NOT_DERIVED"},
		{"overridden", operations.Operation{Origin: "overridden", Kind: "update", Binding: "sales.order.cancel"}, "OPERATION_NOT_DERIVED"},
		{"read", operations.Operation{Origin: "derived", Kind: "read"}, "OPERATION_NOT_WRITE"},
		{"unbound", operations.Operation{Origin: "derived", Kind: "create"}, "OPERATION_UNBOUND"},
		{"runnable", operations.Operation{Origin: "derived", Kind: "create", Binding: "sales.order.register"}, ""},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			failure := runnableDerivedOperation(&test.operation)
			if test.wantCode == "" {
				if failure != nil {
					t.Fatalf("a derived, bound write must run: %+v", failure)
				}
				return
			}
			if failure == nil || failure.Code != test.wantCode {
				t.Fatalf("failure=%+v, want code %s", failure, test.wantCode)
			}
			if failure.Kind != "business_rejection" || failure.Retryable != "not_retryable" {
				t.Fatalf("classification kind=%q retryable=%q", failure.Kind, failure.Retryable)
			}
		})
	}
}

// A version nobody could have read is refused before the service runs, so the
// answer may say nothing was written. The same service failing by itself proves
// nothing about the row and stays unknown.
func TestAMalformedVersionIsRefusedBeforeTheWriteRuns(t *testing.T) {
	versioned := validationWorkspace(t)
	for file, edit := range map[string][2]string{
		"semantic/sales/order.tei": {"attribute status type std.code", "attribute status type std.code\n    attribute revision type std.integer"},
		"databases/sales-core/persistence/order.tei": {"primary-key sales.order.order_id",
			"column sales.order.revision -> revision storage int64 required\n    version sales.order.revision\n    primary-key sales.order.order_id"},
	} {
		path := filepath.Join(versioned, filepath.FromSlash(file))
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(string(source), edit[0], edit[1], 1)
		if changed == string(source) {
			t.Fatalf("%s no longer has the shape this test edits", file)
		}
		if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const update, create = "ledger.update.sales.order", "ledger.create.sales.order"
	explicitNull := struct{}{} // the request names the version and gives it null
	for _, c := range []struct {
		name, root, operation string
		version               any
		refused               string
	}{
		{"not a number", versioned, update, "abc", "INVALID_ARGUMENT"},
		{"empty", versioned, update, "", "INVALID_ARGUMENT"},
		{"a fraction", versioned, update, "3.0", "INVALID_ARGUMENT"},
		{"beyond int64", versioned, update, "9223372036854775808", "INVALID_ARGUMENT"},
		{"an integer", versioned, update, "3", ""},
		{"an integer with spaces", versioned, update, " 3 ", ""},
		{"not stated", versioned, update, nil, ""},
		{"a create has no version to compare", versioned, create, nil, ""},
		// Not the version check: a version is no input of a create.
		{"a create that names a version", versioned, create, "abc", "INVALID_COMMAND_INPUT"},
		{"no declared version", standardCRDWorkspace(t), update, "3", "INVALID_ARGUMENT"},
		{"no declared version, empty", standardCRDWorkspace(t), update, "", "INVALID_ARGUMENT"},
		{"no declared version, a number", standardCRDWorkspace(t), update, 3, "INVALID_ARGUMENT"},
		{"no declared version, null", standardCRDWorkspace(t), update, explicitNull, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			host, err := NewReadOnly([]string{c.root})
			if err != nil {
				t.Fatal(err)
			}
			service := &recordingExecution{err: errors.New("an integer column received text")}
			host.Execution = service
			inputs := map[string]any{"sales.order.order_id": "1"}
			if c.operation == create {
				inputs["sales.order.status"] = "open"
			}
			if c.version == explicitNull {
				inputs["expectedVersion"] = nil
			} else if c.version != nil {
				inputs["expectedVersion"] = c.version
			}
			r := host.ExecuteDerivedOperation("workspace-1", "ledger", c.operation, inputs)
			if r.Failure == nil || service.ran == (c.refused != "") {
				t.Fatalf("service ran=%v, answer %+v", service.ran, r)
			}
			want := Failure{Code: "DERIVED_OPERATION_EXECUTION_FAILED", Kind: "technical_failure", Retryable: "lookup_first", EffectUnknown: true}
			if c.refused != "" {
				want = Failure{Code: c.refused, Kind: "business_rejection", Retryable: "not_retryable"}
			}
			// The refusal does not repeat what was sent (#8350).
			if text, ok := c.version.(string); ok && c.refused != "" && text != "" && text != "3" && strings.Contains(r.Failure.Message, text) {
				t.Fatalf("the answer repeats %q: %s", text, r.Failure.Message)
			}
			if f := r.Failure; f.Code != want.Code || f.Kind != want.Kind || f.Retryable != want.Retryable || f.EffectUnknown != want.EffectUnknown {
				t.Fatalf("failure=%+v, want %+v", *f, want)
			}
		})
	}
}

// A save_collection states the version of its header, so a malformed one is
// refused there as well.
func TestAMalformedHeaderVersionIsRefusedForACollectionSave(t *testing.T) {
	loaded, err := workspace.Load(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	world.Persistence = slices.Clone(world.Persistence)
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "school.course" {
			world.Persistence[i].VersionAttribute = "school.course.revision"
		}
	}
	// Two capabilities can save this set; the operation is derived for one.
	for i, namespace := range world.Semantics {
		world.Semantics[i].Capabilities = slices.DeleteFunc(slices.Clone(namespace.Capabilities), func(c semantic.Capability) bool {
			return c.ID == "school.enrollment.save_all_direct"
		})
	}
	operation := &operations.Operation{ID: "courses.save_collection.school.course", Kind: "save_collection", Target: "school.course"}
	for text, refused := range map[string]bool{"abc": true, "": true, "3": false} {
		failure := refuseMalformedVersion(world, "courses", operation, map[string]any{"expectedVersion": text})
		if (failure != nil) != refused {
			t.Errorf("%q: failure=%+v, want refused=%t", text, failure, refused)
		}
	}
}

// TestAnUpdateWithoutTheReadValueNeverReachesTheWriter fixes N-1127-03 at the
// Studio entrance: the refusal says that nothing was written, which an error
// from the writer could not.
func TestAnUpdateWithoutTheReadValueNeverReachesTheWriter(t *testing.T) {
	for _, c := range []struct {
		name string
		read map[string]any
		ran  bool
	}{
		{"nothing stated", nil, false},
		{"another attribute stated", map[string]any{"expected:sales.order.order_id": "1"}, false},
		{"the read value stated", map[string]any{"expected:sales.order.status": "open"}, true},
		{"no value was read", map[string]any{"expected:sales.order.status": nil}, true},
	} {
		service := &recordingExecution{result: capabilityinvoke.BusinessResult{
			Capability: "sales.order.cancel", Mode: capabilityinvoke.ResultOutcome, Outcome: "cancelled",
		}}
		inputs := map[string]any{"sales.order.order_id": "1", "sales.order.status": "cancelled"}
		for name, value := range c.read {
			inputs[name] = value
		}
		r := hostWithExecution(t, service).ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", inputs)
		if service.ran != c.ran || r.OK != c.ran {
			t.Errorf("%s: writer ran=%v ok=%v failure=%+v, want ran=%v", c.name, service.ran, r.OK, r.Failure, c.ran)
			continue
		}
		if !c.ran && (r.Failure.Code != "PRECONDITION_REQUIRED" || r.Failure.Kind != "business_rejection" || r.Failure.EffectUnknown ||
			!strings.Contains(r.Failure.Message, "sales.order.status")) {
			t.Errorf("%s: failure=%+v", c.name, r.Failure)
		}
	}
}

// An update must not empty an item a create would refuse to leave empty.
func TestAnUpdateCannotEmptyARequiredItem(t *testing.T) {
	for _, c := range []struct {
		name        string
		required    bool
		value, read any
		ran         bool
	}{
		{"emptied", true, "", "open", false},
		{"cleared", true, nil, "open", false},
		{"text over no value", true, "", nil, false},
		{"stored empty and sent back", true, "", "", true},
		{"changed", true, "cancelled", "open", true},
		{"not required", false, "", "open", true},
	} {
		service := &recordingExecution{result: capabilityinvoke.BusinessResult{
			Capability: "sales.order.cancel", Mode: capabilityinvoke.ResultOutcome, Outcome: "cancelled",
		}}
		root := standardCRDWorkspace(t)
		if c.required {
			path := filepath.Join(root, "semantic", "sales", "order.tei")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			const status = "attribute status type std.code"
			if strings.Count(string(raw), status) != 1 {
				t.Fatalf("expected one %q", status)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(raw), status, status+" required", 1)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		host, err := NewReadOnly([]string{root})
		if err != nil {
			t.Fatal(err)
		}
		host.Execution = service
		r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", map[string]any{
			"sales.order.order_id": "1", "sales.order.status": c.value, "expected:sales.order.status": c.read})
		if service.ran != c.ran || r.OK != c.ran {
			t.Errorf("%s: writer ran=%v ok=%v failure=%+v, want ran=%v", c.name, service.ran, r.OK, r.Failure, c.ran)
			continue
		}
		if !c.ran && (r.Failure.Code != "INVALID_COMMAND_INPUT" || r.Failure.EffectUnknown || !strings.Contains(r.Failure.Message, "sales.order.status")) {
			t.Errorf("%s: failure=%+v", c.name, r.Failure)
		}
	}
}

// Only the written mapping says what an update must state. The other database
// mapping the same data must not ask for read values the form never offers.
func TestAVersionedWriteTargetAsksNoReadValues(t *testing.T) {
	loaded, err := workspace.Load(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	world.Persistence = slices.Clone(world.Persistence)
	for i := range world.Persistence {
		switch world.Persistence[i].ID {
		case "sales_core.order":
			world.Persistence[i].VersionAttribute = "sales.order.order_id"
		case "sales_archive.order":
			// Same data, in a database this application does not write.
			world.Persistence[i].Database = "sales_elsewhere"
		}
	}
	operation := &operations.Operation{ID: "ledger.update.sales.order", Kind: "update", Target: "sales.order"}
	if failure := refuseUnstatedReads(world, "ledger", operation, map[string]any{"sales.order.status": "open"}); failure != nil {
		t.Errorf("failure=%+v, want none", failure)
	}
}
