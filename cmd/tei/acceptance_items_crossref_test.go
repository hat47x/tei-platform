package main

import (
	"os"
	"strings"
	"testing"
)

// The acceptance document is what an Owner reads before deciding whether the
// three-element model's meaning is acceptable. Issue #6472 has one decision still
// open — what `crossReferences` is FOR — and the options must be visible there, not
// only in a design-doc bullet. These expectations keep that decision recorded.

// The document states the crossReferences decision and its three options.
func TestAcceptanceItemsRecordTheCrossReferenceDecision(t *testing.T) {
	doc := readAcceptanceItems(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"crossReferences", "the field under decision must be named"},
		{"投影の入力ではない", "the current state must be stated"},
		{"DECLARED_CROSS_REF_NOT_PROJECTED", "the warning that names the gap must be recorded"},
		{"(a)", "option (a) (make it an input) must be recorded"},
		{"(b)", "option (b) (another layer) must be recorded"},
		{"(c)", "option (c) (the diagram alone reads it) must be recorded"},
		{"#6472", "the issue must be referenced"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the acceptance document does not record %q (%s)", need.text, need.why)
		}
	}
}

// The decision is still listed as an open next step, so it is not presented as
// settled.
func TestAcceptanceItemsKeepTheCrossReferenceDecisionOpen(t *testing.T) {
	doc := readAcceptanceItems(t)

	if !strings.Contains(doc, "`crossReferences` を投影の入力にするか") {
		t.Errorf("the next-steps list does not keep the crossReferences decision open")
	}
	// And the three options are described as options, not as a finding of "done".
	if !strings.Contains(doc, "現状は (c) に近いが、受理はまだない") {
		t.Errorf("the section does not say the current state is not yet accepted")
	}
}

var _ = os.Getenv
