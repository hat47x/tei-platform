package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// projectionCommandsOutsideCLIJSONTable are the read-only projections this
// series added, and are deliberately absent from the CLI JSON output contract's
// table because the table's own check compares it against `tei commands`
// advertisements (#2824).
//
// SCOPE: this is a curated list, not every type in the package that declares a
// `tei.operations.*` schema. The package declares about twice as many — the
// application-screen, dialogue-*, operation-contract, operation-form,
// standard-recipes, screen-markup, operation-surface and external-candidates
// families — and those are outside this check's scope on purpose: they were not
// added by this series, and claiming to guard them without guarding them would
// be worse than a narrow check that says where it stops.
//
// Each listed projection must be NAMED in the document with the reason it is
// outside the table. A projection that is simply missing is indistinguishable
// from one that was never recorded, which is how the earlier projections went
// unrecorded through several merges.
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

// TestTheProjectionGuardStatesItsOwnScope pins that the check above declares
// itself a curated list rather than a complete one. A guard whose comment claims
// to cover every `tei.operations.*` projection while its list holds a subset is
// worse than a narrow guard that says where it stops: a reader would trust it to
// notice an omission it cannot notice.
func TestTheProjectionGuardStatesItsOwnScope(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "tools", "repository-plan-check", "projection_cli_contract_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	// Locate the declaration by position: it must sit in the comment block before
	// the first `var`, which is where a scope statement belongs. Searching for a
	// string that the check itself writes would make the check unfailable,
	// because deleting the declaration would leave the copy in the check behind.
	firstVar := strings.Index(text, "\nvar ")
	if firstVar < 0 {
		t.Fatal("the projection guard declares no list at all")
	}
	header := text[:firstVar]
	if !strings.Contains(header, "SCOPE") {
		t.Fatal("the projection guard does not declare its scope before its list; a reader " +
			"cannot tell it apart from a check that covers every `tei.operations.*` projection")
	}
	if !strings.Contains(header, "curated list") {
		t.Fatal("the scope declaration does not say the list is curated")
	}
	// The declaration must name at least one family it does not cover, so the
	// boundary is concrete rather than a vague disclaimer.
	if !strings.Contains(header, "application-screen") {
		t.Fatal("the scope declaration names no uncovered family, so the boundary is not concrete")
	}
}
