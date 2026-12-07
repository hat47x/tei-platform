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
// that the duplicate-mapping coverage reason is unreachable through the product.
func TestADuplicatePersistenceMappingIsRefusedBeforeTheCoverageIsQualified(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapDuplicateMappingWorkspace(t)
	// Without the index line the duplicate is a well-formed mapping: the
	// acceptance diagnostics accept it, which is what makes the next assertion
	// meaningful.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace with a duplicate mapping did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("the duplicate mapping was accepted and the read answered: %+v", report.Result)
	}
	// The key rule stopped it: a row cannot be named without one mapping that
	// carries a primary key. Asserting which rule fired keeps this test honest —
	// if the coverage qualifier ever starts reporting the duplicate instead, that
	// is a product change that has to be stated, not absorbed here.
	if !strings.Contains(got.stdout, "exactly one persistence mapping") {
		t.Fatalf("the read was refused by another rule, not the key rule:\n%s", got.stdout)
	}
	// And it is not the coverage reason: the duplicate-mapping partial reason
	// would appear only after a key was found.
	if strings.Contains(got.stdout, "\"partial\"") {
		t.Fatalf("the read was reported partial, so the coverage qualifier was reached:\n%s", got.stdout)
	}
}
