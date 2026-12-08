package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has two reasons about the SQL realization of a
// Contract Query: `Contract Query %s has more than one SQL realization for %s`
// and `... has no SQL realization for %s`. Both are decided by calling the
// qualifier directly in internal/driver's synthetic tests. Whether the product
// ever reaches them is a separate question, and the answer differs between the
// two.
//
// Measured here, on the reference Workspace:
//
//   - **more than one**: the Workspace is refused at load. The duplicate
//     declaration reports
//     `Contract Query SQL realization ... is already defined in ...`, so the
//     read never starts and the coverage is never asked.
//   - **no realization**: the Workspace **validates** (`ok`) — a missing
//     realization is not an acceptance error — but the read fails at execution
//     with `VIEW_EXECUTION_FAILED`, because the Query the Pattern binds cannot be
//     run. The qualifier at cli_view_environment.go:404 is reached only after a
//     successful execution, so its reason is not observable either.
//
// The two therefore differ in *where* they are stopped (load vs execution) even
// though neither reaches the coverage. Recording which one stops where keeps a
// later reader from assuming both behave alike.
//
// The expectations are written from those two stops, not from the message text
// alone: each case asserts which stage refused the Workspace or the read.

// noRealizationWorkspace removes the Contract Query's SQL realization and its
// SQL file. Removing only the `.tei` leaves the `.sql` unreferenced, which is
// harmless; removing both is what makes the realization absent.
func noRealizationWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	dir := filepath.Join(root, "databases", "sales-core", "query-realizations")
	for _, name := range []string{"order-line-find-by-order.tei", "order-line-find-by-order.sql"} {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatalf("cannot remove %s: %v", path, err)
		}
	}
	return root
}

// TestAMissingSQLRealizationStopsTheReadAtExecution fixes where the
// no-realization case is stopped.
func TestAMissingSQLRealizationStopsTheReadAtExecution(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noRealizationWorkspace(t)
	// The absence of a realization is not an acceptance error: the Workspace
	// validates, so only the read itself can stop it.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace without a realization did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("the read answered although the Query has no realization: %+v", report.Result)
	}
	// The read fails at execution: the bound Query cannot be run. That is the
	// stage before the coverage is qualified.
	if !strings.Contains(got.stdout, "VIEW_EXECUTION_FAILED") {
		t.Fatalf("the read was refused by another stage, not execution:\n%s", got.stdout)
	}
	if strings.Contains(got.stdout, "\"partial\"") {
		t.Fatalf("the read was reported partial, so the coverage qualifier was reached:\n%s", got.stdout)
	}
}

// TestADuplicateSQLRealizationIsRefusedAtLoad fixes where the duplicate-realization
// case is stopped, which is a different stage from the missing one.
func TestADuplicateSQLRealizationIsRefusedAtLoad(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	dir := filepath.Join(root, "databases", "sales-core", "query-realizations")
	source, err := os.ReadFile(filepath.Join(dir, "order-line-find-by-order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	// A second declaration of the same realization, under another file name.
	duplicatePath := filepath.Join(dir, "order-line-find-by-order-copy.tei")
	if err := os.WriteFile(duplicatePath, source, 0o644); err != nil {
		t.Fatal(err)
	}
	// The Workspace is refused while loading, before any read: the duplicate
	// declaration is an acceptance error, unlike a missing one.
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace with a duplicate realization validated: %s", validated.stdout)
	}
	if !strings.Contains(validated.stdout+validated.stderr, "already defined") {
		t.Fatalf("the duplicate was refused for another reason:\n%s%s",
			validated.stdout, validated.stderr)
	}
}
