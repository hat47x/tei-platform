package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMoreAggregatesEmptyRelationIdentities(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates2.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: nil, Coverage: CoverageComplete}}
	for _, rule := range []string{
		"sales.order_line.mean_at_most",
		"sales.order_line.min_at_least",
		"sales.order_line.max_at_most",
		"sales.order_line.distinct_at_most",
	} {
		got, err := w.Decide(rule, rows)
		if err != nil {
			t.Fatalf("%s: %v", rule, err)
		}
		if got.State != StateSatisfied {
			t.Fatalf("%s over no rows = %+v", rule, got)
		}
	}
}

// mean, min, max and distinct are row-scoped aggregates with the same
// explicit absent policy: only an `absent as zero` input counts an absent
// amount as zero. The expected answers are in fixtures/expected.aggregates2.json.
func TestMoreAggregatesMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates2.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.aggregates2.json"))
	if err != nil {
		t.Fatalf("expected: %v", err)
	}
	var expected map[string]map[string]expectedDecision
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("expected json: %v", err)
	}
	for rowsFile, rules := range expected {
		rows, err := LoadRowsFile(filepath.Join("fixtures", rowsFile))
		if err != nil {
			t.Fatalf("load %s: %v", rowsFile, err)
		}
		for ruleID, want := range rules {
			got, err := w.Decide(ruleID, rows)
			if err != nil {
				t.Fatalf("decide %s over %s: %v", ruleID, rowsFile, err)
			}
			if got.State != want.State || got.Reason != want.Reason || got.Coverage != want.Coverage {
				t.Fatalf("%s over %s = %+v, want %+v", ruleID, rowsFile, got, want)
			}
		}
	}
}
