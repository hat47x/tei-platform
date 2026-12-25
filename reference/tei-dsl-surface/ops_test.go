package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type expectedDecision struct {
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Coverage string `json:"coverage"`
}

// The expected answers in fixtures/expected.json are written by hand from the
// row data, not generated from the evaluator. They are the independent side of
// the comparison.
func TestDecideMatchesIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.json"))
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	var expected map[string]map[string]expectedDecision
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("expected json: %v", err)
	}
	if len(expected) != 2 {
		t.Fatalf("expected files = %d, want 2", len(expected))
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

func TestDecideReportsRowsNotRead(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	got, err := w.Decide("sales.order_line.quantity_positive", Rows{})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || got.Reason != "rows-not-read" || got.Coverage != CoveragePartial {
		t.Fatalf("got %+v", got)
	}
}

func TestDecideEmptyRowSetIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	got, err := w.Decide("sales.order_line.quantity_positive", Rows{"sales.order_line": RowSet{}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	// An empty read is neither a witness nor a counterexample.
	if got.State != StateUndecided || got.Reason != "no-rows" {
		t.Fatalf("got %+v", got)
	}
}

func TestDecideRefusesDeclaredOperatorWithoutImplementation(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.at_least_thousand
  takes value number
rule sales.order_line.huge
  attribute sales.order_line.quantity
  is sales.at_least_thousand
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 5}}}}}
	_, err = w.Decide("sales.order_line.huge", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_NO_IMPLEMENTATION" {
		t.Fatalf("err = %v", err)
	}
}

// The same five concepts are enough for a second domain: the member rules use
// relation-unique and a declared text operator, and the expected answers come
// from fixtures/expected.members.json, written by hand.
func TestDecideSecondDomainMatchesIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "members.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.members.json"))
	if err != nil {
		t.Fatalf("read expected: %v", err)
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
				t.Fatalf("%s = %+v, want %+v", ruleID, got, want)
			}
		}
	}
}

func TestDecideRefusesTypeMismatch(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{
			"sales.order_line.line_number": {Kind: ValueNumber, Number: 1},
			"sales.order_line.quantity":    {Kind: ValueText, Text: "5"},
		},
	}}}
	_, err := w.Decide("sales.order_line.quantity_positive", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TYPE" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRowsRefusesNonCanonicalKeys(t *testing.T) {
	_, err := ParseRows([]byte(`{"OrderLine": [{"quantity": 1}]}`))
	ds, ok := err.(*Diagnostics)
	if !ok || len(ds.Items) == 0 || ds.Items[0].Code != "E_ROWS_DATA_ID" {
		t.Fatalf("err = %v", err)
	}

	_, err = ParseRows([]byte(`{"sales.order_line": [{"quantity": 1}]}`))
	ds, ok = err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROWS_ATTRIBUTE_ID" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRowsRefusesStructuredCell(t *testing.T) {
	_, err := ParseRows([]byte(`{"sales.order_line": [{"sales.order_line.quantity": [1,2]}]}`))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROWS_CELL" {
		t.Fatalf("err = %v", err)
	}
}
