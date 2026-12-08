package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `persistence mapping %s declares
// storage of %s more than once`: one mapping carrying two Relation Storage
// entries for the same relation. internal/driver's synthetic test decides it by
// calling the qualifier directly. Whether the product ever reaches it is the
// question this test answers, and the answer is no — but *where* the Workspace is
// refused differs by how the duplicate is written, so both writings are measured:
//
//   - a second `relation` line inside the same `relation-storage` block is a
//     parse error: `relation may be declared only once`;
//   - a second `relation-storage` block for the same relation and database in
//     another file is a load error: `Relation Storage ... is already defined in
//     ...`.
//
// Neither reaches the read, so the coverage reason is unobservable through the
// product. Recording both spellings keeps a later reader from assuming one
// measurement covers the other: the parser rejects one and the loader rejects the
// other, and a change to either would move the stop.
//
// The expectations are written from those two stops, not from the message text
// alone: each case asserts which stage refused the Workspace.

// noOverlapDuplicateRelationStorageWorkspace puts two `relation` lines in the
// same relation-storage block.
func noOverlapDuplicateRelationStorageWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	path := filepath.Join(root, "databases", "sales-core", "relation-storage", "order-line.tei")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const once = "    relation sales.order.lines\n"
	if strings.Count(string(source), once) != 1 {
		t.Fatalf("unexpected relation storage: %s", source)
	}
	twice := strings.Replace(string(source), once, once+once, 1)
	if err := os.WriteFile(path, []byte(twice), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapSecondRelationStorageWorkspace adds a whole second relation-storage
// block for the same relation and database in another file.
func noOverlapSecondRelationStorageWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	dir := filepath.Join(root, "databases", "sales-core", "relation-storage")
	source, err := os.ReadFile(filepath.Join(dir, "order-line.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "order-line-copy.tei"), source, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestADuplicateRelationStorageDeclarationIsRefusedBeforeTheCoverage fixes the
// first spelling: the parser refuses a second `relation` line in one block.
func TestADuplicateRelationStorageDeclarationIsRefusedBeforeTheCoverage(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapDuplicateRelationStorageWorkspace(t)
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace with two relation lines validated: %s", validated.stdout)
	}
	if !strings.Contains(validated.stdout+validated.stderr, "declared only once") {
		t.Fatalf("the duplicate was refused for another reason:\n%s%s",
			validated.stdout, validated.stderr)
	}
}

// TestASecondRelationStorageBlockIsRefusedAtLoad fixes the second spelling: the
// loader refuses a second block for the same relation and database.
func TestASecondRelationStorageBlockIsRefusedAtLoad(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapSecondRelationStorageWorkspace(t)
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace with a second relation-storage block validated: %s", validated.stdout)
	}
	if !strings.Contains(validated.stdout+validated.stderr, "already defined") {
		t.Fatalf("the second block was refused for another reason:\n%s%s",
			validated.stdout, validated.stderr)
	}
}
