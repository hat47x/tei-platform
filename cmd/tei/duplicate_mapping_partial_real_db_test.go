package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `database %s has more than one
// persistence mapping of %s`. Earlier rounds recorded it as "not judged: the
// product's acceptance diagnostics may stop it first". Two measurements settle it:
//
//   - a plain copy of the reference mapping stops `validate` for a different
//     reason (the copied `index` names an attribute the copy does not map, so
//     PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE);
//   - a copy with that index line dropped passes `validate` (`ok`), but the read
//     is refused before the coverage qualifier runs:
//
//     Data sales.order_line needs exactly one persistence mapping with a primary
//     key in database sales_core to point to its rows; found 2
//
// That refusal comes from environmentRowKey, which needs the primary key to name
// each row. A key is needed to report any row at all, so it is asked before the
// coverage of the read: the duplicate-mapping reason is **not reachable through
// the product**, whatever the Workspace says.
//
// This test fixes that: the Workspace validates, and the read is refused by the
// key rule — not left partial for the duplicate-mapping reason. The expectation
// comes from the product's own rule (one mapping with a key per Data), not from
// the message text: the test asserts which rule stopped it, so a later change
// that starts reaching the coverage reason will fail here and have to say so.

// noOverlapDuplicateMappingWorkspace adds a second persistence mapping of
// sales.order_line without the index line that would name an unmapped attribute.
func noOverlapDuplicateMappingWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sourcePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(source), "\n")
	var kept []string
	for _, line := range lines {
		if strings.Contains(line, "index order_lines_order_idx") {
			continue
		}
		kept = append(kept, line)
	}
	clean := strings.Join(kept, "\n")
	const declared = "persist sales_core.order_line {"
	if strings.Count(clean, declared) != 1 {
		t.Fatalf("unexpected persistence shape: %s", clean)
	}
	duplicate := strings.Replace(clean, declared, "persist sales_core.order_line_copy {", 1)
	duplicatePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line-copy.tei")
	if err := os.WriteFile(duplicatePath, []byte(duplicate), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestADuplicatePersistenceMappingIsRefusedBeforeTheCoverageIsQualified fixes
// that a duplicate-mapping refusal never reaches the coverage qualifier.
//
// #6964 C1 moved the refusal to Workspace validation: two Mappings that claim
// the same physical column are DUPLICATE_PERSISTENCE_COLUMN at validate, so the
// duplicate cannot reach a read at all. That is stronger than the earlier
// key-rule refusal this test used to assert, and the assertion moves with the
// product: the duplicate is named at validation, and no read is reported
// partial for it.
func TestADuplicatePersistenceMappingIsRefusedBeforeTheCoverageIsQualified(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapDuplicateMappingWorkspace(t)

	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace with a duplicate mapping validated:\n%s%s", validated.stdout, validated.stderr)
	}
	diagnostics := validated.stdout + validated.stderr
	if !strings.Contains(diagnostics, "DUPLICATE_PERSISTENCE_COLUMN") {
		t.Fatalf("validation refused the Workspace for another reason:\n%s", diagnostics)
	}
	// The duplicate is named by both mappings and by the physical column they
	// both claim, so a reader can find what to fix.
	for _, want := range []string{"sales_core.order_line", "sales_core.order_line_copy", "order_line_id"} {
		if !strings.Contains(diagnostics, want) {
			t.Fatalf("the duplicate refusal does not name %q:\n%s", want, diagnostics)
		}
	}

	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("the duplicate mapping was accepted and the read answered: %+v", report.Result)
	}
	// The read stops at load because validation refuses the Workspace, so the
	// coverage qualifier never runs and no row is reported partial for the
	// duplicate. If that ever changes, this test must be told why.
	if strings.Contains(got.stdout, "\"partial\"") {
		t.Fatalf("the read was reported partial, so the coverage qualifier was reached:\n%s", got.stdout)
	}
}
