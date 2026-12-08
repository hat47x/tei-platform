//go:build !tei_repair_only

// plan/NOW.md road item 5 is now stated as an inventory: every type, in both
// the one-record and the row-set form, is decided on real PostgreSQL rows.
//
// Two guards already read the registry: shipped_impl_db_coverage_test.go checks
// each shipped implementation has evidence, and typed_form_inventory_test.go
// checks each (type, form) cell is occupied. Neither reads the *reference
// Workspace*, which is where a reader learns what the typed predicates mean: it
// declares eight operators and prints an example table beside each. The
// examples are compared with the selected implementations by `tei validate`, but
// nothing required the declared operators to be decided from a real row — a
// ninth operator could ship with an example table, validate cleanly, and never
// be read from PostgreSQL.
//
// This test makes that requirement mechanical over the reference's own
// declarations, so adding one forces a decision.
package shippedcoverage_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// referencePredicateSource is where the reference Workspace states the typed
// predicates and their example tables.
var referencePredicateSource = []string{
	"reference", "workspace", "semantic", "sales", "predicates.tei.md",
}

var referenceOperatorDecl = regexp.MustCompile(`operator (sales\.[A-Za-z0-9_]+):`)

// TestEveryReferenceTypedPredicateIsDecidedOnRealRows closes the inventory over
// the reference Workspace's own declarations.
//
// The evidence rule is the same one the other two guards use: a test that reads
// real PostgreSQL rows must name the operator, and the postgres workflow must
// require that test's PASS by name. Naming is enough here because the operators
// are reached through rules the tests write, so a test that names the operator
// is a test that decides it — the two registry guards then check that the
// implementation answering it has evidence in its own right.
func TestEveryReferenceTypedPredicateIsDecidedOnRealRows(t *testing.T) {
	required := requiredTestNames(t)
	if len(required) == 0 {
		t.Fatal("the workflow names no required tests; the guard would be vacuous")
	}

	declared := referenceDeclaredOperators(t)
	if len(declared) == 0 {
		t.Fatal("the reference Workspace declares no typed predicate; the guard would be vacuous")
	}

	evidence := referenceOperatorEvidence(t)
	for _, operator := range declared {
		tests := evidence[operator]
		if len(tests) == 0 {
			t.Errorf("the reference Workspace declares %s but no real-database test names it; "+
				"add a rule over it and a test that reads a real row, or stop declaring it", operator)
			continue
		}
		// At least one of the tests naming the operator must have its PASS
		// required by the workflow, so the evidence cannot live only in CI's
		// optional set.
		covered := false
		for _, name := range tests {
			if required[name] {
				covered = true
				break
			}
		}
		if !covered {
			t.Errorf("the reference Workspace declares %s and %v name it, but the postgres workflow "+
				"requires no PASS from any of them", operator, tests)
		}
	}
}

// referenceDeclaredOperators reads the operators the reference declares.
func referenceDeclaredOperators(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(repoPath(t, referencePredicateSource...))
	if err != nil {
		t.Fatalf("cannot read the reference's typed-predicate source: %v", err)
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range referenceOperatorDecl.FindAllStringSubmatch(string(raw), -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, m[1])
	}
	return out
}

// referenceOperatorEvidence maps each declared operator to the real-database
// tests that name it. A test is a candidate when it declares the DSN the shipped
// CLI reads or calls one of the shared fixture helpers, which is how the other
// guards recognise a real-database test.
func referenceOperatorEvidence(t *testing.T) map[string][]string {
	t.Helper()
	type testBody struct {
		name string
		text string
	}
	var bodies []testBody
	for _, root := range []string{repoPath(t, "cmd"), repoPath(t, "internal")} {
		err := filepath.Walk(root, func(path string, info os.FileInfo, readErr error) error {
			if readErr != nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			text := string(body)
			real := false
			for _, marker := range realDBMarkers {
				if strings.Contains(text, marker) {
					real = true
					break
				}
			}
			if !real {
				return nil
			}
			for _, m := range funcDecl.FindAllStringSubmatch(text, -1) {
				bodies = append(bodies, testBody{name: m[1], text: text})
			}
			return nil
		})
		if err != nil {
			t.Fatalf("cannot walk %s: %v", root, err)
		}
	}
	out := map[string][]string{}
	for _, operator := range referenceDeclaredOperators(t) {
		for _, body := range bodies {
			if strings.Contains(body.text, operator) {
				out[operator] = append(out[operator], body.name)
			}
		}
	}
	return out
}
