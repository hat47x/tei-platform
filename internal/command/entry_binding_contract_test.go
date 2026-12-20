package command

import (
	"io/fs"
	"os"
	"path/filepath"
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
		"order_line_id": "3",
		"unit_price":    "25",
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

	// Counterexample: line_number 2 is the displayed number of row 3, but it
	// is also the permanent key of a different row (order_line_id=2, unit_price
	// 250). If a caller substitutes the displayed number for the key, the entry
	// cannot tell and the change addresses that other row.
	swapped, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id": "2",
		"unit_price":    "25",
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

// TestTheLineEntryDropsAnExpectedVersionOrOldState pins the current drop point
// named by #9138 and PR #9141: neither CommandInputBinding nor command.Request
// declares a business version or the value the caller read before the change.
// An extra input is therefore not projected into the typed plan and does not
// reach saveunit.EntityChange.ExpectedState. This records the gap; it is not
// acceptance of a versioned save and must change when that input is connected.
func TestTheLineEntryDropsAnExpectedVersionOrOldState(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)

	plan, err := applicationview.BuildCommandPlan(world, lineUpdateApplication, lineUpdatePattern, lineUpdateCapability, map[string]string{
		"order_line_id":         "3",
		"unit_price":            "25",
		"version":               "7",
		"expected_unit_price":   "0",
		"expected_state":        "0",
		"displayed_line_number": "2",
	})
	if err != nil {
		t.Fatalf("build the update-line command plan: %v", err)
	}
	if !plan.Ready {
		t.Fatalf("plan is not ready: missing=%v invalid=%v", plan.Missing, plan.Invalid)
	}
	for _, input := range plan.Inputs {
		switch input.Name {
		case "version", "expected_unit_price", "expected_state", "displayed_line_number":
			t.Fatalf("input %s reached the typed plan; update this contract test when version/expectation is connected", input.Name)
		}
	}
	change := changeForPlan(t, world, plan, capability)
	if change.ExpectedState != nil {
		t.Fatalf("ExpectedState=%v, want nil: the existing entry states no expectation", change.ExpectedState)
	}
	if change.Key != "order_line_id=3" {
		t.Fatalf("change key=%q, want order_line_id=3", change.Key)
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
	if !cancelPlan.Ready {
		t.Fatalf("cancel plan is not ready: missing=%v invalid=%v", cancelPlan.Missing, cancelPlan.Invalid)
	}

	// Values shaped for update_line must not select or complete cancel_line.
	// The undeclared unit_price is ignored by the typed plan and the declared
	// reason is reported missing; the other operation is not substituted.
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
			t.Fatal("unit_price belongs to update_line, not cancel_line, and must not appear in the cancel plan")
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
	change, err := postgresEntityChange(world, capability.Effect, values)
	if err != nil {
		t.Fatalf("build the entity change: %v", err)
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
