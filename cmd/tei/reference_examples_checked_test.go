package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reference Workspace states examples of its typed predicates
// (`reference/workspace/semantic/sales/predicates.tei.md`) and selects an
// implementation for each. `tei validate` checks one against the other: an
// example whose expectation the implementation does not answer is refused with
// TEI_OPERATOR_IMPLEMENTATION_MISMATCH.
//
// That check is what plan/NOW.md's road-5 next change is about, and until this
// test it was only exercised incidentally: TestEnvironmentDateInputReadsRealPostgresRows
// validates the reference Workspace on its way to a date-input read, and
// TestValidateChecksWhatABindingStatesAboutItsRows covers binding coverage. No
// test said "the reference Workspace's own examples are checked", so a change
// that stopped checking them could pass both.
//
// This test states it directly, and proves the check is live by corrupting one
// expectation in a copy: the same Workspace must be accepted before and refused
// after. A test that only asserts the accept would also pass if the examples
// were never looked at.
func TestReferenceWorkspaceExamplesAreCheckedAgainstTheirImplementations(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")

	// The untouched reference Workspace is accepted. This is the half that says
	// the examples and the selections agree today.
	accepted := runCLIProcessWithStreams(t, binary, "validate", "-workspace", reference)
	if accepted.code != 0 {
		t.Fatalf("the reference Workspace did not validate: code=%d stdout=%s stderr=%s",
			accepted.code, accepted.stdout, accepted.stderr)
	}
	if !strings.Contains(accepted.stdout, "ok") {
		t.Fatalf("a successful validate must report ok: %s", accepted.stdout)
	}

	// A copy whose expectation contradicts the selected implementation is
	// refused. `sales.code_non_empty` uses `tei.text.non-empty`, which answers
	// satisfied for "A-100"; stating not-satisfied must be a mismatch.
	root := t.TempDir()
	copyTreeForDestination(t, reference, root)
	examples := filepath.Join(root, "semantic", "sales", "predicates.tei.md")
	raw, err := os.ReadFile(examples)
	if err != nil {
		t.Fatal(err)
	}
	const satisfied = "| \"A-100\" | satisfied |"
	const contradicted = "| \"A-100\" | not-satisfied |"
	if !strings.Contains(string(raw), satisfied) {
		t.Fatalf("the reference examples no longer state %q; this test would not describe the change it makes:\n%s",
			satisfied, raw)
	}
	if err := os.WriteFile(examples, []byte(strings.Replace(string(raw), satisfied, contradicted, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	refused := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if refused.code == 0 {
		t.Fatalf("a contradicting example was accepted: stdout=%s stderr=%s", refused.stdout, refused.stderr)
	}
	combined := refused.stdout + refused.stderr
	if !strings.Contains(combined, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the refusal must name the mismatch, not stop for another reason: %s", combined)
	}
	// The message has to say which operator and which expectation, so a reader
	// can act on it rather than re-reading the Workspace.
	if !strings.Contains(combined, "sales.code_non_empty") {
		t.Fatalf("the refusal must name the operator it checked: %s", combined)
	}
}
