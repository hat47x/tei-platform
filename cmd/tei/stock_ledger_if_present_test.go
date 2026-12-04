package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The stock ledger's date rule has an example row with no counting date next
// to it, expecting undecided. That row is where the choice between
// `A is not after B` and `A is not after B if present` becomes readable: the
// two spellings answer that row differently (#6630, design §19 of
// TEI_MD_RULE_READER_AND_CORE_STRUCTURE_DECISION_2026-11.md), and `validate`
// checks the stated answer against the rule.
//
// The expectation is written from the meaning, not from the CLI: without
// `if present` a movement with no counting date cannot be placed before or
// after it; with `if present` the rule says nothing about such a movement, so
// it holds.
func TestStockLedgerDateExampleTellsIfPresentApart(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "examples", "stock-ledger"), root)

	if got := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); got.code != 0 {
		t.Fatalf("the stock ledger as shipped did not validate: %s%s", got.stdout, got.stderr)
	}

	rules := filepath.Join(root, "semantic", "stock", "movement-date-rules.tei.md")
	raw, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	const rule = "stock.movement.moved_on is not after stock.movement.counted_on\n"
	if strings.Count(string(raw), rule) != 1 {
		t.Fatalf("the rule line was not found once in %s", rules)
	}
	withIfPresent := strings.Replace(string(raw), rule, "stock.movement.moved_on is not after stock.movement.counted_on if present\n", 1)
	if err := os.WriteFile(rules, []byte(withIfPresent), 0o644); err != nil {
		t.Fatal(err)
	}

	got := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	output := got.stdout + got.stderr
	if got.code == 0 {
		t.Fatalf("adding `if present` left the undecided example unchallenged: %s", output)
	}
	if !strings.Contains(output, "RULE_EXAMPLE_MISMATCH") ||
		!strings.Contains(output, "expects undecided") ||
		!strings.Contains(output, "answers satisfied") {
		t.Fatalf("the example row did not report the changed answer: %s", output)
	}

	// Stating the answer the new spelling gives makes the Workspace valid again:
	// the row now reads "outside the rule, so it holds".
	fixed := strings.Replace(withIfPresent, "| 2026-11-10 |  | undecided |", "| 2026-11-10 |  | satisfied |", 1)
	if fixed == withIfPresent {
		t.Fatal("the example row with no counting date was not found")
	}
	if err := os.WriteFile(rules, []byte(fixed), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); got.code != 0 {
		t.Fatalf("`if present` with the satisfied example did not validate: %s%s", got.stdout, got.stderr)
	}
}
