package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `the binding states that the Query
// returns every row of %s, but the Pattern reads %s`: the binding's `covers`
// names one relation while the Pattern reads another.
//
// The classification table recorded this as the one row still unmeasured, with a
// forecast that the acceptance diagnostics stop it first. This test replaces the
// forecast with a measurement, and the forecast was right: `validate` refuses the
// Workspace with HEADER_DETAIL_BINDING_COVERS_OTHER_RELATION, so the read never
// starts and the coverage is never asked.
//
// The expectation is written from that stop, and the test asserts which diagnostic
// fired rather than only that validation failed — a later change that lets the
// Workspace through would move the stop and this test would say so.

// noOverlapCoversOtherRelationWorkspace makes the binding claim coverage of a
// relation the Pattern does not read.
func noOverlapCoversOtherRelationWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const covers = "    covers sales.order.lines\n"
	if strings.Count(string(binding), covers) != 1 {
		t.Fatalf("unexpected binding: %s", binding)
	}
	other := strings.Replace(string(binding), covers, "    covers sales.order.other_lines\n", 1)
	if err := os.WriteFile(bindingPath, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestACoversStatementAboutAnotherRelationIsRefusedAtValidate fixes the last row
// of the classification table: the reason is unreachable because validation stops
// the Workspace first.
func TestACoversStatementAboutAnotherRelationIsRefusedAtValidate(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapCoversOtherRelationWorkspace(t)
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace whose binding covers another relation validated: %s", validated.stdout)
	}
	// The specific diagnostic, not merely "validation failed": a different
	// refusal would mean a different stop and a different reason for the read.
	if !strings.Contains(validated.stdout+validated.stderr, "HEADER_DETAIL_BINDING_COVERS_OTHER_RELATION") {
		t.Fatalf("the Workspace was refused by another diagnostic:\n%s%s",
			validated.stdout, validated.stderr)
	}
	// The read does not start, so no coverage is reported. The acceptance
	// diagnostic's text also contains "returns every row of ... but the Pattern
	// reads ...", so the distinguishing mark is the diagnostic code asserted
	// above, not the wording: this check only confirms that a coverage value is
	// absent.
	if strings.Contains(validated.stdout, "\"coverage\"") {
		t.Fatalf("a coverage was reported although validation refused the Workspace:\n%s", validated.stdout)
	}
}
