package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// projectionCommandsOutsideCLIJSONTable are the read-only projections that return
// a `tei.operations.*/v0` document and are deliberately absent from the CLI JSON
// output contract's table, because the table's own check compares it against
// `tei commands` advertisements (#2824).
//
// Each one must be NAMED in the document with the reason it is outside the
// table. A projection that is simply missing is indistinguishable from one that
// was never recorded, which is how the earlier projections went unrecorded
// through several merges.
var projectionCommandsOutsideCLIJSONTable = []string{
	"operation-api",
	"application-api",
	"integration-surface",
	"external-contract",
	"external-utilization",
	"event-envelope",
	"data-linkage",
}

// TestEveryProjectionIsNamedInTheCLIJSONContract pins that the contract document
// either lists a projection or states why it is outside the table.
//
// The document already explained `operation-api`'s exclusion while saying
// nothing about the six projections added after it. A reader could not tell a
// deliberate exclusion from an omission, and the six were genuinely unrecorded.
// This check makes the set explicit so it cannot drift again.
func TestEveryProjectionIsNamedInTheCLIJSONContract(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "plan", "design", "CLI_JSON_OUTPUT_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	for _, command := range projectionCommandsOutsideCLIJSONTable {
		if !strings.Contains(text, command) {
			t.Errorf("%s returns a tei.operations.*/v0 document but the CLI JSON output "+
				"contract neither lists it nor says why it is outside the table; "+
				"add it to the exclusion note so a reader can tell the two apart", command)
		}
	}
}

// TestTheProjectionExclusionNoteCarriesItsReason pins that naming the commands is
// not enough: the document must also say WHY they are outside the table. A list
// of names without a reason reads as "these were forgotten", which is the state
// this change corrected.
func TestTheProjectionExclusionNoteCarriesItsReason(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "plan", "design", "CLI_JSON_OUTPUT_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	// The reason has three parts: the table compares against `tei commands`, the
	// projections are not advertised there, and the boundary document is their
	// contract instead.
	for _, want := range []string{
		"tei commands",
		"対象外",
		"MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the exclusion note does not state %q, so a reader cannot tell "+
				"a deliberate exclusion from an omission", want)
		}
	}
}
