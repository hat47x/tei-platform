package main

import (
	"os"
	"strings"
	"testing"
)

// The CLI contract table and the getting-started guide both describe the diff
// response. PR #6371 added inputProblems and okScope to the command; the two
// documents must say so, or a reader of the published contract cannot know that
// `ok` does not mean "the inputs are sound". This expectation reads both
// documents, so the next change to the diff response has to update them too.

const cliContractPath = "../../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md"

// The CLI contract's three-element row names the diff response fields the
// implementation now emits.
func TestCLIContractNamesTheDiffResponseFields(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	for _, need := range []string{
		"inputProblems",            // the invalid-input report (#6371)
		"comparison-produced-only", // the diff okScope
		"model",                    // the header category (#6299)
		"ambiguousIdentities",      // the duplicate report (#6132)
	} {
		if !strings.Contains(row, "`"+need+"`") {
			t.Errorf("the CLI contract's three-element row does not name %q", need)
		}
	}
}

// The getting-started guide's diff reading rule warns that ok does not mean the
// inputs are sound.
func TestGettingStartedWarnsThatDiffOKIsNotSoundness(t *testing.T) {
	raw, err := os.ReadFile(gettingStartedPath)
	if err != nil {
		t.Fatalf("read getting-started: %v", err)
	}
	section := threeElementGuideSection(t, string(raw))
	for _, need := range []string{
		"comparison-produced-only",
		"inputProblems",
	} {
		if !strings.Contains(section, need) {
			t.Errorf("the getting-started three-element section does not mention %q", need)
		}
	}
}

// cliContractRow returns the one table row whose first cell names the command.
func cliContractRow(t *testing.T, doc, prefix string) string {
	t.Helper()
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	t.Fatalf("the CLI contract has no row starting with %q", prefix)
	return ""
}
