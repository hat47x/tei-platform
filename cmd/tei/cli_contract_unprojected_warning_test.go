package main

import (
	"os"
	"strings"
	"testing"
)

// PR #6505 added DECLARED_CROSS_REF_NOT_PROJECTED to validate. The published contract
// and the getting-started guide both describe what validate returns, so they have to
// name the new finding; otherwise a reader of the docs does not know the warning
// exists, and the only place it appears is the response. These expectations keep the
// two documents in step with the emitted diagnostic.

// The CLI contract's validate description names the new warning.
func TestCLIContractNamesTheUnprojectedDeclarationWarning(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")
	if !strings.Contains(row, "`DECLARED_CROSS_REF_NOT_PROJECTED`") {
		t.Errorf("the CLI contract's three-element row does not name DECLARED_CROSS_REF_NOT_PROJECTED")
	}
}

// The guide's reading rules explain the projection's input and the warning, and the
// heading count matches the rules.
func TestGettingStartedExplainsTheUnprojectedDeclarationWarning(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))
	for _, need := range []string{
		"DECLARED_CROSS_REF_NOT_PROJECTED",
		"`Function.Operations`",
		"図（`tei model document-draft",
	} {
		if !strings.Contains(section, need) {
			t.Errorf("the guide's three-element section does not mention %q", need)
		}
	}
}
