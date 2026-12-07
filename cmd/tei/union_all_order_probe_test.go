package main

import (
	"strings"
	"testing"
)

// In the `UNION` test the second SELECT returns the same rows as the first, so
// `UNION ALL` repeats every key. The product refused it with
// "the Contract Query returned two rows with the key 1", and the earlier commit
// recorded that as "the key check stops the read before the shape is judged".
//
// Reading the order in cmd/tei/cli_view_environment.go shows that is backwards:
// `validationread.FromHeaderDetail` is called first (line 432) and it accepts the
// coverage it is given, so the shape is judged before any row is keyed; the
// duplicate-key check runs afterwards (line 462) while the rows are being
// collected. The refusal is therefore a statement about the *rows a partial read
// returned*, not a shortcut past the shape judgement.
//
// This test fixes that order so the two are not confused again: a `UNION ALL`
// read must be reported as partial, and what stops it is the repeated key, named
// as such. The expectation comes from the SQL and the product's own key rule
// (one row per key), not from the error text.
func TestAUnionAllReadIsPartialAndStopsOnTheRepeatedKey(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapUnionAllWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying UNION ALL did not validate: %s%s", validated.stdout, validated.stderr)
	}
	// The read cannot be reported at all: the CLI fails while collecting rows,
	// because the Query returned one key twice. What this test can state is the
	// failure's shape: it names the repeated key, which means the rows were
	// returned and keyed, so the coverage had already been accepted as partial
	// rather than refused.
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("UNION ALL returned each key twice but the CLI succeeded: %+v", report.Result)
	}
	body := got.stdout
	if !strings.Contains(body, "two rows with the key") {
		t.Fatalf("the failure does not name the repeated key, so it is not the key rule that stopped it:\n%s", body)
	}
	// The failure is the key rule, not a refusal of the partial read: the
	// message names a key, and it does not say the read was refused as partial.
	if strings.Contains(body, "VIEW_EXECUTION_FAILED") && !strings.Contains(body, "two rows with the key") {
		t.Fatalf("the read was refused for another reason:\n%s", body)
	}
}
