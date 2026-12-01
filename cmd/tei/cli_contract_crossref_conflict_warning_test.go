package main

import (
	"os"
	"strings"
	"testing"
)

// PR #6548 added DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED (warning) to validate: a
// declared cross-reference whose edge IS projected but whose declared `role` differs
// from the derived value. It is the companion of DECLARED_CROSS_REF_NOT_PROJECTED:
// the first covers a missing edge, the second a present edge with a contradicting
// attribute. Neither document named the new one.
//
// These expectations keep the companion warning in all three places a reader can meet
// it: the design contract, the CLI contract, and the getting-started guide.

// The design contract's §35.3 bullet and §35.2 table name the conflict warning.
func TestDesignDocNamesTheCrossReferenceConflictWarning(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	doc := string(raw)

	if !strings.Contains(doc, "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED") {
		t.Errorf("the design doc does not name DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED")
	}
	if !strings.Contains(doc, "PR #6548") {
		t.Errorf("the design doc does not cite the PR that added the warning")
	}
	// The two warnings must be described as exclusive, or a reader will think both
	// fire on one declaration.
	if !strings.Contains(doc, "2つは排他である") {
		t.Errorf("the design doc does not say the two cross-reference warnings are exclusive")
	}
}

// The CLI contract names both warnings in the validate description.
func TestCLIContractNamesBothCrossReferenceWarnings(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	for _, need := range []string{
		"`DECLARED_CROSS_REF_NOT_PROJECTED`",
		"`DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED`",
	} {
		if !strings.Contains(row, need) {
			t.Errorf("the CLI contract's three-element row does not name %s", need)
		}
	}
}

// The getting-started guide tells a reader about both cases.
func TestGettingStartedNamesBothCrossReferenceWarnings(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))
	for _, need := range []string{
		"DECLARED_CROSS_REF_NOT_PROJECTED",
		"DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED",
	} {
		if !strings.Contains(section, need) {
			t.Errorf("the guide's three-element section does not name %s", need)
		}
	}
}
