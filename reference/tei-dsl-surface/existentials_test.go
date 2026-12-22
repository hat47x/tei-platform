package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"
)

// The existential duals (#7154) answer "some row witnesses the comparison".
// The expectations below are written from the product's stated meaning: a
// witness settles the answer wherever it was read, a row on the boundary is
// not a witness, and the empty relation refutes "some row".

// The same existential meaning is also checked from checked-in fixtures with a
// hand-written expected file, so the answers live in data rather than only in
// this test body: complete rows and a partially read row set.
func TestExistentialsFromFixtures(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "existentials.demo.dsl"),
		"rows.existentials.json",
		filepath.Join("fixtures", "expected.existentials.json"))
}

func TestExistentialsPartialFromFixtures(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "existentials.demo.dsl"),
		"rows.existentials.partial.json",
		filepath.Join("fixtures", "expected.existentials.partial.json"))
}

const existentialSource = `namespace demo
data Line
  attribute qty std.decimal
  attribute cap std.decimal
data Order
  attribute order_id std.identifier
  relation lines to demo.line many
operator demo.some_above
  takes value: number of each row
  takes limit: number
  confirms on some rows
implement demo.some_above use tei.number.some-above
operator demo.some_below
  takes value: number of each row
  takes floor: number
  confirms on some rows
implement demo.some_below use tei.number.some-below
operator demo.some_outside
  takes value: number of each row
  takes low: number
  takes high: number
  confirms on some rows
implement demo.some_outside use tei.number.some-outside
rule demo.line.any_above:
  demo.line.qty is demo.some_above limit: demo.line.cap per demo.order.lines
rule demo.line.any_below:
  demo.line.qty is demo.some_below floor: demo.line.cap per demo.order.lines
rule demo.line.any_outside:
  demo.line.qty is demo.some_outside low: 1 high: demo.line.cap per demo.order.lines
`

func existentialRows(t *testing.T, pairs [][2]float64, coverage string) Rows {
	t.Helper()
	rows := make([]Row, 0, len(pairs))
	for _, p := range pairs {
		rows = append(rows, Row{
			"demo.line.qty": {Kind: ValueNumber, Number: p[0]},
			"demo.line.cap": {Kind: ValueNumber, Number: p[1]},
		})
	}
	return Rows{"demo.line": RowSet{Rows: rows, Coverage: coverage}}
}

func TestSomeAboveWitnessDecidesAndEmptyRefutes(t *testing.T) {
	w, err := lowerSource(t, existentialSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	cases := []struct {
		name  string
		pairs [][2]float64
		want  string
	}{
		{"witness first", [][2]float64{{5, 4}, {1, 10}}, StateSatisfied},
		{"witness last", [][2]float64{{1, 10}, {5, 4}}, StateSatisfied},
		{"on the boundary is not a witness", [][2]float64{{4, 4}, {2, 10}}, StateNotSatisfied},
		{"all below", [][2]float64{{1, 10}, {2, 10}}, StateNotSatisfied},
		{"empty relation refutes some", [][2]float64{}, StateNotSatisfied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := w.Decide("demo.line.any_above", existentialRows(t, tc.pairs, CoverageComplete))
			if err != nil {
				t.Fatalf("decide: %v", err)
			}
			if got.State != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestSomeAboveUnreadDoesNotHideWitness(t *testing.T) {
	w, err := lowerSource(t, existentialSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	withWitness := Rows{"demo.line": RowSet{Rows: []Row{
		{"demo.line.qty": {Kind: ValueUnread}, "demo.line.cap": {Kind: ValueNumber, Number: 10}},
		{"demo.line.qty": {Kind: ValueNumber, Number: 5}, "demo.line.cap": {Kind: ValueNumber, Number: 4}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("demo.line.any_above", withWitness)
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("witness hidden: %+v %v", got, err)
	}
	withoutWitness := Rows{"demo.line": RowSet{Rows: []Row{
		{"demo.line.qty": {Kind: ValueUnread}, "demo.line.cap": {Kind: ValueNumber, Number: 10}},
		{"demo.line.qty": {Kind: ValueNumber, Number: 1}, "demo.line.cap": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err = w.Decide("demo.line.any_above", withoutWitness)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("got %+v", got)
	}
}

func TestSomeAbovePartialReadWithWitnessConfirms(t *testing.T) {
	w, err := lowerSource(t, existentialSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide("demo.line.any_above", existentialRows(t, [][2]float64{{5, 4}}, CoveragePartial))
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("partial witness: %+v %v", got, err)
	}
	got, err = w.Decide("demo.line.any_above", existentialRows(t, [][2]float64{{1, 10}}, CoveragePartial))
	if err != nil || got.State != StateUndecided {
		t.Fatalf("partial without witness: %+v %v", got, err)
	}
}

func TestSomeBelowIsStrict(t *testing.T) {
	w, err := lowerSource(t, existentialSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide("demo.line.any_below", existentialRows(t, [][2]float64{{3, 4}}, CoverageComplete))
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("below: %+v %v", got, err)
	}
	got, err = w.Decide("demo.line.any_below", existentialRows(t, [][2]float64{{4, 4}}, CoverageComplete))
	if err != nil || got.State != StateNotSatisfied {
		t.Fatalf("on the floor is not below: %+v %v", got, err)
	}
}

func TestSomeOutsideWitnessAndWrongRange(t *testing.T) {
	w, err := lowerSource(t, existentialSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	// low is the constant 1; cap is the high bound.
	got, err := w.Decide("demo.line.any_outside", existentialRows(t, [][2]float64{{5, 3}}, CoverageComplete))
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("outside: %+v %v", got, err)
	}
	got, err = w.Decide("demo.line.any_outside", existentialRows(t, [][2]float64{{2, 3}}, CoverageComplete))
	if err != nil || got.State != StateNotSatisfied {
		t.Fatalf("inside: %+v %v", got, err)
	}
	// A low above its high is a wrong range specification, refused before any
	// row is compared even when another row would witness.
	inverted := Rows{"demo.line": RowSet{Rows: []Row{
		{"demo.line.qty": {Kind: ValueNumber, Number: 5}, "demo.line.cap": {Kind: ValueNumber, Number: 3}},
	}, Coverage: CoverageComplete}}
	// cap=0 makes low(1) > high(0).
	inverted["demo.line"] = RowSet{Rows: []Row{
		{"demo.line.qty": {Kind: ValueNumber, Number: 5}, "demo.line.cap": {Kind: ValueNumber, Number: 0}},
	}, Coverage: CoverageComplete}
	_, err = w.Decide("demo.line.any_outside", inverted)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATION" || !strings.Contains(ds.Items[0].Message, "greater than high") {
		t.Fatalf("inverted range err = %v", err)
	}
}
