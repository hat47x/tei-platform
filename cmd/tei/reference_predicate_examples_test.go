package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reference Workspace carries the typed predicates and the example tables
// that state their meaning (semantic/sales/predicates.tei.md). `tei validate`
// checks each example against the shipped implementation it selects, so the
// examples are the reference data's statement that those implementations agree
// with the meaning written beside them.
//
// Two things can make that agreement silently stop being checked:
//
//   - the example table is removed or the implementation selection is dropped,
//     so nothing is compared; and
//   - the example's stated answer is changed, so the comparison disagrees.
//
// The first is invisible (a missing example passes), so it needs a check that
// reads the reference data. The second is what the validator already reports;
// this test proves the report reaches the reference data by changing one answer
// in a copy and asserting the refusal names the operator.
//
// Every expectation here is written from the reference files and from the
// meaning of the example tables, not from the validator's output.
const (
	referencePredicateDocument = "semantic/sales/predicates.tei.md"
	referenceWorkspaceManifest = "tei.workspace.yaml"
)

// The predicates the reference data states, with the implementations the
// manifest selects for them. The names are the ones in the reference files.
var referencePredicateImplementations = []struct{ operator, implementation string }{
	{"sales.code_non_empty", "tei.text.non-empty"},
	{"sales.code_non_empty_rows", "tei.text.every-non-empty"},
	{"sales.settled_is_false", "tei.truth.is-false"},
	{"sales.settled_is_false_rows", "tei.truth.every-is-false"},
	{"sales.line_is_absent", "tei.presence.is-absent"},
	{"sales.line_is_absent_rows", "tei.presence.every-absent"},
	{"sales.code_differs", "tei.any.different-from"},
	{"sales.code_differs_rows", "tei.any.every-different-from"},
	{"sales.code_at_most_length", "tei.text.at-most-length"},
}

// TestTheReferenceWorkspaceStatesExamplesForItsTypedPredicates checks that the
// reference data still holds the nine declarations, their nine selections and
// the example tables for each — the material `tei validate` compares. A removal
// would otherwise pass silently.
func TestTheReferenceWorkspaceStatesExamplesForItsTypedPredicates(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	document, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(referencePredicateDocument)))
	if err != nil {
		t.Fatalf("the reference data states no typed predicate examples: %v", err)
	}
	body := string(document)
	manifest, err := os.ReadFile(filepath.Join(root, referenceWorkspaceManifest))
	if err != nil {
		t.Fatal(err)
	}
	manifestBody := string(manifest)

	for _, entry := range referencePredicateImplementations {
		// 1. The operator is declared in the reference data.
		if !strings.Contains(body, "operator "+entry.operator+":") {
			t.Errorf("the reference data does not declare operator %s", entry.operator)
		}
		// 2. The example table for that operator is written: the one-record
		//    form states `expect` in its header, the row-set form states the
		//    answer in the mark.
		if !strings.Contains(body, "cases of "+entry.operator+" ") &&
			!strings.Contains(body, "cases of "+entry.operator+"\n") &&
			!strings.Contains(body, "cases of "+entry.operator+" -->") {
			t.Errorf("the reference data states no example for operator %s", entry.operator)
		}
		// 3. The manifest selects the shipped implementation, so the example
		//    is compared with something.
		selection := "  - operator: " + entry.operator + "\n    use: " + entry.implementation + "\n"
		if !strings.Contains(manifestBody, selection) {
			t.Errorf("the reference manifest does not select %s for %s", entry.implementation, entry.operator)
		}
	}
	// The examples must state answers the implementations can disagree with:
	// a table of only `undecided` examples is never compared.
	if !strings.Contains(body, "| satisfied |") || !strings.Contains(body, "| not-satisfied |") {
		t.Fatalf("the reference examples state no satisfied/not-satisfied pair, so the comparison proves nothing")
	}
}

// TestTheReferenceWorkspaceIsAccepted confirms the reference data validates as
// written: the examples agree with the implementations the manifest selects.
func TestTheReferenceWorkspaceIsAccepted(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	binary := buildCLIForLifecycle(t)
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code != 0 {
		t.Fatalf("the reference Workspace's examples do not agree with the selected implementations: %s%s",
			validated.stdout, validated.stderr)
	}
}

// TestAChangedReferenceExampleIsRefused copies the reference Workspace, changes
// one stated answer, and checks that `tei validate` refuses it and names the
// operator — evidence that the examples in the reference data are compared at
// all, rather than merely present.
func TestAChangedReferenceExampleIsRefused(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	path := filepath.Join(root, filepath.FromSlash(referencePredicateDocument))
	document, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The first one-record example states `"A-100"` is satisfied by
	// `tei.text.non-empty`. Changing that answer makes the example disagree.
	const stated = "| \"A-100\" | satisfied |"
	if strings.Count(string(document), stated) != 1 {
		t.Fatalf("the reference data does not state %q exactly once", stated)
	}
	changed := strings.Replace(string(document), stated, "| \"A-100\" | not-satisfied |", 1)
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	refused := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if refused.code == 0 {
		t.Fatalf("a changed reference example was accepted: %s", refused.stdout)
	}
	for _, want := range []string{"sales.code_non_empty", "TEI_OPERATOR_IMPLEMENTATION_MISMATCH"} {
		if !strings.Contains(refused.stdout+refused.stderr, want) {
			t.Fatalf("the refusal does not name %q: %s%s", want, refused.stdout, refused.stderr)
		}
	}
}
