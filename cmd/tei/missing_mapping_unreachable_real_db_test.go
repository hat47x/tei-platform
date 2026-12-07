package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `database %s has no persistence
// mapping of %s`. The duplicate-mapping sibling (`... has more than one ...`) was
// shown unreachable through the product by
// cmd/tei/duplicate_mapping_partial_real_db_test.go: environmentRowKey needs
// exactly one mapping with a primary key to name a row, and that is asked before
// the coverage. The previous round recorded the missing case as "probably
// unreachable for the same reason, but that is a guess".
//
// This test replaces the guess with a measurement. Two facts it establishes:
//
//   - With the mapping and its Relation Storage declaration both removed, the
//     Workspace **validates** (`ok`). The absence of a mapping is not itself an
//     acceptance error, which is why the coverage reason is reachable in
//     principle.
//   - The read is then refused with `found 0`, from the same key rule. So the
//     missing-mapping coverage reason is also unreachable through the product —
//     not because validate stops it, but because a row cannot be named without a
//     key.
//
// The expectations are written from the product's own rule (one mapping with a
// key per Data), not from the message text: the test asserts which rule fired,
// so a later change that starts reaching the coverage reason fails here.

// noMappingWorkspace removes the persistence mapping of sales.order_line and its
// Relation Storage declaration. Removing only the mapping leaves the Relation
// Storage file naming a mapping that is gone, and the loader refuses the
// Workspace at load time instead — measured, and the reason this helper removes
// both.
func noMappingWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	mappingPath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	storagePath := filepath.Join(root, "databases", "sales-core", "relation-storage", "order-line.tei")
	for _, path := range []string{mappingPath, storagePath} {
		if err := os.Remove(path); err != nil {
			t.Fatalf("cannot remove %s: %v", path, err)
		}
	}
	return root
}

// TestAMissingPersistenceMappingIsRefusedBeforeTheCoverageIsQualified fixes that
// the missing-mapping coverage reason is unreachable through the product.
func TestAMissingPersistenceMappingIsRefusedBeforeTheCoverageIsQualified(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noMappingWorkspace(t)
	// The absence of a mapping is not an acceptance error: the Workspace
	// validates, so the only thing that can stop the read is the read itself.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace without a mapping did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("the read answered although the Data has no mapping: %+v", report.Result)
	}
	// The key rule stopped it, with `found 0`: no mapping means no key.
	if !strings.Contains(got.stdout, "exactly one persistence mapping") {
		t.Fatalf("the read was refused by another rule, not the key rule:\n%s", got.stdout)
	}
	if !strings.Contains(got.stdout, "found 0") {
		t.Fatalf("the refusal does not state that no mapping was found:\n%s", got.stdout)
	}
	// It is not the coverage reason: a partial read would have reported a
	// coverage before refusing.
	if strings.Contains(got.stdout, "\"partial\"") {
		t.Fatalf("the read was reported partial, so the coverage qualifier was reached:\n%s", got.stdout)
	}
}
