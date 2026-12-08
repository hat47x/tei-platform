package main

import (
	"os"
	"strings"
	"testing"
)

// The CLI JSON contract table has one row per enveloped command. Two sessions added a
// `recipes` row independently and the rebase produced two rows with the same name; the
// row-lookup test only reads the first match, so a duplicate silently hid one of them.
// This expectation makes a duplicated command name a test failure, so the table stays a
// single source for each command's advertised version and result shape.

// commandRowCount returns how many table rows begin with the given command name.
func commandRowCount(doc, command string) int {
	count := 0
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "| `"+command+"` |") {
			count++
		}
	}
	return count
}

// No command name appears twice in the contract table.
func TestCLIContractTableHasNoDuplicateCommandRows(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	doc := string(raw)

	seen := map[string]int{}
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		// The command name is the first cell.
		rest := strings.TrimPrefix(line, "| `")
		name, _, ok := strings.Cut(rest, "` |")
		if !ok {
			continue
		}
		seen[name]++
	}

	// These are the command names the discovery record advertises, plus the
	// documented invocation variants that legitimately share a command.
	for name, count := range seen {
		if count > 1 {
			t.Errorf("the CLI contract table has %d rows for %q; one command has one row, so a duplicate hides the other", count, name)
		}
	}
}

// And the recipes row is exactly one of them.
func TestCLIContractHasExactlyOneRecipesRow(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	if count := commandRowCount(string(raw), "recipes"); count != 1 {
		t.Fatalf("the CLI contract table has %d recipes rows, want exactly 1", count)
	}
}
