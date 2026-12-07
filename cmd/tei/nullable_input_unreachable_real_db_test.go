package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `parameter %s may be null; a null key
// reads no rows`, reached when a realization input is declared nullable.
//
// The synthetic test reaches it by setting the field in Go:
//
//	for i := range w.ContractQuerySQLRealizations {
//	    for j := range w.ContractQuerySQLRealizations[i].Inputs {
//	        w.ContractQuerySQLRealizations[i].Inputs[j].Nullable = true
//
// Nothing in the authoring language sets it. Measured: the parser that builds the
// realization's Inputs writes only Input and Parameter
// (internal/syntax/contract_query_sql_realization.go), and no non-test code in the
// repository assigns Nullable at all. The field therefore stays false for every
// Workspace a person can author, and the reason is **unreachable through the
// product** — not because a read stops, but because nothing can make the condition
// true.
//
// This test fixes that: the reference binding declares its input without any
// nullable marker, validates, and the read is **complete** (not partial for that
// reason). The last assertion is the one that matters: if the authoring language
// ever gains a way to declare a nullable input, a Workspace that uses its default
// would stop being complete here, and the test would say so.

// TestNoAuthoringSpellingDeclaresANullableInput fixes that the nullable-input
// condition cannot be produced from the authoring language.
func TestNoAuthoringSpellingDeclaresANullableInput(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	// The realization the test reads declares `input order_id -> order_id` with
	// no nullable marker.
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(realization), "    input order_id -> order_id\n") {
		t.Fatalf("unexpected realization: %s", realization)
	}
	if strings.Contains(strings.ToLower(string(realization)), "nullable") {
		t.Fatalf("the reference realization states nullable, so this test's premise changed: %s", realization)
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	// The parameter is not nullable, so this reason does not apply: the read is
	// complete, not partial for `may be null`.
	if read.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete: no input is declared nullable", read.Coverage)
	}
	if strings.Contains(got.stdout, "may be null") {
		t.Fatalf("the report names a nullable input that the authoring language cannot declare:\n%s", got.stdout)
	}
}
