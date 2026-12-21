package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func checkExpectedFile(t *testing.T, workspacePath, rowsFile, expectedFile string) {
	t.Helper()
	w := lowerFiles(t, workspacePath)
	b, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	var expected map[string]map[string]expectedDecision
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("expected json: %v", err)
	}
	if len(expected) != 1 {
		t.Fatalf("expected files = %d, want 1", len(expected))
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", rowsFile))
	if err != nil {
		t.Fatalf("load %s: %v", rowsFile, err)
	}
	for ruleID, want := range expected[rowsFile] {
		got, err := w.Decide(ruleID, rows)
		if err != nil {
			t.Fatalf("decide %s: %v", ruleID, err)
		}
		if got.State != want.State || got.Reason != want.Reason || got.Coverage != want.Coverage {
			t.Fatalf("%s = %+v, want %+v", ruleID, got, want)
		}
	}
}

// One operator with two constant bindings, written in the product
// rule-authoring form (`low: 0 high: 100`). The expected answers are hand
// written from fixtures/rows.json.
func TestOperatorWithConstantBindings(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "sales.within.dsl"),
		"rows.json",
		filepath.Join("fixtures", "expected.within.json"))
}

// The same rows read partially: a positive rule (no refutation policy) cannot
// say not-satisfied on a counterexample it did not see all of, while an
// operator that declares `refutes on some rows` does settle.
func TestPartialReadPolicies(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "sales.partial.dsl"),
		"rows.partial.json",
		filepath.Join("fixtures", "expected.partial.json"))
}

// A declared absent mapping is explicit: an absent value reads as the name
// the operator states (`absent as zero`), while a value without any mapping
// stays undecided. `of each row` is carried on the input declaration.
func TestOperatorDeclaredAbsentMapping(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "stock.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.stock.json"))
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
				t.Fatalf("decide %s: %v", ruleID, err)
			}
			if got.State != want.State || got.Reason != want.Reason || got.Coverage != want.Coverage {
				t.Fatalf("%s over %s = %+v, want %+v", ruleID, rowsFile, got, want)
			}
		}
	}

	// The candidate carries the same metadata both the product surface and the
	// evaluator need: of-each-row and the absent mapping.
	op, ok := w.Operators["stock.at_most_limit"]
	if !ok {
		t.Fatalf("operator missing")
	}
	if len(op.Inputs) != 2 || !op.Inputs[0].OfEachRow || op.Inputs[0].AbsentAs != "zero" || op.Inputs[1].Name != "limit" {
		t.Fatalf("operator inputs = %+v", op.Inputs)
	}
}

// Dates are typed values, and `if present` is an explicit statement: without
// it, a row whose compared date is absent is undecided, not satisfied.
func TestDateComparisonAndIfPresent(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "period.demo.dsl"),
		"rows.period.json",
		filepath.Join("fixtures", "expected.period.json"))
}

func TestWithinOperatorRefusesInvertedRange(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.within.dsl"))
	rd, ok := w.RuleByID("sales.order_line.quantity_in_range")
	if !ok {
		t.Fatalf("rule missing")
	}
	// Bind low above high through a second rule that uses the same operator.
	invertedSource := `namespace sales
data OrderLine
  attribute quantity std.decimal
operator sales.within
  takes value: number
  takes low: number
  takes high: number
implement sales.within use tei.number.within
rule sales.order_line.inverted
  sales.order_line.quantity is sales.within low: 100 high: 0
`
	w2, err := lowerSource(t, invertedSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 5}}}}}
	_, err = w2.Decide("sales.order_line.inverted", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATION" {
		t.Fatalf("err = %v", err)
	}
	_ = rd
}

func TestDateTypeIsChecked(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "period.demo.dsl"))
	rows := Rows{"hr.membership": RowSet{Rows: []Row{{
		"hr.membership.starts_on": {Kind: ValueText, Text: "2026-13-01"},
		"hr.membership.ends_on":   {Kind: ValueText, Text: "2026-12-31"},
	}}}}
	_, err := w.Decide("hr.membership.period_strict", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TYPE" {
		t.Fatalf("err = %v", err)
	}
}
