package sourceedit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
)

// writePlanSources writes the plan's Source fixtures to a temp directory and
// returns the root. The apply path reads bytes from disk, so the tests need
// real files rather than the in-memory maps the plan tests use.
func writePlanSources(t *testing.T) (string, sourceedit.RenamePlanInput) {
	t.Helper()
	root := t.TempDir()
	sources := map[string][]byte{
		"semantic/sales/order.tei":      []byte(declarationSource),
		"semantic/sales/validation.tei": []byte(usageSource),
	}
	for rel, content := range sources {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, sourceedit.RenamePlanInput{Sources: sources, Index: indexOf(t, sources,
		subjectAt{subject: orderQuantity, path: "semantic/sales/order.tei", text: "quantity", role: sourceindex.RoleDefinition},
		subjectAt{subject: orderQuantity, path: "semantic/sales/validation.tei", text: "sales.order.quantity", role: sourceindex.RoleUsage},
	)}
}

// TestApplyRenameWritesEveryOccurrence checks the happy path: the plan is
// complete, the bytes on disk match what it recorded, and after the apply
// every occurrence reads the new spelling — the declaration in its own file
// and the qualified use in the rule.
func TestApplyRenameWritesEveryOccurrence(t *testing.T) {
	root, input := writePlanSources(t)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Complete {
		t.Fatalf("the plan came back incomplete: %+v", plan.Uncovered)
	}

	if err := sourceedit.ApplyRename(plan, root); err != nil {
		t.Fatalf("apply: %v", err)
	}

	declaration, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(declaration), "attribute amount type std.integer") {
		t.Fatalf("the declaration was not renamed: %s", declaration)
	}
	if strings.Contains(string(declaration), "quantity") {
		t.Fatalf("the declaration still carries the old spelling: %s", declaration)
	}
	usage, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "validation.tei"))
	if err != nil {
		t.Fatal(err)
	}
	// The use keeps its qualifier: only the last segment changes. A bare
	// `attribute amount` would not parse (it was the old, broken expectation).
	if !strings.Contains(string(usage), "attribute sales.order.amount\n") {
		t.Fatalf("the qualified use was not renamed with its qualifier kept: %s", usage)
	}
	if !strings.Contains(string(usage), "quantity_positive") {
		t.Fatalf("the rule's own name was touched: %s", usage)
	}
}

// TestApplyRenameRefusesAStalePlan checks the guard the design asks for: the
// bytes on disk changed after the plan was made, so the recorded text no
// longer matches. The apply refuses and leaves the file alone, because
// forcing old offsets onto new bytes would write the rename somewhere it does
// not belong.
func TestApplyRenameRefusesAStalePlan(t *testing.T) {
	root, input := writePlanSources(t)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	// Someone edits the declaration after the plan was made.
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "order.tei"),
		[]byte(strings.Replace(declarationSource, "attribute orderId", "attribute note type std.text\n    attribute orderId", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	err = sourceedit.ApplyRename(plan, root)
	if err == nil {
		t.Fatal("a stale plan was applied")
	}
	var applyErr *sourceedit.ApplyError
	if !asApplyError(err, &applyErr) || applyErr.Reason != sourceedit.ApplyReasonStale {
		t.Fatalf("the refusal is not a stale-plan one: %v", err)
	}
	// The refusal leaves the file exactly as it was: the caller re-plans.
	usage, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "validation.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(usage), "sales.order.quantity") {
		t.Fatalf("the refusal wrote something: %s", usage)
	}
}

// TestApplyRenameRefusesAnIncompletePlan checks the other guard: a partial
// plan must not be applied, because the uncovered places would keep the old
// spelling and the Source would name the subject two ways.
func TestApplyRenameRefusesAnIncompletePlan(t *testing.T) {
	root, input := writePlanSources(t)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	plan.Complete = false
	plan.Uncovered = []sourceedit.UncoveredOccurrence{{
		ArtifactPath: "persistence/orders.sql",
	}}

	err = sourceedit.ApplyRename(plan, root)
	if err == nil {
		t.Fatal("an incomplete plan was applied")
	}
	var applyErr *sourceedit.ApplyError
	if !asApplyError(err, &applyErr) || applyErr.Reason != sourceedit.ApplyReasonIncomplete {
		t.Fatalf("the refusal is not an incomplete-plan one: %v", err)
	}
	declaration, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(declaration), "quantity") {
		t.Fatalf("the refusal wrote something: %s", declaration)
	}
}

// asApplyError is a local errors.As, so the test does not grow an import for
// one call.
func asApplyError(err error, target **sourceedit.ApplyError) bool {
	for err != nil {
		if e, ok := err.(*sourceedit.ApplyError); ok {
			*target = e
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
