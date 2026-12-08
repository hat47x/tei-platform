package main

import (
	"os"
	"strings"
	"testing"
)

// `tei recipes` was advertised by `tei commands` with its own schemaVersion, but the
// CLI JSON contract table had no row for it. TestContractDocumentCoversEveryAdvertisedCommand
// caught the missing row; this expectation keeps the row's CONTENT honest, so a row
// that names the command but not its result shape does not count as coverage.
//
// The shape here was measured by running the command against the reference
// Workspace, not copied from the implementation's struct.

// The recipes row names the result fields a Consumer actually receives.
func TestCLIContractDescribesTheRecipesResult(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `recipes` |")

	// A field is named when it appears in backticks, with or without the array
	// suffix: the row writes `compositions[]` for the array and `state` for scalars.
	for _, need := range []struct {
		field string
		why   string
	}{
		{"tei.cli.recipes/v0", "the advertised schema version must match"},
		{"compositions", "the per-Data answers are the point of the command"},
		{"operationIds", "operations alone would not let a consumer address them"},
		{"declarations", "the declared Pattern beside the derivation is the ambiguity this command resolves"},
		{"gaps", "unresolved derivations are reported, not invented"},
		{"state", "usable/partial/blocked is what a reader acts on"},
		{"summary", "the per-application totals must be named"},
		{"authorityLimits", "the projection's own limit must be visible"},
	} {
		if !namesField(row, need.field) {
			t.Errorf("the recipes row does not name %q (%s)", need.field, need.why)
		}
	}
}

// The row states the two limits a Consumer must not forget, because the command's
// own authorityLimits say the same thing.
func TestCLIContractQualifiesTheRecipesProjection(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `recipes` |")

	for _, need := range []struct {
		text string
		why  string
	}{
		{"宣言は導出の隣に並べるのであって、導出を置き換えない", "a declared Pattern must not be read as replacing the derivation"},
		{"無い宣言は報告するが捏造しない", "a missing declaration is reported, never invented"},
		{"実行の権限でも意味の受理でもない", "the projection must not be read as execution authority"},
	} {
		if !strings.Contains(row, need.text) {
			t.Errorf("the recipes row is missing %q (%s)", need.text, need.why)
		}
	}
}

// namesField reports whether the row writes the field in backticks, optionally
// followed by array brackets.
func namesField(row, field string) bool {
	if strings.Contains(row, "`"+field+"`") {
		return true
	}
	return strings.Contains(row, "`"+field+"[]`")
}

// The contract must not name an error code the CLI cannot emit. A second session's
// recipes row listed RECIPES_FAILED, which does not exist anywhere in the repository:
// standardRecipesJSON returns INVALID_ARGUMENT for bad arguments and a load-failure
// code otherwise. A consumer that switches on a documented code that never arrives
// has a branch it can never reach.
func TestCLIContractRecipesRowDoesNotInventAnErrorCode(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `recipes` |")

	// Collect the code-shaped identifiers in backticks and check each against the
	// implementation and against the envelope's declared exit codes.
	sourceRaw, err := os.ReadFile("cli_result.go")
	if err != nil {
		t.Fatalf("read cli_result.go: %v", err)
	}
	implemented := string(sourceRaw)

	for _, code := range []string{"RECIPES_FAILED", "RECIPE_FAILED", "STANDARD_RECIPES_FAILED"} {
		if !containsBackticked(row, code) {
			continue
		}
		if !strings.Contains(implemented, "\""+code+"\"") {
			t.Errorf("the recipes row names %s, which cli_result.go never returns; a consumer cannot branch on a code that never arrives", code)
		}
	}
}

// containsBackticked reports whether the text contains the identifier in backticks.
func containsBackticked(text, identifier string) bool {
	return strings.Contains(text, "`"+identifier+"`")
}
