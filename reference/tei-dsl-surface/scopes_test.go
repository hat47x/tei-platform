package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A row-scoped operator is asked once for the relation, not once per row. The
// expected answers cover every/any quantifiers, a refutation in a partly read
// relation, and the two identities over an empty relation.
func TestRowScopedOperatorsMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.scopes.json"))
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

// The folds have identities: "every row holds" over no rows holds, while
// "some row holds" over no rows fails. That is not the same as "no rows read".
func TestRowScopedEmptyRelationUsesTheFoldIdentity(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: nil, Coverage: CoverageComplete}}

	got, err := w.Decide("sales.order_line.quantities_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied {
		t.Fatalf("every-at-most over no rows = %+v", got)
	}

	got, err = w.Decide("sales.order_line.keys_some_same", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied {
		t.Fatalf("some-same-as over no rows = %+v", got)
	}
}

// A row-scoped operator is asked of records; a constant belongs to no record,
// so it is refused rather than expanded to every row.
// A constant states one value for the whole relation, so it is written into
// every row rather than refused.
func TestRowScopedOperatorAcceptsAConstantBinding(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.integer
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator tei.number.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement tei.number.every_at_most use tei.number.every-at-most
rule sales.order_line.quantities_at_most
  sales.order_line.quantity is tei.number.every_at_most limit: 10 per sales.order.lines
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.quantities_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied {
		t.Fatalf("got = %+v", got)
	}
}

// A row-scoped rule is asked of a relation's rows. Without `per <relation>` the
// relation is not named, so the rule is refused rather than answered from the
// data its attribute happens to belong to.
func TestRowScopedRuleWithoutScopeIsRefused(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.integer
operator tei.number.every_at_most
  takes value: number of each row
  takes limit: number
implement tei.number.every_at_most use tei.number.every-at-most
rule sales.order_line.quantities_at_most
  sales.order_line.quantity is tei.number.every_at_most limit: sales.order_line.quantity
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	_, err = w.Decide("sales.order_line.quantities_at_most", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_RULE_SCOPE" {
		t.Fatalf("err = %v", err)
	}
}

// The declaration's `absent as` is a name the rule may ask for on the subject;
// every later input must state its own mapping on the assignment.
func TestRowScopedAbsentMappingBelongsToTheInput(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute limit std.integer
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator tei.number.every_at_most
  takes value: number of each row absent as zero
  takes limit: number
  refutes on some rows
implement tei.number.every_at_most use tei.number.every-at-most
rule sales.order_line.subject_mapped
  sales.order_line.quantity is tei.number.every_at_most limit: sales.order_line.limit per sales.order.lines
rule sales.order_line.both_mapped
  sales.order_line.quantity is tei.number.every_at_most limit: sales.order_line.limit or zero per sales.order.lines
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{
		"sales.order_line.quantity": {Kind: ValueAbsent},
		"sales.order_line.limit":    {Kind: ValueAbsent},
	}}, Coverage: CoverageComplete}}

	got, err := w.Decide("sales.order_line.subject_mapped", rows)
	if err != nil {
		t.Fatalf("subject_mapped: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-1") {
		t.Fatalf("subject_mapped = %+v", got)
	}

	got, err = w.Decide("sales.order_line.both_mapped", rows)
	if err != nil {
		t.Fatalf("both_mapped: %v", err)
	}
	if got.State != StateSatisfied {
		t.Fatalf("both_mapped = %+v", got)
	}
}

// A column the reader did not return is not "no value": it is unread, and a
// universal row-scoped answer cannot settle on it.
// An explicitly unread cell is unread, not absent: the fold cannot settle.
func TestRowScopedExplicitUnreadIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{
			"sales.order_line.quantity": {Kind: ValueUnread},
			"sales.order_line.limit":    {Kind: ValueNumber, Number: 10},
		},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.quantities_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("got = %+v", got)
	}
}

// The product's every-at-most keeps a witnessed counterexample wherever it was
// read; unread or absent rows cannot hide it, and without a counterexample they
// leave the answer undecided. The expected states are written here, not read
// back from the implementation.
func TestEveryAtMostKeepsCounterexampleRegardlessOfRowOrder(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
  attribute limit std.decimal
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most
rule sales.order_line.bounded:
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.limit per sales.order.lines
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	type cell struct {
		kind   ValueKind
		number float64
	}
	num := func(n float64) cell { return cell{kind: ValueNumber, number: n} }
	absent := cell{kind: ValueAbsent}
	unread := cell{kind: ValueUnread}
	cases := []struct {
		name   string
		values []cell
		limits []cell
		want   string
	}{
		{"counterexample then null", []cell{num(5), absent}, []cell{num(4), num(10)}, StateNotSatisfied},
		{"null then counterexample", []cell{absent, num(5)}, []cell{num(10), num(4)}, StateNotSatisfied},
		{"counterexample then unread", []cell{num(5), unread}, []cell{num(4), num(10)}, StateNotSatisfied},
		{"unread then counterexample", []cell{unread, num(5)}, []cell{num(10), num(4)}, StateNotSatisfied},
		{"null no counterexample", []cell{absent, num(5)}, []cell{num(10), num(10)}, StateUndecided},
		{"unread no counterexample", []cell{unread, num(5)}, []cell{num(10), num(10)}, StateUndecided},
		{"every row at most", []cell{num(2), num(5)}, []cell{num(10), num(5)}, StateSatisfied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := make([]Row, 0, len(tc.values))
			for i := range tc.values {
				rows = append(rows, Row{
					"sales.order_line.quantity": {Kind: tc.values[i].kind, Number: tc.values[i].number},
					"sales.order_line.limit":    {Kind: tc.limits[i].kind, Number: tc.limits[i].number},
				})
			}
			got, err := w.Decide("sales.order_line.bounded", Rows{"sales.order_line": RowSet{Rows: rows, Coverage: CoverageComplete}})
			if err != nil {
				t.Fatalf("decide: %v", err)
			}
			if got.State != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestRowScopedUnreadColumnIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "scopes.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.quantities_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-2") {
		t.Fatalf("got = %+v", got)
	}
}
